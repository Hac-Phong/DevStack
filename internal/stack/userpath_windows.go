package stack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/gofrs/flock"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Kind zero represents a missing value, distinct from a present empty PATH.
type pathValue struct {
	Raw  string
	Kind uint32
}
type pathBackup struct {
	Home            string
	Before, Applied pathValue
}

func readPath(k registry.Key) (pathValue, error) {
	raw, kind, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return pathValue{}, nil
	}
	if err != nil {
		return pathValue{}, err
	}
	if kind != registry.SZ && kind != registry.EXPAND_SZ {
		return pathValue{}, errors.New("Kiểu User PATH không được hỗ trợ")
	}
	return pathValue{raw, kind}, nil
}

func (v pathValue) contains(dir string) bool {
	for _, part := range strings.Split(v.Raw, ";") {
		part = strings.Trim(strings.TrimSpace(part), `"`)
		if v.Kind == registry.EXPAND_SZ && strings.Contains(part, "%") {
			if expanded, err := registry.ExpandString(part); err == nil {
				part = expanded
			}
		}
		if part != "" && strings.EqualFold(filepath.Clean(part), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

func pathDirs(home string) []string { return []string{filepath.Join(home, "shims"), home} }

func withDevStack(v pathValue, home string) pathValue {
	var prefix []string
	for _, dir := range pathDirs(home) {
		if !v.contains(dir) {
			prefix = append(prefix, dir)
		}
	}
	if len(prefix) == 0 {
		return v
	}
	if v.Raw != "" {
		prefix = append(prefix, v.Raw)
	}
	if v.Kind == 0 {
		v.Kind = registry.EXPAND_SZ
	}
	v.Raw = strings.Join(prefix, ";")
	return v
}

func (v pathValue) without(dir string) pathValue {
	parts := strings.Split(v.Raw, ";")
	for i, part := range parts {
		if strings.EqualFold(part, dir) {
			v.Raw = strings.Join(append(parts[:i], parts[i+1:]...), ";")
			break
		}
	}
	return v
}

func (b pathBackup) restore(current pathValue) pathValue {
	if current == b.Applied {
		return b.Before
	}
	// A subsequent edit belongs to the user. Remove only entries added by us.
	for _, dir := range pathDirs(b.Home) {
		if !b.Before.contains(dir) && b.Applied.contains(dir) {
			current = current.without(dir)
		}
	}
	return current
}

func userPathStatus(home string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, err := readPath(k)
	if err != nil {
		return "", err
	}
	var missing []string
	for _, dir := range pathDirs(home) {
		if !v.contains(dir) {
			missing = append(missing, filepath.Base(dir))
		}
	}
	if len(missing) > 0 {
		return "User PATH còn thiếu " + strings.Join(missing, ", ") + ". Bật đồng bộ để dùng CMD trực tiếp.", nil
	}
	if !exists(filepath.Join(home, "ds.exe")) {
		return "Thiếu ds.exe trong thư mục DevStack.", nil
	}
	for _, p := range (&Engine{home: home}).packages() {
		if !p.Installed {
			continue
		}
		for name, kind := range tools {
			if p.Kind == kind && !exists(filepath.Join(home, "shims", exeName(name))) {
				return "Thiếu " + name + ".exe trong shims. Bật lại đồng bộ để sửa.", nil
			}
		}
	}
	return "User PATH đã có DevStack và shims. Mở CMD mới để dùng ds và các công cụ đã cài.", nil
}

func changeUserPath(home string, enable bool) (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" || !filepath.IsAbs(home) || strings.ContainsAny(home, ";\r\n\"") {
		return "", errors.New("Đường dẫn không phù hợp với PATH")
	}
	root := filepath.Join(local, "DevStack")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	msg, err := applyUserPath(k, root, home, enable)
	if err != nil {
		return "", err
	}

	// HWND_BROADCAST, WM_SETTINGCHANGE, SMTO_ABORTIFHUNG.
	notify := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	name, _ := windows.UTF16PtrFromString("Environment")
	ok, _, _ := notify.Call(0xffff, 0x001a, 0, uintptr(unsafe.Pointer(name)), 2, 1000, 0)
	if ok == 0 {
		msg += " Nếu chưa nhận PATH mới, đăng xuất và đăng nhập lại."
	}
	return msg, nil
}

func applyUserPath(k registry.Key, root, home string, enable bool) (string, error) {
	save := filepath.Join(root, "path.json")
	legacy := filepath.Join(root, "path.txt")
	lock := flock.New(save + ".lock")
	if err := lock.Lock(); err != nil {
		return "", err
	}
	defer lock.Unlock()
	current, err := readPath(k)
	if err != nil {
		return "", err
	}
	state := pathBackup{Home: home, Before: current, Applied: current}
	b, err := os.ReadFile(save)
	hasBackup := err == nil
	if hasBackup {
		if json.Unmarshal(b, &state) != nil || !strings.EqualFold(state.Home, home) || state.Applied != withDevStack(state.Before, state.Home) {
			return "", errors.New("Bản sao User PATH không hợp lệ hoặc thuộc bản DevStack khác")
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	old, err := os.ReadFile(legacy)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if len(old) > 0 {
		if !strings.EqualFold(string(old), filepath.Join(home, "shims")) {
			return "", errors.New("PATH thuộc bản DevStack khác")
		}
		if !hasBackup {
			state.Before = current.without(string(old))
		}
	}
	next := state.restore(current)
	if enable {
		next = withDevStack(current, home)
		if next != current {
			// Rebase a repair on any unrelated edits since the last activation.
			state.Before = state.restore(current)
			state.Applied = withDevStack(state.Before, home)
			next = state.Applied
			data, err := json.Marshal(state)
			if err != nil {
				return "", err
			}
			if err = writeFile(save, data); err != nil {
				return "", err
			}
		}
	} else if !hasBackup && len(old) == 0 {
		return "DevStack chưa chỉnh User PATH.", nil
	}
	if current != next {
		latest, err := readPath(k)
		if err != nil {
			return "", err
		}
		if latest != current {
			return "", errors.New("User PATH vừa thay đổi, hãy thử lại")
		}
		switch next.Kind {
		case 0:
			err = k.DeleteValue("Path")
		case registry.SZ:
			err = k.SetStringValue("Path", next.Raw)
		case registry.EXPAND_SZ:
			err = k.SetExpandStringValue("Path", next.Raw)
		default:
			return "", fmt.Errorf("Kiểu PATH không hợp lệ: %d", next.Kind)
		}
		if err != nil {
			return "", err
		}
	}
	if len(old) > 0 && (!enable || next != current || hasBackup) {
		if err = os.Remove(legacy); err != nil {
			return "", err
		}
	}
	if !enable {
		if hasBackup {
			if err = os.Remove(save); err != nil {
				return "", err
			}
		}
		return "Đã khôi phục User PATH. Mở lại CMD để áp dụng.", nil
	}
	return "Đã đồng bộ User PATH. Mở CMD mới hoặc khởi động lại ứng dụng đang mở.", nil
}
