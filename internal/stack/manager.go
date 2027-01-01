package stack

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Policy struct {
	Auto, Last      []string
	Resume, Recover bool
}
type EngineSetting struct {
	Version string
	Port    int
}

var extraKinds = []string{"mariadb", "postgres", "redis", "mongodb"}
var webKinds = []string{"nginx", "apache"}

func extra(kind string) bool         { return slices.Contains(extraKinds, kind) }
func web(kind string) bool           { return slices.Contains(webKinds, kind) }
func (e *Engine) policyPath() string { return e.path("config", "startup.yaml") }
func (e *Engine) savePolicy(p Policy) error {
	if err := writeYAML(e.policyPath(), p); err != nil {
		return err
	}
	e.policy = p
	return nil
}
func (e *Engine) remember() error {
	p := e.policy
	p.Last = nil
	for id := range e.running {
		p.Last = append(p.Last, id)
	}
	slices.Sort(p.Last)
	return e.savePolicy(p)
}
func (e *Engine) startup() error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	ids := e.policy.Auto
	if e.policy.Resume {
		ids = e.policy.Last
	}
	var failures []error
	for _, s := range e.plan(c) {
		if slices.ContainsFunc(ids, s.matchesID) || (!e.policy.Resume && s.ID == "mysql" && exists(e.path("config", "mysql-autostart"))) {
			if err = e.start(s.ID); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}
func (e *Engine) watch(quit <-chan struct{}) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-quit:
			return
		case <-tick.C:
			e.mu.Lock()
			if !e.closing {
				e.reap()
				e.retryFailed(time.Now())
				e.syncDomains()
				e.syncPHPRoutes()
			}
			e.mu.Unlock()
		}
	}
}

type attempt struct {
	Count int
	Due   time.Time
}

func (e *Engine) retryFailed(now time.Time) {
	for id, a := range e.retry {
		if !e.policy.Recover {
			delete(e.retry, id)
			continue
		}
		if a.Count >= 3 || e.running[id] != nil || a.Due.IsZero() || now.Before(a.Due) {
			continue
		}
		a.Count++
		e.event(id, fmt.Sprintf("Thử chạy lại %d/3", a.Count))
		if err := e.start(id); err == nil {
			a.Due = time.Time{}
			e.retry[id] = a
		} else {
			e.event(id, err.Error())
			a.Due = now.Add(time.Duration(5*a.Count) * time.Second)
			e.retry[id] = a
		}
	}
}
func (e *Engine) metadata(s *Service, p *process) {
	s.Seconds = int64(time.Since(p.since).Seconds())
	var cpu float64
	for _, pid := range s.PIDs {
		wc, wr := processStats(pid)
		cpu += wc
		s.RAM += wr
	}
	now := time.Now()
	if p.lastSample.IsZero() {
		p.lastSample = now
		p.cpu = cpu
	}
	if elapsed := now.Sub(p.lastSample).Seconds(); elapsed >= 0.75 {
		p.percent = max(0, (cpu-p.cpu)/elapsed*100)
		p.cpu = cpu
		p.lastSample = now
	}
	s.CPU = p.percent
}
func freePort(c Config, after int) int {
	used := map[int]bool{c.HTTP: true, c.HTTPS: true, c.DBPort: true, c.PHPPort: true, c.Upstream: true, c.LANPort: true}
	for _, p := range c.Projects {
		used[p.Port] = true
	}
	for _, x := range c.Engines {
		used[x.Port] = true
	}
	for n := 1; n <= 128; n++ {
		port := after + n
		if port > 65535 {
			port = 10000 + n
		}
		if !used[port] && checkPorts(Service{Ports: []int{port}}) == nil {
			return port
		}
	}
	return 0
}
func (e *Engine) conflict(c Config, s *Service) {
	for _, port := range s.Ports {
		if checkPorts(Service{Ports: []int{port}}) == nil {
			continue
		}
		s.BusyPort = port
		s.Owner = portOwner(port)
		s.Suggest = freePort(c, port)
		return
	}
}
func (e *Engine) movePort(id, from, to string) error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	a, _ := strconv.Atoi(from)
	b, _ := strconv.Atoi(to)
	if e.running[id] != nil || b < 1 || b > 65535 || a == b || checkPorts(Service{Ports: []int{b}}) != nil {
		return errors.New("Dừng dịch vụ hoặc chọn cổng trống khác")
	}
	found := false
	for _, s := range e.plan(c) {
		if s.ID == id && slices.Contains(s.Ports, a) {
			found = true
		}
	}
	if !found {
		return errors.New("Cổng đã thay đổi, hãy làm mới")
	}
	if extra(id) {
		x := c.Engines[id]
		x.Port = b
		c.Engines[id] = x
	} else if id == "mysql" {
		c.DBPort = b
	} else if id == "php" && a == c.PHPPort {
		c.PHPPort = b
	} else if web(id) || id == "caddy" {
		switch a {
		case c.HTTP:
			c.HTTP = b
		case c.HTTPS:
			c.HTTPS = b
		case c.Upstream:
			c.Upstream = b
		case c.LANPort:
			c.LANPort = b
		default:
			return errors.New("Cổng web không hợp lệ")
		}
	} else {
		for _, p := range c.Projects {
			if p.Port == a {
				p.Port = b
				if err = e.saveProject(p, false); err != nil {
					return err
				}
				return e.refreshWeb()
			}
		}
		return errors.New("Không tìm thấy dự án")
	}
	if err = c.validate(e.home); err != nil {
		return err
	}
	if err = writeYAML(e.path("config", "settings.yaml"), c.Settings); err != nil {
		return err
	}
	if id != "mysql" && !extra(id) {
		return e.refreshWeb()
	}
	return nil
}
func (e *Engine) refreshWeb() error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	running := e.running["caddy"] != nil
	plan := e.plan(c)
	for _, id := range []string{"caddy", "nginx", "apache"} {
		active := e.running[id] != nil
		wanted := slices.ContainsFunc(plan, func(s Service) bool { return s.ID == id })
		if active && web(id) && wanted && e.running[id].spec.Ports[0] == c.HTTP {
			continue
		}
		if active {
			if err = e.stop(id); err != nil {
				return err
			}
		}
		if wanted && (active || (running && web(id))) {
			if err = e.start(id); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *Engine) reconcile(old Config) error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	activeWeb := e.running["caddy"] != nil
	next := e.runtimes(c)
	desired := map[string]Service{}
	for _, s := range next {
		desired[s.ID] = s
	}
	changed := map[string]bool{}
	for _, p := range c.Projects {
		if !slices.Contains(old.Projects, p) {
			changed[p.Name] = true
		}
	}
	// Capture membership before stopping anything. A split, merge or leader
	// change can reuse ports that are still held by another group.
	active := map[string]bool{}
	var errs []error
	for id, proc := range e.running {
		prev := proc.spec
		if prev.Kind != "php" && prev.Kind != "node" {
			continue
		}
		active[id] = true
		for _, name := range prev.Members {
			active["php-"+name] = true
		}
		want, ok := desired[id]
		if !ok || prev.MinWorkers != want.MinWorkers || prev.MaxWorkers != want.MaxWorkers || prev.Version != want.Version || prev.iniHash != want.iniHash || !slices.Equal(prev.Ports, want.Ports) || (prev.Kind == "node" && changed[strings.TrimPrefix(id, "node-")]) {
			delete(e.retry, id)
			errs = append(errs, e.stop(id))
		} else {
			proc.spec.Members = want.Members
		}
	}
	for _, s := range next {
		if e.running[s.ID] != nil {
			continue
		}
		start := active[s.ID] || (activeWeb && s.ID == "php" && (!old.local() || old.LocalPHP != c.LocalPHP))
		if s.Kind == "node" {
			name := strings.TrimPrefix(s.ID, "node-")
			start = start || active["php-"+name] || (activeWeb && changed[name])
		}
		for _, name := range s.Members {
			start = start || active["php-"+name] || active["node-"+name] || (activeWeb && changed[name])
		}
		if start {
			errs = append(errs, e.start(s.ID))
		}
	}
	if err := e.refreshWeb(); err != nil {
		errs = append(errs, err)
	}
	if err = errors.Join(errs...); err != nil {
		return fmt.Errorf("Đã lưu cấu hình. Kiểm tra dịch vụ bị lỗi · %w", err)
	}
	return nil
}
func (e *Engine) projectChange(a []string) (string, error) {
	old, err := load(e.home)
	if err != nil {
		return "", err
	}
	msg, err := e.projectCommand(a)
	if err != nil {
		return "", err
	}
	if len(e.running) > 0 {
		err = e.reconcile(old)
	}
	return msg, err
}
func (e *Engine) configurePolicy(raw string) error {
	var p Policy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return err
	}
	p.Last = e.policy.Last
	return e.savePolicy(p)
}
func (e *Engine) switchPHP(version string) error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	v, err := preferred(e.home, "php", version)
	if err != nil {
		return err
	}
	old := c
	was := e.running["php"] != nil
	c.LocalPHP = v
	path := e.path("config", "settings.yaml")
	if err = writeYAML(path, c.Settings); err != nil {
		return err
	}
	if len(e.running) > 0 && c.local() {
		if err = e.reconcile(old); err != nil {
			if rollback := writeYAML(path, old.Settings); rollback != nil {
				return errors.Join(err, rollback)
			}
			restore := e.reconcile(c)
			if was && e.running["php"] == nil {
				restore = errors.Join(restore, e.start("php"))
			}
			return errors.Join(err, restore)
		}
	}
	return SetGlobal(e.home, "php", v)
}
func (c Config) extraValidate(pp []int) ([]int, error) {
	for k, x := range c.Engines {
		if !extra(k) || !verRE.MatchString(x.Version) {
			return nil, errors.New("Phiên bản cơ sở dữ liệu không hợp lệ")
		}
		pp = append(pp, x.Port)
	}
	if c.Web != "" && c.Web != "caddy" {
		if !web(c.Web) || !verRE.MatchString(c.WebVersion) {
			return nil, errors.New("Máy chủ web không hợp lệ")
		}
		pp = append(pp, c.Upstream)
	}
	if c.LANProject != "" {
		ip := net.ParseIP(c.LANIP)
		if ip == nil || ip.To4() == nil || !ip.IsPrivate() || ip.String() != c.LANIP || !slices.ContainsFunc(c.Projects, func(p Project) bool { return p.Name == c.LANProject }) {
			return nil, errors.New("Chọn dự án và IPv4 riêng của máy để chia sẻ LAN")
		}
		pp = append(pp, c.LANPort)
	}
	return pp, nil
}
func (c Config) reserved(port int) bool {
	if web(c.Web) && c.Upstream == port || c.LANProject != "" && c.LANPort == port {
		return true
	}
	for _, x := range c.Engines {
		if x.Port == port {
			return true
		}
	}
	return false
}
func (e *Engine) describeProject(p Project) string {
	d := p.Directory(e.home)
	if exists(filepath.Join(d, "bin", "console")) && exists(filepath.Join(d, "config", "bundles.php")) {
		return "Symfony"
	}
	if exists(filepath.Join(d, "spark")) && exists(filepath.Join(d, "app", "Config", "App.php")) {
		return "CodeIgniter"
	}
	for _, f := range []string{"artisan", "wp-config.php", "wp-includes/version.php", "public/wp-includes/version.php", "htdocs/wp-includes/version.php"} {
		if exists(filepath.Join(d, f)) {
			if f == "artisan" {
				return "Laravel"
			}
			return "WordPress"
		}
	}
	if p.Runtime == "node" {
		for _, f := range []string{"nuxt.config.ts", "next.config.js", "next.config.mjs", "vite.config.mjs"} {
			if exists(filepath.Join(d, f)) {
				return strings.Split(f, ".")[0]
			}
		}
		return "Node.js"
	}
	return "PHP"
}

// Only reload INI changes for known projects. Changes to the list of
// trusted projects go through projectChange or explicit domain discovery.
func (e *Engine) phpRouteKey(c Config) string {
	var b strings.Builder
	for _, s := range e.runtimes(c) {
		if s.Kind == "php" {
			fmt.Fprintf(&b, "%s/%s/%s/%v/%v;", s.ID, s.Version, s.iniHash, s.Members, s.Ports)
		}
	}
	return fingerprint([]byte(b.String()))
}

func (e *Engine) syncPHPRoutes() {
	web := e.running["caddy"]
	if web == nil || web.routes == "" {
		return
	}
	c, err := load(e.home)
	if err != nil || !slices.Equal(c.Projects, web.webConfig.Projects) || e.phpRouteKey(c) == web.routes {
		return
	}
	if err = e.reconcile(web.webConfig); err != nil {
		e.event("php", err.Error())
	} else {
		e.event("php", "Đã cập nhật PHP và tuyến Caddy sau khi thay đổi INI")
	}
}
