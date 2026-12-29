//go:build windows

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gofrs/flock"
	"golang.org/x/mod/semver"
	"golang.org/x/sys/windows"
)

const workerName = "DevStack-updater.exe"

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func Prepare(home, channel, tag, digest string) (string, error) {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Clean(home), filepath.Dir(exe)) {
		return "", errors.New("Cần mở DevStack.exe trong chính thư mục cài đặt để cập nhật")
	}
	dir, err := download(home, channel, tag, digest)
	if err != nil {
		return "", err
	}
	if _, err = readPackage(dir, digest); err != nil {
		return "", err
	}
	src, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer src.Close()
	return dir, copyNew(filepath.Join(dir, workerName), src)
}

// The running GUI cannot replace its own executable on Windows.
func StartWorker(dir, tag, digest string) error {
	cmd := exec.Command(filepath.Join(dir, workerName), strconv.Itoa(os.Getpid()), tag, digest)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func waitForExit(pid int) error {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	status, err := windows.WaitForSingleObject(h, 60000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return errors.New("DevStack chưa thoát")
	}
	return nil
}

func verifyCLI(home, tag string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(home, "ds.exe"), "version")
	cmd.Dir = home
	hide(cmd)
	b, err := cmd.Output()
	if err != nil || "v"+strings.TrimSpace(string(b)) != strings.SplitN(tag, "-", 2)[0] {
		return errors.New("ds.exe không trả về đúng phiên bản")
	}
	return nil
}

func restart(home, dir, tag string) error {
	cmd := exec.Command(filepath.Join(home, "DevStack.exe"), "--after-update", filepath.Base(dir))
	cmd.Dir = home
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	until := time.NewTimer(60 * time.Second)
	defer until.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			return errors.New("Ứng dụng mới thoát trước khi giao diện sẵn sàng")
		case <-tick.C:
			if b, err := os.ReadFile(filepath.Join(dir, "ready")); err == nil && string(b) == tag {
				return nil
			}
		case <-until.C:
			_ = cmd.Process.Kill()
			<-exited
			return errors.New("Không nhận được xác nhận từ giao diện mới")
		}
	}
}

func install(home, dir, tag, digest string) error {
	if err := unpack(dir, digest); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(home, "run", "engine.lock"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 200*time.Millisecond)
	if err != nil || !ok {
		return errors.New("Bộ quản lý cũ vẫn đang chạy")
	}
	defer lock.Unlock()
	return replace(home, dir, func() error {
		if err := verifyCLI(home, tag); err != nil {
			return err
		}
		return restart(home, dir, tag)
	})
}

func RunWorker() bool {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), workerName) {
		return false
	}
	dir := filepath.Dir(exe)
	base := filepath.Dir(dir)
	home := filepath.Dir(base)
	if len(os.Args) != 4 || filepath.Base(base) != "updates" || !strings.HasPrefix(filepath.Base(dir), Current+"-") {
		return true
	}
	pid, err := strconv.Atoi(os.Args[1])
	tag, digest := os.Args[2], os.Args[3]
	if err != nil || pid <= 0 || !semver.IsValid(tag) || semver.Compare(tag, Current) <= 0 {
		return true
	}
	if err = waitForExit(pid); err != nil {
		os.WriteFile(filepath.Join(dir, "error.txt"), []byte(err.Error()), 0600)
		return true
	}
	if err = install(home, dir, tag, digest); err != nil {
		msg := fmt.Sprintf("Cập nhật %s thất bại. %v\nThư mục kiểm tra: %s", tag, err, dir)
		os.WriteFile(filepath.Join(dir, "error.txt"), []byte(msg), 0600)
		cmd := exec.Command(filepath.Join(home, "DevStack.exe"), "--update-error", filepath.Base(dir))
		cmd.Dir = home
		_ = cmd.Start()
	} else {
		os.WriteFile(filepath.Join(dir, "committed"), []byte(tag), 0600)
		os.Remove(filepath.Join(dir, "release.zip"))
	}
	return true
}

// Signal only after the new webview has mounted. The helper holds the engine
// lock until this handshake completes, so a failed GUI cannot start services.
func Acknowledge(home string) (string, error) {
	if len(os.Args) != 3 || !filepath.IsLocal(os.Args[2]) || filepath.Base(os.Args[2]) != os.Args[2] || !strings.HasPrefix(os.Args[2], "v") {
		return "", nil
	}
	dir := filepath.Join(home, "updates", os.Args[2])
	switch os.Args[1] {
	case "--after-update":
		if err := os.WriteFile(filepath.Join(dir, "ready"), []byte(Current), 0600); err != nil {
			return "", err
		}
		for i := 0; i < 100; i++ {
			if b, err := os.ReadFile(filepath.Join(dir, "committed")); err == nil && string(b) == Current {
				return "Đã cập nhật " + Current + ". Bản sao lưu: " + filepath.Join(dir, "backup"), nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return "", errors.New("Chưa xác nhận được kết quả cập nhật. Kiểm tra thư mục " + dir)
	case "--update-error":
		b, err := os.ReadFile(filepath.Join(dir, "error.txt"))
		return string(b), err
	}
	return "", nil
}
