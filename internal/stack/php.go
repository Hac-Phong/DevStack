package stack

import (
	"context"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

type PHPOptions struct {
	Memory, Upload, Post, Zone string
	Seconds                    int
	Show, Cache                bool
	Extensions, Available      []string
}

var extensionNames = []string{"curl", "mbstring", "openssl", "mysqli", "pdo_mysql", "fileinfo", "intl", "gd", "zip", "pdo_pgsql", "pgsql", "pdo_sqlite", "sqlite3", "sodium", "redis", "imagick", "xdebug"}

func phpOptions(home, dir string) (PHPOptions, error) {
	o := PHPOptions{Memory: "256M", Upload: "16M", Post: "32M", Zone: "Asia/Ho_Chi_Minh", Seconds: 30, Show: true}
	for _, x := range extensionNames[:9] {
		if exists(filepath.Join(dir, "ext", "php_"+x+".dll")) {
			o.Extensions = append(o.Extensions, x)
		}
	}
	path := filepath.Join(home, "config", "ini-"+filepath.Base(dir)+".yaml")
	if exists(path) {
		if err := readYAML(path, &o); err != nil {
			return o, err
		}
	}
	o.Available = nil
	for _, x := range append(slices.Clone(extensionNames), "opcache") {
		if exists(filepath.Join(dir, "ext", "php_"+x+".dll")) {
			o.Available = append(o.Available, x)
		}
	}
	return o, nil
}
func buildINI(dir string, o PHPOptions) (string, error) {
	size := regexp.MustCompile("^[1-9][0-9]{0,5}[KMG]$")
	if !size.MatchString(o.Memory) || !size.MatchString(o.Upload) || !size.MatchString(o.Post) || o.Seconds < 0 || o.Seconds > 86400 || !regexp.MustCompile("^[a-zA-Z0-9_+-]+(/[a-zA-Z0-9_+-]+)*$").MatchString(o.Zone) {
		return "", errors.New("Dung lượng cần dạng 256M hoặc 1G, thời gian 0–86400 và múi giờ hợp lệ")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "date.timezone=%s\ndisplay_errors=%t\nlog_errors=On\nmemory_limit=%s\nupload_max_filesize=%s\npost_max_size=%s\nmax_execution_time=%d\nextension_dir=\"%s/ext\"\nopcache.enable=%t\n", o.Zone, o.Show, o.Memory, o.Upload, o.Post, o.Seconds, filepath.ToSlash(dir), o.Cache)
	if o.Cache && exists(filepath.Join(dir, "ext", "php_opcache.dll")) {
		b.WriteString("zend_extension=opcache\n")
	}
	for i, x := range o.Extensions {
		if !slices.Contains(extensionNames, x) || slices.Contains(o.Extensions[:i], x) || !exists(filepath.Join(dir, "ext", "php_"+x+".dll")) {
			return "", fmt.Errorf("Thiếu hoặc trùng extension %s", x)
		}
		if x == "xdebug" {
			b.WriteString("zend_extension=php_xdebug.dll\n")
		} else {
			fmt.Fprintf(&b, "extension=%s\n", x)
		}
	}
	return b.String(), nil
}
func (e *Engine) phpSettings(version, raw string) (string, error) {
	if !verRE.MatchString(version) {
		return "", errors.New("Chọn phiên bản PHP")
	}
	dir := e.path("bin", "php", version)
	op, err := phpOptions(e.home, dir)
	if err != nil && raw != "reset" {
		return "", err
	}
	if raw == "" {
		b, err := json.Marshal(op)
		return string(b), err
	}
	if !exists(filepath.Join(dir, exeName("php"))) {
		return "", errors.New("Hãy cài PHP trước")
	}
	path := e.path("config", "ini-"+version+".yaml")
	if raw == "reset" {
		if exists(path) {
			if err = os.Remove(path); err != nil {
				return "", err
			}
		}
		_, err = preparePHP(e.home, dir)
		return "Đã khôi phục mặc định. Khởi động lại PHP để áp dụng.", err
	}
	if err = json.Unmarshal([]byte(raw), &op); err != nil {
		return "", err
	}
	op.Available = nil
	ini, err := buildINI(dir, op)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		tmp := e.path("run", "probe-"+version+".ini")
		if err = writeFile(tmp, []byte(ini)); err != nil {
			return "", err
		}
		defer os.Remove(tmp)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(dir, "php.exe"), "-c", tmp, "-m")
		hide(cmd)
		cmd.Dir = dir
		out, er := cmd.CombinedOutput()
		if er != nil || strings.Contains(strings.ToLower(string(out)), "warning:") || !strings.Contains(string(out), "[PHP Modules]") {
			return "", fmt.Errorf("PHP từ chối cấu hình · %.700s", out)
		}
	}
	if err = writeYAML(path, op); err != nil {
		return "", err
	}
	_, err = preparePHP(e.home, dir)
	return "Đã kiểm tra và lưu cấu hình. Khởi động lại các dịch vụ PHP để áp dụng.", err
}
func AddDLL(home, version, name, path string) error {
	if !verRE.MatchString(version) || !slices.Contains([]string{"xdebug", "redis", "imagick"}, name) || !strings.EqualFold(filepath.Ext(path), ".dll") {
		return errors.New("DLL không hợp lệ")
	}
	dest := filepath.Join(home, "bin", "php", version, "ext", "php_"+name+".dll")
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("DLL đã tồn tại, không ghi đè")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	mod, err := pe.NewFile(f)
	if err != nil || mod.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || mod.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		return errors.New("Cần chọn thư viện DLL Windows x64")
	}
	defer mod.Close()
	b, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil || len(b) < 128 || len(b) >= 64<<20 || string(b[:2]) != "MZ" {
		return errors.New("DLL không hợp lệ hoặc quá lớn")
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, werr := out.Write(b)
	err = errors.Join(werr, out.Close())
	if err != nil {
		os.Remove(dest)
	}
	return err
}
