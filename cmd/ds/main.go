package main

import (
	"devstack/internal/stack"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const help = `DevStack 1.0.6 · Windows x64
 ds project <name> | ds run <name|-> <tool> [args]
 ds run - <bun|mailpit|meilisearch|adminer|minio|memcached> [args]
 ds engine mariadb|postgres|redis|mongodb <version> <port> | ds engine redis off
 ds engine apache|nginx <version> | ds engine caddy
 ds port <service> <old> <new> | ds switch-php <version>
 ds dbx <kind> ping|list|create [database]
 ds dbx <kind> backup <database|-> <file>
 ds dbx <kind> restore <database|-> <file> --confirm
 ds version | ds db schemas|tables|rows [schema] [table]
 ds terminal [project] | ds env
 ds terminal default|restore|status [windows|vscode|all]
 ds path enable|disable|status | ds terminal menu enable|disable
 ds global node|php <version>
 ds new-node api [24.24.0] [api.test] [http|https] [npm-script]
 ds node use api 22.24.0
 ds install stack                    Cài gói còn thiếu theo cấu hình
 ds localhost auto|always|off [8.4.29]
 ds install default                  Giống ds install stack
 ds packages                         Catalog và gói đã cài
 ds install php@8.3.38               Cài một gói
 ds new shop [8.4.29] [domain] [https]
 ds projects | ds discover
 ds mysql-access <version> check|generate|disable-local-confirmed
 ds daily <version> <schema> status|on|off
 ds php use shop 8.3.38
 ds php mode shop auto|shared|isolated
 ds mysql 8.4.13.1 | ds mysql off
 ds link <folder> [name] [domain] [http|https] [alias] | ds unlink <name>
 ds hosts preview|status|apply|remove       apply/remove cần quyền quản trị
 ds trust | ds untrust               CA cục bộ của tài khoản hiện tại
 ds start|stop|restart [php|php-shop|caddy|mysql]
 ds status | ds doctor | ds logs php-shop
 ds health | ds report
 ds shutdown                         Dừng dịch vụ và bộ quản lý
 ds --json status
`

func main() {
	if stack.DispatchShim() {
		return
	}
	args := os.Args[1:]
	home := stack.Base()
	asJSON := len(args) > 0 && args[0] == "--json"
	if asJSON {
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Print(help)
		return
	}
	var r stack.Result
	var err error
	switch args[0] {
	case "mysql-access":
		if len(args) != 3 || (args[2] != "check" && args[2] != "generate" && args[2] != "disable-local-confirmed") {
			err = fmt.Errorf("Dùng giao diện để đặt mật khẩu, tránh đưa mật khẩu vào dòng lệnh")
		} else {
			r = stack.Call(home, args...)
		}
	case "run":
		if len(args) < 3 {
			err = fmt.Errorf("ds run <project|-> <tool> [args]")
		} else {
			project := args[1]
			if project == "-" {
				project = ""
			}
			err = stack.RunIn(home, project, args[2], args[3:])
		}
	case "dbx":
		if len(args) == 5 && args[2] == "backup" || len(args) == 6 && args[2] == "restore" && args[5] == "--confirm" {
			kind, op, n := args[1], args[2], args[3]
			f, er := filepath.Abs(args[4])
			ext := map[string]string{"redis": ".rdb", "mongodb": ".archive", "postgres": ".dump", "mariadb": ".sql"}[kind]
			if kind == "redis" && n == "-" {
				n = ""
			}
			if er != nil || ext == "" || !strings.EqualFold(filepath.Ext(f), ext) {
				err = fmt.Errorf("Kiểm tra loại máy chủ và phần mở rộng tệp %s", ext)
				break
			}
			if op == "backup" {
				if _, er = os.Lstat(f); !os.IsNotExist(er) {
					err = fmt.Errorf("Chọn tên tệp sao lưu mới")
					break
				}
			}
			if kind == "redis" && op == "restore" {
				r = stack.Call(home, "restore-redis", f)
			} else {
				r.Text, err = stack.ExtraAction(home, kind, op, n, f)
			}
		} else if len(args) < 3 || (args[2] != "ping" && args[2] != "list" && args[2] != "create") {
			err = fmt.Errorf("Dùng ds help để xem cú pháp dbx. Phục hồi cần --confirm")
		} else {
			n := ""
			if len(args) > 3 {
				n = args[3]
			}
			r.Text, err = stack.ExtraAction(home, args[1], args[2], n, "")
		}
	case "version":
		r.Text = "1.0.6"
	case "db":
		req := stack.DBRequest{Action: "schemas"}
		if len(args) > 1 {
			req.Action = args[1]
		}
		if len(args) > 2 {
			req.Schema = args[2]
		}
		if len(args) > 3 {
			req.Table = args[3]
		}
		switch req.Action {
		case "schemas", "tables", "rows", "structure", "keys", "heidi":
			var g stack.Grid
			g, err = stack.DB(home, req, "")
			if err == nil {
				if asJSON {
					_ = json.NewEncoder(os.Stdout).Encode(g)
					return
				}
				fmt.Println(strings.Join(g.Columns, "\t"))
				for _, row := range g.Rows {
					var values []string
					for _, v := range row {
						if v == nil {
							values = append(values, "NULL")
						} else {
							values = append(values, *v)
						}
					}
					fmt.Println(strings.Join(values, "\t"))
				}
				r.Text = g.Text
			}
		default:
			err = fmt.Errorf("db schemas|tables|rows|structure|keys|heidi [schema] [table]")
		}
	case "shell":
		err = stack.Shell(home, "")
	case "here":
		if len(args) != 2 {
			err = fmt.Errorf("Thiếu thư mục")
		} else if err = os.Chdir(args[1]); err == nil {
			err = stack.Shell(home, "")
		}
	case "terminal":
		r.Text, err = stack.Terminal(home, args[1:]...)
	case "path":
		r.Text, err = stack.Terminal(home, args...)
	case "env":
		dir, _ := os.Getwd()
		r.Text, err = stack.Environment(home, dir)
	case "global":
		if len(args) != 3 {
			err = fmt.Errorf("ds global node|php <version>")
		} else {
			err = stack.SetGlobal(home, args[1], args[2])
		}
	case "daemon":
		err = stack.Serve(home)
	case "link":
		if len(args) < 2 || args[1] == "" {
			err = fmt.Errorf("ds link <folder> [name] [domain] [http|https] [alias]")
			break
		}
		args[1], err = filepath.Abs(args[1])
		if err == nil {
			r = stack.Call(home, args...)
		}
	case "hosts":
		mode := "preview"
		if len(args) > 1 {
			mode = args[1]
		}
		r.Text, err = stack.Hosts(home, mode)
	case "trust", "untrust":
		err = stack.Trust(home, args[0] == "untrust")
		r.Text = "Đã cập nhật kho chứng chỉ người dùng"
	default:
		r = stack.Call(home, args...)
	}
	if err != nil {
		r.Error = err.Error()
	}
	if asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else if r.Error != "" {
		fmt.Fprintln(os.Stderr, "DevStack:", r.Error)
	} else {
		if r.Text != "" && args[0] != "health" {
			fmt.Println(r.Text)
		}
		switch args[0] {
		case "health":
			for _, c := range r.Checks {
				fmt.Printf("%-8s %s %s %s · %s\n", c.Status, c.Kind, c.Version, c.Service, c.Detail)
			}
		case "packages":
			for _, p := range r.Packages {
				fmt.Printf("%-23s installed=%t\n", p.ID(), p.Installed)
			}
		case "projects":
			for _, p := range r.Config.Projects {
				fmt.Printf("%-16s %-26s php@%s node@%s port=%d https=%t\n", p.Name, p.Domain, p.PHP, p.Node, p.Port, p.HTTPS)
			}
		case "status", "start", "restart", "stop", "doctor":
			for _, s := range r.Services {
				fmt.Printf("%-20s %-12s %-13s pids=%v ports=%v %s\n", s.ID, s.Version, s.State, s.PIDs, s.Ports, strings.TrimSpace(s.Detail))
				if s.Kind == "php" {
					fmt.Printf("  workers=%d/%d busy=%d requests=%d restarts=%d\n", len(s.PIDs), s.MaxWorkers, s.BusyWorkers, s.Requests, s.Restarts)
				}
				if len(s.Members) > 0 {
					fmt.Println("  →", strings.Join(s.Members, ", "))
				}
			}
			if args[0] == "status" && len(r.Services) == 0 {
				fmt.Println("Chưa có dịch vụ. Dùng ds localhost auto hoặc bật MySQL")
			}
		}
	}
	if r.Error != "" {
		os.Exit(1)
	}
}
