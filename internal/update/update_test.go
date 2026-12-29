package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestChannels(t *testing.T) {
	var releases []release
	for _, tag := range []string{"v0.9.9", "v0.10.0-beta.10", "v0.10.0-beta.2", "v0.10.0", "v1.0.0-rc.1", "invalid"} {
		a := asset{Name: "DevStack-" + tag + "-windows-x64.zip", Size: 100, ID: 5, Digest: "sha256:" + strings.Repeat("a", 64)}
		releases = append(releases, release{Tag: tag, Draft: tag == "v1.0.0-rc.1", Prerelease: tag == "v0.10.0", Assets: []asset{a}})
	}
	for _, tc := range []struct {
		channel, current, want string
		available              bool
	}{
		{"stable", "v0.9.8", "v0.9.9", true},
		{"stable", "v0.10.0-beta", "v0.9.9", false},
		{"beta", "v0.10.0-beta.10", "v0.10.0", true},
		{"beta", "v0.10.0", "v0.10.0", false},
	} {
		info, err := selectRelease(releases, tc.channel, tc.current)
		if err != nil || info.Tag != tc.want || info.Available != tc.available {
			t.Fatal(tc, info, err)
		}
	}
	info, err := selectRelease(releases[1:3], "beta", "v0.10.0-beta.2")
	if err != nil || info.Tag != "v0.10.0-beta.10" || !info.Available {
		t.Fatal(info, err)
	}
	if info, err = selectRelease(releases[1:3], "stable", Current); err != nil || info.Available || info.Tag != "" {
		t.Fatal(info, err)
	}
	releases[0].Assets[0].Digest = ""
	if _, err = selectRelease(releases, "stable", Current); err == nil {
		t.Fatal("accepted missing SHA")
	}
}

func fixture(t *testing.T, dir string, names []string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("new " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "release.zip"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
}

func TestInvalidArchives(t *testing.T) {
	for _, names := range [][]string{files[1:], append(slices.Clone(files), "ds.exe"), append(slices.Clone(files), "../config/settings.yaml"), append(slices.Clone(files), "data/password")} {
		dir := t.TempDir()
		if err := unpack(dir, fixture(t, dir, names)); err == nil {
			t.Fatal("accepted unexpected ZIP", names)
		}
	}
	dir := t.TempDir()
	fixture(t, dir, files)
	if err := unpack(dir, "wrong"); err == nil {
		t.Fatal("accepted wrong digest")
	}
}

func TestInstallAndRollback(t *testing.T) {
	for _, mode := range []string{"success", "failed startup", "incomplete stage"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, "update")
			for _, d := range []string{"update", "shims", "config", "data", "www", "bin"} {
				if err := os.Mkdir(filepath.Join(home, d), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(home, name), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			assertFile := func(name, text string) {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(home, name))
				if err != nil || string(b) != text {
					t.Fatal(name, err, string(b))
				}
			}
			keep := []string{"config/settings.yaml", "www/project", "data/database", "bin/php", "shims/custom.exe"}
			for _, path := range keep {
				write(path, "keep")
			}
			for _, name := range files {
				write(name, "old "+name)
			}
			if err := os.Link(filepath.Join(home, "ds.exe"), filepath.Join(home, "shims", "php.exe")); err != nil {
				t.Fatal(err)
			}
			write("shims/php.exe.managed", "")
			if err := unpack(dir, fixture(t, dir, files)); err != nil {
				t.Fatal(err)
			}
			if mode == "incomplete stage" {
				if err := os.Remove(filepath.Join(dir, "new", "DevStack.exe")); err != nil {
					t.Fatal(err)
				}
			}
			err := replace(home, dir, func() error {
				if mode == "failed startup" {
					return errors.New("test failure")
				}
				return nil
			})
			if (err == nil) != (mode == "success") {
				t.Fatal(err)
			}
			want := "old "
			if mode == "success" {
				want = "new "
				for _, name := range files {
					assertFile("update/backup/"+name, "old "+name)
				}
			}
			for _, name := range files {
				assertFile(name, want+name)
			}
			for _, path := range keep {
				assertFile(path, "keep")
			}
			assertFile("shims/php.exe", want+"ds.exe")
			a, _ := os.Stat(filepath.Join(home, "ds.exe"))
			b, _ := os.Stat(filepath.Join(home, "shims", "php.exe"))
			if !os.SameFile(a, b) {
				t.Fatal("lost managed hard link")
			}
		})
	}
}

func TestGitHubDownload(t *testing.T) {
	if os.Getenv("DEVSTACK_TEST_GITHUB") != "1" {
		t.Skip("optional signed-in GitHub CLI test")
	}
	home := t.TempDir()
	info, err := Check(home, "beta")
	if err != nil || info.Tag == "" {
		t.Fatal(info, err)
	}
	dir, err := fetch(home, info)
	if err != nil {
		t.Fatal(err)
	}
	if err = unpack(dir, info.Digest); err != nil {
		t.Fatal(err)
	}
	t.Log(info.Tag, info.Digest)
}
