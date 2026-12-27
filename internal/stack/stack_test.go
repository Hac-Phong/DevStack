package stack

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func engine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.stopTarget(""); e.db.Close() })
	return e
}
func run(t *testing.T, e *Engine, args ...string) Result {
	t.Helper()
	r := e.Do(args)
	if r.Error != "" {
		t.Fatal(args, r.Error)
	}
	return r
}
func TestProjects(t *testing.T) {
	e := engine(t)
	run(t, e, "mysql", "off")
	run(t, e, "new", "one", "8.4.29")
	r := run(t, e, "new", "two", "8.3.38", "two.localhost", "https")
	if len(r.Config.Projects) != 2 || len(r.Services) != 3 || r.Services[0].Ports[0] == r.Services[1].Ports[0] {
		t.Fatal(r)
	}
	cfg := e.caddyfile(r.Config)
	for _, part := range []string{"http://one.test:80", "https://two.localhost:443", "tls internal", "skip_install_trust", "php_fastcgi 127.0.0.1:9001", "php_fastcgi 127.0.0.1:9002", "bind 127.0.0.1"} {
		if !strings.Contains(cfg, part) {
			t.Fatal(part, cfg)
		}
	}
	r = run(t, e, "php", "use", "two", "8.5.14")
	if r.Config.Projects[1].PHP != "8.5.14" || r.Config.Projects[0].PHP != "8.4.29" {
		t.Fatal(r)
	}
	if e.Do([]string{"start"}).Error == "" || len(e.running) > 0 {
		t.Fatal("missing packages should block launch")
	}
}
func TestRejectBadProject(t *testing.T) {
	e := engine(t)
	for _, p := range []Project{{Name: "../bad"}, {Name: "invalid", PHP: "8.4", Domain: "evil.com"}, {Name: "invalid", PHP: "../../"}, {Name: "invalid", Root: "..", PHP: "8.3"}, {Name: "invalid", PHP: "8.3", Port: 80}, {Name: "invalid", PHP: "8.3", Domain: "bad.test\nextra"}} {
		if e.saveProject(p, true) == nil {
			t.Fatal("accepted", p)
		}
	}
	dirs, _ := os.ReadDir(e.path("www"))
	if len(dirs) != 0 {
		t.Fatal(dirs)
	}
}
func TestExistingProject(t *testing.T) {
	e := engine(t)
	dir := e.path("www", "hello", "public")
	os.MkdirAll(dir, 0700)
	f := filepath.Join(dir, "index.php")
	os.WriteFile(f, []byte("original"), 0600)
	run(t, e, "new", "hello")
	if e.Do([]string{"new", "hello"}).Error == "" {
		t.Fatal("duplicate")
	}
	if b, _ := os.ReadFile(f); string(b) != "original" {
		t.Fatal("user file changed")
	}
}
func TestConfigValidation(t *testing.T) {
	e := engine(t)
	run(t, e, "new", "abc")
	if e.Do([]string{"new", "xyz", "8.4", "abc.test"}).Error == "" {
		t.Fatal("duplicate host")
	}
	if e.Do([]string{"settings", `{"HTTP":9001}`}).Error == "" {
		t.Fatal("duplicate port")
	}
	if run(t, e, "status").Config.HTTP != 80 {
		t.Fatal("bad update persisted")
	}
}
func TestHostsIdempotent(t *testing.T) {
	before := []byte("# custom\r\n127.0.0.1 localhost\r\n")
	p := []Project{{Domain: "abc.test"}}
	b, err := hostsContent(before, p)
	if err != nil {
		t.Fatal(err)
	}
	after, err := hostsContent(b, p)
	if err != nil || string(b) != string(after) {
		t.Fatal(err, string(after))
	}
	restored, err := hostsContent(after, nil)
	if err != nil || string(restored) != string(before) {
		t.Fatal(err, string(restored))
	}
	for _, in := range []string{begin, "127.0.0.1 ABC.TEST", end} {
		if _, err = hostsContent([]byte(in), p); err == nil {
			t.Fatal(in)
		}
	}
}
func TestBusyPort(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if checkPorts(Service{Ports: []int{l.Addr().(*net.TCPAddr).Port}}) == nil {
		t.Fatal("port in use")
	}
}
func TestArchive(t *testing.T) {
	for _, name := range []string{"valid", "../escape", "/absolute", "x\\bad", "x:ads", "checksum"} {
		t.Run(name, func(t *testing.T) {
			e := engine(t)
			p := Package{Kind: "caddy", Version: "1.0"}
			file := e.path("test.zip")
			f, err := os.Create(file)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			out, _ := z.Create("caddy.exe")
			out.Write([]byte("binary"))
			if name != "valid" && name != "checksum" {
				z.Create(name)
			}
			z.Close()
			f.Close()
			b, _ := os.ReadFile(file)
			p.SHA = fmt.Sprintf("%x", sha256.Sum256(b))
			if name == "checksum" {
				p.SHA = "invalid"
			}
			err = e.unpack(p, file)
			if (err == nil) != (name == "valid") {
				t.Fatal(name, err)
			}
			if exists(e.path("bin", "caddy", "1.0", "caddy.exe")) != (name == "valid") {
				t.Fatal("partial install")
			}
		})
	}
}
func TestCatalogArchives(t *testing.T) {
	dir := os.Getenv("DEVSTACK_ARCHIVES")
	if dir == "" {
		t.Skip("set DEVSTACK_ARCHIVES to a cache of Windows ZIPs")
	}
	e := engine(t)
	for _, p := range e.packages() {
		t.Run(p.ID(), func(t *testing.T) {
			if err := e.unpack(p, filepath.Join(dir, p.cacheName())); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestLogTail(t *testing.T) {
	e := engine(t)
	os.WriteFile(e.log("caddy"), []byte(strings.Repeat("0", 40000)+"end"), 0600)
	r := run(t, e, "logs", "caddy")
	if len(r.Text) != 32768 || !strings.HasSuffix(r.Text, "end") {
		t.Fatal(len(r.Text))
	}
	if e.Do([]string{"logs", "../data"}).Error == "" {
		t.Fatal("path traversal")
	}
}
func TestMySQLSelection(t *testing.T) {
	e := engine(t)
	run(t, e, "localhost", "off")
	r := run(t, e, "mysql", "8.4.13.1")
	if len(r.Services) != 1 || r.Services[0].ID != "mysql" || r.Services[0].State != "missing" {
		t.Fatal(r.Services)
	}
	if len(run(t, e, "mysql", "off").Services) != 0 {
		t.Fatal("mysql off")
	}
}
func TestHistoryAndShutdown(t *testing.T) {
	e := engine(t)
	run(t, e, "new", "sample")
	r := run(t, e, "status")
	if len(r.Events) == 0 || r.Events[0].Service != "sample" {
		t.Fatal(r.Events)
	}
	run(t, e, "shutdown")
	if e.Do([]string{"start"}).Error == "" {
		t.Fatal("restart after close")
	}
}
