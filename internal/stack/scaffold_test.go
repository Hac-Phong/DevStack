package stack

import (
	"database/sql"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestScaffoldMySQL(t *testing.T) {
	bin := os.Getenv("DEVSTACK_TEST_BIN")
	if bin == "" {
		t.Skip("optional test with local MySQL")
	}
	e := engine(t)
	c := run(t, e, "status").Config.Settings
	if err := os.CopyFS(e.path("bin", "mysql", c.MySQL), os.DirFS(filepath.Join(bin, "mysql", c.MySQL))); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c.DBPort = l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err = writeYAML(e.path("config", "settings.yaml"), c); err != nil {
		t.Fatal(err)
	}
	run(t, e, "start", "mysql")
	p := Project{Name: "demo", PHP: c.LocalPHP, Database: "demo_shop"}
	if _, err = e.scaffold("php", projectSetup{Project: p, CreateDB: true}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(e.path("www", "demo", ".env"))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(line, "=")
		m[k] = v
	}
	if m["DB_PORT"] != strconv.Itoa(c.DBPort) || m["DB_DATABASE"] != p.Database || !localUser.MatchString(m["DB_USERNAME"]) {
		t.Fatal("invalid environment")
	}
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr, cfg.DBName = "tcp", m["DB_HOST"]+":"+m["DB_PORT"], p.Database
	cfg.User, cfg.Passwd = m["DB_USERNAME"], m["DB_PASSWORD"]
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(conn)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("SELECT User FROM mysql.user"); err == nil {
		t.Fatal("unexpected access to system accounts")
	}
}

func TestScaffoldNewOnly(t *testing.T) {
	e := engine(t)
	s := projectSetup{Project: Project{Name: "sample", PHP: "8.4.29", HTTPS: true}, Env: true}
	if _, err := e.scaffold("php", s); err != nil {
		t.Fatal(err)
	}
	check := func(name, want string) {
		b, err := os.ReadFile(filepath.Join(e.home, "www", "sample", name))
		if err != nil || !strings.Contains(string(b), want) {
			t.Fatal(name, err, string(b))
		}
	}
	check(".env", "APP_URL=https://sample.test")
	check(".gitignore", "/.env")
	check("devstack.yaml", "sample.test")
	if _, err := e.scaffold("php", s); err == nil {
		t.Fatal("existing project overwritten")
	}
	s.Project.Name = "other"
	s.Project.Database = "mysql"
	s.CreateDB = true
	if _, err := e.scaffold("php", s); err == nil {
		t.Fatal("reserved database")
	}
	if got := string(mergeEnv("APP_KEY=keep\nAPP_URL=old\n", []string{"APP_URL=new"})); strings.Count(got, "APP_URL=") != 1 || !strings.Contains(got, "APP_KEY=keep") {
		t.Fatal(got)
	}
}
