package stack

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

type Engine struct {
	lastHosts string
	progress  atomic.Pointer[string]
	home      string
	mu        sync.Mutex
	db        *sql.DB
	running   map[string]*process
	closing   bool
	backingUp bool
	policy    Policy
	retry     map[string]attempt
}
type Event struct{ Time, Service, Message string }
type Result struct {
	HostsPending      bool
	HostsIssue        string
	Checks            []Check `json:",omitempty"`
	Policy            Policy
	Frameworks        map[string]string
	AutoMySQL         bool
	Home, Error, Text string
	Config            Config
	Packages          []Package
	Services          []Service
	Events            []Event
}

func New(home string) (*Engine, error) {
	if err := setup(home); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", filepath.Join(home, "data", "history.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS events(stamp TEXT, service TEXT, message TEXT)"); err != nil {
		db.Close()
		return nil, err
	}
	e := &Engine{home: home, db: db, running: map[string]*process{}, retry: map[string]attempt{}}
	if err = readYAML(e.policyPath(), &e.policy); err != nil && !os.IsNotExist(err) {
		db.Close()
		return nil, err
	}
	e.prepareInstalledPHP()
	return e, nil
}
func (e *Engine) Do(args []string) (r Result) {
	if len(args) == 1 && args[0] == "progress" {
		if p := e.progress.Load(); p != nil {
			r.Text = *p
		}
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r.Home = e.home
	if e.closing {
		r.Error = "Đang đóng"
		return
	}
	e.reap()
	if len(args) == 1 && (args[0] == "health" || args[0] == "report") {
		checks := e.health()
		if args[0] == "report" {
			return Result{Text: healthReport(checks)}
		}
		return Result{Checks: checks, Text: healthReport(checks)}
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	msg, err := e.execute(args)
	if err != nil {
		r.Error = err.Error()
		e.event(args[0], r.Error)
	}
	r.Text = msg
	if args[0] == "logs" || args[0] == "shutdown" {
		return
	}
	c, err := load(e.home)
	if err != nil {
		if r.Error == "" {
			r.Error = err.Error()
		}
	} else {
		r.AutoMySQL = exists(e.path("config", "mysql-autostart"))
		r.Config = c
		if args[0] == "status" {
			pending, er := hostsDelta(hostsPath(), c)
			r.HostsPending = pending
			if er != nil {
				r.HostsIssue = er.Error()
			}
		}
		r.Policy = e.policy
		r.Frameworks = map[string]string{}
		for _, p := range c.Projects {
			r.Frameworks[p.Name] = e.describeProject(p)
		}
		r.Services = e.plan(c)
	}
	r.Packages = e.packages()
	rows, err := e.db.Query("SELECT stamp,service,message FROM events ORDER BY rowid DESC LIMIT 16")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var v Event
			if rows.Scan(&v.Time, &v.Service, &v.Message) == nil {
				r.Events = append(r.Events, v)
			}
		}
	}
	return
}
func (e *Engine) execute(a []string) (string, error) {
	arg := func(i int) string {
		if i >= len(a) {
			return ""
		}
		return a[i]
	}
	id := arg(1)
	switch a[0] {
	case "start", "stop", "restart", "logs", "port":
		if strings.HasPrefix(id, "php-") {
			if c, err := load(e.home); err == nil {
				for _, s := range e.runtimes(c) {
					if s.matchesID(id) {
						id = s.ID
						break
					}
				}
			}
		}
	}
	switch a[0] {
	case "status", "packages", "projects":
		return "", nil
	case "restore-redis":
		return "Đã lưu snapshot, hãy chạy Redis", e.redisRestore(id)
	case "project":
		return e.inspectProject(id)
	case "policy":
		return "Đã lưu chính sách", e.configurePolicy(id)
	case "startup":
		return "", e.startup()
	case "port":
		return "Đã đổi cổng", e.movePort(id, arg(2), arg(3))
	case "switch-php":
		return "Đã chuyển PHP", e.switchPHP(id)
	case "php-settings":
		return e.phpSettings(id, arg(2))
	case "daily":
		return e.schedule(id, arg(2), arg(3))
	case "mysql-access":
		return e.access(id, arg(2), arg(3))
	case "discover":
		b, err := json.Marshal(e.discover())
		return string(b), err
	case "mysql-auto":
		file := e.path("config", "mysql-autostart")
		if id == "on" {
			return "Đã bật tự chạy MySQL", writeFile(file, nil)
		}
		if id == "off" {
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
				return "", err
			}
			return "Đã tắt tự chạy MySQL", nil
		}
		return "", errors.New("Chọn bật hoặc tắt")
	case "doctor":
		c, err := load(e.home)
		if err != nil {
			return "", err
		}
		var issues []error
		for _, s := range e.plan(c) {
			if s.State != "stopped" && s.State != "running" {
				issues = append(issues, fmt.Errorf("%s: %s %s", s.ID, s.State, s.Detail))
			}
		}
		if len(e.plan(c)) == 0 {
			issues = append(issues, errors.New("Chưa bật dịch vụ nào"))
		}
		if len(issues) > 0 {
			return "", errors.Join(issues...)
		}
		return "Cấu hình, binary và cổng hợp lệ", nil
	case "logs":
		if !extra(id) && !web(id) && id != "php" && id != "quick" && id != "caddy" && id != "mysql" && !(strings.HasPrefix(id, "node-") && validName(id[5:])) && !(strings.HasPrefix(id, "php-") && validName(id[4:])) {
			return "", errors.New("Chọn caddy, mysql, php hoặc php-<project>")
		}
		f, err := os.Open(e.log(id))
		if err != nil {
			return "", err
		}
		defer f.Close()
		if st, er := f.Stat(); er == nil && st.Size() > 32768 {
			_, _ = f.Seek(-32768, io.SeekEnd)
		}
		b, err := io.ReadAll(io.LimitReader(f, 32768))
		return string(b), err
	case "shutdown":
		if err := e.remember(); err != nil && e.policy.Resume {
			return "", err
		}
		err := e.stopTarget("")
		if err == nil {
			e.closing = true
		}
		return "Đã tắt DevStack", err
	case "start":
		delete(e.retry, id)
		return "Đã khởi động", e.start(id)
	case "stop":
		return "Đã dừng", e.stopTarget(id)
	case "restart":
		if err := e.stopTarget(id); err != nil {
			return "", err
		}
		return "Đã khởi động lại", e.start(id)
	case "clean-cache":
		return e.cleanCache()
	case "install":
		if id == "stack" || id == "default" {
			c, err := load(e.home)
			if err != nil {
				return "", err
			}
			var failed []error
			seen := map[string]bool{}
			for _, svc := range e.plan(c) {
				pkg := svc.Kind + "@" + svc.Version
				if svc.State == "missing" && !seen[pkg] {
					if err = e.install(pkg); err != nil {
						failed = append(failed, fmt.Errorf("%s · %w", pkg, err))
					}
					seen[pkg] = true
				}
			}
			if len(failed) > 0 {
				return "", errors.Join(failed...)
			}
		} else if err := e.install(id); err != nil {
			return "", err
		}
		if exists(e.path(exeName("ds"))) {
			if err := ensureShims(e.home); err != nil {
				return "", err
			}
		}
		e.event(id, "Đã cài gói")
		return "Đã cài gói", nil
	}
	switch a[0] {
	case "new", "new-node", "add", "edit", "quick", "scaffold", "node", "php", "link", "unlink":
		return e.projectChange(a)
	}
	if len(e.running) > 0 {
		return "", errors.New("Dừng tất cả dịch vụ trước khi thay đổi cấu hình")
	}
	switch a[0] {
	case "engine":
		return e.chooseEngine(id, arg(2), arg(3))
	case "settings", "mysql", "localhost":
		c, err := load(e.home)
		if err != nil {
			return "", err
		}
		if a[0] == "localhost" {
			c.LocalMode = id
			if arg(2) != "" {
				c.LocalPHP = arg(2)
			}
		} else if a[0] == "settings" {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal([]byte(id), &fields)
			if fields["Engines"] != nil {
				c.Engines = nil
			}
			if err = json.Unmarshal([]byte(id), &c.Settings); err != nil {
				return "", err
			}
		} else {
			if id == "" {
				return "", errors.New("mysql <version>|off")
			}
			if id == "off" {
				id = ""
			}
			c.MySQL = id
		}
		if err = c.validate(e.home); err != nil {
			return "", err
		}
		return "Đã lưu cấu hình", writeYAML(e.path("config", "settings.yaml"), c.Settings)
	}
	return "", errors.New("Lệnh không hợp lệ, xem ds help")
}

func (e *Engine) projectCommand(a []string) (string, error) {
	arg := func(i int) string {
		if i >= len(a) {
			return ""
		}
		return a[i]
	}
	id := arg(1)
	switch a[0] {
	case "link":
		p, err := DetectExternal(e.home, id)
		if err != nil {
			return "", err
		}
		if arg(2) != "" {
			p.Name = arg(2)
			p.Domain = p.Name + domainSuffix(e.home)
		}
		if arg(3) != "" {
			p.Domain = arg(3)
		}
		p.HTTPS = arg(4) == "https"
		p.Alias = arg(5) == "alias"
		return "Đã liên kết " + p.Domain, e.saveProject(p, true)
	case "unlink":
		if !validName(id) {
			return "", errors.New("Tên dự án không hợp lệ")
		}
		c, err := load(e.home)
		if err != nil {
			return "", err
		}
		if c.LANProject == id {
			return "", errors.New("Tắt chia sẻ LAN trước khi gỡ liên kết")
		}
		return "Đã gỡ liên kết, giữ nguyên mã nguồn", os.Remove(e.path("config", "links", id+".yaml"))
	case "scaffold":
		var spec projectSetup
		if err := json.Unmarshal([]byte(arg(2)), &spec); err != nil {
			return "", err
		}
		return e.scaffold(id, spec)
	case "quick":
		var p Project
		if err := json.Unmarshal([]byte(arg(2)), &p); err != nil {
			return "", err
		}
		return "Đã tạo dự án " + p.Name, e.quick(id, p)
	case "new-node":
		p := Project{Name: id, Runtime: "node", Node: arg(2), Domain: arg(3), HTTPS: arg(4) == "https", Script: arg(5)}
		if p.Node == "" {
			p.Node = "24.24.0"
		}
		return "Đã tạo dự án Node.js", e.saveProject(p, true)
	case "new", "add", "edit":
		p := Project{Name: id, PHP: arg(2), Domain: arg(3)}
		if a[0] == "new" {
			if p.PHP == "" {
				p.PHP = "8.4.29"
			}
			p.HTTPS = arg(4) == "https"
		} else if err := json.Unmarshal([]byte(id), &p); err != nil {
			return "", err
		}
		if err := e.saveProject(p, a[0] != "edit"); err != nil {
			return "", err
		}
		e.event(p.Name, "Đã lưu project")
		return "Đã lưu project", nil
	case "node", "php":
		mode := a[0] == "php" && id == "mode"
		if mode && (len(a) != 4 || arg(3) == "") {
			return "", errors.New("php mode <project> auto|shared|isolated")
		}
		if id != "use" && !mode {
			return "", errors.New("php use <project> <version>")
		}
		c, err := load(e.home)
		if err != nil {
			return "", err
		}
		for _, p := range c.Projects {
			if p.Name == arg(2) {
				if mode {
					if p.Runtime == "node" {
						return "", errors.New("Cần chọn dự án PHP")
					}
					p.PHPMode = arg(3)
					return "Đã đổi chế độ PHP", e.saveProject(p, false)
				}
				if a[0] == "node" {
					p.Node = arg(3)
				} else {
					p.PHP = arg(3)
				}
				return "Đã đổi phiên bản", e.saveProject(p, false)
			}
		}
		return "", errors.New("Không tìm thấy project")
	}
	return "", errors.New("Lệnh dự án không hợp lệ")
}
