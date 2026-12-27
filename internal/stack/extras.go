package stack

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func SQLite(file, query string) (Grid, error) {
	if file == "" {
		return Grid{}, errors.New("Chọn tệp SQLite")
	}
	if query == "" {
		query = "SELECT name,type FROM sqlite_schema WHERE type IN ('table','view') ORDER BY name"
	}
	if len(query) > 65536 || !readQuery.MatchString(strings.TrimSpace(query)) || strings.Contains(strings.TrimSuffix(strings.TrimSpace(query), ";"), ";") {
		return Grid{}, errors.New("SQLite chỉ nhận một câu SELECT")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(file), RawQuery: "mode=ro"}
	// The Go SQLite VFS expects file:C:/... rather than file:///C:/... on Windows.
	if !strings.HasPrefix(u.Path, "/") {
		u.Opaque = u.EscapedPath()
	}
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return Grid{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err = db.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
		return Grid{}, err
	}
	return readGrid(ctx, db, 300, query)
}
func (e *Engine) redisRestore(file string) error {
	c, err := load(e.home)
	if err != nil {
		return err
	}
	x, ok := c.Engines["redis"]
	if !ok || e.running["redis"] != nil {
		return errors.New("Bật Redis trong cấu hình rồi dừng Redis trước khi thay snapshot")
	}
	path := e.path("data", "redis-"+x.Version, "dump.rdb")
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	var magic [5]byte
	if _, err = io.ReadFull(f, magic[:]); err != nil || string(magic[:]) != "REDIS" {
		return errors.New("Tệp RDB không hợp lệ")
	}
	dst, err := os.CreateTemp(filepath.Dir(path), ".restore-")
	if err != nil {
		return err
	}
	defer os.Remove(dst.Name())
	_, err = f.Seek(0, 0)
	if err == nil {
		_, err = io.Copy(dst, f)
	}
	closeErr := dst.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	checker := exec.CommandContext(ctx, e.path("bin", "redis", x.Version, exeName("redis-check-rdb")), filepath.Base(dst.Name()))
	checker.Dir = filepath.Dir(path)
	hide(checker)
	if err = checker.Run(); err != nil {
		return fmt.Errorf("Không xác minh được tệp RDB, giữ nguyên dữ liệu cũ · %w", err)
	}
	prev := path + "." + time.Now().Format("20060102-150405") + ".bak"
	if exists(path) {
		if exists(prev) {
			return errors.New("Đã có bản sao")
		}
		if err = os.Rename(path, prev); err != nil {
			return err
		}
	}
	if err = os.Rename(dst.Name(), path); err != nil && exists(prev) {
		_ = os.Rename(prev, path)
	}
	return err
}
func RunIn(home, name, tool string, args []string) error {
	dir, err := ShellDir(home, name)
	if err != nil {
		return err
	}
	cmd, err := resolve(home, dir, tool, args)
	if err != nil {
		return err
	}
	return runInteractive(cmd)
}
func (e *Engine) chooseEngine(kind, v, port string) (string, error) {
	c, err := load(e.home)
	if err != nil {
		return "", err
	}
	if extra(kind) {
		if v == "off" {
			delete(c.Engines, kind)
		} else {
			n, err := strconv.Atoi(port)
			if err != nil {
				return "", errors.New("Nhập cổng")
			}
			c.Engines[kind] = EngineSetting{Version: v, Port: n}
		}
	} else if web(kind) || kind == "caddy" {
		c.Web = kind
		c.WebVersion = v
	} else {
		return "", errors.New("Máy chủ không hợp lệ")
	}
	if err = c.validate(e.home); err != nil {
		return "", err
	}
	return "Đã lưu máy chủ", writeYAML(e.path("config", "settings.yaml"), c.Settings)
}
func (e *Engine) inspectProject(name string) (string, error) {
	c, err := load(e.home)
	if err != nil {
		return "", err
	}
	for _, p := range c.Projects {
		if p.Name == name {
			b, err := json.MarshalIndent(p, "", "  ")
			return string(b), err
		}
	}
	return "", errors.New("Không tìm thấy dự án")
}
