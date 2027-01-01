package stack

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSharedRuntimePlan(t *testing.T) {
	e := engine(t)
	run(t, e, "mysql", "off")
	run(t, e, "localhost", "always", "8.4.29")
	r := run(t, e, "new", "alpha", "8.4.29")
	if len(r.Services) != 2 || !slices.Equal(r.Services[0].Ports, []int{9000}) || !r.Services[0].matchesID("php-alpha") {
		t.Fatal(r.Services)
	}
	run(t, e, "new", "beta", "8.4.29")
	run(t, e, "new", "gamma", "8.4.29")
	run(t, e, "new", "legacy", "8.3.38")
	r = run(t, e, "new-node", "api", "22.24.0")
	groups := e.runtimes(r.Config)
	if len(groups) != 3 || len(groups[0].Members) != 3 || !slices.Equal(groups[0].Ports, []int{9000}) {
		t.Fatal(groups)
	}
	c := r.Config
	c.LANProject = "gamma"
	c.LANIP = "192.168.1.10"
	c.LANPort = 8888
	c.PHPWorkers = 1
	cfg := e.caddyfile(c)
	if !strings.Contains(cfg, "reverse_proxy 127.0.0.1:9005") || strings.Count(cfg, "php_fastcgi 127.0.0.1:9000") < 5 || strings.Contains(cfg, "lb_policy") {
		t.Fatal(cfg)
	}
	for _, name := range []string{"alpha", "beta", "gamma"} {
		if err := writeFile(e.path("config", "php-"+name+".ini"), []byte("memory_limit=128M\n")); err != nil {
			t.Fatal(err)
		}
	}
	if g := e.runtimes(c); len(g) != 6 {
		t.Fatal(g)
	}
	run(t, e, "php", "mode", "alpha", "shared")
	r = run(t, e, "php", "mode", "beta", "shared")
	if g := e.runtimes(r.Config); len(g) != 5 || !g[1].matchesID("php-beta") {
		t.Fatal(g)
	}
	if err := writeFile(e.path("config", "php-beta.ini"), []byte("memory_limit=256M\n")); err != nil {
		t.Fatal(err)
	}
	if g := e.runtimes(r.Config); len(g) != 6 {
		t.Fatal(g)
	}
	if e.Do([]string{"php", "mode", "gamma", "invalid"}).Error == "" || e.Do([]string{"settings", `{"PHPWorkers":9}`}).Error == "" {
		t.Fatal("bad mode or limit accepted")
	}
}

func TestSharedFastCGI(t *testing.T) {
	bin := os.Getenv("DEVSTACK_TEST_BIN")
	if bin == "" {
		t.Skip("optional Windows integration")
	}
	e := engine(t)
	for _, pkg := range []string{"php/8.4.29", "caddy/2.11.9"} {
		if err := os.CopyFS(e.path("bin", pkg), os.DirFS(filepath.Join(bin, pkg))); err != nil {
			t.Fatal(err)
		}
	}
	var listeners []net.Listener
	var ports []int
	for range 5 {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, l)
		ports = append(ports, l.Addr().(*net.TCPAddr).Port)
	}
	for _, l := range listeners {
		l.Close()
	}
	c := run(t, e, "status").Config.Settings
	c.MySQL = ""
	c.LocalMode = "always"
	c.LocalTLS = false
	c.HTTP, c.PHPPort = ports[0], ports[1]
	if err := writeYAML(e.path("config", "settings.yaml"), c); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"alpha", "beta", "gamma"} {
		p := Project{Name: name, PHP: c.LocalPHP, Port: ports[i+2]}
		if err := e.saveProject(p, true); err != nil {
			t.Fatal(err)
		}
		code := fmt.Sprintf("<?php if ('%[1]s' === 'alpha') { touch(__DIR__.'/busy'); usleep(1200000); } echo '%[1]s:',getmypid();", name)
		if err := writeFile(e.path("www", name, "public", "index.php"), []byte(code)); err != nil {
			t.Fatal(err)
		}
	}
	r := run(t, e, "start")
	group := r.Services[0]
	if group.ID != "php" || len(group.PIDs) != 1 || len(e.running) != 2 {
		t.Fatal(r.Services)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	request := func(name string) string {
		req, _ := http.NewRequest("GET", "http://"+addr(c.HTTP)+"/", nil)
		req.Host = name + ".test"
		res, err := client.Do(req)
		if err != nil {
			return err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	replies := make(chan string, 2)
	go func() { replies <- request("alpha") }()
	// Wait for a busy worker. Two simultaneous arrivals can race the
	// least-connection accounting and tie on the same upstream.
	deadline := time.Now().Add(3 * time.Second)
	for !exists(e.path("www", "alpha", "public", "busy")) {
		if time.Now().After(deadline) {
			t.Fatal("first PHP request never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	go func() { replies <- request("gamma") }()
	got := map[string]bool{}
	pids := map[int]bool{}
	for range 2 {
		reply := <-replies
		name, pid, _ := strings.Cut(reply, ":")
		id, _ := strconv.Atoi(pid)
		group = run(t, e, "status").Services[0]
		if !slices.Contains(group.PIDs, id) {
			t.Fatal(reply, group)
		}
		got[name] = true
		pids[id] = true
	}
	if len(pids) != 2 || !got["alpha"] || !got["gamma"] {
		t.Fatal(got, pids)
	}
	if group.Requests != 2 || len(group.PIDs) != 2 {
		t.Fatal(group)
	}
	poolBefore := e.running["php"].pool
	poolBefore.mu.Lock()
	victim := poolBefore.workers[1]
	poolBefore.mu.Unlock()
	if err := victim.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-victim.done
	poolBefore.maintain(time.Now())
	after := run(t, e, "status").Services[0]
	if len(after.PIDs) != 2 || after.PIDs[0] != group.PIDs[0] || after.PIDs[1] == group.PIDs[1] {
		t.Fatal(after)
	}
	poolBefore.maintain(time.Now().Add(2 * time.Minute))
	if len(run(t, e, "status").Services[0].PIDs) != 1 {
		t.Fatal("idle trim")
	}
	run(t, e, "php", "mode", "gamma", "isolated")
	isolated := e.running["php-gamma"]
	if isolated == nil || request("gamma") != fmt.Sprintf("gamma:%d", isolated.pool.workers[0].cmd.Process.Pid) {
		t.Fatal("isolated route")
	}
	run(t, e, "php", "mode", "gamma", "auto")
	if e.running["php-gamma"] != nil || ready(ports[4]) || !strings.HasPrefix(request("gamma"), "gamma:") {
		t.Fatal("merge")
	}
	run(t, e, "stop", "php-beta")
	if e.running["php"] != nil || ready(ports[1]) || ready(ports[2]) {
		t.Fatal("group did not stop")
	}
	run(t, e, "start", "php-gamma")
	run(t, e, "logs", "php-alpha")
	proc := e.running["php"]
	pool := proc.pool
	pool.mu.Lock()
	first := pool.workers[0]
	pool.mu.Unlock()
	if err := first.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-first.done
	pool.maintain(time.Now())
	status := run(t, e, "status").Services[0]
	if status.Restarts != 1 || len(status.PIDs) != 1 || !strings.HasPrefix(request("beta"), "beta:") {
		t.Fatal(status)
	}
	if err := writeFile(e.path("config", "php-gamma.ini"), []byte("memory_limit=128M\n")); err != nil {
		t.Fatal(err)
	}
	e.syncPHPRoutes()
	if e.running["php-gamma"] == nil || !strings.HasPrefix(request("gamma"), "gamma:") {
		t.Fatal("failed to reconcile INI change")
	}
	run(t, e, "stop")
	if ready(ports[1]) {
		t.Fatal("orphan listener")
	}
}

func TestWorkerProfiles(t *testing.T) {
	e := engine(t)
	for _, v := range []struct {
		profile   string
		low, high int
	}{{"eco", 1, 1}, {"balanced", 1, 4}, {"performance", 2, 8}, {"custom", 1, 6}} {
		r := run(t, e, "settings", fmt.Sprintf(`{"PHPProfile":"%s","PHPWorkers":6}`, v.profile))
		low, high := r.Config.workerLimits()
		if low != v.low || high != v.high {
			t.Fatal(v, r.Config)
		}
	}
	if e.Do([]string{"settings", `{"PHPProfile":"unknown"}`}).Error == "" {
		t.Fatal("invalid mode")
	}
}
