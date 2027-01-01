package stack

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func smartPage(t *testing.T, e *Engine, name, root, file string) {
	t.Helper()
	if err := os.MkdirAll(e.path("www", name, root), 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(e.path("www", name, root, file), []byte("<?php echo 'smart-site';")); err != nil {
		t.Fatal(err)
	}
}

func TestSmartDomains(t *testing.T) {
	e := engine(t)
	smartPage(t, e, "shop", "public", "index.php")
	smartPage(t, e, "plain", "web", "index.html")
	smartPage(t, e, "private", "", "index.php")
	smartPage(t, e, "node", "", "server.js")
	if len(run(t, e, "status").Config.Projects) != 0 {
		t.Fatal("opt-in required")
	}
	run(t, e, "new", "manual", "8.4.29", "manual.test")
	r := run(t, e, "settings", `{"SmartDomains":true,"DomainSuffix":".dev.test","DomainTLS":true}`)
	ps := r.Config.Projects
	if len(ps) != 3 || ps[0].Domain != "manual.test" || !ps[2].Automatic || ps[2].Domain != "shop.dev.test" || !ps[2].HTTPS || ps[1].Port == ps[2].Port {
		t.Fatal(ps)
	}
	if exists(e.path("www", "shop", "devstack.yaml")) {
		t.Fatal("unexpected file")
	}
	if !strings.Contains(e.caddyfile(r.Config), "https://shop.dev.test:443") {
		t.Fatal("no TLS route")
	}
	if e.Do([]string{"settings", `{"DomainSuffix":".com"}`}).Error == "" {
		t.Fatal("invalid suffix")
	}
	if e.Do([]string{"new", "bad", "8.4.29", "shop.dev.test"}).Error == "" {
		t.Fatal("duplicate domain")
	}
	path := e.path("tmp", "hosts-test")
	before := []byte("127.0.0.1 old.local\r\n")
	content, err := hostsContent(before, hostProjects(r.Config))
	if err != nil {
		t.Fatal(err)
	}
	if err = writeFile(path, content); err != nil {
		t.Fatal(err)
	}
	if dirty, err := hostsDelta(path, r.Config); err != nil || dirty {
		t.Fatal("already synced", err)
	}
	if err = os.Rename(e.path("www", "shop"), e.path("www", "store")); err != nil {
		t.Fatal(err)
	}
	r = run(t, e, "status")
	if dirty, err := hostsDelta(path, r.Config); err != nil || !dirty {
		t.Fatal("missing delta")
	}
	content, err = hostsContent(content, hostProjects(r.Config))
	if err != nil || strings.Contains(string(content), "shop.dev.test") || !strings.Contains(string(content), "store.dev.test") || !strings.HasPrefix(string(content), string(before)) {
		t.Fatal(string(content), err)
	}
	run(t, e, "php", "mode", "store", "isolated")
	r = run(t, e, "settings", `{"DomainSuffix":".localhost","DomainTLS":false}`)
	if len(hostProjects(r.Config)) != 2 || !exists(e.path("www", "store", "devstack.yaml")) {
		t.Fatal(r.Config.Projects)
	}
	if !strings.Contains(e.caddyfile(r.Config), "http://plain.localhost:80") {
		t.Fatal("suffix or HTTP")
	}
	run(t, e, "settings", `{"DomainSuffix":".local"}`)
	run(t, e, "new", "other", "8.4.29")
	preview, err := Hosts(e.home, "preview")
	if err != nil || !strings.Contains(preview, "other.local") || !strings.Contains(preview, "store.dev.test") {
		t.Fatal(preview, err)
	}
}

func TestSmartDomainTLS(t *testing.T) {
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
	c := run(t, e, "status").Config.Settings
	c.MySQL = ""
	if !c.DomainTLS {
		t.Fatal("new installations must default to TLS for discovered sites")
	}
	c.SmartDomains, c.LocalTLS = true, false
	var listeners []net.Listener
	for _, port := range []*int{&c.HTTP, &c.HTTPS, &c.PHPPort} {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, l)
		*port = l.Addr().(*net.TCPAddr).Port
	}
	for _, l := range listeners {
		l.Close()
	}
	if err := writeYAML(e.path("config", "settings.yaml"), c); err != nil {
		t.Fatal(err)
	}
	run(t, e, "start")
	smartPage(t, e, "store", "htdocs", "index.php")
	e.syncDomains()
	if e.running["caddy"] == nil || !ready(c.HTTPS) {
		t.Fatal("route not loaded")
	}
	roots := x509.NewCertPool()
	cert, err := os.ReadFile(e.path("data", "caddy", "pki", "authorities", "local", "root.crt"))
	if err != nil || !roots.AppendCertsFromPEM(cert) {
		t.Fatal("local CA", err)
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", addr(c.HTTPS))
		},
	}}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(8 * time.Second)
	for {
		res, err := client.Get("https://store.test/")
		if err == nil {
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if string(b) != "smart-site" || res.StatusCode != 200 {
				t.Fatal(res.Status, string(b))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
	}
	if err = os.Rename(e.path("www", "store"), e.path("retired")); err != nil {
		t.Fatal(err)
	}
	e.syncDomains()
	if ready(c.HTTPS) || !ready(c.HTTP) || len(run(t, e, "status").Config.Projects) > 0 {
		t.Fatal("stale HTTPS route")
	}
}

func TestSmartHostsBatch(t *testing.T) {
	e := engine(t)
	path := e.path("tmp", "hosts-batch")
	before := "127.0.0.1 old.local\r\n"
	if err := writeFile(path, []byte(before)); err != nil {
		t.Fatal(err)
	}
	c := Config{Projects: []Project{{Domain: "shop.local"}, {Domain: "demo.dev.test"}, {Domain: "site.localhost"}}}
	if _, err := applyHosts(path, hostProjects(c)); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(after), "demo.dev.test") || strings.Contains(string(after), "site.localhost") {
		t.Fatal(string(after), err)
	}
	if _, err := applyHosts(path, hostProjects(c)); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(path + ".devstack-*.bak")
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	if _, err := applyHosts(path, nil); err != nil {
		t.Fatal(err)
	}
	restored, _ := os.ReadFile(path)
	if string(restored) != before {
		t.Fatal("unrelated hosts changed")
	}
}
