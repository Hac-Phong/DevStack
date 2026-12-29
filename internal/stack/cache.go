package stack

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"time"
)

func validCache(file, digest string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && fmt.Sprintf("%x", h.Sum(nil)) == digest
}

type downloadMeter struct {
	engine   *Engine
	id       string
	total, n int64
	last     time.Time
}

func (e *Engine) setProgress(s string) { e.progress.Store(&s) }
func (m *downloadMeter) Write(b []byte) (int, error) {
	m.n += int64(len(b))
	if time.Since(m.last) > 200*time.Millisecond {
		m.last = time.Now()
		text := fmt.Sprintf("%s · %.1f MiB", m.id, float64(m.n)/(1<<20))
		if m.total > 0 {
			text += fmt.Sprintf(" · %d%%", 100*m.n/m.total)
		}
		m.engine.setProgress(text)
	}
	return len(b), nil
}

func (e *Engine) cleanCache() (string, error) {
	var freed int64
	for _, p := range e.packages() {
		if p.URL == "" || !p.Installed || p.Cached <= 0 {
			continue
		}
		f := e.path("packages", p.cacheName())
		if !validCache(f, p.SHA) {
			continue
		}
		if err := os.Remove(f); err != nil {
			return "", err
		}
		freed += p.Cached
	}
	return fmt.Sprintf("Đã dọn %.1f MiB bộ cài lưu tạm", float64(freed)/(1<<20)), nil
}
