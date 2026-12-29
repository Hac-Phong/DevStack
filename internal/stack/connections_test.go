package stack

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestConnectionSelection(t *testing.T) {
	e := engine(t)
	for _, key := range []string{"unknown", "mariadb"} {
		if _, err := DB(e.home, DBRequest{Server: key, Action: "schemas"}, ""); err == nil {
			t.Fatal("unknown connection", key)
		}
	}
	run(t, e, "engine", "mariadb", "11.4.12", "14306")
	for _, op := range []string{"restore", "accounts", "env"} {
		if _, err := DB(e.home, DBRequest{Server: "mariadb", Action: op, Schema: "shop"}, ""); err == nil {
			t.Fatal(op)
		}
	}
}
func TestLocalMariaDB(t *testing.T) {
	if os.Getenv("DEVSTACK_TEST_MARIA") != "1" {
		t.Skip("optional MariaDB integration")
	}
	e := engine(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	run(t, e, "engine", "mariadb", "11.4.12", strconv.Itoa(port))
	run(t, e, "install", "mariadb@11.4.12")
	run(t, e, "start", "mariadb")
	file := filepath.Join(e.home, "tmp", "check.sql")
	for _, op := range []string{"create", "query", "backup", "restore", "tables"} {
		if _, err := DB(e.home, DBRequest{Server: "mariadb", Action: op, Schema: "checkdb", SQL: "CREATE TABLE notes (id INT PRIMARY KEY)", Write: true}, file); err != nil {
			t.Fatal(op, err)
		}
	}
	run(t, e, "stop", "mariadb")
}
