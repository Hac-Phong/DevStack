package stack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (e *Engine) dataDir(s Service) string { return e.path("data", s.Kind+"-"+s.Version) }
func (e *Engine) dbTool(s Service, name string) string {
	if name == "mongosh" {
		return e.path("bin", "mongosh", "2.5.8", "bin", exeName(name))
	}
	if name == "mongodump" || name == "mongorestore" {
		return e.path("bin", "mongotools", "100.13.0", "bin", exeName(name))
	}
	return filepath.Join(filepath.Dir(e.binary(Package{Kind: s.Kind, Version: s.Version})), exeName(name))
}
func (e *Engine) databaseArgs(s Service, exe string) ([]string, error) {
	dir := e.dataDir(s)
	key := dir + ".password"
	port := strconv.Itoa(s.Ports[0])
	if s.Kind == "mongodb" && !exists(e.dbTool(s, "mongosh")) {
		return nil, errors.New("Cần cài mongosh@2.5.8")
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if exists(key) {
			return nil, errors.New("Còn tệp mật khẩu nhưng mất thư mục dữ liệu. Kiểm tra bản sao lưu")
		}
		pass := "Ds7" + token()
		stage, err := os.MkdirTemp(e.path("data"), ".new-"+s.Kind+"-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(stage)
		if err = writeFile(key, []byte(pass)); err != nil {
			return nil, err
		}
		commit := false
		defer func() {
			if !commit {
				os.Remove(key)
				os.Remove(dir + ".init")
			}
		}()
		var cmd *exec.Cmd
		switch s.Kind {
		case "postgres":
			cmd = exec.Command(e.dbTool(s, "initdb"), "-D", stage, "-U", "postgres", "--encoding=UTF8", "--locale=C", "--auth=scram-sha-256", "--pwfile="+key)
		case "mariadb":
			cmd = exec.Command(e.dbTool(s, "mariadb-install-db"), "--datadir="+stage, "--port="+port)
			if err = writeFile(dir+".init", []byte("ALTER USER 'root'@'localhost' IDENTIFIED BY '"+pass+"';\n")); err != nil {
				return nil, err
			}
		case "mongodb":
			if err = writeFile(dir+".init", nil); err != nil {
				return nil, err
			}
		}
		if cmd != nil {
			cmd.Dir = filepath.Dir(exe)
			hide(cmd)
			if out, er := cmd.CombinedOutput(); er != nil {
				return nil, fmt.Errorf("Khởi tạo %s: %w · %.900s", s.ID, er, strings.ReplaceAll(string(out), pass, "***"))
			}
		}
		if err = os.Rename(stage, dir); err != nil {
			return nil, err
		}
		commit = true
	}
	pass, err := credential(key)
	if err != nil || pass == "" {
		return nil, errors.New("Thiếu mật khẩu của " + s.Kind)
	}
	switch s.Kind {
	case "mariadb":
		exchange := e.path("data", "mariadb-files-"+s.Version)
		if err = os.MkdirAll(exchange, 0700); err != nil {
			return nil, err
		}
		args := []string{"--no-defaults", "--console", "--basedir=" + filepath.Dir(filepath.Dir(exe)), "--datadir=" + dir, "--bind-address=127.0.0.1", "--port=" + port, "--local-infile=0", "--secure-file-priv=" + exchange}
		if exists(dir + ".init") {
			args = append(args, "--init-file="+dir+".init")
		}
		return args, nil
	case "postgres":
		return []string{"-D", dir, "-h", "127.0.0.1", "-p", port, "-k", ""}, nil
	case "mongodb":
		return []string{"--dbpath", dir, "--bind_ip", "127.0.0.1", "--port", port, "--auth"}, nil
	case "redis":
		b := "bind 127.0.0.1\nport " + port + "\nprotected-mode yes\nrequirepass " + pass + "\ndir ./\ndbfilename dump.rdb\n"
		if err = writeFile(filepath.Join(dir, "devstack.conf"), []byte(b)); err != nil {
			return nil, err
		}
		return []string{"devstack.conf"}, nil
	}
	return nil, errors.New("Chưa chọn máy chủ")
}

func (e *Engine) dbReady(s Service) error {
	init := e.dataDir(s) + ".init"
	if s.Kind == "mongodb" && exists(init) {
		if _, err := e.client(s, "ping", "", ""); err != nil {
			if _, err = e.client(s, "init", "", ""); err != nil {
				return err
			}
		}
	}
	var err error
	for i := 0; i < 6; i++ {
		if _, err = e.client(s, "ping", "", ""); err == nil {
			if exists(init) {
				return os.Remove(init)
			}
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}
func (e *Engine) stopDatabase(s Service) error {
	_, err := e.client(s, "shutdown", "", "")
	if err != nil && !ready(s.Ports[0]) {
		return nil
	}
	return err
}
func (e *Engine) client(s Service, op, name, file string) (string, error) {
	pass, err := credential(e.dataDir(s) + ".password")
	if err != nil || pass == "" {
		return "", errors.New("Thiếu thông tin kết nối")
	}
	if name != "" && !dbName.MatchString(name) {
		return "", errors.New("Tên database chỉ gồm chữ, số và dấu _")
	}
	port := strconv.Itoa(s.Ports[0])
	host := "127.0.0.1"
	timeout := 15 * time.Second
	if op == "backup" || op == "restore" {
		timeout = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var tool string
	var args, env []string
	var input io.Reader
	var output *os.File
	if op == "backup" {
		output, err = os.CreateTemp(filepath.Dir(file), ".ds-bak-")
		if err != nil {
			return "", err
		}
		defer os.Remove(output.Name())
		defer output.Close()
	}
	if op == "restore" {
		f, er := os.Open(file)
		if er != nil {
			return "", er
		}
		defer f.Close()
		input = f
	}
	switch s.Kind {
	case "mariadb":
		tmp, er := os.CreateTemp(e.path("run"), ".maria-*.cnf")
		if er != nil {
			return "", er
		}
		defer os.Remove(tmp.Name())
		_, er = fmt.Fprintf(tmp, "[client]\nprotocol=TCP\nhost=127.0.0.1\nuser=root\nport=%s\npassword=%s\n", port, pass)
		tmp.Close()
		if er != nil {
			return "", er
		}
		tool = "mariadb"
		args = []string{"--defaults-file=" + tmp.Name()}
		switch op {
		case "ping":
			args = append(args, "-N", "-e", "SELECT VERSION()")
		case "list":
			args = append(args, "-N", "-e", "SHOW DATABASES")
		case "create":
			args = append(args, "-e", "CREATE DATABASE "+quote(name)+" CHARACTER SET utf8mb4")
		case "shutdown":
			tool = "mariadb-admin"
			args = append(args, "shutdown")
		case "backup":
			tool = "mariadb-dump"
			args = append(args, "--single-transaction", "--routines", "--events", name)
		case "restore":
			args = append(args, "--binary-mode", "--local-infile=0", name)
		default:
			return "", errors.New("Thao tác không hợp lệ")
		}
	case "postgres":
		tool = "psql"
		env = []string{"PGPASSWORD=" + pass, "PGCONNECT_TIMEOUT=4"}
		args = []string{"-h", host, "-p", port, "-U", "postgres", "-w"}
		switch op {
		case "shutdown":
			tool = "pg_ctl"
			args = []string{"-D", e.dataDir(s), "stop", "-m", "fast", "-w", "-t", "12"}
		case "ping":
			args = append(args, "-XAt", "-c", "SELECT version()")
		case "list":
			args = append(args, "-XAt", "-c", "SELECT datname FROM pg_database WHERE NOT datistemplate")
		case "create":
			args = append(args, "-X", "-c", `CREATE DATABASE "`+name+`"`)
		case "backup":
			tool = "pg_dump"
			args = append(args, "-Fc", name)
		case "restore":
			tool = "pg_restore"
			args = append(args, "--exit-on-error", "-d", name)
		default:
			return "", errors.New("Thao tác không hợp lệ")
		}
	case "redis":
		tool = "redis-cli"
		args = []string{"-h", host, "-p", port, "--raw"}
		env = []string{"REDISCLI_AUTH=" + pass}
		switch op {
		case "ping":
			args = append(args, "PING")
		case "list":
			args = append(args, "INFO", "keyspace")
		case "shutdown":
			args = append(args, "SHUTDOWN", "SAVE")
		case "backup":
			if err = output.Close(); err != nil {
				return "", err
			}
			args = append(args, "--rdb", filepath.Base(output.Name()))
		default:
			return "", errors.New("Redis dùng database đánh số. Dùng snapshot RDB để sao lưu")
		}
	case "mongodb":
		tool = "mongosh"
		env = []string{"DS_MONGO_PASS=" + pass}
		js := `const a=db.getSiblingDB("admin"); if(!a.auth("devstack",process.env.DS_MONGO_PASS)) quit(2); `
		switch op {
		case "init":
			js = `db.getSiblingDB("admin").createUser({user:"devstack",pwd:process.env.DS_MONGO_PASS,roles:["root"]})`
		case "ping":
			js += `print(a.serverStatus().version)`
		case "list":
			js += `print(a.runCommand({listDatabases:1}).databases.map(x=>x.name).join("\n"))`
		case "create":
			js += `db.getSiblingDB("` + name + `").createCollection("items")`
		case "shutdown":
			js += `a.shutdownServer()`
		case "backup", "restore":
			tmp, er := os.CreateTemp(e.path("run"), ".mongo-*.yaml")
			if er != nil {
				return "", er
			}
			defer os.Remove(tmp.Name())
			_, er = fmt.Fprintf(tmp, "password: '%s'\n", pass)
			tmp.Close()
			if er != nil {
				return "", er
			}
			args = []string{"--config=" + tmp.Name(), "--host=" + host, "--port=" + port, "--username=devstack", "--authenticationDatabase=admin", "--archive"}
			if op == "backup" {
				tool = "mongodump"
				args = append(args, "--db="+name)
			} else {
				tool = "mongorestore"
				args = append(args, "--nsInclude="+name+".*", "--stopOnError")
			}
		default:
			return "", errors.New("Thao tác không hợp lệ")
		}
		if tool == "mongosh" {
			args = []string{"--quiet", "--norc", "--host", host, "--port", port, "--eval", js}
		}
	default:
		return "", errors.New("Loại database không hợp lệ")
	}
	cmd := exec.CommandContext(ctx, e.dbTool(s, tool), args...)
	hide(cmd)
	cmd.Env = append(os.Environ(), env...)
	cmd.Dir = e.dataDir(s)
	cmd.Stdin = input
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if output != nil {
		if s.Kind == "redis" {
			cmd.Dir = filepath.Dir(file)
		} else {
			cmd.Stdout = output
		}
	}
	if err = cmd.Run(); err != nil {
		msg := strings.ReplaceAll(stderr.String()+stdout.String(), pass, "***")
		return "", fmt.Errorf("%s · %w · %.800s", tool, err, msg)
	}
	if output != nil {
		if s.Kind != "redis" {
			if err = output.Close(); err != nil {
				return "", err
			}
		}
		if info, er := os.Stat(output.Name()); er != nil || info.Size() == 0 {
			return "", errors.New("Bản sao rỗng")
		}
		return "Đã sao lưu", os.Rename(output.Name(), file)
	}
	result := strings.TrimSpace(strings.ReplaceAll(stdout.String(), pass, "***"))
	if s.Kind == "redis" && op == "ping" && result != "PONG" {
		return "", errors.New("Redis chưa xác thực")
	}
	if result == "" {
		result = "Hoàn tất"
	}
	return result, nil
}
func ExtraService(home, kind string) (Service, error) {
	if extra(kind) {
		state := Call(home, "status")
		for _, s := range state.Services {
			if s.Kind == kind && s.PID != 0 && s.State == "running" {
				return s, nil
			}
		}
	}
	return Service{}, errors.New("Hãy khởi động dịch vụ trước")
}
func ExtraAction(home, kind, op, name, file string) (string, error) {
	s, err := ExtraService(home, kind)
	if err != nil {
		return "", err
	}
	if op == "backup" || op == "restore" || op == "create" {
		if kind != "redis" {
			if err = checkDBName(name); err != nil {
				return "", err
			}
			if name == "admin" || name == "config" || name == "local" || name == "postgres" {
				return "", errors.New("Hãy chọn database ứng dụng")
			}
		}
	} else if op != "list" && op != "ping" && op != "env" {
		return "", errors.New("Thao tác không hợp lệ")
	}
	e := &Engine{home: home}
	if op == "env" {
		if name != "" && !dbName.MatchString(name) {
			return "", errors.New("Tên database không hợp lệ")
		}
		pass, err := credential(e.dataDir(s) + ".password")
		if err != nil {
			return "", err
		}
		port := s.Ports[0]
		switch kind {
		case "redis":
			return fmt.Sprintf("REDIS_HOST=127.0.0.1\nREDIS_PORT=%d\nREDIS_PASSWORD=%s", port, pass), nil
		case "mongodb":
			return fmt.Sprintf("MONGODB_URI=mongodb://devstack:%s@127.0.0.1:%d/%s?authSource=admin", pass, port, name), nil
		default:
			driver, user := "mysql", "root"
			if kind == "postgres" {
				driver, user = "pgsql", "postgres"
			}
			return fmt.Sprintf("DB_CONNECTION=%s\nDB_HOST=127.0.0.1\nDB_PORT=%d\nDB_DATABASE=%s\nDB_USERNAME=%s\nDB_PASSWORD=%s", driver, port, name, user, pass), nil
		}
	}
	return e.client(s, op, name, file)
}
