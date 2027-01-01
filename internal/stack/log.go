package stack

import (
	"os"
	"sync"
	"time"
)

const logLimit = 8 << 20

// os/exec uses one copy goroutine when stdout and stderr share this writer.
// Only read tail after Wait, so diagnostics cannot pick up a previous run.
type serviceLog struct {
	mu    sync.Mutex
	file  *os.File
	size  int64
	tail  []byte
	retry time.Time
}

func openServiceLog(path string) (*serviceLog, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &serviceLog{file: f, size: st.Size()}, nil
}

func (l *serviceLog) Write(b []byte) (int, error) {
	// Multiple FastCGI workers can write to this log concurrently.
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(b)) > logLimit && time.Now().After(l.retry) {
		path := l.file.Name()
		l.file.Close()
		if err := os.Rename(path, path+".old"); err != nil {
			// A Windows reader can block rename. Keep logging and retry later.
			l.retry = time.Now().Add(time.Second * 5)
		} else {
			l.size = 0
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return 0, err
		}
		l.file = f
	}
	const keep = 8192
	if len(b) >= keep {
		l.tail = append(l.tail[:0], b[len(b)-keep:]...)
	} else {
		if extra := len(l.tail) + len(b) - keep; extra > 0 {
			l.tail = l.tail[:copy(l.tail, l.tail[extra:])]
		}
		l.tail = append(l.tail, b...)
	}
	n, err := l.file.Write(b)
	l.size += int64(n)
	return n, err
}
