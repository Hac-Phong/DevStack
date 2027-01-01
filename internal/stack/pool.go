package stack

import (
	"os"
	"os/exec"
	"slices"
	"strings"
)

// runtimes is the single source for the manager, FastCGI routes and CLI.
// The first compatible service owns the group, with localhost taking priority.
// Keep each project's reserved port intact for later isolation.
func (e *Engine) runtimes(c Config) []Service {
	type key struct{ version, ini string }
	groups := map[key]int{}
	var out []Service
	addPHP := func(name, version, mode string, port int) {
		id := "php"
		if name != "" {
			id += "-" + name
		}
		b, err := os.ReadFile(e.path("config", "php-"+name+".ini"))
		custom := !os.IsNotExist(err)
		k := key{version: version}
		if custom {
			k.ini = fingerprint(b)
		}
		// Auto keeps custom configurations private. Shared requires an exact
		// match and explicit opt-in on both sides for customized projects.
		share := mode != "isolated" && (!custom || (mode == "shared" && err == nil))
		i, ok := groups[k]
		if !ok || !share {
			i = len(out)
			out = append(out, Service{ID: id, Kind: "php", Version: version, iniHash: k.ini})
			if share {
				groups[k] = i
			}
		}
		s := &out[i]
		if name != "" {
			s.Members = append(s.Members, name)
		}
		s.Ports = append(s.Ports, port)
	}
	if c.local() {
		addPHP("", c.LocalPHP, "auto", c.PHPPort)
	}
	for _, p := range c.Projects {
		if p.Runtime == "node" {
			out = append(out, Service{ID: "node-" + p.Name, Kind: "node", Version: p.Node, Ports: []int{p.Port}})
		} else {
			addPHP(p.Name, p.PHP, p.PHPMode, p.Port)
		}
	}
	limit := c.PHPWorkers
	if limit == 0 {
		limit = 2
	}
	for i, s := range out {
		if s.Kind == "php" {
			// The localhost landing page alone does not warrant an extra worker.
			n := max(1, min(limit, len(s.Members)))
			out[i].Ports = s.Ports[:n:n]
		}
	}
	return out
}

func (s Service) matchesID(id string) bool {
	return s.ID == id || s.Kind == "php" && strings.HasPrefix(id, "php-") && slices.Contains(s.Members, phpProject(id))
}

func (e *Engine) phpUpstreams(c Config) map[string]string {
	result := map[string]string{}
	for _, s := range e.runtimes(c) {
		if s.Kind != "php" {
			continue
		}
		var addresses []string
		for _, port := range s.Ports {
			addresses = append(addresses, addr(port))
		}
		upstream := strings.Join(addresses, " ")
		if len(addresses) > 1 {
			upstream += " {\n  lb_policy least_conn\n }"
		}
		if s.ID == "php" {
			result[""] = upstream
		}
		for _, name := range s.Members {
			result[name] = upstream
		}
	}
	return result
}

// A worker failure takes down the group so the existing recovery policy
// can restart all listeners together. Wait for all log writers before close.
func (p *process) waitWorkers() *exec.Cmd {
	if len(p.workers) == 0 {
		_ = p.cmd.Wait()
		return p.cmd
	}
	exited := make(chan *exec.Cmd, len(p.workers)+1)
	all := append([]*exec.Cmd{p.cmd}, p.workers...)
	for _, cmd := range all {
		go func() { _ = cmd.Wait(); exited <- cmd }()
	}
	first := <-exited
	for _, cmd := range all {
		if cmd != first {
			_ = cmd.Process.Kill()
		}
	}
	for range p.workers {
		<-exited
	}
	return first
}
