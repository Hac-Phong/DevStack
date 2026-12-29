package stack

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDiagnostics(t *testing.T) {
	for code, msg := range map[string]string{
		"runtime":    "PHP Warning: 'C:\\WINDOWS\\SYSTEM32\\VCRUNTIME140.dll' 14.32 is not compatible with this PHP build linked with 14.44 in Unknown on line 0",
		"extension":  "PHP Startup: Unable to load dynamic library 'redis'",
		"dll":        "exit status 0xc0000135",
		"conflict":   "EADDRINUSE",
		"permission": "Access is denied",
		"config":     "syntax error at line 23",
		"disk":       "No space left on device",
		"":           "exit status 0xffffffff",
	} {
		got, detail := diagnose(msg, nil)
		if got != code {
			t.Errorf("%q: %s", msg, got)
		}
		if code == "runtime" && (!strings.Contains(detail, "14.32") || !strings.Contains(detail, "14.44")) {
			t.Fatal(detail)
		}
	}
}

func TestHealthReport(t *testing.T) {
	e := engine(t)
	r := run(t, e, "health")
	if !strings.Contains(r.Text, "missing") || !strings.Contains(r.Text, "writable") {
		t.Fatal(r.Text)
	}
	if err := os.WriteFile(e.path("config", "settings.yaml"), []byte("private: [token-123"), 0600); err != nil {
		t.Fatal(err)
	}
	r = run(t, e, "health")
	if len(r.Checks) == 0 || r.Checks[0].Status != "error" {
		t.Fatal(r)
	}
	report := run(t, e, "report")
	raw, _ := json.Marshal(report)
	if !json.Valid([]byte(report.Text)) || strings.Contains(string(raw), "token-123") || report.Home != "" || report.Checks != nil {
		t.Fatal(report)
	}
	if strings.Contains(healthReport([]Check{{Kind: "php", Service: "php-private", Detail: "private token"}}), "private") {
		t.Fatal("report exposed details")
	}
}

func TestServiceLogRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "php.log")
	log, err := openServiceLog(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { log.file.Close() }()
	if _, err = log.Write(make([]byte, logLimit)); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(log, "new"); err != nil {
		t.Fatal(err)
	}
	old, err := os.Stat(path + ".old")
	if err != nil || old.Size() != logLimit {
		t.Fatal(old, err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "new" || len(log.tail) != 8192 || !strings.HasSuffix(string(log.tail), "new") {
		t.Fatal(err)
	}
}

// Optional offline integration check using fresh copies of previously installed packages.
func TestHealthWindowsPHP(t *testing.T) {
	bin := os.Getenv("DEVSTACK_TEST_BIN")
	if runtime.GOOS != "windows" || bin == "" {
		t.Skip("Set DEVSTACK_TEST_BIN to a trusted DevStack bin folder")
	}
	e := engine(t)
	for _, pkg := range []string{"php/8.4.29", "caddy/2.11.9"} {
		if err := os.CopyFS(e.path("bin", pkg), os.DirFS(filepath.Join(bin, pkg))); err != nil {
			t.Fatal(err)
		}
	}
	var ports []int
	var listeners []net.Listener
	for i := 0; i < 2; i++ {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ports = append(ports, l.Addr().(*net.TCPAddr).Port)
		listeners = append(listeners, l)
	}
	for _, l := range listeners {
		l.Close()
	}
	c := run(t, e, "status").Config.Settings
	c.HTTP, c.PHPPort, c.LocalTLS, c.MySQL = ports[0], ports[1], false, ""
	if err := writeYAML(e.path("config", "settings.yaml"), c); err != nil {
		t.Fatal(err)
	}
	ini := e.path("config", "php-.ini")
	if err := os.WriteFile(ini, []byte("extension=missing_module\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if msg := e.Do([]string{"start", "php"}).Error; !strings.Contains(msg, "missing_module") || e.running["php"] != nil {
		t.Fatal(msg)
	}
	if report := run(t, e, "report").Text; !strings.Contains(report, "extension") || strings.Contains(report, "missing_module") {
		t.Fatal(report)
	}
	if err := os.Remove(ini); err != nil {
		t.Fatal(err)
	}
	run(t, e, "start")
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	resp, err := client.Get(LocalAddress(Config{Settings: c}, false) + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(b), "8.4.29") {
		t.Fatalf("HTTP %d %v", resp.StatusCode, err)
	}
	for _, row := range run(t, e, "health").Checks {
		if row.Status == "error" {
			t.Fatal(row)
		}
	}
	run(t, e, "restart", "php")
}
