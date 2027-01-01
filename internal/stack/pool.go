package stack

import (
	"os"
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
			out = append(out, Service{ID: id, Kind: "php", Version: version, Ports: []int{port}, iniHash: k.ini})
			if share {
				groups[k] = i
			}
		}
		s := &out[i]
		if name != "" {
			s.Members = append(s.Members, name)
		}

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
	for i, s := range out {
		if s.Kind == "php" {
			out[i].MinWorkers, out[i].MaxWorkers = c.workerLimits()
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
		upstream := addr(s.Ports[0])
		if s.ID == "php" {
			result[""] = upstream
		}
		for _, name := range s.Members {
			result[name] = upstream
		}
	}
	return result
}
