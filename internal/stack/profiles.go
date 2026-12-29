package stack

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/gofrs/flock"
	"github.com/tailscale/hujson"
)

const terminalName = "DevStack Terminal"
const terminalGUID = "{7367e368-767b-4cd9-8a6a-9e598ce88517}"
const vsPath = "/terminal.integrated.profiles.windows"
const vsDefault = "/terminal.integrated.defaultProfile.windows"

type backup struct {
	File, Home, Applied string
	Before              []byte
	Created             bool
}

func fingerprint(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

var bom = []byte{239, 187, 191}

func parseSettings(raw []byte) (hujson.Value, error) {
	b := bytes.TrimPrefix(raw, bom)
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	v, err := hujson.Parse(b)
	if err != nil {
		return v, err
	}
	if v.Value.Kind() != '{' {
		return v, errors.New("Cấu hình cần là JSON object")
	}
	return v, nil
}
func valueAt(v *hujson.Value, path string) any {
	x := v.Find(path)
	if x == nil {
		return nil
	}
	u := x.Clone()
	u.Standardize()
	var a any
	_ = json.Unmarshal(u.Pack(), &a)
	return a
}
func patch(v *hujson.Value, op, path string, what any) error {
	b, err := json.Marshal([]map[string]any{{"op": op, "path": path, "value": what}})
	if err != nil {
		return err
	}
	return v.Patch(b)
}
func set(v *hujson.Value, path string, a any) error {
	return patch(v, "add", path, a)
}
func remove(v *hujson.Value, path string) error {
	if v.Find(path) == nil {
		return nil
	}
	return patch(v, "remove", path, nil)
}
func profile(home, target string) map[string]any {
	if target == "windows" {
		return map[string]any{"name": terminalName, "guid": terminalGUID, "commandline": `"` + filepath.Join(home, "ds.exe") + `" shell`, "hidden": false, "startingDirectory": nil}
	}
	return map[string]any{"path": shellPath(), "args": []any{"-NoLogo"}, "overrideName": true, "env": map[string]any{"DEVSTACK_HOME": home, "PATH": filepath.Join(home, "shims") + ";" + home + ";" + string('$') + "{env:PATH}"}}
}

// Only the installation path is case-insensitive. Keep protecting user changes
// to profile fields, shell arguments and environment variables.
func matchesProfile(current any, home, target string) bool {
	m, ok := current.(map[string]any)
	if !ok {
		return false
	}
	var installed string
	if target == "windows" {
		line, _ := m["commandline"].(string)
		_, exe, _ := strings.Cut(line, `"`)
		exe, _, _ = strings.Cut(exe, `"`)
		installed = filepath.Dir(exe)
	} else {
		env, _ := m["env"].(map[string]any)
		installed, _ = env["DEVSTACK_HOME"].(string)
	}
	return strings.EqualFold(installed, home) && reflect.DeepEqual(current, profile(installed, target))
}
func findWT(v *hujson.Value) string {
	list, _ := valueAt(v, "/profiles/list").([]any)
	for i, entry := range list {
		m, _ := entry.(map[string]any)
		if m["guid"] == terminalGUID || m["name"] == terminalName {
			return fmt.Sprintf("/profiles/list/%d", i)
		}
	}
	return ""
}
func updateProfile(home, target string, b, original []byte, restore bool) ([]byte, error) {
	v, err := parseSettings(b)
	if err != nil {
		return nil, err
	}
	old, err := parseSettings(original)
	if err != nil {
		return nil, err
	}
	profilePath, def, selected := vsPath+"/"+terminalName, vsDefault, terminalName
	wt := target == "windows"
	if wt {
		profilePath = findWT(&v)
		def = "/defaultProfile"
		selected = terminalGUID
	}
	expected := profile(home, target)
	current := func() any {
		if profilePath == "" {
			return nil
		}
		return valueAt(&v, profilePath)
	}()
	if current != nil && !matchesProfile(current, home, target) {
		return nil, errors.New("Profile DevStack đã được sửa hoặc thuộc bản cài khác. Giữ nguyên cấu hình.")
	}
	if restore {
		if err = removeIfSet(&v, profilePath); err != nil {
			return nil, err
		}
		for _, k := range []string{def, "/firstWindowPreference"} {
			if k != def && !wt {
				continue
			}
			want := selected
			if k != def {
				want = "defaultProfile"
			}
			if valueAt(&v, k) != want {
				continue
			}
			if old.Find(k) == nil {
				err = remove(&v, k)
			} else {
				err = set(&v, k, valueAt(&old, k))
			}
			if err != nil {
				return nil, err
			}
		}
		paths := []string{vsPath}
		if wt {
			paths = []string{"/profiles/list", "/profiles"}
		}
		for _, k := range paths {
			if old.Find(k) == nil && v.Find(k) != nil {
				item := valueAt(&v, k)
				if reflect.DeepEqual(item, []any{}) || reflect.DeepEqual(item, map[string]any{}) {
					if err = remove(&v, k); err != nil {
						return nil, err
					}
				}
			}
		}
	} else {
		if wt {
			if v.Find("/profiles") == nil {
				if err = set(&v, "/profiles", map[string]any{}); err != nil {
					return nil, err
				}
			}
			if v.Find("/profiles/list") == nil {
				if err = set(&v, "/profiles/list", []any{}); err != nil {
					return nil, err
				}
			}
			if v.Find("/profiles/list").Value.Kind() != '[' {
				return nil, errors.New("profiles.list phải là mảng")
			}
			if profilePath == "" {
				profilePath = "/profiles/list/-"
			}
			if err = set(&v, "/firstWindowPreference", "defaultProfile"); err != nil {
				return nil, err
			}
		} else if v.Find(vsPath) == nil {
			if err = set(&v, vsPath, map[string]any{}); err != nil {
				return nil, err
			}
		}
		if current == nil {
			if err = set(&v, profilePath, expected); err != nil {
				return nil, err
			}
		}
		if err = set(&v, def, selected); err != nil {
			return nil, err
		}
	}
	v.Format()
	result := v.Pack()
	if bytes.HasPrefix(b, bom) {
		result = append(bytes.Clone(bom), result...)
	}
	return result, nil
}
func removeIfSet(v *hujson.Value, path string) error {
	if path == "" {
		return nil
	}
	return remove(v, path)
}
func paths(target string) (string, string, error) {
	local := os.Getenv("LOCALAPPDATA")
	roam := os.Getenv("APPDATA")
	if local == "" || roam == "" {
		return "", "", errors.New("Thiếu thư mục tài khoản Windows")
	}
	save := filepath.Join(local, "DevStack", "profiles", target+".json")
	if target == "vscode" {
		return filepath.Join(roam, "Code", "User", "settings.json"), save, nil
	}
	if target != "windows" {
		return "", "", errors.New("Chọn windows hoặc vscode")
	}
	store := filepath.Join(local, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json")
	plain := filepath.Join(local, "Microsoft", "Windows Terminal", "settings.json")
	if !exists(store) && exists(plain) {
		return plain, save, nil
	}
	return store, save, nil
}
func configureProfile(home, target, op string) (string, error) {
	file, save, err := paths(target)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(save), 0700); err != nil {
		return "", err
	}
	lock := flock.New(save + ".lock")
	if err = lock.Lock(); err != nil {
		return "", err
	}
	defer lock.Unlock()
	var state backup
	hasBackup := exists(save)
	if hasBackup {
		raw, er := os.ReadFile(save)
		if er != nil {
			return "", er
		}
		if json.Unmarshal(raw, &state) != nil || !strings.EqualFold(state.Home, home) || !strings.EqualFold(state.File, file) {
			return "", errors.New("Bản sao lưu thuộc một bản DevStack khác. Hãy khôi phục từ bản đó trước.")
		}
	}
	b, err := os.ReadFile(file)
	missing := os.IsNotExist(err)
	if err != nil && !missing {
		return "", err
	}
	if op == "status" {
		v, er := parseSettings(b)
		if er != nil {
			return "", er
		}
		key, sel, path := vsDefault, terminalName, vsPath+"/"+terminalName
		if target == "windows" {
			key = "/defaultProfile"
			sel = terminalGUID
			path = findWT(&v)
		}
		if path != "" && valueAt(&v, key) == sel && matchesProfile(valueAt(&v, path), home, target) {
			return "Mặc định", nil
		}
		if hasBackup {
			return "Đã thay đổi", nil
		}
		return "Chưa đặt", nil
	}
	restore := op == "restore"
	if !restore && op != "default" {
		return "", errors.New("terminal default|restore|status")
	}
	if restore && !hasBackup {
		return "Không có thay đổi", nil
	}
	if restore && missing {
		return "", errors.New("Thiếu tệp cài đặt. Đã giữ bản sao lưu")
	}
	if !restore {
		if target == "windows" && missing {
			return "", errors.New("Mở Windows Terminal bản ổn định một lần rồi thử lại")
		}
		if target == "vscode" && missing {
			if st, er := os.Stat(filepath.Dir(file)); er != nil || !st.IsDir() {
				return "", errors.New("Mở VS Code bản ổn định một lần rồi thử lại")
			}
		}
		if err = ensureShims(home); err != nil {
			return "", err
		}
		if !hasBackup {
			state = backup{Home: home, File: file, Before: b, Created: missing}
		}
	}
	var out []byte
	if restore && fingerprint(b) == state.Applied {
		out = state.Before
	} else {
		out, err = updateProfile(home, target, b, state.Before, restore)
		if err != nil {
			return "", err
		}
	}
	if !restore {
		state.Applied = fingerprint(out)
		raw, _ := json.Marshal(state)
		if err = writeFile(save, raw); err != nil {
			return "", err
		}
	}
	current, er := os.ReadFile(file)
	if er != nil && !os.IsNotExist(er) || os.IsNotExist(er) != missing || !bytes.Equal(current, b) {
		return "", errors.New("Cấu hình vừa thay đổi, thử lại")
	}
	if restore && state.Created && len(out) == 0 {
		err = os.Remove(file)
	} else {
		err = writeFile(file, out)
	}
	if err != nil {
		return "", err
	}
	if restore {
		if err = os.Remove(save); err != nil {
			return "", err
		}
		return "Đã khôi phục " + target, nil
	}
	return "Đã đặt mặc định cho " + target + ". Mở tab mới để sử dụng.", nil
}
func Terminal(home string, args ...string) (string, error) {
	if len(args) == 0 {
		return "", Shell(home, "")
	}
	op := args[0]
	if op == "path" && len(args) == 2 && args[1] == "status" {
		return userPathStatus(home)
	}
	if op == "path" || op == "menu" {
		if len(args) != 2 || args[1] != "enable" && args[1] != "disable" {
			return "", errors.New("Chọn enable hoặc disable")
		}
		return integration(home, op, args[1] == "enable")
	}
	if op != "default" && op != "restore" && op != "status" {
		return "", Shell(home, op)
	}
	targets := []string{"windows", "vscode"}
	if len(args) > 1 && args[1] != "all" {
		targets = []string{args[1]}
	}
	var messages []string
	var errs []error
	for _, t := range targets {
		msg, err := configureProfile(home, t, op)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t, err))
		} else {
			messages = append(messages, t+" · "+msg)
		}
	}
	if len(errs) > 0 {
		if len(messages) > 0 {
			errs = append(errs, errors.New(strings.Join(messages, "\n")))
		}
		return "", errors.Join(errs...)
	}
	return strings.Join(messages, "\n"), nil
}
