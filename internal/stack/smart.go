package stack

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func domainSuffix(home string) string {
	var settings Settings
	if readYAML(filepath.Join(home, "config", "settings.yaml"), &settings) == nil && allowedSuffix(settings.DomainSuffix) {
		return settings.DomainSuffix
	}
	return ".test"
}
func allowedSuffix(s string) bool {
	return slices.Contains([]string{".test", ".dev.test", ".local", ".localhost"}, s)
}

// Automatic sites are derived in memory. Only an explicit edit creates
// devstack.yaml. Never launch npm or expose the repository root on discovery.
func (c *Config) smartSites(home string, dirs []os.DirEntry, linked []Project) {
	used := map[int]bool{c.PHPPort: true, c.HTTP: true, c.HTTPS: true, c.DBPort: true, c.Upstream: true, c.LANPort: true}
	names, domains := map[string]bool{}, map[string]bool{}
	reserve := func(p Project) { names[p.Name] = true; domains[p.Domain] = true; used[p.Port] = true }
	for _, p := range c.Projects {
		reserve(p)
	}
	for _, p := range linked {
		reserve(p)
	}
	for _, d := range dirs {
		name := d.Name()
		if !d.IsDir() || d.Type()&os.ModeSymlink != 0 || !validName(name) || names[name] || domains[name+c.DomainSuffix] {
			continue
		}
		path := filepath.Join(home, "www", name)
		if _, err := os.Lstat(filepath.Join(path, "devstack.yaml")); !os.IsNotExist(err) {
			continue
		}
		p := Project{Name: name, Runtime: "php", PHP: c.LocalPHP, Domain: name + c.DomainSuffix, HTTPS: c.DomainTLS, Automatic: true, Alias: true}
		for _, root := range []string{"public", "web", "htdocs"} {
			dir := filepath.Join(path, root)
			if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
				continue
			}
			for _, file := range []string{"index.php", "index.html"} {
				if st, err := os.Lstat(filepath.Join(dir, file)); err == nil && st.Mode().IsRegular() {
					p.Root = root
					break
				}
			}
			if p.Root != "" {
				break
			}
		}
		if p.Root == "" {
			continue
		}
		// Stable across rescans and insertion of earlier names.
		base := int(crc32.ChecksumIEEE([]byte(name)) % 20000)
		for i := range 20000 {
			port := 20000 + (base+i)%20000
			if !used[port] && !c.reserved(port) {
				p.Port = port
				break
			}
		}
		if p.Port == 0 {
			continue
		}
		reserve(p)
		c.Projects = append(c.Projects, p)
	}
}

func hostProjects(c Config) []Project {
	var list []Project
	for _, p := range c.Projects {
		if !strings.HasSuffix(p.Domain, ".localhost") {
			list = append(list, p)
		}
	}
	slices.SortFunc(list, func(a, b Project) int { return strings.Compare(a.Domain, b.Domain) })
	return list
}

func hostsDelta(path string, c Config) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	next, err := hostsContent(old, hostProjects(c))
	if err != nil {
		return false, err
	}
	return !bytes.Equal(old, next), nil
}

func (e *Engine) syncDomains() {
	c, err := load(e.home)
	if err != nil {
		return
	}
	if web := e.running["caddy"]; web != nil && !slices.Equal(c.Projects, web.webConfig.Projects) {
		old := web.webConfig
		// Never launch a new or edited user script just because a file changed.
		safe := true
		for _, p := range c.Projects {
			if !p.Automatic && !slices.Contains(old.Projects, p) {
				safe = false
				break
			}
		}
		if safe {
			if err = e.reconcile(old); err != nil {
				e.event("caddy", err.Error())
			} else {
				e.event("caddy", "Đã đồng bộ tuyến tên miền")
			}
		}
	}
	if !c.AutoHosts {
		e.lastHosts = ""
		return
	}
	key := fingerprint([]byte(fmt.Sprint(hostProjects(c))))
	if key == e.lastHosts {
		return
	}
	e.lastHosts = key
	changed, err := hostsDelta(hostsPath(), c)
	if err == nil && changed {
		_, err = applyHosts(hostsPath(), hostProjects(c))
		if err == nil {
			e.event("hosts", "Đã đồng bộ tên miền")
		}
	}
	if errors.Is(err, os.ErrPermission) {
		e.event("hosts", "Cần quyền ghi. Mở Dự án để đồng bộ một lần cho tất cả tên miền.")
	} else if err != nil {
		e.event("hosts", err.Error())
	}
}
