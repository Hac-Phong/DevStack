package stack

import (
	"errors"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
)

func integration(home, kind string, enable bool) (string, error) {
	if enable {
		if err := ensureShims(home); err != nil {
			return "", err
		}
	}
	if kind == "menu" {
		base := `Software\Classes\Directory\shell\DevStack.Terminal`
		command := `"` + filepath.Join(home, "ds.exe") + `" here "%1"`
		prev, err := registry.OpenKey(registry.CURRENT_USER, base+`\command`, registry.QUERY_VALUE)
		if err == nil {
			v, _, er := prev.GetStringValue("")
			prev.Close()
			if er != nil || v != command {
				return "", errors.New("Menu đã thuộc ứng dụng khác")
			}
		} else if !errors.Is(err, registry.ErrNotExist) {
			return "", err
		}
		if !enable {
			if err != nil {
				return "Menu chưa bật", nil
			}
			if err = registry.DeleteKey(registry.CURRENT_USER, base+`\command`); err != nil {
				return "", err
			}
			return "Đã gỡ menu", registry.DeleteKey(registry.CURRENT_USER, base)
		}
		key, _, err := registry.CreateKey(registry.CURRENT_USER, base, registry.SET_VALUE|registry.CREATE_SUB_KEY)
		if err != nil {
			return "", err
		}
		defer key.Close()
		if err = key.SetStringValue("", "Open in DevStack Terminal"); err != nil {
			return "", err
		}
		sub, _, err := registry.CreateKey(key, "command", registry.SET_VALUE)
		if err != nil {
			return "", err
		}
		defer sub.Close()
		return "Đã thêm menu thư mục", sub.SetStringValue("", command)
	}
	if strings.Contains(home, ";") {
		return "", errors.New("Đường dẫn không phù hợp với PATH")
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer key.Close()
	old, typ, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return "", err
	}
	dir := filepath.Join(home, "shims")
	flag := filepath.Join(os.Getenv("LOCALAPPDATA"), "DevStack", "path.txt")
	if err = os.MkdirAll(filepath.Dir(flag), 0700); err != nil {
		return "", err
	}
	owner, _ := os.ReadFile(flag)
	if len(owner) > 0 && !strings.EqualFold(string(owner), dir) {
		return "", errors.New("PATH thuộc bản DevStack khác")
	}
	parts := strings.Split(old, ";")
	out := []string{}
	for _, part := range parts {
		if strings.EqualFold(part, dir) {
			if enable {
				return "Đã có trong PATH", nil
			}
			continue
		}
		out = append(out, part)
	}
	if enable {
		if err = writeFile(flag, []byte(dir)); err != nil {
			return "", err
		}
		if old == "" {
			out = nil
		}
		out = append([]string{dir}, out...)
	} else if len(owner) == 0 {
		return "DevStack chưa chỉnh PATH", nil
	}
	v := strings.Join(out, ";")
	if typ == registry.SZ {
		err = key.SetStringValue("Path", v)
	} else {
		err = key.SetExpandStringValue("Path", v)
	}
	if err == nil && !enable {
		_ = os.Remove(flag)
	}
	return "Đã cập nhật User PATH. Đăng xuất rồi đăng nhập để áp dụng ở mọi ứng dụng.", err
}
