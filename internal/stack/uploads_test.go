package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNativeUploadINI(t *testing.T) {
	a, err := uploadDefaults(filepath.Join(t.TempDir(), "Old home"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := uploadDefaults(filepath.Join(t.TempDir(), "New home"))
	if err != nil {
		t.Fatal(err)
	}
	old := []byte("; user ini\r\nmemory_limit=333M\r\n[Date]\r\ndate.timezone=UTC\r\n")
	for _, input := range [][]byte{nil, old, append(bytes.Clone(bom), old...)} {
		once, err := nativeContent(input, a, "first\n")
		if err != nil {
			t.Fatal(err)
		}
		again, err := nativeContent(once, a, "first\n")
		if err != nil || !bytes.Equal(once, again) {
			t.Fatal("not idempotent", err)
		}
		if input == nil {
			crlf := bytes.ReplaceAll(once, []byte("\n"), []byte("\r\n"))
			refreshed, err := nativeContent(crlf, b, "second\n")
			if err != nil || bytes.Contains(refreshed, []byte(a)) || !bytes.HasSuffix(refreshed, []byte("second\n")) {
				t.Fatal("CRLF relocation", err)
			}
		}
		moved, err := nativeContent(again, b, "second\n")
		if err != nil || bytes.Contains(moved, []byte(a)) || !bytes.Contains(moved, []byte(b)) || bytes.Count(moved, []byte(tempHeader)) != 1 {
			t.Fatal("move", string(moved), err)
		}
		if input == nil {
			if !bytes.HasSuffix(moved, []byte("second\n")) {
				t.Fatal("stale generated settings")
			}
			edited, err := nativeContent(append(once, old...), b, "second\n")
			if err != nil || !bytes.HasSuffix(edited, old) {
				t.Fatal("user edits overwritten", err)
			}
		} else if !bytes.HasSuffix(moved, old) {
			t.Fatal("user settings lost")
		}
	}
}

func TestPHPTempRecovery(t *testing.T) {
	e := engine(t)
	for _, v := range []string{"8.3.38", "8.4.29"} {
		dir := e.path("bin", "php", v)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, exeName("php")), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	e.prepareInstalledPHP()
	if runtime.GOOS == "windows" {
		for _, v := range []string{"8.3.38", "8.4.29"} {
			if !exists(e.path("bin", "php", v, "php.ini")) {
				t.Fatal("missing native config", v)
			}
		}
	}
	if err := os.Remove(e.path("tmp")); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(e.path("config", "php-shop.ini"), []byte("memory_limit=511M\n")); err != nil {
		t.Fatal(err)
	}
	ini, err := phpConfig(e.home, e.path("bin", "php", "8.4.29"), "shop")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := os.Stat(e.path("tmp")); err != nil || !s.IsDir() {
		t.Fatal("tmp not recreated")
	}
	b, err := os.ReadFile(ini)
	if err != nil || !bytes.Contains(b, []byte("memory_limit=511M")) || !bytes.Contains(b, []byte("upload_tmp_dir=")) || !bytes.Contains(b, []byte("sys_temp_dir=")) {
		t.Fatal(string(b), err)
	}
	if runtime.GOOS == "windows" {
		native, err := os.ReadFile(e.path("bin", "php", "8.4.29", "php.ini"))
		if err != nil || bytes.Contains(native, []byte("511M")) {
			t.Fatal("leaked project settings", err)
		}
	}
	if err := os.Remove(e.path("tmp")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.path("tmp"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := phpConfig(e.home, e.path("bin", "php", "8.4.29"), "shop"); err == nil {
		t.Fatal("invalid tmp accepted")
	}
}

const uploadScript = `<?php
$f=$_FILES["probe"];
echo $f["error"].":".$f["size"].":".(int)is_uploaded_file($f["tmp_name"]).":".realpath(dirname($f["tmp_name"]));
`

func checkMultipart(t *testing.T, url, host, dir string) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{}, Timeout: 8 * time.Second}
	defer client.CloseIdleConnections()
	for _, size := range []int{31, 1310720} {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		f, err := w.CreateFormFile("probe", "upload.bin")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest("POST", url, &b)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		prefix := fmt.Sprintf("0:%d:1:", size)
		if err != nil || resp.StatusCode != 200 || !bytes.HasPrefix(body, []byte(prefix)) {
			t.Fatal(resp.StatusCode, string(body), err)
		}
		actual, err := os.Stat(strings.TrimSpace(string(body[len(prefix):])))
		expect, er := os.Stat(dir)
		if err != nil || er != nil || !os.SameFile(actual, expect) {
			t.Fatal("wrong temporary folder", string(body), err, er)
		}
		t.Logf("%d bytes, UPLOAD_ERR_OK", size)
	}
}

func TestUploadWithoutEnvironment(t *testing.T) {
	bin := os.Getenv("DEVSTACK_TEST_BIN")
	if runtime.GOOS != "windows" || bin == "" {
		t.Skip("Windows PHP integration")
	}
	e := engine(t)
	dir := e.path("bin", "php", "8.4.29")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(bin, "php", "8.4.29"))); err != nil {
		t.Fatal(err)
	}
	// Isolate the copied runtime from the workstation's active OPcache.
	native := filepath.Join(dir, "php.ini")
	options, err := phpOptions(e.home, dir)
	if err != nil {
		t.Fatal(err)
	}
	options.Memory = "333M"
	custom, err := buildINI(dir, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(native, []byte(custom+"opcache.cache_id=ds-test-"+token()+"\n")); err != nil {
		t.Fatal(err)
	}
	ini, err := phpConfig(e.home, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{ini, ""} {
		if c := uploadCheck(context.Background(), e.home, dir, file); c.Status != "ok" {
			t.Fatal(c)
		}
	}
	if b, err := os.ReadFile(native); err != nil || !bytes.Contains(b, []byte("memory_limit=333M")) {
		t.Fatal("lost php.ini", err)
	}
	if matches, _ := filepath.Glob(e.path("config", "php-8.4.29-before-upload-*.ini.bak")); len(matches) != 1 {
		t.Fatal("backup", matches)
	}
	// Same environment and invocation as the child PHP server of artisan serve.
	if err = writeFile(e.path("www", "check.php"), []byte(uploadScript)); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "php.exe"), "-S", address)
	cmd.Dir = e.path("www")
	cmd.Stderr = os.Stderr
	cmd.Env = []string{"SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "PATH=" + dir + ";" + filepath.Join(os.Getenv("SYSTEMROOT"), "System32")}
	hide(cmd)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	for i := 0; i < 250; i++ {
		conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	checkMultipart(t, "http://"+address+"/check.php", address, e.path("tmp"))
	if autoload := os.Getenv("DEVSTACK_TEST_LARAVEL_AUTOLOAD"); autoload != "" {
		t.Run("Laravel", func(t *testing.T) { testArtisanServer(t, e, ini, dir, autoload) })
	}
	if err = writeFile(e.path("config", "php-bad.ini"), []byte("upload_tmp_dir=\""+filepath.ToSlash(e.path("missing"))+"\"\n")); err != nil {
		t.Fatal(err)
	}
	invalid, err := phpConfig(e.home, dir, "bad")
	if err != nil {
		t.Fatal(err)
	}
	if c := uploadCheck(context.Background(), e.home, dir, invalid); c.Status != "error" || c.Code != "upload_tmp" {
		t.Fatal(c)
	}
}

func testArtisanServer(t *testing.T, e *Engine, ini, dir, autoload string) {
	// Bootstrap only the framework from a trusted Composer installation.
	// No host project source, database or .env is used.
	app := e.path("www", "laravel")
	for _, folder := range []string{"bootstrap/cache", "public", "storage/logs", "config"} {
		if err := os.MkdirAll(filepath.Join(app, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, body := range map[string]string{
		"artisan": `<?php
require getenv('DS_AUTOLOAD');
$app = Illuminate\Foundation\Application::configure(basePath: __DIR__)->create();
exit($app->handleCommand(new Symfony\Component\Console\Input\ArgvInput));
`,
		".env":                    "APP_ENV=local\n",
		"bootstrap/providers.php": "<?php return [];",
		"public/check.php":        uploadScript,
		"composer.json":           `{"autoload":{"psr-4":{"App\\":"app/"}}}`,
	} {
		if err := writeFile(filepath.Join(app, file), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	l.Close()
	cmd := exec.Command(filepath.Join(dir, "php.exe"), "-c", ini, "artisan", "serve", "--host=127.0.0.1", "--port="+port, "--tries=1")
	cmd.Dir = app
	cmd.Env = append(phpEnvironment(e.home, dir), "DS_AUTOLOAD="+autoload)
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	hide(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	closeJob, err := ownTree(cmd)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal(err)
	}
	defer func() { closeJob(); cmd.Wait() }()
	for i := 0; i < 200; i++ {
		conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	checkMultipart(t, "http://"+address+"/check.php", address, e.path("tmp"))
}
