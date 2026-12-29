package stack

import (
	"errors"
	"golang.org/x/sys/windows/registry"
	"path/filepath"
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
	return changeUserPath(home, enable)
}
