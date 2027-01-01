package stack

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed catalog.json
var catalogData []byte

type Package struct {
	Kind, Version, URL, SHA string
	Installed, Newer        bool
	Cached                  int64
}

func (p Package) ID() string  { return p.Kind + "@" + p.Version }
func (p Package) exe() string { return p.executable(runtime.GOOS) }
func (p Package) executable(platform string) string {
	switch p.Kind {
	case "adminer":
		return "adminer.php"
	case "bun", "mailpit", "meilisearch", "minio", "memcached":
		if platform == "windows" {
			return p.Kind + ".exe"
		}
		return p.Kind
	case "composer":
		return "composer.phar"
	case "pnpm":
		return filepath.FromSlash("bin/pnpm.cjs")
	case "yarn":
		return filepath.FromSlash("bin/yarn.js")
	}
	name := map[string]string{"nginx": "nginx", "apache": "bin/httpd", "mariadb": "bin/mariadbd", "postgres": "bin/postgres", "redis": "redis-server", "mongodb": "bin/mongod", "mongosh": "bin/mongosh", "mongotools": "bin/mongodump", "node": "node", "git": "cmd/git", "heidi": "heidisql", "php": "php-cgi", "caddy": "caddy", "mysql": "bin/mysqld"}[p.Kind]
	if platform == "windows" {
		name += ".exe"
	}
	return filepath.FromSlash(name)
}
func (e *Engine) binary(p Package) string { return e.path("bin", p.Kind, p.Version, p.exe()) }
func exists(f string) bool                { s, err := os.Stat(f); return err == nil && s.Mode().IsRegular() }
func (e *Engine) packages() []Package {
	var ps []Package
	if err := json.Unmarshal(catalogData, &ps); err != nil {
		panic(err)
	}
	known := map[string]bool{}
	for i, p := range ps {
		ps[i].Installed = exists(e.binary(p))
		if st, err := os.Lstat(e.path("packages", p.cacheName())); err == nil && st.Mode().IsRegular() {
			ps[i].Cached = st.Size()
		}
		known[p.ID()] = true
	}
	for _, kind := range []string{"php", "caddy", "mysql", "node", "git", "composer", "heidi", "pnpm", "yarn", "nginx", "apache", "mariadb", "postgres", "redis", "mongodb", "mongosh", "mongotools", "bun", "adminer", "mailpit", "meilisearch", "minio", "memcached"} {
		dirs, _ := os.ReadDir(e.path("bin", kind))
		for _, d := range dirs {
			p := Package{Kind: kind, Version: d.Name(), Installed: true}
			if d.IsDir() && verRE.MatchString(p.Version) && !known[p.ID()] && exists(e.binary(p)) {
				ps = append(ps, p)
			}
		}
	}
	for i, p := range ps {
		if p.Installed {
			continue
		}
		for _, q := range ps {
			if q.Kind == p.Kind && q.Installed && versionGreater(p.Version, q.Version) {
				ps[i].Newer = true
			}
		}
	}
	return ps
}
func (e *Engine) install(id string) error {
	if strings.HasPrefix(id, "mongodb@") {
		for _, dep := range []string{"mongosh@2.5.8", "mongotools@100.13.0"} {
			if err := e.install(dep); err != nil {
				return err
			}
		}
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return errors.New("Kho tải tự động dành cho Windows x64")
	}
	for _, p := range e.packages() {
		if p.ID() != id || p.URL == "" {
			continue
		}
		if p.Installed {
			return nil
		}
		zipPath := e.path("packages", p.cacheName())
		defer e.progress.Store(nil)
		e.setProgress("Kiểm tra " + id)
		if exists(zipPath) && !validCache(zipPath, p.SHA) {
			if err := os.Rename(zipPath, zipPath+"."+token()[:8]+".bad"); err != nil {
				return err
			}
		}
		if !exists(zipPath) {
			client := http.Client{Timeout: 12 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 8 || r.URL.Scheme != "https" {
					return errors.New("Chuyển hướng không hợp lệ")
				}
				return nil
			}}
			resp, err := client.Get(p.URL)
			if err != nil {
				return err
			}
			if resp.StatusCode == 404 && p.Kind == "php" {
				resp.Body.Close()
				resp, err = client.Get(strings.Replace(p.URL, "/releases/", "/releases/archives/", 1))
				if err != nil {
					return err
				}
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				return fmt.Errorf("%s: %s", p.ID(), resp.Status)
			}
			f, err := os.CreateTemp(e.path("packages"), ".download-*")
			if err != nil {
				return err
			}
			defer os.Remove(f.Name())
			h := sha256.New()
			_, err = io.Copy(io.MultiWriter(f, h, &downloadMeter{engine: e, id: id, total: resp.ContentLength}), io.LimitReader(resp.Body, 1024<<20))
			ce := f.Close()
			if err != nil {
				return err
			}
			if ce != nil {
				return ce
			}
			if fmt.Sprintf("%x", h.Sum(nil)) != p.SHA {
				return errors.New("Sai SHA-256, tải xuống bị hủy")
			}
			if err = os.Rename(f.Name(), zipPath); err != nil {
				return err
			}
		}
		e.setProgress("Xác minh và cài " + id)
		if err := e.unpack(p, zipPath); err != nil {
			return err
		}
		if p.Kind == "php" {
			_, err := preparePHP(e.home, e.path("bin", "php", p.Version))
			return err
		}
		return nil
	}
	return fmt.Errorf("Không có %s trong catalog", id)
}
func (e *Engine) unpack(p Package, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != p.SHA {
		return fmt.Errorf("Sai SHA-256, kiểm tra %s", path)
	}
	if _, err = f.Seek(0, 0); err != nil {
		return err
	}
	parent := e.path("bin", p.Kind)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	switch filepath.Ext(p.URL) {
	case ".phar", ".exe", ".php":
		out, er := os.OpenFile(filepath.Join(stage, p.executable("windows")), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if er != nil {
			return er
		}
		_, er = io.Copy(out, f)
		ce := out.Close()
		if er != nil {
			return er
		}
		if ce != nil {
			return ce
		}
	case ".tgz":
		if err = untar(f, stage); err != nil {
			return err
		}
	default:
		z, err := zip.NewReader(f, n)
		if err != nil {
			return err
		}
		var total uint64
		for _, item := range z.File {
			name := item.Name
			if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || item.Mode()&os.ModeSymlink != 0 || item.UncompressedSize64 > 2<<30 {
				return errors.New("Mục ZIP không an toàn")
			}
			if p.Kind == "mongodb" && strings.HasSuffix(strings.ToLower(name), ".pdb") {
				continue
			}
			total += item.UncompressedSize64
			if total > 3<<30 {
				return errors.New("ZIP quá lớn")
			}
			if p.Kind == "bun" || p.Kind == "mysql" || p.Kind == "node" || web(p.Kind) || extra(p.Kind) || p.Kind == "mongosh" || p.Kind == "mongotools" {
				_, name, _ = strings.Cut(name, "/")
				if name == "" {
					continue
				}
			}
			if !filepath.IsLocal(name) {
				return errors.New("Tên tệp không hợp lệ")
			}
			if item.FileInfo().IsDir() {
				continue
			}
			out := filepath.Join(stage, name)
			if err = os.MkdirAll(filepath.Dir(out), 0700); err != nil {
				return err
			}
			in, err := item.Open()
			if err != nil {
				return err
			}
			dst, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
			if err != nil {
				in.Close()
				return err
			}
			_, err = io.Copy(dst, in)
			ce := dst.Close()
			in.Close()
			if err != nil {
				return err
			}
			if ce != nil {
				return ce
			}
		}
	}
	// HeidiSQL's portable ZIP already contains portable.lock. Never
	// create an empty settings file over bundled or user settings.
	if p.Kind == "heidi" && !exists(filepath.Join(stage, "portable.lock")) && !exists(filepath.Join(stage, "portable_settings.txt")) {
		if err = os.WriteFile(filepath.Join(stage, "portable.lock"), nil, 0600); err != nil {
			return err
		}
	}
	if !exists(filepath.Join(stage, p.executable("windows"))) {
		return errors.New("Thiếu chương trình trong ZIP")
	}
	return os.Rename(stage, filepath.Join(parent, p.Version))
}
func (p Package) cacheName() string { return p.ID() + filepath.Ext(p.URL) }
func untar(in io.Reader, stage string) error {
	gz, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		name, ok := strings.CutPrefix(h.Name, "package/")
		total += h.Size
		if !ok || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || h.Typeflag != tar.TypeReg || h.Size < 0 || total > 1<<30 {
			return errors.New("Gói npm không hợp lệ")
		}
		path := filepath.Join(stage, name)
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, tr)
		ce := f.Close()
		if err != nil {
			return err
		}
		if ce != nil {
			return ce
		}
	}
}
