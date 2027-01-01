package stack

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"slices"
	"sync"
	"time"
)

func (c Config) workerLimits() (int, int) {
	switch c.PHPProfile {
	case "eco":
		return 1, 1
	case "performance":
		return 2, 8
	case "custom":
		return 1, max(1, min(8, c.PHPWorkers))
	default:
		return 1, 4
	}
}

type phpWorker struct {
	cmd     *exec.Cmd
	address string
	done    chan struct{}
	busy    bool
	last    time.Time
}

func (w *phpWorker) exited() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

func (w *phpWorker) stop() {
	_ = w.cmd.Process.Kill()
	<-w.done
}

// Caddy connects to one stable loopback address per group. It opens one
// connection per FastCGI request, so we can scale without reloading routes.
type phpPool struct {
	mu                 sync.Mutex
	listener           net.Listener
	template           *exec.Cmd
	workers            []*phpWorker
	min, max           int
	requests, restarts uint64
	stopped            chan struct{}
	slots              chan struct{}
	pending            chan struct{}
	wg                 sync.WaitGroup
	lastError          string
}

func (p *phpPool) spawn() error {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	address := l.Addr().String()
	t := p.template
	args := slices.Clone(t.Args[1:])
	args[1] = address
	cmd := exec.Command(t.Path, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = t.Dir, t.Env, t.WaitDelay
	cmd.Stdout, cmd.Stderr = t.Stdout, t.Stderr
	prepareTree(cmd)
	hide(cmd)
	l.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	closeTree, err := ownTree(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	w := &phpWorker{cmd: cmd, address: address, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); closeTree(); close(w.done) }()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-w.done:
			return fmt.Errorf("PHP worker đã thoát (%s)", cmd.ProcessState)
		case <-time.After(25 * time.Millisecond):
		}
		conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			w.last = time.Now()
			p.workers = append(p.workers, w)
			p.lastError = ""
			return nil
		}
	}
	w.stop()
	return errors.New("PHP worker không mở được cổng")
}

func newPHPPool(s Service, t *exec.Cmd) (*phpPool, error) {
	l, err := net.Listen("tcp4", addr(s.Ports[0]))
	if err != nil {
		return nil, err
	}
	p := &phpPool{listener: l, template: t, min: s.MinWorkers, max: s.MaxWorkers, stopped: make(chan struct{}), slots: make(chan struct{}, s.MaxWorkers), pending: make(chan struct{}, 128)}
	for range p.min {
		if err = p.spawn(); err != nil {
			p.close()
			return nil, err
		}
	}
	p.wg.Add(2)
	go p.accept()
	go func() {
		defer p.wg.Done()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-p.stopped:
				return
			case now := <-tick.C:
				p.maintain(now)
			}
		}
	}()
	return p, nil
}

func (p *phpPool) maintain(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.stopped:
		return
	default:
	}
	target := len(p.workers)
	for i := len(p.workers) - 1; i >= 0; i-- {
		w := p.workers[i]
		if w.exited() {
			p.workers = slices.Delete(p.workers, i, i+1)
			p.restarts++
		} else if target > p.min && !w.busy && now.Sub(w.last) >= time.Minute {
			w.stop()
			p.workers = slices.Delete(p.workers, i, i+1)
			target--
		}
	}
	for len(p.workers) < max(p.min, target) {
		if err := p.spawn(); err != nil {
			p.lastError = err.Error()
			return
		}
	}
}

func (p *phpPool) accept() {
	defer p.wg.Done()
	for {
		c, err := p.listener.Accept()
		if err != nil {
			return
		}
		select {
		case p.pending <- struct{}{}:
			p.wg.Add(1)
			go func() { defer p.wg.Done(); defer func() { <-p.pending }(); p.forward(c) }()
		default:
			c.Close()
		}
	}
}

func (p *phpPool) acquire() *phpWorker {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.stopped:
		return nil
	default:
	}
	p.requests++
	for i := len(p.workers) - 1; i >= 0; i-- {
		if p.workers[i].exited() {
			p.workers = slices.Delete(p.workers, i, i+1)
			p.restarts++
		}
	}
	for _, w := range p.workers {
		if !w.busy {
			w.busy = true
			return w
		}
	}
	if len(p.workers) >= p.max {
		return nil
	}
	if err := p.spawn(); err != nil {
		p.lastError = err.Error()
		return nil
	}
	w := p.workers[len(p.workers)-1]
	w.busy = true
	return w
}

func (p *phpPool) forward(client net.Conn) {
	defer client.Close()
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-p.stopped:
			client.Close()
		case <-finished:
		}
	}()
	// Ignore TCP readiness checks. Do not buffer uploads or responses.
	var header [8]byte
	client.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(client, header[:]); err != nil || header[0] != 1 || header[1] != 1 {
		return
	}
	client.SetReadDeadline(time.Time{})
	select {
	case p.slots <- struct{}{}:
	case <-p.stopped:
		return
	}
	defer func() { <-p.slots }()
	w := p.acquire()
	if w == nil {
		return
	}
	defer func() { p.mu.Lock(); w.busy = false; w.last = time.Now(); p.mu.Unlock() }()
	backend, err := net.DialTimeout("tcp4", w.address, time.Second)
	if err != nil {
		return
	}
	defer backend.Close()
	if _, err = backend.Write(header[:]); err != nil {
		return
	}
	sent := make(chan struct{})
	go func() {
		_, _ = io.Copy(backend, client)
		_ = backend.(*net.TCPConn).CloseWrite()
		close(sent)
	}()
	_, _ = io.Copy(client, backend)
	client.Close()
	backend.Close()
	<-sent
}

func (p *phpPool) close() {
	close(p.stopped)
	p.listener.Close()
	p.mu.Lock()
	for _, w := range p.workers {
		w.stop()
	}
	p.mu.Unlock()
	p.wg.Wait()
}

func (p *phpPool) snapshot(s *Service) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s.Requests, s.Restarts = p.requests, p.restarts
	for _, w := range p.workers {
		if w.exited() {
			continue
		}
		s.PIDs = append(s.PIDs, w.cmd.Process.Pid)
		if w.busy {
			s.BusyWorkers++
		}
	}
	if len(s.PIDs) > 0 {
		s.PID = s.PIDs[0]
	} else {
		s.State = "unhealthy"
		s.Detail = "Đang khôi phục PHP worker"
	}
	if p.lastError != "" {
		s.Detail = p.lastError
	}
}
