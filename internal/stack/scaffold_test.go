package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
