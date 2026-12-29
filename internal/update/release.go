// Package update handles Windows x64 releases of DevStack.
package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const Current = "v0.9.5-beta"
const repository = "repos/Hac-Phong/DevStack/releases"
const maxZIP = 96 << 20

type asset struct {
	ID, Size     int64
	Name, Digest string
}
type release struct {
	Tag               string `json:"tag_name"`
	Body              string
	Prerelease, Draft bool
	Assets            []asset
}
type Info struct {
	Current, Tag, Notes, Digest string
	Size                        int64
	Available                   bool
	id                          int64
}

func selectRelease(list []release, channel, current string) (Info, error) {
	info := Info{Current: current}
	if channel != "stable" && channel != "beta" {
		return info, errors.New("Kênh cập nhật không hợp lệ")
	}
	var latest release
	for _, r := range list {
		if r.Draft || !semver.IsValid(r.Tag) || semver.Canonical(r.Tag) != r.Tag {
			continue
		}
		if channel == "stable" && (r.Prerelease || semver.Prerelease(r.Tag) != "") {
			continue
		}
		if latest.Tag == "" || semver.Compare(r.Tag, latest.Tag) > 0 {
			latest = r
		}
	}
	if latest.Tag == "" {
		return info, nil
	}
	info.Tag = latest.Tag
	info.Notes = latest.Body
	info.Available = semver.Compare(latest.Tag, current) > 0
	name := "DevStack-" + latest.Tag + "-windows-x64.zip"
	for _, a := range latest.Assets {
		if a.Name != name {
			continue
		}
		hash, ok := strings.CutPrefix(a.Digest, "sha256:")
		raw, err := hex.DecodeString(hash)
		if !ok || err != nil || len(raw) != sha256.Size || a.ID <= 0 || a.Size <= 0 || a.Size > maxZIP {
			return info, errors.New("Gói Windows thiếu SHA-256 hợp lệ hoặc sai kích thước")
		}
		info.Digest, info.Size, info.id = strings.ToLower(hash), a.Size, a.ID
		return info, nil
	}
	return info, errors.New("Bản phát hành chưa có ZIP Windows x64. Hãy thử lại sau.")
}

func github(ctx context.Context, home string, output io.Writer, args ...string) error {
	cli := filepath.Join(home, "tools", "github-cli", "gh.exe")
	if _, err := os.Stat(cli); os.IsNotExist(err) {
		cli, err = exec.LookPath("gh.exe")
		if err != nil {
			return errors.New("Cần GitHub CLI để đọc kho riêng tư. Cài gh và chạy gh auth login.")
		}
	}
	cmd := exec.CommandContext(ctx, cli, append([]string{"api", "--hostname", "github.com"}, args...)...)
	hide(cmd)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.Stdout = output
	// Never return raw CLI output, authentication data or signed asset URLs to the UI.
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New("Quá thời gian kết nối GitHub")
		}
		return errors.New("Không truy cập được GitHub. Kiểm tra kết nối, quyền đọc Hac-Phong/DevStack và đăng nhập gh auth login.")
	}
	return nil
}

func Check(home, channel string) (Info, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var buf bytes.Buffer
	if err := github(ctx, home, &buf, "--paginate", repository+"?per_page=100"); err != nil {
		return Info{}, err
	}
	dec := json.NewDecoder(&buf)
	var all []release
	for {
		var page []release
		if err := dec.Decode(&page); err == io.EOF {
			break
		} else if err != nil {
			return Info{}, err
		}
		all = append(all, page...)
	}
	return selectRelease(all, channel, Current)
}

type limitedWriter struct {
	w    io.Writer
	left int64
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errors.New("Gói tải vượt kích thước đã công bố")
	}
	n, err := w.w.Write(p)
	w.left -= int64(n)
	return n, err
}

// Fetch release metadata again at installation time. No URL or path supplied by the webview is used.
func download(home, channel, tag, digest string) (string, error) {
	info, err := Check(home, channel)
	if err != nil {
		return "", err
	}
	if !info.Available || tag != info.Tag || digest != info.Digest {
		return "", errors.New("Bản phát hành đã thay đổi. Hãy kiểm tra lại.")
	}
	return fetch(home, info)
}

func fetch(home string, info Info) (string, error) {
	base := filepath.Join(home, "updates")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	if fi, err := os.Lstat(base); err != nil || !fi.IsDir() {
		return "", errors.New("Thư mục updates không hợp lệ")
	}
	dir, err := os.MkdirTemp(base, Current+"-")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(dir)
		}
	}()
	f, err := os.OpenFile(filepath.Join(dir, "release.zip"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	h := sha256.New()
	writer := &limitedWriter{io.MultiWriter(f, h), info.Size}
	err = github(ctx, home, writer, "-H", "Accept: application/octet-stream", fmt.Sprintf("%s/assets/%d", repository, info.id))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if writer.left != 0 || hex.EncodeToString(h.Sum(nil)) != info.Digest {
		return "", errors.New("ZIP không khớp SHA-256 hoặc kích thước trên GitHub")
	}
	success = true
	return dir, nil
}
