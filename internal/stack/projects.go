package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Discovery reads metadata only. An unregistered folder must never start a script.
func (e *Engine) discover() []Project {
	dirs, _ := os.ReadDir(e.path("www"))
	var out []Project
	c, _ := load(e.home)
	registered := map[string]bool{}
	for _, p := range c.Projects {
		registered[p.Name] = true
	}
	php, _ := preferred(e.home, "php", "")
	if php == "" {
		php = "8.4.29"
	}
	node, _ := preferred(e.home, "node", "")
	if node == "" {
		node = "24.24.0"
	}
	for _, d := range dirs {
		name := d.Name()
		if !d.IsDir() || registered[name] || !validName(name) {
			continue
		}
		path := e.path("www", name)
		if _, err := os.Lstat(filepath.Join(path, "devstack.yaml")); !os.IsNotExist(err) {
			continue
		}
		p := Project{Name: name, Domain: name + c.DomainSuffix, HTTPS: true, Runtime: "php", PHP: php}
		if detectEntry(path, &p, node) {
			out = append(out, p)
		}
	}
	return out
}

func detectEntry(path string, p *Project, node string) bool {
	for _, root := range []string{"public", "web", "htdocs"} {
		if st, err := os.Lstat(filepath.Join(path, root)); err == nil && st.IsDir() && (exists(filepath.Join(path, root, "index.php")) || exists(filepath.Join(path, root, "index.html"))) {
			p.Root = root
			break
		}
	}
	if p.Root == "" {
		p.Node = node
		p.PHP = ""
		p.Runtime = "node"
		p.Root = "public"
		if !exists(filepath.Join(path, "server.js")) {
			file := filepath.Join(path, "package.json")
			if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
				return false
			}
			b, err := os.ReadFile(file)
			var m struct{ Scripts map[string]string }
			if err != nil || json.Unmarshal(b, &m) != nil {
				return false
			}
			if m.Scripts["dev"] != "" {
				p.Script = "dev"
			} else if m.Scripts["start"] != "" {
				p.Script = "start"
			} else {
				return false
			}
		}
	} else if exists(filepath.Join(path, "package.json")) {
		p.Node = node
	}
	return true
}

func starter(kind, domain string) (map[string]string, error) {
	files := map[string]string{}
	deps := map[string]string{}
	dev := "node server.js"
	switch kind {
	case "express":
		deps["express"] = "^5.1.0"
		files["server.js"] = "const app=require('express')();\napp.get('/',(_,res)=>res.send('DevStack · Express'));\napp.listen(Number(process.env.PORT||3000),'127.0.0.1');\n"
	case "vue", "react":
		deps["vite"] = "^7.3.1"
		dev = "vite"
		files["vite.config.mjs"] = fmt.Sprintf("export default {server:{host:'127.0.0.1',port:Number(process.env.PORT||5173),strictPort:true,allowedHosts:[%q]}}\n", domain)
		files["index.html"] = `<!doctype html><meta charset="utf-8"><title>DevStack</title><div id="app"></div><script type="module" src="/main.js"></script>`
		if kind == "vue" {
			deps["vue"] = "^3.5.24"
			files["main.js"] = "import {createApp,h} from 'vue'\ncreateApp({render:()=>h('h1','DevStack · Vue')}).mount('#app')\n"
		} else {
			deps["react"] = "^19.2.0"
			deps["react-dom"] = "^19.2.0"
			files["main.js"] = "import React from 'react'\nimport {createRoot} from 'react-dom/client'\ncreateRoot(document.getElementById('app')).render(React.createElement('h1',null,'DevStack · React'))\n"
		}
	case "next":
		deps["next"] = "^16.1.0"
		deps["react"] = "^19.2.0"
		deps["react-dom"] = "^19.2.0"
		dev = "next dev --hostname 127.0.0.1"
		files["pages/index.jsx"] = "export default function Home(){return <h1>DevStack · Next.js</h1>}\n"
		files["next.config.mjs"] = fmt.Sprintf("export default {allowedDevOrigins:[%q]}\n", domain)
	case "nuxt":
		deps["nuxt"] = "^4.2.0"
		deps["vue"] = "^3.5.24"
		deps["vue-router"] = "^4.6.0"
		dev = "nuxt dev --host 127.0.0.1"
		files["app/app.vue"] = "<template><h1>DevStack · Nuxt</h1></template>\n"
		files["nuxt.config.ts"] = fmt.Sprintf("export default defineNuxtConfig({vite:{server:{allowedHosts:[%q]}}})\n", domain)
	default:
		return nil, errors.New("Mẫu không hợp lệ")
	}
	b, err := json.MarshalIndent(map[string]any{"private": true, "scripts": map[string]string{"dev": dev}, "dependencies": deps}, "", "  ")
	files["package.json"] = string(b) + "\n"
	files[".gitignore"] = "node_modules/\n.env\n.next/\n.nuxt/\n.output/\ndist/\n"
	return files, err
}

// Build in a fresh directory; do not install packages into an existing project.
func (e *Engine) quick(kind string, p Project) error {
	if p.External != "" {
		return errors.New("Chỉ tạo mẫu trong www")
	}
	if !validName(p.Name) {
		return errors.New("Tên dự án không hợp lệ")
	}
	if p.Domain == "" {
		p.Domain = p.Name + domainSuffix(e.home)
	}
	if !domainRE.MatchString(p.Domain) {
		return errors.New("Tên miền không hợp lệ")
	}
	dest := e.path("www", p.Name)
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("Thư mục đã tồn tại. Dùng chức năng quét www")
	}
	cfg, err := load(e.home)
	if err != nil {
		return err
	}
	for _, v := range cfg.Projects {
		if v.Domain == p.Domain {
			return errors.New("Tên miền đã được dùng")
		}
	}
	tmp, err := os.MkdirTemp(e.path("tmp"), "project-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, p.Name)
	if err = os.Mkdir(stage, 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	p.Root = "public"
	if kind == "laravel" || kind == "wordpress" || kind == "symfony" || kind == "codeigniter" {
		p.Runtime = "php"
		p.Script = ""
		php, err := preferred(e.home, "php", p.PHP)
		if err != nil {
			return err
		}
		p.PHP = php
		comp, err := preferred(e.home, "composer", "")
		if err != nil {
			return err
		}
		d := e.path("bin", "php", php)
		ini, err := phpConfig(e.home, d, "")
		if err != nil {
			return err
		}
		args := []string{"-c", ini, e.path("bin", "composer", comp, "composer.phar"), "create-project", "--prefer-dist", "--no-interaction", "--no-plugins"}
		if kind == "wordpress" {
			p.Root = "htdocs"
			args = append(args, "--no-scripts", "johnpbloch/wordpress-core", "htdocs")
		} else if kind == "symfony" {
			// Symfony Flex is needed to install the public front controller.
			args = append(args[:len(args)-1], "symfony/skeleton", ".")
		} else if kind == "codeigniter" {
			args = append(args, "codeigniter4/appstarter", ".")
		} else {
			args = append(args, "laravel/laravel", ".")
		}
		cmd = exec.CommandContext(ctx, filepath.Join(d, exeName("php")), args...)
		cmd.Env = append(os.Environ(), "PATH="+d+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		files, err := starter(kind, p.Domain)
		if err != nil {
			return err
		}
		p.Runtime = "node"
		p.PHP = ""
		p.Script = "dev"
		v, err := preferred(e.home, "node", p.Node)
		if err != nil {
			return err
		}
		p.Node = v
		for name, data := range files {
			path := filepath.Join(stage, name)
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			if err = writeFile(path, []byte(data)); err != nil {
				return err
			}
		}
		d := e.path("bin", "node", v)
		cmd = exec.CommandContext(ctx, filepath.Join(d, exeName("node")), filepath.Join(d, "node_modules", "npm", "bin", "npm-cli.js"), "install", "--no-audit", "--no-fund")
		cmd.Env = append(os.Environ(), "PATH="+d+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	log, err := os.OpenFile(e.log("quick"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd.Dir = stage
	cmd.Stderr = log
	cmd.Stdout = log
	hide(cmd)
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("Cài %s thất bại (%w), xem logs/quick.log", kind, err)
	}
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("Thư mục đích đã thay đổi")
	}
	if err = os.Rename(stage, dest); err != nil {
		return err
	}
	if err = e.saveProject(p, true); err != nil {
		return fmt.Errorf("Đã tạo tệp ở www/%s, chưa đăng ký: %w", p.Name, err)
	}
	return nil
}
