package stack

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// Opening a database client does not require a local server. In particular,
// passing a host on startup can trigger an unwanted login with no password.
func launchHeidi(home, schema string) (Grid, error) {
	return runHeidi(home, schema, nil)
}
func runHeidi(home, schema string, args []string) (Grid, error) {
	version, err := preferred(home, "heidi", "")
	if err != nil {
		return Grid{}, errors.New("Không tìm thấy HeidiSQL Portable. Cài HeidiSQL trong Kho gói hoặc chạy ds install heidi@12.23.")
	}
	exe := (&Engine{home: home}).binary(Package{Kind: "heidi", Version: version})
	cmd := exec.Command(exe, args...)
	if len(args) > 0 {
		heidiCommand(cmd, args)
	}
	cmd.Dir = filepath.Dir(exe)
	if err = cmd.Start(); err != nil {
		return Grid{}, fmt.Errorf("Không thể khởi chạy HeidiSQL (%s): %w", exe, err)
	}
	// Wait only through early startup. A running GUI should not block the caller.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
		if err != nil {
			return Grid{}, fmt.Errorf("HeidiSQL thoát ngay sau khi khởi chạy (%s): %w. Hãy mở tệp này trực tiếp để xem thông báo của Windows.", exe, err)
		}
		return Grid{Text: "Tiến trình HeidiSQL đã kết thúc. Kiểm tra cửa sổ HeidiSQL đang mở hoặc chạy trực tiếp " + exe}, nil
	case <-time.After(1200 * time.Millisecond):
	}
	if len(args) > 0 {
		return Grid{Text: "Đã yêu cầu HeidiSQL kết nối. Nếu phiên cũ báo lỗi, cập nhật mật khẩu trong HeidiSQL."}, nil
	}
	msg := "Đã khởi chạy HeidiSQL. Chọn phiên có sẵn hoặc tạo kết nối mới."
	// Hints are optional. Unrelated projects, connection errors and missing
	// settings must never prevent the portable client from starting.
	var cfg Settings
	if readYAML(filepath.Join(home, "config", "settings.yaml"), &cfg) == nil && verRE.MatchString(cfg.MySQL) && cfg.DBPort > 0 && cfg.DBPort <= 65535 {
		msg += fmt.Sprintf("\nMySQL DevStack · 127.0.0.1 · cổng %d · tài khoản root", cfg.DBPort)
		if checkDBName(schema) == nil {
			msg += " · database " + schema
		}
		key := "mysql-" + cfg.MySQL + ".password"
		if _, err := MySQLPasswordPath(home, cfg.MySQL); err == nil {
			msg += "\nTệp mật khẩu: data/" + key
		}
	}
	return Grid{Text: msg}, nil
}

// Only open the active instance's own local credential file, on explicit
// user action. The UI, the command line and the logs never receive its contents.
func MySQLPasswordPath(home, expected string) (string, error) {
	var cfg Settings
	if err := readYAML(filepath.Join(home, "config", "settings.yaml"), &cfg); err != nil {
		return "", err
	}
	if !verRE.MatchString(cfg.MySQL) || cfg.MySQL != expected {
		return "", errors.New("Phiên bản MySQL đã thay đổi. Kiểm tra lại Cài đặt.")
	}
	path := filepath.Join(home, "data", "mysql-"+cfg.MySQL+".password")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("Chưa có tệp mật khẩu cho phiên bản này. Hãy khởi động MySQL của DevStack và kiểm tra thư mục data.")
	}
	return path, nil
}

func heidiArgs(port int, protected bool, r DBRequest) ([]string, error) {
	args := []string{"-h=127.0.0.1", "-P=" + strconv.Itoa(port), "-u=root", "-n=0"}
	if protected {
		if !regexp.MustCompile("^[A-Za-z0-9_]{1,48}$").MatchString(r.Session) {
			return nil, errors.New("Nhập tên phiên HeidiSQL đã lưu, chỉ dùng chữ, số, dấu _")
		}
		args = append([]string{"-d=" + r.Session}, args...)
	}
	if r.Schema != "" {
		if err := checkDBName(r.Schema); err != nil {
			return nil, err
		}
		args = append(args, "-db="+r.Schema)
	}
	return args, nil
}
func autoHeidi(e *Engine, s Service, r DBRequest) (Grid, error) {
	p, err := credential(e.key(s))
	if err != nil {
		return Grid{}, err
	}
	if err = verifyLogin(s, p); err != nil {
		return Grid{}, err
	}
	args, err := heidiArgs(s.Ports[0], p != "", r)
	if err != nil {
		return Grid{}, err
	}
	return runHeidi(e.home, r.Schema, args)
}
