package stack

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Settings struct {
	DomainSuffix                       string
	SmartDomains, DomainTLS, AutoHosts bool
	Engines                            map[string]EngineSetting
	Web, WebVersion, LANIP, LANProject string
	Upstream, LANPort                  int
	HTTP                               int
	HTTPS                              int
	Caddy                              string
	MySQL                              string
	DBPort                             int
	LocalMode                          string
	LocalPHP                           string
	PHPPort                            int
	PHPWorkers                         int
	PHPProfile                         string
	LocalTLS                           bool
}
type Project struct {
	Automatic bool   `yaml:"-"`
	PHPMode   string `yaml:"phpmode,omitempty"`
	External  string `yaml:"external,omitempty"`
	Alias     bool
	Runtime   string
	Node      string
	Script    string
	Database  string
	Name      string
	Domain    string
	Root      string
	PHP       string
	Port      int
	HTTPS     bool
}
type Config struct {
	OriginalHTTP int `json:"-" yaml:"-"`
	Settings
	Projects []Project
}

var nameRE = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,60}[a-z0-9])?$")
var verRE = regexp.MustCompile("^[0-9]+([.][0-9]+){1,3}$")
var domainRE = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,60}[a-z0-9])?[.](test|dev[.]test|local|localhost)$")

func validName(s string) bool { return nameRE.MatchString(s) && filepath.IsLocal(s) }
func token() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Base() string {
	if dir := os.Getenv("DEVSTACK_HOME"); dir != "" {
		p, _ := filepath.Abs(dir)
		return p
	}
	exe, _ := os.Executable()
	return filepath.Dir(exe)
}
func setup(home string) error {
	if strings.ContainsAny(home, "\r\n\"{}") {
		return errors.New("Đường dẫn chứa ký tự không hỗ trợ")
	}
	for _, dir := range []string{"www", "config", "data", "logs", "bin", "run", "packages", "tmp"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
			return err
		}
	}
	file := filepath.Join(home, "config", "settings.yaml")
	if _, err := os.Stat(file); os.IsNotExist(err) {
		return writeYAML(file, Settings{DomainTLS: true, DomainSuffix: ".test", HTTP: 80, HTTPS: 443, Caddy: "2.11.9", MySQL: "8.4.13.1", DBPort: 3306, LocalMode: "auto", LocalTLS: true, PHPPort: 9000, LocalPHP: "8.4.29"})
	}
	return nil
}
func writeFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func writeYAML(path string, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}
func readYAML(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := yaml.NewDecoder(io.LimitReader(f, 65536))
	dec.KnownFields(true)
	if err = dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
func load(home string) (c Config, err error) {
	c.LocalTLS = true
	c.DomainSuffix = ".test"
	c.DomainTLS = true
	if err = readYAML(filepath.Join(home, "config", "settings.yaml"), &c.Settings); err != nil {
		return
	}
	c.localDefaults(home)
	if c.DomainSuffix == "" {
		c.DomainSuffix = ".test"
	}
	if c.Web == "" {
		c.Web = "caddy"
	}
	if c.Upstream == 0 {
		c.Upstream = 19080
	}
	if c.LANPort == 0 {
		c.LANPort = 8088
	}
	if c.Engines == nil {
		c.Engines = map[string]EngineSetting{}
	}
	dirs, err := os.ReadDir(filepath.Join(home, "www"))
	if err != nil {
		return c, err
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		var p Project
		e := readYAML(filepath.Join(home, "www", d.Name(), "devstack.yaml"), &p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return c, e
		}
		if p.Name != d.Name() || p.External != "" {
			return c, fmt.Errorf("Tên project trong www/%s/devstack.yaml phải trùng tên thư mục", d.Name())
		}
		c.Projects = append(c.Projects, p)
	}
	links, err := linkedProjects(home)
	if err != nil {
		return c, err
	}
	for _, p := range links {
		if !missingLink(p) {
			c.Projects = append(c.Projects, p)
		}
	}
	if c.SmartDomains {
		c.smartSites(home, dirs, links)
	}
	if c.LANProject != "" && !slices.ContainsFunc(c.Projects, func(p Project) bool { return p.Name == c.LANProject }) {
		c.LANProject = ""
	}
	return c, c.validate(home)
}
func (c Config) validate(home string) error {
	if !allowedSuffix(c.DomainSuffix) && c.DomainSuffix != "" {
		return errors.New("Chọn .test, .dev.test, .local hoặc .localhost")
	}
	ports := map[int]bool{}
	domains := map[string]bool{}
	names := map[string]bool{}
	if !verRE.MatchString(c.Caddy) || c.MySQL != "" && !verRE.MatchString(c.MySQL) {
		return errors.New("Phiên bản dịch vụ không hợp lệ")
	}
	if !slices.Contains([]string{"", "eco", "balanced", "performance", "custom"}, c.PHPProfile) {
		return errors.New("Chế độ hiệu năng PHP không hợp lệ")
	}
	if c.PHPWorkers < 0 || c.PHPWorkers > 8 || (c.PHPProfile == "custom" && c.PHPWorkers == 0) {
		return errors.New("Số worker PHP phải từ 1 đến 8")
	}
	if !slices.Contains([]string{"auto", "always", "off"}, c.LocalMode) || !verRE.MatchString(c.LocalPHP) || c.PHPPort < 1 || c.PHPPort > 65535 {
		return errors.New("Kiểm tra chế độ localhost, phiên bản PHP và cổng FastCGI")
	}
	pp, err := c.extraValidate([]int{c.HTTP, c.HTTPS, c.DBPort})
	if err != nil {
		return err
	}
	if c.local() {
		pp = append(pp, c.PHPPort)
	}
	for _, p := range c.Projects {
		if names[p.Name] {
			return fmt.Errorf("Trùng tên dự án %s", p.Name)
		}
		names[p.Name] = true
		if p.External != "" {
			if err := checkExternal(home, p.External); err != nil {
				return err
			}
		}
		if !slices.Contains([]string{"", "auto", "shared", "isolated"}, p.PHPMode) {
			return fmt.Errorf("Chế độ PHP không hợp lệ: %s", p.Name)
		}
		if p.Runtime != "" && p.Runtime != "php" && p.Runtime != "node" || p.Node != "" && !verRE.MatchString(p.Node) || p.Runtime == "node" && p.Node == "" || p.Script != "" && !regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9:_-]{0,64}$").MatchString(p.Script) || p.Database != "" && !regexp.MustCompile("^[a-zA-Z0-9_]{1,64}$").MatchString(p.Database) {
			return fmt.Errorf("Runtime, script hoặc database không hợp lệ: %s", p.Name)
		}
		if !validName(p.Name) || !domainRE.MatchString(p.Domain) || domains[p.Domain] || p.Runtime != "node" && !verRE.MatchString(p.PHP) || !slices.Contains([]string{"public", "web", "htdocs"}, p.Root) {
			return fmt.Errorf("Cấu hình hoặc domain trùng/không hợp lệ: %s", p.Name)
		}
		if p.Runtime == "node" {
			file := "server.js"
			if p.Script != "" {
				file = "package.json"
			}
			if !exists(filepath.Join(p.Directory(home), file)) {
				return fmt.Errorf("Thiếu www/%s/%s", p.Name, file)
			}
		} else if st, err := os.Lstat(filepath.Join(p.Directory(home), p.Root)); err != nil || !st.IsDir() {
			return fmt.Errorf("Thiếu thư mục www/%s/%s", p.Name, p.Root)
		}
		domains[p.Domain] = true
		pp = append(pp, p.Port)
	}
	for _, port := range pp {
		if ports[port] || port < 1 || port > 65535 {
			return fmt.Errorf("Cổng trùng hoặc không hợp lệ: %d", port)
		}
		ports[port] = true
	}
	return nil
}
func (e *Engine) saveProject(p Project, create bool) error {
	if !validName(p.Name) {
		return errors.New("Tên chỉ gồm a-z, 0-9 và dấu gạch ngang")
	}
	c, err := load(e.home)
	if err != nil {
		return err
	}
	path := e.path("www", p.Name)
	file := filepath.Join(path, "devstack.yaml")
	if p.External != "" {
		if err := checkExternal(e.home, p.External); err != nil {
			return err
		}
		for _, other := range c.Projects {
			if other.Name != p.Name && strings.EqualFold(other.External, p.External) {
				return errors.New("Thư mục đã liên kết với " + other.Name)
			}
		}
		path = p.External
		file = e.path("config", "links", p.Name+".yaml")
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return err
		}
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	i := slices.IndexFunc(c.Projects, func(q Project) bool { return q.Name == p.Name })
	if create {
		if i >= 0 && c.Projects[i].Automatic && p.External == "" {
			c.Projects = slices.Delete(c.Projects, i, i+1)
			i = -1
		}
		if _, statErr := os.Lstat(file); !os.IsNotExist(statErr) {
			return errors.New("Đã tồn tại tệp cấu hình dự án")
		}
		if i >= 0 {
			return errors.New("Đã tồn tại project")
		}
		if p.Port == 0 {
			p.Port = 9001
			for c.reserved(p.Port) || ((c.LocalMode == "always" || p.Alias || c.local()) && p.Port == c.PHPPort) || p.Port == c.HTTP || p.Port == c.HTTPS || p.Port == c.DBPort || slices.ContainsFunc(c.Projects, func(q Project) bool { return q.Port == p.Port }) {
				p.Port++
			}
		}
		if p.Domain == "" {
			p.Domain = p.Name + c.DomainSuffix
		}
		if p.Root == "" {
			p.Root = "public"
		}
		if !slices.Contains([]string{"public", "web", "htdocs"}, p.Root) {
			return errors.New("Root phải là public, web hoặc htdocs")
		}
		if _, err = os.Lstat(path); os.IsNotExist(err) && p.External == "" {
			if err = os.Mkdir(path, 0700); err != nil {
				return err
			}
			defer func() {
				if err != nil {
					os.Remove(filepath.Join(path, "server.js"))
					os.Remove(filepath.Join(path, "package.json"))
					os.Remove(filepath.Join(path, p.Root, "index.php"))
					os.Remove(filepath.Join(path, p.Root))
					os.Remove(path)
				}
			}()
			if p.Runtime == "node" {
				if err = os.WriteFile(filepath.Join(path, "server.js"), []byte(nodeExample), 0600); err != nil {
					return err
				}
				if err = os.WriteFile(filepath.Join(path, "package.json"), []byte(`{"private":true,"scripts":{"dev":"node server.js","start":"node server.js"}}`), 0600); err != nil {
					return err
				}
			} else {
				if err = os.Mkdir(filepath.Join(path, p.Root), 0700); err != nil {
					return err
				}
				page := "<!doctype html><html lang=vi><meta charset=utf-8><title>" + p.Name + "</title><style>body{font:18px system-ui;background:#102221;color:#a3f0cf;margin:12vw}h1{font-size:56px;color:white}</style>DevStack / Local<h1>" + p.Name + "</h1>PHP <?= PHP_VERSION ?> · <?= htmlspecialchars($_SERVER['HTTP_HOST']) ?></html>"
				if err = os.WriteFile(filepath.Join(path, p.Root, "index.php"), []byte(page), 0600); err != nil {
					return err
				}
			}
		} else if err != nil {
			return err
		} else if st, _ := os.Lstat(path); st == nil || !st.IsDir() {
			return errors.New("Thư mục không hợp lệ")
		}
		c.Projects = append(c.Projects, p)
	} else {
		if i < 0 {
			return errors.New("Không tìm thấy project")
		}
		if c.Projects[i].External != p.External {
			return errors.New("Gỡ liên kết cũ trước khi đổi thư mục")
		}
		c.Projects[i] = p
	}
	if err = c.validate(e.home); err != nil {
		return err
	}
	err = writeYAML(file, p)
	return err
}

const begin = "# BEGIN DEVSTACK"
const end = "# END DEVSTACK"

func hostsContent(old []byte, projects []Project) ([]byte, error) {
	nl := "\n"
	if bytes.Contains(old, []byte("\r\n")) {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(old), "\r\n", "\n"), "\n")
	var keep []string
	inside, seen := false, false
	for _, line := range lines {
		if line == begin {
			if seen {
				return nil, errors.New("Khối hosts bị lặp")
			}
			inside = true
			seen = true
			continue
		}
		if line == end {
			if !inside {
				return nil, errors.New("Khối hosts không hợp lệ")
			}
			inside = false
			continue
		}
		if inside {
			continue
		}
		fields := strings.Fields(strings.ToLower(strings.SplitN(line, "#", 2)[0]))
		for _, p := range projects {
			if len(fields) > 1 && slices.Contains(fields[1:], p.Domain) {
				return nil, fmt.Errorf("hosts đã chứa %s, cần xử lý xung đột", p.Domain)
			}
		}
		keep = append(keep, line)
	}
	if inside {
		return nil, errors.New("Khối hosts thiếu dòng kết thúc")
	}
	s := strings.Join(keep, nl)
	if len(projects) > 0 {
		if s != "" && !strings.HasSuffix(s, nl) {
			s += nl
		}
		s += begin + nl
		for _, p := range projects {
			s += "127.0.0.1 " + p.Domain + nl
		}
		s += end + nl
	}
	return []byte(s), nil
}
func Hosts(home, mode string) (string, error) {
	var ps []Project
	if mode != "remove" {
		c, err := load(home)
		if err != nil {
			return "", err
		}
		ps = hostProjects(c)
	}
	if mode == "status" {
		path := hostsPath()
		old, er := os.ReadFile(path)
		if er != nil {
			return "", er
		}
		b, er := hostsContent(old, ps)
		if er != nil {
			return "", er
		}
		if bytes.Equal(old, b) {
			return "synced", nil
		}
		return "pending", nil
	}
	if mode == "preview" {
		b, err := hostsContent(nil, ps)
		return string(b), err
	}
	if mode != "apply" && mode != "remove" {
		return "", errors.New("hosts preview|status|apply|remove")
	}
	return applyHosts(hostsPath(), ps)
}

func applyHosts(path string, ps []Project) (string, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	b, err := hostsContent(old, ps)
	if err != nil {
		return "", err
	}
	if bytes.Equal(old, b) {
		return "hosts đã đồng bộ", nil
	}
	if err = os.WriteFile(path+".devstack-"+token()[:8]+".bak", old, 0600); err != nil {
		return "", err
	}
	if err = os.WriteFile(path, b, 0644); err != nil {
		_ = os.WriteFile(path, old, 0644)
		return "", err
	}
	return "Đã cập nhật " + path, nil
}

const nodeExample = `const http = require('node:http');
http.createServer((request, response) => {
  response.setHeader('Content-Type', 'text/plain; charset=utf-8');
  response.end('DevStack · Node.js ' + process.version + ' · ' + request.headers.host);
}).listen(Number(process.env.PORT || 3000), '127.0.0.1');
`
