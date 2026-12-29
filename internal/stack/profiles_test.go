package stack

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultProfiles(t *testing.T) {
	for _, target := range []string{"windows", "vscode"} {
		t.Run(target, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("LOCALAPPDATA", t.TempDir())
			t.Setenv("APPDATA", t.TempDir())
			file, save, _ := paths(target)
			os.MkdirAll(filepath.Dir(file), 0700)
			os.WriteFile(filepath.Join(home, exeName("ds")), []byte("test"), 0700)
			initial := append(bytes.Clone(bom), []byte("{\n // keep me\n \"profiles\":{\"list\":[{\"name\":\"custom\"}]},\"firstWindowPreference\":\"persistedWindowLayout\",\"terminal.integrated.defaultProfile.windows\":\"Other\",\"defaultProfile\":\"{old}\",\"other\": 100,\n}")...)
			os.WriteFile(file, initial, 0600)
			for round := 0; round < 2; round++ {
				for i := 0; i < 2; i++ {
					if _, err := configureProfile(home, target, "default"); err != nil {
						t.Fatal(err)
					}
				}
				if msg, err := configureProfile(home, target, "status"); err != nil || msg != "Mặc định" {
					t.Fatal(msg, err)
				}
				data, _ := os.ReadFile(file)
				if !bytes.Contains(data, []byte("// keep me")) || !exists(save) {
					t.Fatal("missing backup/comment")
				}
				if round > 0 {
					os.WriteFile(file, bytes.Replace(data, []byte("100"), []byte("200"), 1), 0600)
				}
				if _, err := configureProfile(home, target, "restore"); err != nil {
					t.Fatal(err)
				}
				got, _ := os.ReadFile(file)
				if round == 0 && !bytes.Equal(got, initial) {
					t.Fatal("expected byte-exact restore")
				}
				if round > 0 && (!bytes.Contains(got, []byte("200")) || bytes.Contains(got, []byte(terminalName)) || !bytes.Contains(got, []byte("persistedWindowLayout"))) {
					t.Fatal(string(got))
				}
			}
		})
	}
}
func TestProfilePathCase(t *testing.T) {
	for _, target := range []string{"windows", "vscode"} {
		home := filepath.Join(t.TempDir(), "Dev Stack")
		updated, err := updateProfile(home, target, []byte("{}"), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = updateProfile(strings.ToUpper(home), target, updated, nil, false); err != nil {
			t.Fatal(err)
		}
		if _, err = updateProfile(strings.ToUpper(home), target, updated, nil, true); err != nil {
			t.Fatal(err)
		}
		if _, err = updateProfile(home+"2", target, updated, nil, true); err == nil {
			t.Fatal("different home accepted")
		}
		profileData := profile(home, target)
		profileData["other"] = true
		if matchesProfile(profileData, strings.ToUpper(home), target) {
			t.Fatal("external change ignored")
		}
	}
}
func TestProfileConflicts(t *testing.T) {
	for _, b := range []string{"{", `{"profiles":{"list":[{"name":"DevStack Terminal","commandline":"another.exe"}]}}`, `{"profiles":{"list":"bad"}}`} {
		if _, err := updateProfile("root", "windows", []byte(b), nil, false); err == nil {
			t.Fatal(b)
		}
	}
	for _, target := range []string{"windows", "vscode"} {
		if _, err := updateProfile("with spaces", target, []byte("{}"), nil, false); err != nil {
			t.Fatal(err)
		}
	}
}
func TestNodePlan(t *testing.T) {
	e := engine(t)
	run(t, e, "mysql", "off")
	r := run(t, e, "new-node", "api")
	if r.Services[0].ID != "node-api" || !strings.Contains(e.caddyfile(r.Config), "reverse_proxy 127.0.0.1:9001") {
		t.Fatal(r)
	}
	r = run(t, e, "node", "use", "api", "22.24.0")
	if r.Config.Projects[0].Node != "22.24.0" {
		t.Fatal("wrong node")
	}
	if e.Do([]string{"new-node", "bad", "24.24.0", "bad.test", "http", "dev && other"}).Error == "" {
		t.Fatal("bad script")
	}
}
func TestShimSelection(t *testing.T) {
	e := engine(t)
	run(t, e, "new-node", "api", "22.24.0")
	for _, v := range []string{"22.24.0", "24.24.0"} {
		d := e.path("bin", "node", v)
		os.MkdirAll(d, 0700)
		os.WriteFile(filepath.Join(d, exeName("node")), []byte("mock"), 0700)
	}
	if err := SetGlobal(e.home, "node", "24"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"node", "npm", "npx"} {
		for _, pair := range [][2]string{{e.home, "24.24.0"}, {e.path("www", "api", "src"), "22.24.0"}} {
			c, err := resolve(e.home, pair[0], n, []string{"arg with space"})
			if err != nil || !strings.Contains(c.Path, pair[1]) || c.Args[len(c.Args)-1] != "arg with space" {
				t.Fatal(n, c, err)
			}
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := SetGlobal(e.home, "node", "25"); err == nil {
		t.Fatal("nonexistent node")
	}
}
