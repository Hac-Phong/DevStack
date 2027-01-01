package stack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func (p Project) Directory(home string) string {
	if p.External != "" {
		return p.External
	}
	return filepath.Join(home, "www", p.Name)
}
func under(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}
func checkExternal(home, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.HasPrefix(path, `\\`) || strings.ContainsAny(path, "\r\n\"{}") || under(home, path) || under(path, home) {
		return errors.New("Chọn thư mục dự án cục bộ bên ngoài DevStack, không chứa dấu ngoặc nhọn")
	}
	return nil
}

func linkedProjects(home string) ([]Project, error) {
	dir := filepath.Join(home, "config", "links")
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Project
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".yaml") || !f.Type().IsRegular() {
			continue
		}
		var p Project
		if err := readYAML(filepath.Join(dir, f.Name()), &p); err != nil {
			return nil, err
		}
		if !validName(p.Name) || p.Name+".yaml" != f.Name() || checkExternal(home, p.External) != nil {
			return nil, fmt.Errorf("Liên kết không hợp lệ trong %s", f.Name())
		}
		list = append(list, p)
	}
	return list, nil
}

func missingLink(p Project) bool {
	if p.External == "" {
		return false
	}
	if p.Runtime == "node" {
		file := "server.js"
		if p.Script != "" {
			file = "package.json"
		}
		return !exists(filepath.Join(p.External, file))
	}
	st, err := os.Lstat(filepath.Join(p.External, p.Root))
	return err != nil || !st.IsDir()
}

// DetectExternal inspects the source without writing to it or running scripts.
func DetectExternal(home, dir string) (Project, error) {
	var p Project
	path, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return p, err
	}
	if err = checkExternal(home, path); err != nil {
		return p, err
	}
	name := strings.Trim(regexp.MustCompile("[^a-z0-9-]+").ReplaceAllString(strings.ToLower(filepath.Base(path)), "-"), "-")
	if !validName(name) {
		return p, errors.New("Tên thư mục không tạo được tên miền hợp lệ")
	}
	p = Project{External: path, Runtime: "php", Name: name, Domain: name + domainSuffix(home)}
	p.PHP, _ = preferred(home, "php", "")
	node, _ := preferred(home, "node", "")
	if !detectEntry(path, &p, node) {
		return p, errors.New("Không tìm thấy public, web, htdocs có index.php hoặc index.html, hay ứng dụng Node.js")
	}
	if p.Runtime == "php" && p.PHP == "" || p.Runtime == "node" && p.Node == "" {
		return p, fmt.Errorf("Cài %s trong Kho gói trước", p.Runtime)
	}
	return p, nil
}
