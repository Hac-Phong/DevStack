package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

const tempHeader = "; DevStack upload defaults\n"
const tempEnd = "; End DevStack upload defaults\n"
const managedPHP = "; DevStack generated configuration "

func uploadDefaults(home string) (string, error) {
	dir := filepath.Join(home, "tmp")
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\r\n\"{}") {
		return "", errors.New("Đường dẫn tmp không hợp lệ")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("Không tạo được thư mục tải lên DevStack/tmp: %w", err)
	}
	path := filepath.ToSlash(dir)
	return fmt.Sprintf("upload_tmp_dir=\"%s\"\nsys_temp_dir=\"%s\"\n", path, path), nil
}

// Laravel's development server starts PHP_BINARY again without -c or TEMP.
// Keep the native ini independent of per-project overrides and preserve user edits.
func nativeContent(old []byte, defaults, base string) ([]byte, error) {
	data := string(bytes.TrimPrefix(old, bom))
	if strings.HasPrefix(data, strings.TrimSpace(tempHeader)) {
		// Windows editors can change the line endings. Only replace the
		// original four lines, never discard unknown directives or comments.
		lines := strings.SplitN(data, "\n", 5)
		if len(lines) != 5 || strings.TrimSpace(lines[0]) != strings.TrimSpace(tempHeader) ||
			!strings.HasPrefix(lines[1], "upload_tmp_dir=") || !strings.HasPrefix(lines[2], "sys_temp_dir=") ||
			strings.TrimSpace(lines[3]) != strings.TrimSpace(tempEnd) {
			return nil, errors.New("Khối DevStack upload defaults trong php.ini đã thay đổi. Kiểm tra trước khi cập nhật")
		}
		data = lines[4]
	}
	if strings.HasPrefix(data, managedPHP) {
		line, body, ok := strings.Cut(data, "\n")
		if ok && strings.TrimSuffix(line, "\r") == managedPHP+fingerprint([]byte(strings.ReplaceAll(body, "\r\n", "\n"))) {
			data = ""
		} else if ok {
			data = body // User modified a generated file. Retain those edits from now on.
		}
	}
	if data == "" {
		data = managedPHP + fingerprint([]byte(base)) + "\n" + base
	}
	prefix := ""
	if bytes.HasPrefix(old, bom) {
		prefix = string(bom)
	}
	return []byte(prefix + tempHeader + defaults + tempEnd + data), nil
}

func syncNativeINI(home, dir, defaults, base string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	path := filepath.Join(dir, "php.ini")
	lock := flock.New(filepath.Join(home, "run", "php-ini-"+filepath.Base(dir)+".lock"))
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	st, err := os.Lstat(path)
	missing := os.IsNotExist(err)
	if !missing {
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > 4<<20 {
			return errors.New("Không thay đổi php.ini không phải tệp thường hoặc lớn hơn 4 MiB")
		}
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next, err := nativeContent(old, defaults, base)
	if err != nil || bytes.Equal(old, next) {
		return err
	}
	if !missing && !bytes.HasPrefix(bytes.TrimPrefix(old, bom), []byte(strings.TrimSpace(tempHeader))) {
		backup := filepath.Join(home, "config", "php-"+filepath.Base(dir)+"-before-upload-"+fingerprint(old)[:12]+".ini.bak")
		if !exists(backup) {
			if err = writeFile(backup, old); err != nil {
				return err
			}
		}
		if b, er := os.ReadFile(backup); er != nil || !bytes.Equal(b, old) {
			return errors.New("Không xác minh được bản sao php.ini")
		}
	}
	current, er := os.ReadFile(path)
	if er != nil && !os.IsNotExist(er) || os.IsNotExist(er) != missing || !bytes.Equal(current, old) {
		return errors.New("php.ini vừa thay đổi, hãy thử lại")
	}
	return writeFile(path, next)
}

func preparePHP(home, dir string) (string, error) {
	defaults, err := uploadDefaults(home)
	if err != nil {
		return "", err
	}
	op, err := phpOptions(home, dir)
	if err != nil {
		return "", err
	}
	base, err := buildINI(dir, op)
	if err != nil {
		return "", err
	}
	if err = syncNativeINI(home, dir, defaults, base); err != nil {
		return "", fmt.Errorf("Không thể cập nhật php.ini cho tiến trình PHP con: %w", err)
	}
	return defaults + base, nil
}

func (e *Engine) prepareInstalledPHP() {
	if runtime.GOOS != "windows" {
		return
	}
	dirs, _ := os.ReadDir(e.path("bin", "php"))
	for _, entry := range dirs {
		dir := e.path("bin", "php", entry.Name())
		if entry.IsDir() && verRE.MatchString(entry.Name()) && exists(filepath.Join(dir, "php.exe")) {
			if _, err := preparePHP(e.home, dir); err != nil {
				e.event("php", err.Error())
			}
		}
	}
}

// Exercise the effective PHP configuration. tempnam can silently fall back to
// another directory, so compare the actual parent as well as the write result.
const checkUpload = `$ok = (bool) ini_get("file_uploads");
foreach ([ini_get("upload_tmp_dir") ?: sys_get_temp_dir(),sys_get_temp_dir()] as $dir) {
 if (!is_dir($dir)) { $ok=false; break; }
 $f = @tempnam($dir,"ds-check-");
 if ($f === false) { $ok=false; break; }
 $write = realpath(dirname($f)) === realpath($dir) && @file_put_contents($f,"1") === 1;
 if (!@unlink($f) || !$write) { $ok=false; break; }
}
echo json_encode(["ok"=>$ok,"enabled"=>(bool)ini_get("file_uploads")]);`

func uploadCheck(ctx context.Context, home, dir, ini string) Check {
	row := Check{Kind: "upload", Version: filepath.Base(dir), Status: "error", Code: "upload_tmp"}
	args := []string{}
	mode := "PHP trực tiếp / artisan serve"
	if ini != "" {
		args = append(args, "-c", ini)
		mode = "PHP DevStack"
	}
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timeout, filepath.Join(dir, exeName("php")), append(args, "-d", "display_errors=stderr", "-d", "opcache.enable_cli=0", "-r", checkUpload)...)
	cmd.Dir = home
	cmd.Env = phpEnvironment(home, dir)
	hide(cmd)
	out, err := cmd.Output()
	var result struct{ OK, Enabled bool }
	switch {
	case timeout.Err() != nil:
		row.Detail = mode + " · Hết thời gian kiểm tra thư mục tải lên."
	case err != nil || json.Unmarshal(out, &result) != nil:
		row.Detail = mode + " · Không kiểm tra được cấu hình tải lên. Kiểm tra php.ini."
	case !result.Enabled:
		row.Status = "warning"
		row.Code = "upload_disabled"
		row.Detail = mode + " · file_uploads đang tắt."
	case !result.OK:
		row.Detail = mode + " · Không ghi được tệp tạm. Kiểm tra quyền ghi DevStack/tmp, upload_tmp_dir, sys_temp_dir và open_basedir (UPLOAD_ERR_NO_TMP_DIR)."
	default:
		row.Status = "ok"
		row.Detail = mode + " · Tạo, ghi và xóa tệp tạm thành công."
	}
	return row
}
