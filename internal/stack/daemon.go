package stack

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

type endpoint struct {
	Port int
	Key  string
}
type request struct {
	Key  string
	Args []string
}

func Serve(home string) error {
	if err := os.MkdirAll(filepath.Join(home, "run"), 0700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(home, "run", "engine.lock"))
	ok, err := lock.TryLock()
	if err != nil || !ok {
		return err
	}
	defer lock.Unlock()
	e, err := New(home)
	if err != nil {
		return err
	}
	defer e.db.Close()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	ep := endpoint{ln.Addr().(*net.TCPAddr).Port, token()}
	f := e.path("run", "endpoint.json")
	b, _ := json.Marshal(ep)
	if err = writeFile(f, b); err != nil {
		return err
	}
	defer os.Remove(f)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	quit := make(chan struct{})
	defer close(quit)
	go e.scheduled(quit)
	go e.watch(quit)
	go func() {
		select {
		case <-sig:
			if e.Do([]string{"shutdown"}).Error == "" {
				ln.Close()
			}
		case <-quit:
		}
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go func() {
			defer conn.Close()
			_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
			var req request
			if json.NewDecoder(io.LimitReader(conn, 65536)).Decode(&req) != nil || req.Key != ep.Key {
				return
			}
			r := e.Do(req.Args)
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_ = json.NewEncoder(conn).Encode(r)
			if len(req.Args) > 0 && req.Args[0] == "shutdown" && r.Error == "" {
				ln.Close()
			}
		}()
	}
}
func connect(home string) (net.Conn, string, error) {
	var ep endpoint
	b, err := os.ReadFile(filepath.Join(home, "run", "endpoint.json"))
	if err != nil {
		return nil, "", err
	}
	if json.Unmarshal(b, &ep) != nil || len(ep.Key) != 48 {
		return nil, "", errors.New("Endpoint không hợp lệ")
	}
	c, err := net.DialTimeout("tcp4", addr(ep.Port), 350*time.Millisecond)
	return c, ep.Key, err
}
func Call(home string, args ...string) (r Result) {
	r.Home = home
	c, key, err := connect(home)
	if err != nil {
		if len(args) > 0 && (args[0] == "shutdown" || args[0] == "stop") {
			r.Text = "Bộ quản lý đang tắt"
			return
		}
		exe, _ := os.Executable()
		name := "ds"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		cmd := exec.Command(filepath.Join(filepath.Dir(exe), name), "daemon")
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "DEVSTACK_HOME="+home)
		hide(cmd)
		if er := os.MkdirAll(home, 0700); er != nil {
			r.Error = er.Error()
			return
		}
		log, er := os.OpenFile(filepath.Join(home, "daemon.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if er != nil {
			r.Error = er.Error()
			return
		}
		defer log.Close()
		cmd.Stderr = log
		cmd.Stdout = log
		if err = cmd.Start(); err != nil {
			r.Error = err.Error()
			return
		}
		go cmd.Wait()
		for i := 0; i < 150; i++ {
			time.Sleep(100 * time.Millisecond)
			c, key, err = connect(home)
			if err == nil {
				break
			}
		}
		if err != nil {
			r.Error = fmt.Sprintf("Không kết nối được, xem daemon.log: %v", err)
			return
		}
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Minute))
	if err = json.NewEncoder(c).Encode(request{key, args}); err == nil {
		err = json.NewDecoder(c).Decode(&r)
	}
	if err != nil {
		r.Error = err.Error()
	}
	return
}
