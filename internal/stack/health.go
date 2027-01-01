package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type Check struct {
	Kind, Version, Service, Status, Code, Detail string
}

var runtimeWarning = regexp.MustCompile("(?i)vcruntime[0-9_]*[.]dll['\"]?\\s+([0-9.]+) is not compatible .*linked with ([0-9.]+)")
var extensionWarning = regexp.MustCompile("(?i)unable to load dynamic library ['\"]([a-z0-9_.-]+)['\"]")

// Keep raw child output local. Only return a known cause, never a log excerpt.
func diagnose(output string, err error) (string, string) {
	lower := strings.ToLower(output)
	switch {
	case runtimeWarning.MatchString(output):
		m := runtimeWarning.FindStringSubmatch(output)
		return "runtime", fmt.Sprintf("Visual C++ Runtime %s không tương thích. PHP cần %s trở lên. Cập nhật Microsoft Visual C++ Redistributable x64 rồi thử lại.", m[1], m[2])
	case strings.Contains(lower, "vcruntime140") || strings.Contains(lower, "msvcp140"):
		return "runtime", "Không nạp được Visual C++ Runtime. Kiểm tra Microsoft Visual C++ Redistributable x64."
	case strings.Contains(lower, "0xc0000135"):
		return "dll", "Thiếu DLL phụ thuộc. Kiểm tra Visual C++ Redistributable x64 và các DLL của gói."
	case strings.Contains(lower, "0xc000007b"):
		return "architecture", "Định dạng DLL không hợp lệ. Kiểm tra phiên bản x64 của gói và thư viện."
	case strings.Contains(lower, "unable to load dynamic library"), strings.Contains(lower, "unable to initialize module"), strings.Contains(lower, "already loaded"), strings.Contains(lower, "failed loading"):
		name := ""
		if m := extensionWarning.FindStringSubmatch(output); m != nil {
			name = " " + m[1]
		}
		return "extension", "Không nạp được extension" + name + ". Kiểm tra DLL, phiên bản PHP và các khai báo trùng trong INI."
	case strings.Contains(lower, "address already in use"), strings.Contains(lower, "only one usage"), strings.Contains(lower, "eaddrinuse"):
		return "conflict", "Cổng đang được sử dụng. Kiểm tra mục Dịch vụ để đổi cổng."
	case errors.Is(err, os.ErrPermission), strings.Contains(lower, "permission denied"), strings.Contains(lower, "access is denied"):
		return "permission", "Không đủ quyền truy cập. Kiểm tra quyền đọc, ghi và chạy tệp."
	case strings.Contains(lower, "no space left"), strings.Contains(lower, "not enough space on the disk"):
		return "disk", "Ổ đĩa không còn đủ dung lượng."
	case strings.Contains(lower, "syntax error"), strings.Contains(lower, "parse error"), strings.Contains(lower, "unknown variable"), strings.Contains(lower, "invalid configuration"):
		return "config", "Cấu hình không hợp lệ. Kiểm tra cú pháp trong tệp cấu hình và nhật ký."
	}
	return "", ""
}

func phpProbe(ctx context.Context, home, dir, ini string) (string, string) {
	for _, name := range []string{"php", "php-cgi"} {
		if ctx.Err() != nil {
			return "timeout", "Hết thời gian chẩn đoán. Chưa kiểm tra xong phiên bản này."
		}
		exe := filepath.Join(dir, exeName(name))
		if !exists(exe) {
			return "missing", "Thiếu " + filepath.Base(exe) + ". Kiểm tra lại gói PHP."
		}
		timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(timeout, exe, "-c", ini, "-d", "display_startup_errors=1", "-d", "display_errors=stderr", "-d", "log_errors=0", "-m")
		cmd.Dir = home
		cmd.Env = phpEnvironment(home, dir)
		cmd.WaitDelay = time.Second
		hide(cmd)
		out, err := cmd.CombinedOutput()
		expired := timeout.Err() != nil
		cancel()
		if expired {
			return "timeout", name + " không phản hồi kịp. Kiểm tra cấu hình và extension."
		}
		text := string(out)
		if err != nil {
			text += "\n" + err.Error()
		}
		if code, detail := diagnose(text, err); code != "" {
			return code, name + " · " + detail
		}
		lower := strings.ToLower(text)
		if err != nil || !strings.Contains(text, "[PHP Modules]") || strings.Contains(lower, "warning:") || strings.Contains(lower, "fatal error:") {
			return "php", name + " không vượt qua kiểm tra module. Chạy " + name + " -c \"" + ini + "\" -m để xem chi tiết."
		}
	}
	return "modules", "PHP CLI và CGI nạp được cấu hình và các module."
}

func (e *Engine) health() []Check {
	var checks []Check
	add := func(kind, status, code, detail string) {
		checks = append(checks, Check{Kind: kind, Status: status, Code: code, Detail: detail})
	}
	c, err := load(e.home)
	var services []Service
	if err != nil {
		add("config", "error", "config", err.Error())
	} else {
		add("config", "ok", "config", "Đã đọc cấu hình dịch vụ và dự án.")
		services = e.plan(c)
	}
	var blocked []string
	if _, tmpErr := uploadDefaults(e.home); tmpErr != nil {
		add("upload", "error", "upload_tmp", tmpErr.Error())
	}
	for _, dir := range []string{"config", "data", "logs", "run", "tmp", "www", "bin", "packages"} {
		f, err := os.CreateTemp(e.path(dir), ".health-*")
		if err == nil {
			_, err = f.WriteString("ok")
			err = errors.Join(err, f.Close(), os.Remove(f.Name()))
		}
		if err != nil {
			blocked = append(blocked, dir)
		}
	}
	if len(blocked) > 0 {
		add("folders", "error", "permission", "Không ghi hoặc dọn được tệp thử trong "+strings.Join(blocked, ", "))
	} else {
		add("folders", "ok", "writable", "Ghi và xóa tệp thử thành công trong 8 thư mục DevStack.")
	}
	if free, err := diskAvailable(e.home); err == nil {
		status := "ok"
		if free < 1<<30 {
			status = "warning"
		}
		add("disk", status, "disk", fmt.Sprintf("Còn %.2f GiB trên ổ đĩa DevStack.", float64(free)/(1<<30)))
	} else {
		add("disk", "warning", "disk", "Không đọc được dung lượng trống.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	seen := map[string]bool{}
	probe := func(version, id, name string) {
		key := version + "/" + name
		if seen[key] {
			return
		}
		seen[key] = true
		dir := e.path("bin", "php", version)
		row := Check{Kind: "php", Version: version, Service: id, Status: "error", Code: "config"}
		ini, err := phpConfig(e.home, dir, name)
		if err != nil {
			row.Detail = err.Error()
			if strings.Contains(row.Detail, "extension") {
				row.Code = "extension"
			}
		} else {
			row.Code, row.Detail = phpProbe(ctx, e.home, dir, ini)
			if row.Code == "modules" {
				row.Status = "ok"
			}
		}
		checks = append(checks, row)
		if row.Code == "modules" && runtime.GOOS == "windows" {
			test := uploadCheck(ctx, e.home, dir, ini)
			test.Service = id
			checks = append(checks, test)
			if name == "" {
				checks = append(checks, uploadCheck(ctx, e.home, dir, ""))
			}
		}
	}
	for _, s := range services {
		row := Check{Kind: s.Kind, Service: s.ID, Version: s.Version, Code: s.State, Status: "error", Detail: s.Detail}
		switch s.State {
		case "stopped":
			row.Status = "ok"
			row.Detail = fmt.Sprintf("Đã dừng · Cổng %v khả dụng.", s.Ports)
		case "running":
			row.Status = "ok"
			row.Detail = fmt.Sprintf("Đang chạy · Cổng %v phản hồi.", s.Ports)
			if s.Detail != "" {
				row.Status = "warning"
				row.Detail = s.Detail
			}
			if !exists(e.binary(Package{Kind: s.Kind, Version: s.Version})) {
				row.Status, row.Code, row.Detail = "error", "missing", "Thiếu tệp thực thi. Dịch vụ không thể khởi động lại."
			}
		case "conflict":
			row.Detail = fmt.Sprintf("Cổng %d bận hoặc bị chặn. %s", s.BusyPort, s.Owner)
			if s.Suggest > 0 {
				row.Detail += fmt.Sprintf(" Gợi ý cổng %d.", s.Suggest)
			}
		case "unhealthy":
			if row.Detail == "" {
				row.Detail = "Dịch vụ không phản hồi trên cổng đã cấu hình."
			}
		}
		checks = append(checks, row)
		if s.Kind == "php" && s.State != "missing" {
			probe(s.Version, s.ID, phpProject(s.ID))
		}
	}
	dirs, _ := os.ReadDir(e.path("bin", "php"))
	for _, d := range dirs {
		if d.IsDir() && verRE.MatchString(d.Name()) {
			probe(d.Name(), "", "")
		}
	}
	if err == nil {
		checks = append(checks, e.domainChecks(ctx, c)...)
	}
	return checks
}

// The shared report deliberately omits project identifiers, paths, logs and free text.
func healthReport(checks []Check) string {
	type item struct{ Kind, Version, Status, Code string }
	rows := make([]item, 0, len(checks))
	for _, c := range checks {
		rows = append(rows, item{c.Kind, c.Version, c.Status, c.Code})
	}
	b, _ := json.MarshalIndent(struct {
		Time, Platform string
		Checks         []item
	}{time.Now().UTC().Format(time.RFC3339), runtime.GOOS + "/" + runtime.GOARCH, rows}, "", "  ")
	return string(b)
}
