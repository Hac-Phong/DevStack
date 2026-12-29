package main

import (
	"context"
	"devstack/internal/stack"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/UserExistsError/conpty"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

var sessions sync.Map
var sessionID = regexp.MustCompile("^[a-z0-9-]{1,48}$")

func (a *App) StartTerminal(id, project string, cols, rows int) error {
	return a.NewShell(id, project, cols, rows, "powershell")
}
func (a *App) NewShell(id, project string, cols, rows int, kind string) error {
	if !sessionID.MatchString(id) || a.quitting.Load() {
		return errors.New("Tab không hợp lệ")
	}
	if _, ok := sessions.Load(id); ok {
		return errors.New("Tab đang chạy")
	}
	dir, err := stack.ShellDir(a.home, project)
	if err != nil {
		return err
	}
	env, err := stack.ShellEnv(a.home)
	if err != nil {
		return err
	}
	root, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	shell := filepath.Join(root, "WindowsPowerShell", "v1.0", "powershell.exe")
	command := `"` + shell + `" -NoLogo -NoExit -Command "if (Get-Module -ListAvailable PSReadLine) { Import-Module PSReadLine -ErrorAction SilentlyContinue }"`
	if kind == "cmd" {
		command = `"` + filepath.Join(root, "cmd.exe") + `" /D`
	}
	c, err := conpty.Start(command, conpty.ConPtyEnv(env), conpty.ConPtyWorkDir(dir), conpty.ConPtyDimensions(max(20, min(cols, 600)), max(5, min(rows, 300))))
	if err != nil {
		return err
	}
	sessions.Store(id, c)
	go func() {
		buf := make([]byte, 16384)
		for {
			n, err := c.Read(buf)
			if n > 0 && !a.quitting.Load() {
				wr.EventsEmit(a.ctx, "pty-"+id, base64.StdEncoding.EncodeToString(buf[:n]))
			}
			if err != nil || n == 0 {
				break
			}
		}
	}()
	go func() {
		_, _ = c.Wait(context.Background())
		a.CloseTerminal(id)
		if !a.quitting.Load() {
			wr.EventsEmit(a.ctx, "pty-end-"+id)
		}
	}()
	return nil
}
func (a *App) TerminalInput(id, s string) error {
	v, ok := sessions.Load(id)
	if !ok {
		return errors.New("Tab đã đóng")
	}
	_, err := v.(*conpty.ConPty).Write([]byte(s))
	return err
}
func (a *App) ResizeTerminal(id string, x, y int) {
	if v, ok := sessions.Load(id); ok && x >= 10 && y >= 3 && x <= 600 && y <= 300 {
		_ = v.(*conpty.ConPty).Resize(x, y)
	}
}
func (a *App) CloseTerminal(id string) {
	if v, ok := sessions.LoadAndDelete(id); ok {
		_ = v.(*conpty.ConPty).Close()
	}
}
func (a *App) stopTerminals() {
	sessions.Range(func(key, value any) bool { a.CloseTerminal(key.(string)); return true })
}
func (a *App) Profile(op, target string) (string, error) {
	switch op {
	case "default", "restore", "status", "menu", "path":
		return stack.Terminal(a.home, op, target)
	case "system":
		wr.BrowserOpenURL(a.ctx, "ms-settings:developers")
		return "Trong Windows, chọn Windows Terminal làm ứng dụng terminal mặc định.", nil
	}
	return "", errors.New("Thao tác không hợp lệ")
}
func (a *App) Database(payload string) (string, error) {
	var r stack.DBRequest
	if err := json.Unmarshal([]byte(payload), &r); err != nil {
		return "", err
	}
	var g stack.Grid
	file := ""
	if r.Server == "" {
		r.Server = "mysql"
	}
	if r.Server != "mysql" && r.Server != "mariadb" {
		return "", errors.New("Kết nối không hợp lệ")
	}
	if r.Server != "mysql" && r.Action == "env" {
		return "", errors.New("Chỉ hỗ trợ .env cho MySQL")
	}
	if r.Action != "heidi" {
		state := stack.Call(a.home, "status")
		running := false
		for _, s := range state.Services {
			if s.ID == r.Server && s.State == "running" && s.Detail == "" {
				running = true
			}
		}
		if !running {
			return "", fmt.Errorf("Hãy khởi động %s của DevStack trước", r.Server)
		}
	}
	if r.Action == "env" {
		env, err := stack.DotEnv(a.home, r.Schema)
		if err != nil {
			return "", err
		}
		if err = wr.ClipboardSetText(a.ctx, env); err != nil {
			return "", err
		}
		return `{"Text":"Đã chép cấu hình .env có mật khẩu. Dán vào dự án cục bộ rồi xóa lịch sử clipboard."}`, nil
	}
	if r.Action == "backup" || r.Action == "restore" {
		r.Format = "sql"
	}
	if r.Action == "backup" || r.Action == "restore" || r.Action == "export" || r.Action == "import" {
		if r.Format != "sql" && r.Format != "json" && r.Format != "csv" {
			return "", errors.New("Định dạng không hợp lệ")
		}
		filter := []wr.FileFilter{{DisplayName: strings.ToUpper(r.Format), Pattern: "*." + r.Format}}
		var err error
		if r.Action == "backup" || r.Action == "export" {
			file, err = wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{Title: "Lưu dữ liệu", DefaultFilename: "devstack-export." + r.Format, Filters: filter})
		} else {
			file, err = wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Chọn tệp tin cậy", Filters: filter})
		}
		if err != nil {
			return "", err
		}
		if file == "" {
			return `{"Text":"Đã hủy","Canceled":true}`, nil
		}
		if !strings.EqualFold(filepath.Ext(file), "."+r.Format) {
			return "", fmt.Errorf("Cần phần mở rộng .%s", r.Format)
		}
	}
	if r.Action == "export" {
		if err := json.Unmarshal([]byte(payload), &g); err != nil {
			return "", err
		}
		if err := stack.SaveGrid(file, r.Format, g); err != nil {
			return "", err
		}
		return `{"Text":"Đã xuất kết quả"}`, nil
	}
	g, err := stack.DB(a.home, r, file)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(g)
	return string(data), err
}
