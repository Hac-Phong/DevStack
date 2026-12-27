package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use the test binary as a stand-in for a graphical application on all CI
// platforms. Record only whether the caller gave us any launch arguments.
func TestMain(m *testing.M) {
	if os.Getenv("DEVSTACK_HEIDI_FIXTURE") == "1" && filepath.Base(os.Args[0]) == exeName("heidisql") {
		if len(os.Args) != 1 {
			os.Exit(9)
		}
		if os.WriteFile("started", nil, 0600) != nil {
			os.Exit(10)
		}
		if os.Getenv("DEVSTACK_HEIDI_FAIL") == "1" {
			os.Exit(13)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func fakeHeidi(t *testing.T, home string) string {
	t.Helper()
	t.Setenv("DEVSTACK_HEIDI_FIXTURE", "1")
	t.Setenv("DEVSTACK_HEIDI_FAIL", "0")
	dir := filepath.Join(home, "bin", "heidi", "12.23")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, exeName("heidisql")), bin, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
func TestHeidiOpensWithoutServerOrLoginArgs(t *testing.T) {
	for _, name := range []string{"unconfigured", "configured", "badProject"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			if err := setup(home); err != nil {
				t.Fatal(err)
			}
			if name != "unconfigured" {
				if err := writeYAML(filepath.Join(home, "config", "settings.yaml"), Settings{HTTP: 80, HTTPS: 443, Caddy: "2.11.9", MySQL: "8.4.13.1", DBPort: 3307}); err != nil {
					t.Fatal(err)
				}
			}
			if name == "badProject" {
				d := filepath.Join(home, "www", "broken")
				os.Mkdir(d, 0700)
				os.WriteFile(filepath.Join(d, "devstack.yaml"), []byte("bad: ["), 0600)
			}
			dir := fakeHeidi(t, home)
			if _, err := DB(home, DBRequest{Action: "heidi", Schema: "shop-db"}, ""); err != nil {
				t.Fatal(err)
			}
			if !exists(filepath.Join(dir, "started")) {
				t.Fatal("client not started in its package directory")
			}
		})
	}
}
func TestHeidiLaunchFailure(t *testing.T) {
	home := t.TempDir()
	if _, err := launchHeidi(home, ""); err == nil || !strings.Contains(err.Error(), "ds install heidi") {
		t.Fatal(err)
	}
	fakeHeidi(t, home)
	t.Setenv("DEVSTACK_HEIDI_FAIL", "1")
	if _, err := launchHeidi(home, ""); err == nil || !strings.Contains(err.Error(), "13") {
		t.Fatal(err)
	}
}
func TestHeidiPasswordPath(t *testing.T) {
	home := t.TempDir()
	if err := setup(home); err != nil {
		t.Fatal(err)
	}
	if err := writeYAML(filepath.Join(home, "config", "settings.yaml"), Settings{HTTP: 80, HTTPS: 443, Caddy: "2.11.9", MySQL: "8.4.13.1", DBPort: 3307}); err != nil {
		t.Fatal(err)
	}
	if _, err := MySQLPasswordPath(home, "8.4.13.1"); err == nil {
		t.Fatal("missing file")
	}
	file := filepath.Join(home, "data", "mysql-8.4.13.1.password")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if p, err := MySQLPasswordPath(home, "8.4.13.1"); err != nil || p != file {
		t.Fatal(p, err)
	}
	for _, v := range []string{"8.4.12", "../other", ""} {
		if _, err := MySQLPasswordPath(home, v); err == nil {
			t.Fatal("accepted", v)
		}
	}
}
