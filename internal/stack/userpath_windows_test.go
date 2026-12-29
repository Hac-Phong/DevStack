package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Exercise real Windows registry types in a unique scratch key, never HKCU\\Environment.
func testPathKey(t *testing.T) registry.Key {
	t.Helper()
	name := "Software\\DevStackTest-" + token()
	k, existing, err := registry.CreateKey(registry.CURRENT_USER, name, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil || existing {
		t.Fatal(err, existing)
	}
	t.Cleanup(func() {
		k.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, name); err != nil {
			t.Error(err)
		}
	})
	return k
}

func TestUserPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Dev Stack")
	t.Setenv("DS_TEST_HOME", home)
	shim := filepath.Join(home, "shims")
	for _, tc := range []struct {
		name   string
		before pathValue
		legacy bool
	}{
		{"missing", pathValue{}, false},
		{"empty", pathValue{"", registry.SZ}, false},
		{"preserve", pathValue{"%USERPROFILE%\\bin;;C:\\Tools;", registry.EXPAND_SZ}, false},
		{"owned", pathValue{strings.ToUpper(shim) + ";C:\\Tools", registry.SZ}, false},
		{"existing", pathValue{"%DS_TEST_HOME%\\;C:\\Tools", registry.EXPAND_SZ}, false},
		{"legacy", pathValue{"C:\\Tools", registry.SZ}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, root := testPathKey(t), t.TempDir()
			raw := tc.before.Raw
			if tc.legacy {
				raw = shim + ";" + raw
				if err := os.WriteFile(filepath.Join(root, "path.txt"), []byte(shim), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var err error
			if tc.before.Kind == registry.SZ {
				err = k.SetStringValue("Path", raw)
			} else if tc.before.Kind != 0 {
				err = k.SetExpandStringValue("Path", raw)
			}
			if err != nil {
				t.Fatal(err)
			}
			toggle := func(dir string, on bool) pathValue {
				t.Helper()
				if _, err := applyUserPath(k, root, dir, on); err != nil {
					t.Fatal(err)
				}
				v, err := readPath(k)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			first := toggle(home, true)
			if first != withDevStack(tc.before, home) || !first.contains(home) || !first.contains(shim) {
				t.Fatal(first)
			}
			if second := toggle(strings.ToUpper(home), true); second != first {
				t.Fatal("repeated activation changed PATH")
			}
			if _, err := applyUserPath(k, root, home+"2", false); err == nil {
				t.Fatal("another copy claimed PATH")
			}
			if got := toggle(strings.ToUpper(home), false); got != tc.before {
				t.Fatal("restore", got, tc.before)
			}
			if got := toggle(home, false); got != tc.before {
				t.Fatal("repeat restore", got)
			}
		})
	}
}
func TestUserPathExternalChanges(t *testing.T) {
	k, root, home := testPathKey(t), t.TempDir(), filepath.Join(t.TempDir(), "Dev Stack")
	if err := k.SetStringValue("Path", home+";other"); err != nil {
		t.Fatal(err)
	}
	if _, err := applyUserPath(k, root, home, true); err != nil {
		t.Fatal(err)
	}
	v, err := readPath(k)
	if err != nil {
		t.Fatal(err)
	}
	if err = k.SetStringValue("Path", "new;"+v.Raw+";later"); err != nil {
		t.Fatal(err)
	}
	if _, err = applyUserPath(k, root, home, false); err != nil {
		t.Fatal(err)
	}
	if v, err = readPath(k); err != nil || v.Raw != "new;"+home+";other;later" {
		t.Fatal(v, err)
	}
}

func TestDirectCMDPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Dev Stack")
	shim := filepath.Join(home, "shims")
	if err := os.MkdirAll(shim, 0700); err != nil {
		t.Fatal(err)
	}
	k := testPathKey(t)
	if _, err := applyUserPath(k, t.TempDir(), home, true); err != nil {
		t.Fatal(err)
	}
	v, err := readPath(k)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ds", "php", "composer", "mysql", "node", "npm"} {
		dir := shim
		if name == "ds" {
			dir = home
		}
		path := filepath.Join(dir, name+".exe")
		if err = os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
		cmd := exec.Command(filepath.Join(sys, "cmd.exe"), "/d", "/c", "where.exe", name)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "PATH="+sys+";"+v.Raw)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(name, err, string(out))
		}
		// where.exe can expand an 8.3 TEMP path on the hosted Windows runner.
		// Compare file identities, including when the path uses a junction.
		got, err := os.Stat(strings.TrimSpace(string(out)))
		if err != nil {
			t.Fatal(name, err, string(out))
		}
		want, err := os.Stat(path)
		if err != nil || !os.SameFile(want, got) {
			t.Fatalf("%s: expected %q, got %q (%v)", name, path, out, err)
		}
	}
}
