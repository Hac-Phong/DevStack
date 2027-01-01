package stack

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func laravelFolder(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Novel App")
	if err := os.MkdirAll(filepath.Join(path, "public"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"artisan": "", "public/index.php": "<?php echo 'external '.PHP_VERSION;", ".env": "private"} {
		if err := os.WriteFile(filepath.Join(path, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}
func TestLocalDomainLink(t *testing.T) {
	e := engine(t)
	dir := laravelFolder(t)
	php := e.path("bin", "php", "8.4.29")
	os.MkdirAll(php, 0700)
	os.WriteFile(filepath.Join(php, exeName("php-cgi")), []byte("test"), 0700)
	r := run(t, e, "link", dir)
	if len(r.Config.Projects) != 1 {
		t.Fatal(r.Config)
	}
	p := r.Config.Projects[0]
	if p.Domain != "novel-app.test" || p.Root != "public" || p.HTTPS || p.Port == 0 || r.Frameworks[p.Name] != "Laravel" || !strings.Contains(e.caddyfile(r.Config), filepath.ToSlash(filepath.Join(p.External, "public"))) {
		t.Fatal(p, r.Frameworks)
	}
	if _, err := os.Stat(filepath.Join(dir, "devstack.yaml")); !os.IsNotExist(err) {
		t.Fatal("modified external project")
	}
	if e.Do([]string{"link", dir, "extra"}).Error == "" {
		t.Fatal("duplicate folder")
	}
	if got, err := ShellDir(e.home, p.Name); err != nil || got != p.External {
		t.Fatal(got, err)
	}
	if got, _, err := active(e.home, filepath.Join(dir, "public")); err != nil || got.Name != p.Name {
		t.Fatal(got, err, dir, p.External)
	}
	alias := filepath.Join(t.TempDir(), "shortcut")
	if err := os.Symlink(dir, alias); err == nil {
		if got, _, err := active(e.home, filepath.Join(alias, "public")); err != nil || got.Name != p.Name {
			t.Fatal("alias", got, err)
		}
	}
	if preview, err := Hosts(e.home, "preview"); err != nil || !strings.Contains(preview, "127.0.0.1 novel-app.test") {
		t.Fatal(preview, err)
	}
	run(t, e, "php", "use", p.Name, "8.3.38")
	if err := os.Rename(dir, dir+"x"); err != nil {
		t.Fatal(err)
	}
	if len(run(t, e, "status").Config.Projects) != 0 {
		t.Fatal("missing project still active")
	}
	run(t, e, "unlink", p.Name)
	if !exists(filepath.Join(dir+"x", "public", "index.php")) {
		t.Fatal("deleted original")
	}
	if e.Do([]string{"unlink", "../settings"}).Error == "" || e.Do([]string{"link", e.home}).Error == "" {
		t.Fatal("unsafe path")
	}
}
func TestLocalDomainDNS(t *testing.T) {
	for ip, want := range map[string]string{"": "warning", "127.0.0.1": "ok", "192.0.2.1": "error"} {
		var ips []net.IP
		if ip != "" {
			ips = append(ips, net.ParseIP(ip))
		}
		r := dnsResult("demo.test", ips, nil)
		if r.Status != want || strings.Contains(healthReport([]Check{r}), "demo.test") {
			t.Fatal(r)
		}
	}
}

func TestExternalCaddy(t *testing.T) {
	bin := os.Getenv("DEVSTACK_TEST_BIN")
	if bin == "" {
		t.Skip("optional Windows PHP/Caddy integration")
	}
	e := engine(t)
	for _, pkg := range []string{"php/8.4.29", "caddy/2.11.9"} {
		if err := os.CopyFS(e.path("bin", pkg), os.DirFS(filepath.Join(bin, pkg))); err != nil {
			t.Fatal(err)
		}
	}
	c := run(t, e, "status").Config.Settings
	c.MySQL = ""
	c.LocalTLS = false
	listeners := make([]net.Listener, 3)
	for i := range listeners {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners[i] = l
	}
	c.HTTP = listeners[0].Addr().(*net.TCPAddr).Port
	c.PHPPort = listeners[1].Addr().(*net.TCPAddr).Port
	port := listeners[2].Addr().(*net.TCPAddr).Port
	for _, l := range listeners {
		l.Close()
	}
	if err := writeYAML(e.path("config", "settings.yaml"), c); err != nil {
		t.Fatal(err)
	}
	p, err := DetectExternal(e.home, laravelFolder(t))
	if err != nil {
		t.Fatal(err)
	}
	p.Port = port
	p.Alias = true
	if err = e.saveProject(p, true); err != nil {
		t.Fatal(err)
	}
	run(t, e, "start")
	if err := writeFile(filepath.Join(p.External, "public", "upload.php"), []byte(uploadScript)); err != nil {
		t.Fatal(err)
	}
	checkMultipart(t, "http://"+addr(c.HTTP)+"/upload.php", p.Domain, e.path("tmp"))
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	for _, route := range []string{"/", "/books/42", "/.env"} {
		req, _ := http.NewRequest("GET", "http://"+addr(c.HTTP)+route, nil)
		req.Host = p.Domain
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if route == "/.env" {
			if res.StatusCode != 404 {
				t.Fatal(res.StatusCode)
			}
		} else if res.StatusCode != 200 || !strings.Contains(string(b), "external 8.4.29") {
			t.Fatal(route, res.StatusCode, string(b))
		}
	}
	run(t, e, "unlink", p.Name)
	if e.running["php-"+p.Name] != nil {
		t.Fatal("orphan service")
	}
}
