package stack

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func (e *Engine) frontend(s Service, c Config, exe string) ([]string, error) {
	dir := e.path("run", s.Kind)
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0700); err != nil {
		return nil, err
	}
	dest := filepath.Join(dir, "server.conf")
	if s.Kind == "nginx" {
		cfg := fmt.Sprintf(`daemon off;
worker_processes 1;
pid logs/nginx.pid;
error_log logs/error.log;
events { worker_connections 512; }
http {
 access_log logs/access.log;
 client_body_temp_path body;
 proxy_temp_path proxy;
 fastcgi_temp_path fcgi;
 scgi_temp_path scgi;
 uwsgi_temp_path uwsgi;
 map $http_upgrade $connection_upgrade { default upgrade; '' close; }
 server {
  listen 127.0.0.1:%d;
  location / {
   proxy_pass http://127.0.0.1:%d;
   proxy_http_version 1.1;
   proxy_set_header Host $http_host;
   proxy_set_header Upgrade $http_upgrade;
   proxy_set_header Connection $connection_upgrade;
  }
 }
}
`, c.HTTP, c.Upstream)
		return []string{"-p", filepath.ToSlash(dir) + "/", "-c", filepath.ToSlash(dest)}, writeFile(dest, []byte(cfg))
	}
	root := filepath.Dir(filepath.Dir(exe))
	mods := filepath.Join(root, "modules")
	names := []string{"authz_core", "proxy", "proxy_http"}
	if runtime.GOOS != "windows" {
		names = append(names, "mpm_event")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "ServerRoot \"%s\"\nServerName localhost\nListen 127.0.0.1:%d\nPidFile logs/httpd.pid\nErrorLog logs/error.log\n", filepath.ToSlash(dir), c.HTTP)
	for _, mod := range names {
		fmt.Fprintf(&b, "LoadModule %s_module \"%s/mod_%s.so\"\n", mod, filepath.ToSlash(mods), mod)
	}
	fmt.Fprintf(&b, "ProxyRequests Off\nProxyPreserveHost On\nProxyPass / http://127.0.0.1:%d/ upgrade=websocket\nProxyPassReverse / http://127.0.0.1:%d/\n<Location />\n Require all granted\n</Location>\n", c.Upstream, c.Upstream)
	return []string{"-X", "-f", dest}, writeFile(dest, []byte(b.String()))
}
func (e *Engine) shareSite(b *strings.Builder, c Config, upstream map[string]string) {
	if c.LANProject == "" {
		return
	}
	for _, p := range c.Projects {
		if p.Name != c.LANProject {
			continue
		}
		fmt.Fprintf(b, "http://%s:%d {\n bind %s\n", c.LANIP, c.LANPort, c.LANIP)
		if p.Runtime == "node" {
			fmt.Fprintf(b, " reverse_proxy %s\n", addr(p.Port))
		} else {
			fmt.Fprintf(b, " root * \"%s\"\n @private path_regexp private (^|/)[.]|/devstack[.]yaml$\n respond @private 404\n php_fastcgi %s\n file_server\n", filepath.ToSlash(filepath.Join(p.Directory(e.home), p.Root)), upstream[p.Name])
		}
		b.WriteString(" log\n}\n")
	}
}
func (c Config) aliases() string {
	var b strings.Builder
	for _, p := range c.Projects {
		if !p.Alias {
			continue
		}
		scheme, port := "http", c.HTTP
		if web(c.Web) {
			port = c.OriginalHTTP
		}
		if p.HTTPS {
			scheme, port = "https", c.HTTPS
		}
		fmt.Fprintf(&b, "  @alias_%s path /%s /%s/*\n  route @alias_%s {\n   uri strip_prefix /%s\n   redir %s://%s:%d{uri} 302\n  }\n", p.Name, p.Name, p.Name, p.Name, p.Name, scheme, p.Domain, port)
	}
	return b.String()
}
