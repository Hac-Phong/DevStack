package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// No release can write to config, data, www, bin or any other runtime tree.
var files = []string{"README.md", "catalog.json", "THIRD_PARTY.txt", "Test-DevStack.ps1", "Test-Services.ps1", "Test-Terminal.ps1", "ds.exe", "DevStack.exe"}

func readPackage(dir, digest string) ([]*zip.File, error) {
	f, err := os.Open(filepath.Join(dir, "release.zip"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxZIP+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if len(b) > maxZIP || hex.EncodeToString(sum[:]) != digest {
		return nil, errors.New("Sai SHA-256 của ZIP")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, entry := range z.File {
		if !slices.Contains(files, entry.Name) || seen[entry.Name] || !entry.Mode().IsRegular() || entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > 64<<20 {
			return nil, errors.New("ZIP có tệp không hợp lệ hoặc trùng tên")
		}
		seen[entry.Name] = true
	}
	if len(seen) != len(files) {
		return nil, errors.New("ZIP thiếu tệp DevStack")
	}
	return z.File, nil
}

func copyNew(name string, src io.Reader) error {
	dst, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Sync(), dst.Close())
}

func unpack(dir, digest string) error {
	entries, err := readPackage(dir, digest)
	if err != nil {
		return err
	}
	stage := filepath.Join(dir, "new")
	if err = os.Mkdir(stage, 0700); err != nil {
		return err
	}
	for _, entry := range entries {
		r, err := entry.Open()
		if err != nil {
			return err
		}
		err = copyNew(filepath.Join(stage, entry.Name), r)
		if err = errors.Join(err, r.Close()); err != nil {
			return err
		}
	}
	return nil
}

func managedShims(home string) ([]string, error) {
	ds, err := os.Stat(filepath.Join(home, "ds.exe"))
	if err != nil {
		return nil, err
	}
	var shims []string
	root := filepath.Join(home, "shims")
	if fi, err := os.Lstat(root); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil || !fi.IsDir() {
		return nil, errors.New("Thư mục shims không hợp lệ")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".exe") {
			continue
		}
		path := filepath.Join(root, entry.Name())
		if _, err := os.Stat(path + ".managed"); err != nil {
			continue
		}
		fi, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if fi.Mode().IsRegular() && os.SameFile(fi, ds) {
			shims = append(shims, filepath.Join("shims", entry.Name()))
		}
	}
	return shims, nil
}

// Keep the original files (including their hard links) together on the same volume.
// On failure only roll back files this invocation touched.
func replace(home, dir string, verify func() error) (err error) {
	backup := filepath.Join(dir, "backup")
	stage := filepath.Join(dir, "new")
	shims, err := managedShims(home)
	if err != nil {
		return err
	}
	for _, folder := range []string{backup, filepath.Join(backup, "shims"), filepath.Join(stage, "shims")} {
		if err = os.Mkdir(folder, 0700); err != nil {
			return err
		}
	}
	for _, s := range shims {
		if err = os.Link(filepath.Join(stage, "ds.exe"), filepath.Join(stage, s)); err != nil {
			return err
		}
	}
	names := append(slices.Clone(files), shims...)
	var saved, installed []string
	defer func() {
		if err == nil {
			return
		}
		var rollback []error
		for i := len(installed) - 1; i >= 0; i-- {
			name := installed[i]
			rollback = append(rollback, os.Rename(filepath.Join(home, name), filepath.Join(stage, name)))
		}
		for _, name := range saved {
			rollback = append(rollback, os.Rename(filepath.Join(backup, name), filepath.Join(home, name)))
		}
		if failure := errors.Join(rollback...); failure != nil {
			err = fmt.Errorf("%w. Không thể hoàn tác đầy đủ, kiểm tra %s: %v", err, backup, failure)
		}
	}()
	for _, name := range names {
		path := filepath.Join(home, name)
		fi, statErr := os.Lstat(path)
		if os.IsNotExist(statErr) && !strings.HasSuffix(name, ".exe") {
			continue
		}
		if statErr != nil {
			return statErr
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("Tệp %s không hợp lệ", name)
		}
		if err = os.Rename(path, filepath.Join(backup, name)); err != nil {
			return err
		}
		saved = append(saved, name)
	}
	for _, name := range names {
		if err = os.Rename(filepath.Join(stage, name), filepath.Join(home, name)); err != nil {
			return err
		}
		installed = append(installed, name)
	}
	return verify()
}
