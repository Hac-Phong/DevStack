package stack

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

//go:embed localhost.php
var landing string

func (c Config) local() bool {
	for _, p := range c.Projects {
		if p.Alias && c.LocalMode != "off" {
			return true
		}
	}
	return c.LocalMode == "always" || (c.LocalMode == "auto" && len(c.Projects) == 0)
}

// Fields not present in 0.8.5 are filled in memory only.
func (c *Config) localDefaults(home string) {
	if c.LocalMode == "" {
		c.LocalMode = "auto"
	}
	if c.LocalPHP == "" {
		c.LocalPHP = globals(home)["php"]
		if !verRE.MatchString(c.LocalPHP) {
			if v, err := preferred(home, "php", ""); err == nil {
				c.LocalPHP = v
			} else {
				c.LocalPHP = "8.4.29"
			}
		}
	}
	if c.PHPProfile == "" {
		c.PHPProfile = "balanced"
		if c.PHPWorkers > 0 {
			c.PHPProfile = "custom"
		}
	}
	if c.PHPWorkers == 0 {
		c.PHPWorkers = 4
	}
	if c.PHPPort == 0 {
		c.PHPPort = 9000
		for c.PHPPort == c.HTTP || c.PHPPort == c.HTTPS || c.PHPPort == c.DBPort {
			c.PHPPort++
		}
	}
}

func LocalAddress(c Config, tls bool) string {
	scheme, port, standard := "http", c.HTTP, 80
	if tls {
		scheme, port, standard = "https", c.HTTPS, 443
	}
	u := scheme + "://localhost"
	if port != standard {
		u += ":" + strconv.Itoa(port)
	}
	return u + "/"
}

func (e *Engine) dashboard(c Config) error {
	dir := e.path("run", "localhost")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	t, err := template.New("localhost").Parse(landing)
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err = t.Execute(&html, c); err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "index.php"), html.Bytes())
}

// Explicit routes keep the other projects' trees out of the shared web root.
// Serve the fallback from run, leaving all files in www owned by the user.
func (e *Engine) localSite(b *strings.Builder, c Config, upstream string) {
	if !c.local() {
		return
	}
	fmt.Fprintf(b, `(devstack_local) {
 bind 127.0.0.1
 route {
  root * "%s"
%s  @index {
   path /
   file /index.php /index.html
  }
  rewrite @index {file_match.relative}
  @home path / /_devstack
  handle @home {
   root * "%s"
   rewrite * /index.php
   php_fastcgi %s
  }
  @script {
   path_regexp php ^/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*[.]php$
   file {path}
  }
  php_fastcgi @script %s
  @asset path_regexp asset ^/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*[.](html?|css|js|mjs|png|jpe?g|gif|ico|webp|svg|woff2?)$
  file_server @asset
  respond 404
 }
 log
}
http://localhost:%d, http://127.0.0.1:%d {
 import devstack_local
}
`, filepath.ToSlash(e.path("www")), c.aliases(), filepath.ToSlash(e.path("run", "localhost")), upstream, upstream, c.HTTP, c.HTTP)
	if c.LocalTLS {
		fmt.Fprintf(b, "https://localhost:%d {\n tls internal\n import devstack_local\n}\n", c.HTTPS)
	}
}
