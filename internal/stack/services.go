package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	MinWorkers, MaxWorkers, BusyWorkers int
	Requests, Restarts                  uint64
	Members                             []string
	PIDs                                []int
	iniHash                             string
	CPU                                 float64
	RAM                                 uint64
	Seconds                             int64
	BusyPort, Suggest                   int
	Owner                               string
	ID, Kind, Version, State, Detail    string
	Ports                               []int
	PID                                 int
}
type process struct {
	routes            string
	webConfig         Config
	pool              *phpPool
	startErr          string
	since, lastSample time.Time
	cpu, percent      float64
	closeTree         func()
	spec              Service
	cmd               *exec.Cmd
	done              chan struct{}
}

func addr(port int) string                { return "127.0.0.1:" + strconv.Itoa(port) }
func (e *Engine) path(s ...string) string { return filepath.Join(append([]string{e.home}, s...)...) }
func (e *Engine) log(id string) string    { return e.path("logs", id+".log") }
func (e *Engine) event(id, msg string) {
	_, _ = e.db.Exec("INSERT INTO events (stamp,service,message) VALUES(?,?,?)", time.Now().Format("15:04:05"), id, msg)
}
func (e *Engine) reap() {
	for id, p := range e.running {
		select {
		case <-p.done:
			delete(e.running, id)
			e.event(id, "Tiến trình đã thoát, xem log")
			if e.policy.Recover {
				a := e.retry[id]
				if time.Since(p.since) > time.Minute {
					a.Count = 0
				}
				a.Due = time.Now().Add(4 * time.Second)
				e.retry[id] = a
			}
		default:
		}
	}
}
func (e *Engine) plan(c Config) []Service {
	var out []Service
	if c.MySQL != "" {
		out = append(out, Service{ID: "mysql", Kind: "mysql", Version: c.MySQL, Ports: []int{c.DBPort}})
	}
	for _, k := range extraKinds {
		if x, ok := c.Engines[k]; ok {
			out = append(out, Service{ID: k, Kind: k, Version: x.Version, Ports: []int{x.Port}})
		}
	}
	httpOn, tlsOn := c.local(), c.local() && c.LocalTLS
	out = append(out, e.runtimes(c)...)
	for _, p := range c.Projects {
		if p.HTTPS {
			tlsOn = true
		} else {
			httpOn = true
		}
	}
	var ports []int
	if httpOn {
		if web(c.Web) {
			ports = append(ports, c.Upstream)
		} else {
			ports = append(ports, c.HTTP)
		}
	}
	if tlsOn {
		ports = append(ports, c.HTTPS)
	}
	if len(ports) > 0 {
		out = append(out, Service{ID: "caddy", Kind: "caddy", Version: c.Caddy, Ports: ports})
	}
	if httpOn && web(c.Web) {
		out = append(out, Service{ID: c.Web, Kind: c.Web, Version: c.WebVersion, Ports: []int{c.HTTP}})
	}
	for i, s := range out {
		out[i].State = "stopped"
		if proc := e.running[s.ID]; proc != nil {
			out[i].State = "running"
			if proc.pool != nil {
				proc.pool.snapshot(&out[i])
			} else {
				out[i].PID = proc.cmd.Process.Pid
				out[i].PIDs = []int{out[i].PID}
			}
			e.metadata(&out[i], proc)
			if proc.startErr != "" {
				out[i].State = "unhealthy"
				out[i].Detail = proc.startErr
			}
			if proc.spec.Version != s.Version || proc.spec.iniHash != s.iniHash || !slices.Equal(proc.spec.Ports, s.Ports) {
				out[i].Detail = "Cần khởi động lại"
			}
			if s.Kind == "mysql" {
				if err := e.pingDB(proc.spec); err != nil {
					out[i].State = "unhealthy"
					out[i].Detail = err.Error()
				}
				continue
			}
			for _, port := range proc.spec.Ports {
				if !ready(port) {
					out[i].State = "unhealthy"
				}
			}
		} else if !exists(e.binary(Package{Kind: s.Kind, Version: s.Version})) {
			out[i].State = "missing"
			out[i].Detail = "Cài " + s.Kind + "@" + s.Version
		} else if err := checkPorts(s); err != nil {
			out[i].State = "conflict"
			out[i].Detail = err.Error()
			e.conflict(c, &out[i])
		}
	}
	return out
}
func checkPorts(s Service) error {
	for _, port := range s.Ports {
		l, err := net.Listen("tcp4", addr(port))
		if err != nil {
			return fmt.Errorf("Cổng %d đang bận hoặc bị chặn: %w", port, err)
		}
		l.Close()
	}
	return nil
}
func ready(port int) bool {
	conn, err := net.DialTimeout("tcp4", addr(port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
func (e *Engine) caddyfile(c Config) string {
	var b strings.Builder
	c.OriginalHTTP = c.HTTP
	if web(c.Web) {
		c.HTTP = c.Upstream
	}
	fmt.Fprintf(&b, "{\n admin off\n auto_https disable_redirects\n skip_install_trust\n http_port %d\n https_port %d\n storage file_system {\n root \"%s\"\n }\n}\n", c.HTTP, c.HTTPS, filepath.ToSlash(e.path("data", "caddy")))
	upstreams := e.phpUpstreams(c)
	e.localSite(&b, c, upstreams[""])
	e.shareSite(&b, c, upstreams)
	for _, p := range c.Projects {
		scheme, port, tls := "http", c.HTTP, ""
		if p.HTTPS {
			scheme, port, tls = "https", c.HTTPS, " tls internal\n"
		}
		if p.Runtime == "node" {
			fmt.Fprintf(&b, "%s://%s:%d {\n bind 127.0.0.1\n%s reverse_proxy %s\n log\n}\n", scheme, p.Domain, port, tls, addr(p.Port))
			continue
		}
		fmt.Fprintf(&b, "%s://%s:%d {\n bind 127.0.0.1\n%s root * \"%s\"\n @private path /.env /.env.* /.git/* /devstack.yaml\n respond @private 404\n php_fastcgi %s\n file_server\n log\n}\n", scheme, p.Domain, port, tls, filepath.ToSlash(filepath.Join(p.Directory(e.home), p.Root)), upstreams[p.Name])
	}
	return b.String()
}
func serviceEnvironment(home string) []string {
	tmp := filepath.Join(home, "tmp")
	return append(os.Environ(), "TMPDIR="+tmp, "TEMP="+tmp, "TMP="+tmp, "PHP_FCGI_MAX_REQUESTS=0",
		"XDG_CONFIG_HOME="+filepath.Join(home, "run"), "XDG_DATA_HOME="+filepath.Join(home, "data"))
}

func phpEnvironment(home, dir string) []string {
	return append(serviceEnvironment(home), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func phpProject(id string) string {
	if id == "php" {
		return ""
	}
	return strings.TrimPrefix(id, "php-")
}

func (e *Engine) prepare(s Service, c Config, exe string, log io.Writer) ([]string, error) {
	switch s.Kind {
	case "apache", "nginx":
		return e.frontend(s, c, exe)
	case "mariadb", "postgres", "redis", "mongodb":
		return e.databaseArgs(s, exe)
	case "caddy":
		if c.local() {
			if err := e.dashboard(c); err != nil {
				return nil, err
			}
		}
		file := e.path("run", "Caddyfile")
		if err := writeFile(file, []byte(e.caddyfile(c))); err != nil {
			return nil, err
		}
		return []string{"run", "--config", file, "--adapter", "caddyfile"}, nil
	case "node":
		for _, p := range c.Projects {
			if s.ID == "node-"+p.Name {
				if p.Script == "" {
					return []string{"server.js"}, nil
				}
				cli := filepath.Join(filepath.Dir(exe), "node_modules", "npm", "bin", "npm-cli.js")
				if !exists(cli) {
					return nil, errors.New("Thiếu npm-cli.js")
				}
				return []string{cli, "run", p.Script}, nil
			}
		}
	case "php":
		args := []string{"-b", addr(s.Ports[0])}
		if runtime.GOOS == "windows" {
			name := phpProject(s.ID)
			file, err := phpConfig(e.home, filepath.Dir(exe), name)
			if err != nil {
				return nil, err
			}
			b, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			file = e.path("run", s.ID+".ini")
			if err = writeFile(file, b); err != nil {
				return nil, err
			}
			if code, detail := phpProbe(context.Background(), e.home, filepath.Dir(exe), file); code != "modules" {
				fmt.Fprintln(log, "PHP preflight error:", detail)
				return nil, fmt.Errorf("PHP %s · %s", s.Version, detail)
			}
			args = append(args, "-c", file)
		}
		return args, nil
	case "mysql":
		return e.mysqlArgs(s, exe, log)
	}
	return nil, errors.New("Service không hợp lệ")
}
func (e *Engine) mysqlArgs(s Service, exe string, log io.Writer) ([]string, error) {
	dir := e.path("data", "mysql-"+s.Version)
	key := dir + ".password"
	args := []string{"--no-defaults", "--basedir=" + filepath.Dir(filepath.Dir(exe)), "--datadir=" + dir, "--tmpdir=" + e.path("tmp"), "--console"}
	if runtime.GOOS != "windows" {
		args = append(args, "--socket="+filepath.Join(e.home, "run", "mysql.sock"))
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if exists(key) {
			return nil, errors.New("Thiếu thư mục dữ liệu MySQL nhưng còn mật khẩu, kiểm tra data trước khi tiếp tục")
		}
		pass := "Ds!7" + token()
		if err = writeFile(key, []byte(pass)); err != nil {
			return nil, err
		}
		init := dir + ".first.sql"
		if err = writeFile(init, []byte("ALTER USER 'root'@'localhost' IDENTIFIED BY '"+pass+"';\n")); err != nil {
			return nil, err
		}
		cmd := exec.Command(exe, append(args, "--initialize")...)
		cmd.Dir = e.home

		hide(cmd)
		// Do not copy the temporary root password from the bootstrap output into service logs.
		output, initErr := cmd.CombinedOutput()
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, "[ERROR]") {
				fmt.Fprintln(log, line)
			}
		}
		if err = initErr; err != nil {
			return nil, fmt.Errorf("Khởi tạo MySQL thất bại, xem logs/mysql.log: %w", err)
		}
	}
	if !exists(key) || !exists(filepath.Join(dir, "auto.cnf")) {
		return nil, errors.New("Dữ liệu MySQL chưa hoàn tất hoặc thiếu mật khẩu, xem logs/mysql.log")
	}
	// MySQL applies account management statements on first normal startup.
	if exists(dir + ".first.sql") {
		args = append(args, "--init-file="+dir+".first.sql")
	}
	return append(args, "--bind-address=127.0.0.1", "--port="+strconv.Itoa(s.Ports[0]), "--mysqlx=OFF", "--secure-file-priv=NULL", "--local-infile=OFF"), nil
}
func (e *Engine) launch(s Service, c Config) error {
	if err := checkPorts(s); err != nil {
		return err
	}
	exe := e.binary(Package{Kind: s.Kind, Version: s.Version})
	if !exists(exe) {
		return fmt.Errorf("Cần cài %s@%s", s.Kind, s.Version)
	}
	file := e.log(s.ID)
	log, err := openServiceLog(file)
	if err != nil {
		return err
	}
	owned := true
	defer func() {
		if owned {
			log.file.Close()
		}
	}()
	fmt.Fprintln(log, time.Now().Format(time.RFC3339), "Starting", s.ID, s.Version)
	args, err := e.prepare(s, c, exe, log)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = e.home
	if s.Kind == "redis" {
		cmd.Dir = e.dataDir(s)
	}
	if s.Kind == "caddy" {
		prepareTree(cmd)
	}
	if web(s.Kind) {
		cmd.Dir = e.path("run", s.Kind)
		prepareTree(cmd)
	}
	hide(cmd)
	if s.Kind == "php" {
		cmd.Env = phpEnvironment(e.home, filepath.Dir(exe))
	} else {
		cmd.Env = serviceEnvironment(e.home)
	}
	if s.Kind == "node" {
		for _, p := range c.Projects {
			if "node-"+p.Name == s.ID {
				cmd.Dir = p.Directory(e.home)
				break
			}
		}
		cmd.Env = append(cmd.Env, "HOST=127.0.0.1", "NUXT_HOST=127.0.0.1", "NUXT_PORT="+strconv.Itoa(s.Ports[0]), "PORT="+strconv.Itoa(s.Ports[0]), "PATH="+filepath.Dir(exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
		prepareTree(cmd)
	}
	if s.Kind == "php" {
		pool, er := newPHPPool(s, cmd)
		if er != nil {
			return fmt.Errorf("%w · xem %s", er, file)
		}
		p := &process{since: time.Now(), spec: s, pool: pool, done: make(chan struct{}), closeTree: func() { pool.close(); log.file.Close() }}
		e.running[s.ID] = p
		owned = false
		e.event(s.ID, "Đã chạy PHP")
		return nil
	}
	if err = cmd.Start(); err != nil {
		if _, detail := diagnose(err.Error(), err); detail != "" {
			return fmt.Errorf("%s · %w", detail, err)
		}
		return err
	}
	p := &process{since: time.Now(), spec: s, cmd: cmd, done: make(chan struct{})}
	if s.Kind == "caddy" {
		p.routes = e.phpRouteKey(c)
		p.webConfig = c
	}
	if s.Kind == "node" || web(s.Kind) || s.Kind == "caddy" {
		p.closeTree, err = ownTree(cmd)
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return err
		}
	}
	e.running[s.ID] = p
	owned = false
	go func() {
		_ = cmd.Wait()
		log.file.Close()
		if p.closeTree != nil {
			p.closeTree()
		}
		close(p.done)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-p.done:
			delete(e.running, s.ID)
			if _, detail := diagnose(string(log.tail)+"\n"+cmd.ProcessState.String(), nil); detail != "" {
				return fmt.Errorf("%s Xem logs/%s.log", detail, s.ID)
			}
			return fmt.Errorf("Tiến trình đã thoát (%s), xem %s", cmd.ProcessState, file)
		case <-time.After(120 * time.Millisecond):
		}
		ok := true
		for _, port := range s.Ports {
			if !ready(port) {
				ok = false
				break
			}
		}
		if ok {
			if extra(s.Kind) {
				if err := e.dbReady(s); err != nil {
					p.startErr = err.Error()
					return err
				}
			}
			if s.Kind == "mysql" {
				er := e.pingDB(s)
				if er != nil {
					if time.Until(deadline) > time.Second {
						time.Sleep(200 * time.Millisecond)
						continue
					}
					return fmt.Errorf("MySQL chưa xác thực được, kiểm tra mật khẩu và log: %w", er)
				}
			}
			if s.Kind == "mysql" {
				first := e.path("data", "mysql-"+s.Version+".first.sql")
				if err := os.Remove(first); err != nil && !os.IsNotExist(err) {
					return fmt.Errorf("Không dọn được tệp khởi tạo: %w", err)
				}
			}
			e.event(s.ID, "Đã chạy")
			return nil
		}
	}
	if s.Kind != "mysql" && !extra(s.Kind) {
		_ = e.stop(s.ID)
	}
	return fmt.Errorf("Quá thời gian chờ %s, xem %s", s.ID, file)
}
func (e *Engine) stop(id string) error {
	p := e.running[id]
	if p == nil {
		return nil
	}
	select {
	case <-p.done:
		delete(e.running, id)
		return nil
	default:
	}
	if p.pool != nil {
		p.closeTree()
		close(p.done)
	} else if extra(p.spec.Kind) {
		if err := e.stopDatabase(p.spec); err != nil {
			return err
		}
	} else if p.spec.Kind == "mysql" {
		db, err := e.sqlConn(p.spec)
		if err != nil {
			return err
		}
		_, err = db.Exec("SHUTDOWN")
		db.Close()
		if err != nil {
			return fmt.Errorf("Không thể dừng MySQL an toàn: %w", err)
		}
	} else {
		if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
	}
	select {
	case <-p.done:
		delete(e.running, id)
		e.event(id, "Đã dừng")
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("%s chưa dừng", id)
	}
}
func (e *Engine) stopTarget(target string) error {
	if e.backingUp && (target == "" || target == "mysql") {
		return errors.New("Đang sao lưu. Hãy đợi hoàn tất trước khi dừng MySQL")
	}
	if target != "" {
		delete(e.retry, target)
		return e.stop(target)
	}
	var errs []error
	clear(e.retry)
	errs = append(errs, e.stop("nginx"), e.stop("apache"), e.stop("caddy"))
	for id := range e.running {
		if id != "mysql" && id != "caddy" {
			errs = append(errs, e.stop(id))
		}
	}
	errs = append(errs, e.stop("mysql"))
	return errors.Join(errs...)
}
func (e *Engine) start(target string) error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	plan := e.plan(c)
	if len(plan) == 0 {
		return errors.New("Bật localhost hoặc MySQL trong Cài đặt")
	}
	var todo []Service
	var issues []error
	found := false
	for _, s := range plan {
		if target != "" && !s.matchesID(target) {
			continue
		}
		found = true
		if s.State == "running" {
			continue
		}
		if s.State != "stopped" {
			issues = append(issues, fmt.Errorf("%s: %s %s", s.ID, s.State, s.Detail))
			continue
		}
		todo = append(todo, s)
	}
	if !found {
		return errors.New("Không tìm thấy service")
	}
	for _, s := range todo {
		if err = e.launch(s, c); err != nil {
			issues = append(issues, fmt.Errorf("%s · %w", s.ID, err))
		}
	}
	return errors.Join(issues...)
}
func phpConfig(home, dir, name string) (string, error) {
	ini, err := preparePHP(home, dir)
	if err != nil {
		return "", err
	}
	custom := filepath.Join(home, "config", "php-"+name+".ini")
	if exists(custom) {
		b, err := os.ReadFile(custom)
		if err != nil {
			return "", err
		}
		ini += string(b)
	}
	file := filepath.Join(home, "run", "cli-"+filepath.Base(dir)+"-"+name+".ini")
	if old, er := os.ReadFile(file); er == nil && string(old) == ini {
		return file, nil
	}
	if err := writeFile(file, []byte(ini)); err != nil {
		return "", err
	}
	return file, nil
}
