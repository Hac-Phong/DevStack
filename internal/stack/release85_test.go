package stack

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAccessMigration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mysql-8.4.13.1.password")
	old := "Ds!7" + token()
	if err := writeFile(file, []byte(old)); err != nil {
		t.Fatal(err)
	}
	current := old
	change := func(p string) error { current = p; return nil }
	verify := func(p string) error {
		if p != current {
			return errors.New("denied")
		}
		return nil
	}
	for _, p := range []string{"", "MyNewPass!42", old} {
		if err := rotate(file, current, p, change, verify); err != nil {
			t.Fatal(err)
		}
		read, err := credential(file)
		if err != nil || read != p || current != p || exists(file+".next") {
			t.Fatal("inconsistent credential")
		}
	}
	if err := rotate(file, old, "", change, func(p string) error {
		if p == "" {
			return errors.New("failed probe")
		}
		return verify(p)
	}); err == nil {
		t.Fatal("probe should fail")
	}
	if v, _ := credential(file); current != old || v != old || exists(file+".next") {
		t.Fatal("rollback failed")
	}
	if err := rotate(file, old, "", func(p string) error { return errors.New("policy") }, verify); err == nil || exists(file+".next") {
		t.Fatal("server rejection")
	}
}
func TestNoAccessChangeOnStoppedServer(t *testing.T) {
	e := engine(t)
	if _, err := e.access("8.4.13.1", "disable-local-confirmed", ""); err == nil {
		t.Fatal("stopped mysql accepted")
	}
	for _, s := range []string{"short", "a long space value", "longvaluewith'quote", "newline\ninpass", "mysql;dangerous"} {
		if passwordChars.MatchString(s) {
			t.Fatal("unsafe password accepted")
		}
	}
	if !run(t, e, "mysql-auto", "on").AutoMySQL || run(t, e, "mysql-auto", "off").AutoMySQL {
		t.Fatal("auto start state")
	}
}
func TestHeidiAuto(t *testing.T) {
	r := DBRequest{Schema: "store_db", Session: "DevStack", Password: "dont-send"}
	for _, protected := range []bool{true, false} {
		a, err := heidiArgs(13306, protected, r)
		args := strings.Join(a, " ")
		if err != nil || strings.Contains(args, r.Password) || strings.Contains(args, "-p=") || strings.Contains(args, "-d=") != protected || !strings.Contains(args, "-P=13306") || !strings.Contains(args, "-db=store_db") {
			t.Fatal(args, err)
		}
	}
	r.Session = "x -p=other"
	if _, err := heidiArgs(3306, true, r); err == nil {
		t.Fatal("invalid session")
	}
	r.Schema = "app;mysql"
	if _, err := heidiArgs(3306, false, r); err == nil {
		t.Fatal("invalid schema")
	}
}
func TestDailySelection(t *testing.T) {
	e := engine(t)
	e.running["mysql"] = &process{spec: Service{Version: "8.4.13.1"}, done: make(chan struct{})}
	defer delete(e.running, "mysql")
	for _, op := range []string{"on", "on", "off"} {
		if _, err := e.schedule("8.4.13.1", "store_db", op); err != nil {
			t.Fatal(err)
		}
		if v, err := e.schedule("8.4.13.1", "store_db", "status"); err != nil || v != op {
			t.Fatal(v, err)
		}
	}
	if _, err := e.schedule("8.4.13.1", "mysql", "on"); err == nil {
		t.Fatal("system schema")
	}
	if _, err := e.schedule("8.3.0", "shop", "on"); err == nil {
		t.Fatal("wrong instance")
	}
	e.daily(time.Now())
}
func TestAccountScope(t *testing.T) {
	c, m := databaseMock(t)
	r := DBRequest{Action: "new-user", User: "ds_demo", Schema: "shop_db", Password: "SamplePass!9"}
	if _, err := browse(context.Background(), c, r, ""); err == nil {
		t.Fatal("read-only accepted")
	}
	r.Write = true
	m.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(0))
	m.ExpectExec("CREATE USER 'ds_demo'@'localhost'").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectExec("GRANT SELECT,INSERT,UPDATE,DELETE ON .shop\\\\_db.").WillReturnResult(sqlmock.NewResult(0, 0))
	if _, err := browse(context.Background(), c, r, ""); err != nil {
		t.Fatal(err)
	}
	r.Action = "lock-user"
	r.User = "root"
	if _, err := browse(context.Background(), c, r, ""); err == nil {
		t.Fatal("root lock accepted")
	}
}
func TestDiscoverAndAdopt(t *testing.T) {
	e := engine(t)
	for name, body := range map[string]string{"site/public/index.php": "<?php echo 42;", "api/server.js": "//test", "ui/package.json": `{"scripts":{"dev":"vite"}}`, "notes/text": "skip"} {
		path := e.path("www", name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := writeFile(path, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	candidates := e.discover()
	if len(candidates) != 3 {
		t.Fatal(candidates)
	}
	for _, p := range candidates {
		if exists(e.path("www", p.Name, "devstack.yaml")) || p.Domain != p.Name+".test" || !p.HTTPS {
			t.Fatal(p)
		}
		if err := e.saveProject(p, true); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.discover()) != 0 {
		t.Fatal("duplicate")
	}
	if err := e.quick("react", candidates[0]); err == nil {
		t.Fatal("overwriting")
	}
	if b, _ := os.ReadFile(e.path("www", "site", "public", "index.php")); string(b) != "<?php echo 42;" {
		t.Fatal("changed source")
	}
}
func TestTemplates(t *testing.T) {
	for _, kind := range []string{"express", "react", "vue", "next", "nuxt"} {
		files, err := starter(kind, "site.test")
		if err != nil || !json.Valid([]byte(files["package.json"])) || !strings.Contains(files["package.json"], "\"dev\"") {
			t.Fatal(kind, err)
		}
	}
	if _, err := starter("invalid", "site.test"); err == nil {
		t.Fatal("unknown template")
	}
}

func TestUpgrade081(t *testing.T) {
	e := engine(t)
	version := "8.4.13.1"
	dir := e.path("data", "mysql-"+version)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	old := "Ds!7" + token()
	for path, body := range map[string]string{
		e.path("config", "settings.yaml"): "http: 80\nhttps: 443\ncaddy: 2.11.9\nmysql: 8.4.13.1\ndbport: 3307\n",
		dir + ".password":                 old,
		filepath.Join(dir, "auto.cnf"):    "[auto]\n",
		filepath.Join(dir, "keep"):        "old data",
	} {
		if err := writeFile(path, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	run(t, e, "new", "shop", "8.4.29")
	status := run(t, e, "status")
	if status.Config.MySQL != version || status.Config.DBPort != 3307 || status.AutoMySQL {
		t.Fatal("settings changed")
	}
	s := Service{Version: version, Ports: []int{3307}}
	args, err := e.mysqlArgs(s, "", nil)
	if err != nil || strings.Contains(strings.Join(args, " "), "initialize") {
		t.Fatal("unexpected re-initialization", err)
	}
	if v, err := credential(dir + ".password"); err != nil || v != old {
		t.Fatal("password changed")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "keep")); err != nil || string(data) != "old data" {
		t.Fatal("data changed")
	}
	if err = writeFile(dir+".password", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = e.mysqlArgs(s, "", nil); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(dir + ".password"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.mysqlArgs(s, "", nil); err == nil {
		t.Fatal("missing file treated as opt-in")
	}
}
