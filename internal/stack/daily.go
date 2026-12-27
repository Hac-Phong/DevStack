package stack

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func (e *Engine) schedule(version, schema, mode string) (string, error) {
	p := e.running["mysql"]
	if p == nil || p.spec.Version != version || !verRE.MatchString(version) {
		return "", errors.New("MySQL đã thay đổi, hãy tải lại")
	}
	if err := checkDBName(schema); err != nil {
		return "", err
	}
	file := e.path("config", "backup-"+version+".yaml")
	var list []string
	if err := readYAML(file, &list); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	enabled := slices.Contains(list, schema)
	if mode == "status" {
		if enabled {
			return "on", nil
		}
		return "off", nil
	}
	if mode != "on" && mode != "off" {
		return "", errors.New("Chọn bật hoặc tắt sao lưu")
	}
	if mode == "on" && !enabled {
		list = append(list, schema)
	}
	if mode == "off" {
		list = slices.DeleteFunc(list, func(v string) bool { return v == schema })
	}
	if err := writeYAML(file, list); err != nil {
		return "", err
	}
	return mode, nil
}

// Snapshot only while the managed daemon and the selected server are running.
func (e *Engine) daily(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reap()
	p := e.running["mysql"]
	if e.closing || e.backingUp || p == nil {
		return
	}
	s := p.spec
	var list []string
	if err := readYAML(e.path("config", "backup-"+s.Version+".yaml"), &list); err != nil {
		if !os.IsNotExist(err) {
			e.event("backup", "Không đọc được cấu hình sao lưu")
		}
		return
	}
	for _, schema := range list {
		if checkDBName(schema) != nil {
			continue
		}
		dir := e.path("backups", s.Version, schema)
		path := filepath.Join(dir, now.Format("2006-01-02")+".sql")
		if exists(path) {
			continue
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			e.event("backup", err.Error())
			continue
		}
		if e.running["mysql"] != p || e.closing {
			return
		}
		if mode, err := e.schedule(s.Version, schema, "status"); err != nil || mode != "on" {
			continue
		}
		e.backingUp = true
		e.mu.Unlock()
		_, err := e.dump(s, DBRequest{Action: "backup", Schema: schema}, path)
		e.mu.Lock()
		e.backingUp = false
		if err != nil {
			e.event("backup", "Lỗi sao lưu "+schema+" · "+err.Error())
			continue
		}
		e.event("backup", "Đã sao lưu "+path)
	}
}
func (e *Engine) scheduled(quit <-chan struct{}) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case now := <-tick.C:
			e.daily(now)
		case <-quit:
			return
		}
	}
}
