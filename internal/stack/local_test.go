package stack

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func checkServices(t *testing.T, r Result, ids ...string) {
	t.Helper()
	got := []string{}
	for _, s := range r.Services {
		got = append(got, s.ID)
	}
	if !slices.Equal(got, ids) {
		t.Fatalf("got %v, want %v", got, ids)
	}
}

func TestNoProjectDefaults(t *testing.T) {
	e := engine(t)
	r := run(t, e, "status")
	checkServices(t, r, "mysql", "php", "caddy")
	if len(r.Config.Projects) != 0 || r.Config.MySQL != "8.4.13.1" || r.Config.LocalPHP != "8.4.29" || r.Config.PHPPort != 9000 || !slices.Equal(r.Services[2].Ports, []int{80, 443}) {
		t.Fatal(r.Config)
	}
	if LocalAddress(r.Config, false) != "http://localhost/" || LocalAddress(r.Config, true) != "https://localhost/" {
		t.Fatal("default URLs")
	}
	if err := e.dashboard(r.Config); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(e.path("www")); err != nil || len(files) != 0 {
		t.Fatal("created project or files")
	}
	if b, err := os.ReadFile(e.path("run", "localhost", "index.php")); err != nil || !strings.Contains(string(b), "<?php echo PHP_VERSION; ?>") {
		t.Fatal("no landing page")
	}
	for _, item := range r.Services {
		if item.State != "missing" {
			t.Fatal(item)
		}
		path := e.binary(Package{Kind: item.Kind, Version: item.Version})
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := writeFile(path, []byte("stub")); err != nil {
			t.Fatal(err)
		}
	}
	run(t, e, "install", "stack")
	if err := e.Do([]string{"doctor"}).Error; strings.Contains(err, "project") {
		t.Fatal(err)
	}
}
func TestLocalModeChanges(t *testing.T) {
	e := engine(t)
	checkServices(t, run(t, e, "mysql", "off"), "php", "caddy")
	checkServices(t, run(t, e, "localhost", "off"))
	checkServices(t, run(t, e, "mysql", "8.4.13.1"), "mysql")
	checkServices(t, run(t, e, "localhost", "auto"), "mysql", "php", "caddy")
	checkServices(t, run(t, e, "new", "localhost", "8.3.38"), "mysql", "php-localhost", "caddy")
	r := run(t, e, "localhost", "always", "8.2.37")
	checkServices(t, r, "mysql", "php", "php-localhost", "caddy")
	if r.Services[1].Version != "8.2.37" || r.Services[2].Version != "8.3.38" {
		t.Fatal("versions not independent")
	}
	cfg := e.caddyfile(r.Config)
	for _, part := range []string{"http://localhost:80", "https://localhost:443", "http://localhost.test:80", "127.0.0.1:9000", "127.0.0.1:9001"} {
		if !strings.Contains(cfg, part) {
			t.Fatal(part)
		}
	}
}
func TestLocalCustomPorts(t *testing.T) {
	e := engine(t)
	for _, invalid := range []string{`{"PHPPort":3306}`, `{"PHPPort":80}`, `{"PHPPort":-1}`, `{"LocalMode":"bad"}`, `{"LocalPHP":"../x"}`} {
		if e.Do([]string{"settings", invalid}).Error == "" {
			t.Fatal("accepted", invalid)
		}
	}
	r := run(t, e, "settings", `{"LocalMode":"always","HTTP":18080,"HTTPS":18443,"PHPPort":9001,"LocalTLS":false}`)
	if LocalAddress(r.Config, false) != "http://localhost:18080/" || !slices.Equal(r.Services[2].Ports, []int{18080}) || strings.Contains(e.caddyfile(r.Config), "https://localhost") {
		t.Fatal("unexpected listener")
	}
	r = run(t, e, "new", "site")
	if r.Config.Projects[0].Port != 9002 {
		t.Fatal("did not skip FastCGI port")
	}
}
func TestLocalLegacyConfig(t *testing.T) {
	e := engine(t)
	old := `http: 9000
https: 18443
dbport: 3307
caddy: 2.11.9
mysql: ""
`
	path := e.path("config", "settings.yaml")
	if err := writeFile(path, []byte(old)); err != nil {
		t.Fatal(err)
	}
	r := run(t, e, "status")
	checkServices(t, r, "php", "caddy")
	if r.Config.PHPPort == 9000 || r.Config.HTTP != 9000 || r.Config.MySQL != "" || !r.Config.LocalTLS {
		t.Fatal(r.Config)
	}
	if b, _ := os.ReadFile(path); string(b) != old {
		t.Fatal("wrote settings during upgrade")
	}
}
func TestLocalDoesNotReplaceIndex(t *testing.T) {
	e := engine(t)
	file := e.path("www", "index.php")
	if err := writeFile(file, []byte("preserve")); err != nil {
		t.Fatal(err)
	}
	r := run(t, e, "status")
	if _, err := e.prepare(r.Services[2], r.Config, "", nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "preserve" {
		t.Fatal("overwrote user file")
	}
	cfg := e.caddyfile(r.Config)
	for _, part := range []string{"bind 127.0.0.1", "file /index.php /index.html", "file_server @asset", "respond 404"} {
		if !strings.Contains(cfg, part) {
			t.Fatal(part)
		}
	}
}
