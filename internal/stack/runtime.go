package stack

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var tools = map[string]string{"node": "node", "npm": "node", "npx": "node", "pnpm": "pnpm", "yarn": "yarn", "composer": "composer", "php": "php", "git": "git", "mysql": "mysql", "mysqldump": "mysql", "bun": "bun", "mailpit": "mailpit", "meilisearch": "meilisearch", "adminer": "adminer", "memcached": "memcached", "minio": "minio"}

func versionGreater(a, b string) bool {
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i, v := range aa {
		if i >= len(bb) {
			return true
		}
		n, _ := strconv.Atoi(v)
		m, _ := strconv.Atoi(bb[i])
		if n != m {
			return n > m
		}
	}
	return false
}
func preferred(home, kind, want string) (string, error) {
	var best string
	for _, p := range (&Engine{home: home}).packages() {
		if p.Installed && kind == p.Kind && (want == "" || want == p.Version || strings.HasPrefix(p.Version, want+".")) && (best == "" || versionGreater(p.Version, best)) {
			best = p.Version
		}
	}
	if best == "" {
		return "", fmt.Errorf("Chưa cài %s %s, kiểm tra ds packages", kind, want)
	}
	return best, nil
}
func globals(home string) map[string]string {
	m := map[string]string{}
	_ = readYAML(filepath.Join(home, "config", "global.yaml"), &m)
	if m == nil {
		m = map[string]string{}
	}
	var s Settings
	if readYAML(filepath.Join(home, "config", "settings.yaml"), &s) == nil {
		m["mysql"] = s.MySQL
	}
	return m
}
func SetGlobal(home, kind, ver string) error {
	if !slices.Contains([]string{"node", "php"}, kind) || ver == "" {
		return errors.New("ds global node|php <version>")
	}
	if err := setup(home); err != nil {
		return err
	}
	v, err := preferred(home, kind, ver)
	if err != nil {
		return err
	}
	m := globals(home)
	delete(m, "mysql")
	m[kind] = v
	return writeYAML(filepath.Join(home, "config", "global.yaml"), m)
}
func active(home, cwd string) (Project, map[string]string, error) {
	m := globals(home)
	var p Project
	rel, err := filepath.Rel(filepath.Join(home, "www"), cwd)
	if err == nil && filepath.IsLocal(rel) && rel != "." {
		name, _, _ := strings.Cut(rel, string(filepath.Separator))
		file := filepath.Join(home, "www", name, "devstack.yaml")
		if exists(file) {
			if err = readYAML(file, &p); err != nil {
				return p, m, err
			}
			if !validName(p.Name) || !strings.EqualFold(name, p.Name) {
				return p, m, errors.New("Sai tên dự án")
			}
			if p.PHP != "" {
				m["php"] = p.PHP
			}
			if p.Node != "" {
				m["node"] = p.Node
			}
		}
	}
	if p.Name == "" {
		links, err := linkedProjects(home)
		if err != nil {
			return p, m, err
		}
		// DetectExternal resolves junctions and Windows short names at registration.
		// Compare the same representation when launched from a project subfolder.
		if len(links) > 0 {
			if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
				cwd = resolved
			}
		}
		for _, link := range links {
			if under(link.External, cwd) && len(link.External) > len(p.External) && !missingLink(link) {
				p = link
			}
		}
		if p.PHP != "" {
			m["php"] = p.PHP
		}
		if p.Node != "" {
			m["node"] = p.Node
		}
	}
	return p, m, nil
}
func Environment(home, cwd string) (string, error) {
	p, m, err := active(home, cwd)
	if err != nil {
		return "", err
	}
	b := strings.Builder{}
	fmt.Fprintf(&b, "DevStack 1.0.3 · %s\n", cwd)
	if p.Name != "" {
		fmt.Fprintln(&b, "Project", p.Name)
	}
	for _, k := range []string{"php", "node", "pnpm", "yarn", "composer", "git", "mysql"} {
		if v, err := preferred(home, k, m[k]); err == nil {
			fmt.Fprintln(&b, k, v)
		} else if m[k] != "" {
			fmt.Fprintln(&b, err)
		}
	}
	return b.String(), nil
}
func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}
func resolve(home, cwd, tool string, args []string) (*exec.Cmd, error) {
	kind, ok := tools[tool]
	if !ok {
		return nil, errors.New("Công cụ không hợp lệ")
	}
	p, m, err := active(home, cwd)
	if err != nil {
		return nil, err
	}
	dir := func(kind string) (string, error) {
		v, err := preferred(home, kind, m[kind])
		return filepath.Join(home, "bin", kind, v), err
	}
	d, err := dir(kind)
	if err != nil {
		return nil, err
	}
	prefix := []string{}
	var exe string
	switch tool {
	case "bun", "mailpit", "meilisearch", "memcached", "minio":
		exe = filepath.Join(d, exeName(tool))
		if len(args) == 0 {
			switch tool {
			case "mailpit":
				prefix = []string{"--listen", "127.0.0.1:8025", "--smtp", "127.0.0.1:1025"}
			case "meilisearch":
				prefix = []string{"--http-addr", "127.0.0.1:7700", "--db-path", filepath.Join(home, "data", "meilisearch")}
			case "memcached":
				prefix = []string{"-l", "127.0.0.1"}
			case "minio":
				prefix = []string{"server", "--address", "127.0.0.1:9010", "--console-address", "127.0.0.1:9011", filepath.Join(home, "data", "minio")}
			}
		}
	case "adminer":
		php, err := dir("php")
		if err != nil {
			return nil, err
		}
		ini, err := phpConfig(home, php, p.Name)
		if err != nil {
			return nil, err
		}
		exe = filepath.Join(php, exeName("php"))
		prefix = []string{"-c", ini, "-S", "127.0.0.1:9080", filepath.Join(d, "adminer.php")}
	case "node", "npm", "npx", "pnpm", "yarn":
		node, err := dir("node")
		if err != nil {
			return nil, err
		}
		exe = filepath.Join(node, exeName("node"))
		if tool == "npm" || tool == "npx" {
			prefix = []string{filepath.Join(node, "node_modules", "npm", "bin", tool+"-cli.js")}
		}
		if tool == "pnpm" || tool == "yarn" {
			prefix = []string{filepath.Join(d, Package{Kind: tool}.exe())}
		}
	case "php", "composer":
		php, err := dir("php")
		if err != nil {
			return nil, err
		}
		exe = filepath.Join(php, exeName("php"))
		if runtime.GOOS == "windows" {
			ini, err := phpConfig(home, php, p.Name)
			if err != nil {
				return nil, err
			}
			prefix = []string{"-c", ini}
		}
		if tool == "composer" {
			prefix = append(prefix, filepath.Join(d, "composer.phar"))
		}
	case "mysql", "mysqldump":
		exe = filepath.Join(d, "bin", exeName(tool))
	case "git":
		exe = filepath.Join(d, "cmd", exeName("git"))
	}
	if !exists(exe) {
		return nil, fmt.Errorf("Không tìm thấy %s", exe)
	}
	cmd := exec.Command(exe, append(prefix, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(exe)+string(os.PathListSeparator)+filepath.Join(home, "shims")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return cmd, nil
}
func runInteractive(c *exec.Cmd) error {
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	defer signal.Stop(ch)
	return c.Run()
}

// The CLI uses hard links so each shim can dispatch without a shell or re-quoting arguments.
func DispatchShim() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
	if _, ok := tools[name]; !ok || filepath.Base(filepath.Dir(exe)) != "shims" {
		return false
	}
	home := filepath.Dir(filepath.Dir(exe))
	cwd, _ := os.Getwd()
	cmd, err := resolve(home, cwd, name, os.Args[1:])
	if err == nil {
		err = runInteractive(cmd)
	}
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return true
}
func ensureShims(home string) error {
	exe := filepath.Join(home, exeName("ds"))
	if !exists(exe) {
		return fmt.Errorf("Thiếu %s", exe)
	}
	dir := filepath.Join(home, "shims")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	src, err := os.Stat(exe)
	if err != nil {
		return err
	}
	installed := map[string]bool{}
	for _, p := range (&Engine{home: home}).packages() {
		if p.Installed {
			installed[p.Kind] = true
		}
	}
	for name, k := range tools {
		if !installed[k] {
			continue
		}
		f := filepath.Join(dir, exeName(name))
		if old, er := os.Stat(f); er == nil {
			if os.SameFile(old, src) {
				continue
			}
			if !exists(f + ".managed") {
				return fmt.Errorf("Tệp đã tồn tại: %s", f)
			}
			if old.Size() == src.Size() && old.ModTime().Equal(src.ModTime()) {
				continue
			}
			if err = os.Remove(f); err != nil {
				return err
			}
		}
		if err = os.Link(exe, f); err != nil {
			if exists(f) {
				continue
			}
			b, er := os.ReadFile(exe)
			if er != nil {
				return er
			}
			if er = os.WriteFile(f, b, 0700); er != nil {
				return er
			}
			_ = os.Chtimes(f, src.ModTime(), src.ModTime())
		}
		if err = os.WriteFile(f+".managed", nil, 0600); err != nil {
			return err
		}
	}
	return nil
}
func ShellDir(home, name string) (string, error) {
	if name == "" {
		return home, nil
	}
	c, err := load(home)
	if err != nil {
		return "", err
	}
	for _, p := range c.Projects {
		if p.Name == name {
			return p.Directory(home), nil
		}
	}
	return "", errors.New("Không tìm thấy project")
}
func ShellEnv(home string) ([]string, error) {
	if err := ensureShims(home); err != nil {
		return nil, err
	}
	env := []string{}
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		if !strings.EqualFold(k, "PATH") && !strings.EqualFold(k, "DEVSTACK_HOME") {
			env = append(env, item)
		}
	}
	return append(env, "DEVSTACK_HOME="+home, "PATH="+strings.Join([]string{filepath.Join(home, "shims"), home, os.Getenv("PATH")}, string(os.PathListSeparator))), nil
}
func Shell(home, name string) error {
	dir, err := ShellDir(home, name)
	if err != nil {
		return err
	}
	if name == "" {
		dir, _ = os.Getwd()
	}
	env, err := ShellEnv(home)
	if err != nil {
		return err
	}
	c := exec.Command(shellPath(), "-NoLogo", "-NoExit", "-Command", "$Host.UI.RawUI.WindowTitle='DevStack Terminal'; Write-Host 'DevStack 1.0.3  |  ds env' -ForegroundColor Cyan")
	c.Env = env
	c.Dir = dir
	return runInteractive(c)
}
