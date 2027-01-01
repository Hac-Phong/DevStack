package stack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type projectSetup struct {
	Project            Project
	Git, Env, CreateDB bool
}

func (e *Engine) scaffold(kind string, spec projectSetup) (string, error) {
	p := spec.Project
	if p.External != "" {
		return "", errors.New("Chỉ khởi tạo dự án mới trong www")
	}
	if !validName(p.Name) {
		return "", errors.New("Tên dự án không hợp lệ")
	}
	if p.Domain == "" {
		p.Domain = p.Name + domainSuffix(e.home)
	}
	if !domainRE.MatchString(p.Domain) {
		return "", errors.New("Tên miền không hợp lệ")
	}
	dir := e.path("www", p.Name)
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		return "", errors.New("Chỉ khởi tạo trong thư mục mới")
	}
	var git string
	if spec.Git {
		v, err := preferred(e.home, "git", "")
		if err != nil {
			return "", errors.New("Cài Git từ Kho gói trước khi tạo dự án")
		}
		git = e.binary(Package{Kind: "git", Version: v})
	}
	if spec.CreateDB {
		if err := checkDBName(p.Database); err != nil {
			return "", err
		}
		if e.running["mysql"] == nil {
			return "", errors.New("Cần khởi động MySQL trước khi tạo database")
		}
	}
	var err error
	if kind == "node" || kind == "php" {
		p.Runtime = kind
		err = e.saveProject(p, true)
	} else {
		err = e.quick(kind, p)
	}
	if err != nil {
		return "", err
	}
	msg := "Đã tạo " + p.Name
	if spec.Env || spec.Git || spec.CreateDB {
		ignore := filepath.Join(dir, ".gitignore")
		old, err := os.ReadFile(ignore)
		if err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("%s. %w", msg, err)
		}
		if err = writeFile(ignore, append(old, []byte("\n/.env\n/.env.local\n")...)); err != nil {
			return "", fmt.Errorf("%s. %w", msg, err)
		}
	}
	if spec.Env || spec.CreateDB {
		if err = e.setupEnv(dir, kind, p, spec.CreateDB); err != nil {
			return "", fmt.Errorf("%s. Kiểm tra cấu hình .env và database: %w", msg, err)
		}
	}
	if spec.Git {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, git, "init", "--quiet")
		cmd.Dir = dir
		hide(cmd)
		if err = cmd.Run(); err != nil {
			return "", fmt.Errorf("%s. Không khởi tạo được Git: %w", msg, err)
		}
	}
	return msg, nil
}

func (e *Engine) setupEnv(dir, kind string, p Project, create bool) error {
	scheme := "http"
	if p.HTTPS {
		scheme = "https"
	}
	c, err := load(e.home)
	if err != nil {
		return err
	}
	port := c.HTTP
	if p.HTTPS {
		port = c.HTTPS
	}
	endpoint := scheme + "://" + p.Domain
	if (p.HTTPS && port != 443) || (!p.HTTPS && port != 80) {
		endpoint += fmt.Sprintf(":%d", port)
	}
	name := ".env"
	if kind == "symfony" {
		name = ".env.local"
	}
	file := filepath.Join(dir, name)
	b, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	vars := []string{"APP_URL=" + endpoint}
	if create {
		s := e.running["mysql"].spec
		db, err := e.sqlConn(s)
		if err != nil {
			return err
		}
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		user, pass := "ds_"+token()[:16], "Ds!7"+token()[:32]
		if _, err = conn.ExecContext(ctx, "CREATE DATABASE "+quote(p.Database)+" CHARACTER SET utf8mb4"); err != nil {
			return err
		}
		if _, err = manageAccount(ctx, conn, DBRequest{Action: "new-user", Schema: p.Database, User: user, Password: pass, Write: true}); err != nil {
			return err
		}
		vars = append(vars, "DB_CONNECTION=mysql", "DB_HOST=127.0.0.1", fmt.Sprintf("DB_PORT=%d", s.Ports[0]), "DB_DATABASE="+p.Database, "DB_USERNAME="+user, "DB_PASSWORD="+pass)
		if kind == "symfony" {
			vars = append(vars, fmt.Sprintf("DATABASE_URL=\"mysql://%s:%s@127.0.0.1:%d/%s\"", user, pass, s.Ports[0], p.Database))
		}
		if kind == "codeigniter" {
			vars = append(vars, "database.default.hostname=127.0.0.1", "database.default.database="+p.Database, "database.default.username="+user, "database.default.password="+pass, fmt.Sprintf("database.default.port=%d", s.Ports[0]))
		}
	}
	return writeFile(file, mergeEnv(string(b), vars))
}

func mergeEnv(old string, vars []string) []byte {
	var out []string
	keys := map[string]bool{}
	for _, v := range vars {
		k, _, _ := strings.Cut(v, "=")
		keys[k] = true
	}
	for _, line := range strings.Split(strings.ReplaceAll(old, "\r\n", "\n"), "\n") {
		key, _, ok := strings.Cut(line, "=")
		if !ok || !keys[strings.TrimSpace(key)] {
			out = append(out, line)
		}
	}
	return []byte(strings.TrimLeft(strings.Join(append(out, vars...), "\n"), "\n") + "\n")
}
