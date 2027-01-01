package main

import (
	"context"
	"devstack/internal/stack"
	"devstack/internal/update"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/getlantern/systray"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	win "golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/icon.ico
var icon []byte

type App struct {
	updating atomic.Bool
	started  atomic.Bool
	report   atomic.Value
	sqlite   atomic.Value
	ctx      context.Context
	home     string
	quitting atomic.Bool
}

func (a *App) Command(args []string) string {
	var r stack.Result
	if a.quitting.Load() {
		return "{}"
	}
	if len(args) == 1 && args[0] == "hosts-apply" {
		state, err := stack.Hosts(a.home, "status")
		if err != nil || state == "synced" {
			if err != nil {
				r.Error = err.Error()
			} else {
				r.Text = "hosts đã đồng bộ"
			}
			b, _ := json.Marshal(r)
			return string(b)
		}
		path := filepath.Join(a.home, "ds.exe")
		if os.Getenv("DEVSTACK_HOME") != "" {
			exe, _ := os.Executable()
			if !strings.EqualFold(filepath.Dir(exe), filepath.Clean(a.home)) {
				return `{"Error":"Hãy chạy ds hosts apply tại thư mục DevStack của bạn"}`
			}
		}
		if err := win.ShellExecute(0, win.StringToUTF16Ptr("runas"), win.StringToUTF16Ptr(path), win.StringToUTF16Ptr("hosts apply"), win.StringToUTF16Ptr(a.home), win.SW_SHOWNORMAL); err != nil {
			r.Error = err.Error()
		} else {
			r.Text = "Đã gửi yêu cầu cập nhật hosts. Kiểm tra tên miền sau khi Windows hoàn tất."
		}
	} else if len(args) == 1 && (args[0] == "trust" || args[0] == "untrust") {
		if err := stack.Trust(a.home, args[0] == "untrust"); err != nil {
			r.Error = err.Error()
		} else {
			r.Text = "Đã cập nhật kho chứng chỉ"
		}
	} else {
		r = stack.Call(a.home, args...)
	}
	if len(args) == 1 && args[0] == "health" && len(r.Checks) > 0 {
		a.report.Store(r.Text)
	}
	b, _ := json.Marshal(r)
	return string(b)
}
func (a *App) PickProject() (string, error) {
	dir, err := wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "Chọn thư mục dự án bên ngoài DevStack"})
	if err != nil || dir == "" {
		return "", err
	}
	p, err := stack.DetectExternal(a.home, dir)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}
func (a *App) SaveHealthReport() (bool, error) {
	report, ok := a.report.Load().(string)
	if !ok {
		return false, fmt.Errorf("Hãy chạy chẩn đoán trước")
	}
	path, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{Title: "Xuất báo cáo chẩn đoán", DefaultFilename: "devstack-health.json", Filters: []wr.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}}})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return false, fmt.Errorf("Hãy lưu tệp với đuôi .json")
	}
	if err = os.WriteFile(path, []byte(report+"\n"), 0600); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) Open(target string) string {
	if target == "vc-runtime" {
		wr.BrowserOpenURL(a.ctx, "https://aka.ms/vs/17/release/vc_redist.x64.exe")
		return ""
	}
	if version, ok := strings.CutPrefix(target, "mysql-password:"); ok {
		file, err := stack.MySQLPasswordPath(a.home, version)
		if err != nil {
			return err.Error()
		}
		dir, err := win.GetSystemDirectory()
		if err != nil {
			return err.Error()
		}
		cmd := exec.Command(filepath.Join(dir, "notepad.exe"), file)
		if err = cmd.Start(); err != nil {
			return err.Error()
		}
		go cmd.Wait()
		return ""
	}
	if target == "pgadmin" {
		state := stack.Call(a.home, "status")
		if state.Error != "" {
			return state.Error
		}
		pg, ok := state.Config.Engines["postgres"]
		if !ok {
			return "Hãy chọn PostgreSQL trong Dữ liệu mở rộng"
		}
		bin := filepath.Join(a.home, "bin", "postgres", pg.Version, "pgAdmin 4", "runtime", "pgAdmin4.exe")
		if _, err := os.Stat(bin); err != nil {
			return "Không tìm thấy pgAdmin trong gói PostgreSQL đã chọn"
		}
		cmd := exec.Command(bin)
		cmd.Dir = filepath.Dir(bin)
		if err := cmd.Start(); err != nil {
			return err.Error()
		}
		go cmd.Wait()
		return ""
	}
	if target == "localhost" || target == "localtls" {
		state := stack.Call(a.home, "status")
		if state.Error != "" {
			return state.Error
		}
		php, web := false, false
		front := state.Config.Web == "" || state.Config.Web == "caddy" || target == "localtls"
		for _, s := range state.Services {
			if s.State == "running" && s.Detail == "" {
				if s.ID == state.Config.Web {
					front = true
				}
				if s.ID == "php" {
					php = true
				}
				if s.ID == "caddy" {
					web = true
				}
			}
		}
		if !front {
			return "Cần khởi động " + state.Config.Web + " cho HTTP"
		}
		if !php || !web || target == "localtls" && !state.Config.LocalTLS {
			return "Cần chạy PHP và Caddy cho localhost"
		}
		wr.BrowserOpenURL(a.ctx, stack.LocalAddress(state.Config, target == "localtls"))
		return ""
	}
	path := a.home
	if target == "www" {
		path = filepath.Join(a.home, "www")
	} else if target != "root" {
		action, name, _ := strings.Cut(target, ":")
		r := stack.Call(a.home, "status")
		if r.Error != "" {
			return r.Error
		}
		path = ""
		for _, p := range r.Config.Projects {
			if p.Name != name {
				continue
			}
			if action == "url" {
				proto, port := "http", r.Config.HTTP
				if p.HTTPS {
					proto, port = "https", r.Config.HTTPS
				}
				wr.BrowserOpenURL(a.ctx, fmt.Sprintf("%s://%s:%d/", proto, p.Domain, port))
				return ""
			}
			if action == "code" {
				for _, dir := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles")} {
					if !filepath.IsAbs(dir) {
						continue
					}
					bin := filepath.Join(dir, "Microsoft VS Code", "Code.exe")
					if _, err := os.Stat(bin); err == nil {
						cmd := exec.Command(bin, p.Directory(a.home))
						if err = cmd.Start(); err != nil {
							return err.Error()
						}
						go cmd.Wait()
						return ""
					}
				}
				return "Không tìm thấy VS Code trong vị trí cài đặt mặc định"
			}
			if action == "dir" {
				path = p.Directory(a.home)
			}
		}
		if path == "" {
			return "Không tìm thấy dự án"
		}
	}
	dir, err := win.GetSystemWindowsDirectory()
	if err != nil {
		return err.Error()
	}
	if err = exec.Command(filepath.Join(dir, "explorer.exe"), path).Start(); err != nil {
		return err.Error()
	}
	return ""
}
func (a *App) Exit() string {
	if !a.quitting.CompareAndSwap(false, true) {
		return ""
	}
	r := stack.Call(a.home, "shutdown")
	if r.Error != "" {
		a.quitting.Store(false)
		return r.Error
	}
	wr.Quit(a.ctx)
	return ""
}
func (a *App) show() { wr.WindowShow(a.ctx); wr.WindowUnminimise(a.ctx) }
func (a *App) tray() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip("DevStack · Local")
		show := systray.AddMenuItem("Mở DevStack", "")
		systray.AddSeparator()
		start := systray.AddMenuItem("Chạy tất cả", "")
		stop := systray.AddMenuItem("Dừng tất cả", "")
		web := systray.AddMenuItem("Localhost", "")
		folder := systray.AddMenuItem("Mở www", "")
		terminal := systray.AddMenuItem("Terminal", "")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Dừng và thoát", "")
		for {
			var msg string
			select {
			case <-show.ClickedCh:
				a.show()
			case <-start.ClickedCh:
				msg = stack.Call(a.home, "start").Error
			case <-web.ClickedCh:
				msg = a.Open("localhost")
			case <-folder.ClickedCh:
				msg = a.Open("www")
			case <-terminal.ClickedCh:
				a.show()
				wr.EventsEmit(a.ctx, "tray-terminal", "")
			case <-stop.ClickedCh:
				msg = stack.Call(a.home, "stop").Error
			case <-quit.ClickedCh:
				msg = a.Exit()
				if msg == "" {
					return
				}
			case <-a.ctx.Done():
				return
			}
			if msg != "" {
				a.show()
				_, _ = wr.MessageDialog(a.ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "DevStack", Message: msg})
			}
		}
	}, func() {})
}
func main() {
	if update.RunWorker() {
		return
	}
	a := &App{home: stack.Base()}
	err := wails.Run(&options.App{
		Title: "DevStack", Width: 1110, Height: 790, MinWidth: 900, MinHeight: 640,
		AssetServer: &assetserver.Options{Assets: assets},
		Windows:     &windows.Options{WebviewUserDataPath: filepath.Join(a.home, "run", "webview"), Theme: windows.Light},
		OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			go a.tray()
			if len(os.Args) < 2 || os.Args[1] != "--after-update" {
				a.startServices()
			}
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if a.quitting.Load() {
				return false
			}
			wr.WindowHide(ctx)
			return true
		},
		OnShutdown: func(ctx context.Context) { a.stopTerminals(); systray.Quit() },
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "bc874114-6a7c-4f02-aa66-e18c0a29b03a", OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
			if a.ctx != nil {
				a.show()
			}
		}},
		Bind: []interface{}{a},
	})
	if err != nil {
		_ = os.WriteFile(filepath.Join(a.home, "desktop-error.log"), []byte(err.Error()), 0600)
	}
}
