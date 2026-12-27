package main

import (
	"devstack/internal/stack"
	"encoding/json"
	"errors"
	"fmt"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"path/filepath"
	"strings"
)

func (a *App) Compact(on bool) {
	if on {
		wr.WindowSetMinSize(a.ctx, 455, 490)
		wr.WindowSetSize(a.ctx, 520, 620)
	} else {
		wr.WindowSetSize(a.ctx, 1160, 810)
		wr.WindowSetMinSize(a.ctx, 900, 640)
	}
	wr.WindowCenter(a.ctx)
}
func (a *App) Startup(mode string) (string, error) { return stack.Startup(a.home, mode) }
func (a *App) Extension(v, name string) (string, error) {
	f, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Chọn DLL x64 NTS tin cậy cho " + name, Filters: []wr.FileFilter{{DisplayName: "PHP extension", Pattern: "*.dll"}}})
	if f == "" || err != nil {
		return "Đã hủy", err
	}
	return "Đã thêm DLL. Chọn extension rồi lưu để kiểm tra.", stack.AddDLL(a.home, v, name, f)
}
func (a *App) SQLite(choose bool, query string) (string, error) {
	if choose {
		f, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "SQLite · chỉ đọc", Filters: []wr.FileFilter{{DisplayName: "SQLite", Pattern: "*.db;*.sqlite;*.sqlite3"}}})
		if f == "" || err != nil {
			return "{}", err
		}
		a.sqlite.Store(f)
	}
	f, _ := a.sqlite.Load().(string)
	g, err := stack.SQLite(f, query)
	if err != nil {
		return "", err
	}
	g.Text = filepath.Base(f)
	b, err := json.Marshal(g)
	return string(b), err
}
func (a *App) DBTools(kind, op, name string) (string, error) {
	ext := map[string]string{"mariadb": "sql", "postgres": "dump", "redis": "rdb", "mongodb": "archive"}[kind]
	if ext == "" {
		return "", errors.New("Database không hỗ trợ")
	}
	file := ""
	if op == "backup" || op == "restore" {
		filters := []wr.FileFilter{{DisplayName: kind, Pattern: "*." + ext}}
		var err error
		if op == "backup" {
			file, err = wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{Title: "Sao lưu " + kind, DefaultFilename: kind + "-backup." + ext, Filters: filters})
		} else {
			file, err = wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Chọn bản sao tin cậy", Filters: filters})
		}
		if err != nil || file == "" {
			return "Đã hủy", err
		}
		if !strings.EqualFold(filepath.Ext(file), "."+ext) {
			return "", fmt.Errorf("Cần tệp .%s", ext)
		}
		if kind == "redis" && op == "restore" {
			r := stack.Call(a.home, "restore-redis", file)
			if r.Error != "" {
				return "", errors.New(r.Error)
			}
			return r.Text, nil
		}
	}
	result, err := stack.ExtraAction(a.home, kind, op, name, file)
	if err == nil && op == "env" {
		return "Đã chép cấu hình có mật khẩu. Xóa lịch sử clipboard sau khi dán.", wr.ClipboardSetText(a.ctx, result)
	}
	return result, err
}
