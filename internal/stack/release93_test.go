package stack

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func Test93StackContinuesAfterErrors(t *testing.T) {
	e := engine(t)
	run(t, e, "mysql", "8.4.13.1")
	r := e.Do([]string{"start"})
	for _, kind := range []string{"mysql:", "php:", "caddy:"} {
		if !strings.Contains(r.Error, kind) {
			t.Fatalf("Expected all errors, got %s", r.Error)
		}
	}
}
func Test93PolicyAndRetries(t *testing.T) {
	e := engine(t)
	r := run(t, e, "policy", `{"Auto":["php"],"Last":["invalid"],"Recover":true}`)
	if !r.Policy.Recover || len(r.Policy.Last) != 0 || !slices.Equal(r.Policy.Auto, []string{"php"}) {
		t.Fatal(r.Policy)
	}
	if err := e.startup(); err == nil || !strings.Contains(err.Error(), "php:") || strings.Contains(err.Error(), "mysql:") {
		t.Fatal(err)
	}
	dead := make(chan struct{})
	close(dead)
	e.running["php"] = &process{done: dead, since: time.Now()}
	e.reap()
	for i := 0; i < 6; i++ {
		e.retryFailed(time.Now().Add(time.Duration(i+1) * time.Minute))
	}
	if e.retry["php"].Count != 3 {
		t.Fatal(e.retry)
	}
	e.stopTarget("php")
	if len(e.retry) != 0 {
		t.Fatal(e.retry)
	}
	var p Policy
	if err := readYAML(e.policyPath(), &p); err != nil || !p.Recover {
		t.Fatal(err, p)
	}
}
func Test93Engines(t *testing.T) {
	e := engine(t)
	for _, a := range [][]string{{"redis", "8.12.2", "6379"}, {"postgres", "17.9", "5432"}, {"mongodb", "8.0.25", "27017"}, {"mariadb", "11.4.12", "3307"}, {"nginx", "1.30.9"}} {
		run(t, e, append([]string{"engine"}, a...)...)
	}
	r := run(t, e, "status")
	if len(r.Config.Engines) != 4 || !slices.ContainsFunc(r.Services, func(s Service) bool { return s.ID == "nginx" && s.Ports[0] == r.Config.HTTP }) {
		t.Fatal(r.Services)
	}
	for _, a := range [][]string{{"engine", "redis", "8.12.2", "5432"}, {"engine", "postgres", "bad", "5432"}, {"engine", "other", "1.1", "1111"}, {"settings", `{"Upstream":6379}`}} {
		if e.Do(a).Error == "" {
			t.Fatal(a)
		}
	}
	r = run(t, e, "settings", `{"Engines":{"redis":{"Version":"8.12.2","Port":6379}}}`)
	if len(r.Config.Engines) != 1 || r.Config.Web != "nginx" {
		t.Fatal(r.Config)
	}
	run(t, e, "engine", "redis", "off")
}
func Test93PortChange(t *testing.T) {
	e := engine(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n := l.Addr().(*net.TCPAddr).Port
	run(t, e, "settings", fmt.Sprintf(`{"MySQL":"8.4.13.1","DBPort":%d}`, n))
	fake := e.binary(Package{Kind: "mysql", Version: "8.4.13.1"})
	if err = os.MkdirAll(filepath.Dir(fake), 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeFile(fake, nil); err != nil {
		t.Fatal(err)
	}
	s := run(t, e, "status").Services[0]
	if s.State != "conflict" || s.BusyPort != n || s.Suggest == 0 {
		t.Fatal(s)
	}
	a := []string{"port", "mysql", strconv.Itoa(n), strconv.Itoa(s.Suggest)}
	if r := run(t, e, a...); r.Config.DBPort != s.Suggest {
		t.Fatal(r.Config)
	}
	if e.Do(a).Error == "" {
		t.Fatal("stale update accepted")
	}
}
func Test93LANAndRedirect(t *testing.T) {
	e := engine(t)
	r := run(t, e, "new", "shop")
	p := r.Config.Projects[0]
	p.Alias = true
	b, _ := json.Marshal(p)
	r = run(t, e, "edit", string(b))
	if !r.Config.local() || r.Frameworks[p.Name] != "PHP" {
		t.Fatal(r.Frameworks)
	}
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "1.1.1.1", "invalid", "::1"} {
		if e.Do([]string{"settings", fmt.Sprintf(`{"LANProject":"shop","LANIP":"%s"}`, ip)}).Error == "" {
			t.Fatal(ip)
		}
	}
	r = run(t, e, "settings", `{"LANProject":"shop","LANIP":"192.168.1.42","Web":"nginx","WebVersion":"1.30.9"}`)
	cfg := e.caddyfile(r.Config)
	for _, part := range []string{"bind 192.168.1.42", "http://shop.test:19080", "uri strip_prefix /shop", "redir http://shop.test:80{uri}", "respond @private 404"} {
		if !strings.Contains(cfg, part) {
			t.Fatal(part, cfg)
		}
	}
	if !strings.Contains(run(t, e, "project", "shop").Text, "shop.test") {
		t.Fatal("inspect")
	}
}
func Test93PHP(t *testing.T) {
	dir := t.TempDir()
	o, err := phpOptions(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	o.Memory = "512M"
	o.Show = false
	ini, err := buildINI(dir, o)
	if err != nil || !strings.Contains(ini, "memory_limit=512M") || !strings.Contains(ini, "display_errors=false") {
		t.Fatal(err, ini)
	}
	o.Zone = "UTC\nextension=other"
	if _, err = buildINI(dir, o); err == nil {
		t.Fatal("newline")
	}
	o.Zone = "UTC"
	o.Extensions = []string{"redis"}
	if _, err = buildINI(dir, o); err == nil {
		t.Fatal("missing extension")
	}
	if err = os.MkdirAll(filepath.Join(dir, "ext"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeFile(filepath.Join(dir, "ext", "php_redis.dll"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err = buildINI(dir, o); err != nil {
		t.Fatal(err)
	}
	o.Extensions = append(o.Extensions, "redis")
	if _, err = buildINI(dir, o); err == nil {
		t.Fatal("duplicate")
	}
}
func Test93SQLiteReadonly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test #1.sqlite")
	if _, err := SQLite(path, "SELECT 1"); err == nil {
		t.Fatal("read-only SQLite opened a missing database")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("read-only SQLite must not create a file", err)
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE notes (value TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO notes VALUES ('hello')"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, q := range []string{"DELETE FROM notes", "SELECT 1; DROP TABLE notes", "WITH a AS (SELECT 1) DELETE FROM notes RETURNING value"} {
		if _, err = SQLite(path, q); err == nil {
			t.Fatal(q)
		}
	}
	g, err := SQLite(path, "")
	if err != nil || len(g.Rows) != 1 || *g.Rows[0][0] != "notes" {
		t.Fatal(err, g)
	}
	g, err = SQLite(path, "SELECT * FROM notes")
	if err != nil || len(g.Rows) != 1 || *g.Rows[0][0] != "hello" {
		t.Fatal(err, g)
	}
}
func Test93RedisSetup(t *testing.T) {
	e := engine(t)
	run(t, e, "engine", "redis", "8.12.2", "6379")
	s := Service{ID: "redis", Kind: "redis", Version: "8.12.2", Ports: []int{6379}}
	args, err := e.databaseArgs(s, "")
	if err != nil || len(args) != 1 || args[0] != "devstack.conf" {
		t.Fatal(err)
	}
	pass, err := credential(e.dataDir(s) + ".password")
	if err != nil || len(pass) < 24 {
		t.Fatal("missing secret")
	}
	path := filepath.Join(e.dataDir(s), "dump.rdb")
	if err = os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	sample := filepath.Join(t.TempDir(), "broken.rdb")
	os.WriteFile(sample, []byte("broken"), 0600)
	if e.redisRestore(sample) == nil {
		t.Fatal("bad RDB")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "keep" {
		t.Fatal("overwritten")
	}
}
