package stack

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Restrict the alphabet so values also round-trip through mysql option files,
// dotenv, and SQL regardless of NO_BACKSLASH_ESCAPES.
var passwordChars = regexp.MustCompile("^[A-Za-z0-9!@%_.+=:-]{12,64}$")
var localUser = regexp.MustCompile("^ds_[a-z0-9_]{1,29}$")

func (e *Engine) key(s Service) string { return e.path("data", "mysql-"+s.Version+".password") }
func credential(file string) (string, error) {
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 256 {
		return "", errors.New("Thiếu tệp mật khẩu hợp lệ")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(string(b))
	if p != "" && !passwordChars.MatchString(p) {
		return "", errors.New("Mật khẩu không đúng định dạng của DevStack")
	}
	return p, nil
}
func connectWith(s Service, pass string) (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = pass
	cfg.Net = "tcp"
	cfg.Addr = addr(s.Ports[0])
	cfg.Timeout = time.Second
	cfg.ReadTimeout = 30 * time.Second
	cfg.WriteTimeout = 3 * time.Second
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(conn), nil
}
func (e *Engine) sqlConn(s Service) (*sql.DB, error) {
	pass, err := credential(e.key(s))
	if err != nil {
		return nil, err
	}
	return connectWith(s, pass)
}
func verifyLogin(s Service, pass string) error {
	db, err := connectWith(s, pass)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return db.PingContext(ctx)
}

// Resolve an interrupted update only against the managed server, on the daemon.
func (e *Engine) pingDB(s Service) error {
	file := e.key(s)
	pass, err := credential(file)
	if err != nil {
		return err
	}
	err = verifyLogin(s, pass)
	next := file + ".next"
	if !exists(next) {
		return err
	}
	if err == nil {
		return os.Remove(next)
	}
	var auth *mysql.MySQLError
	if !errors.As(err, &auth) || auth.Number != 1045 {
		return err
	}
	staged, readErr := credential(next)
	if readErr != nil || verifyLogin(s, staged) != nil {
		return err
	}
	return os.Rename(next, file)
}
func (e *Engine) access(version, mode, newPass string) (string, error) {
	proc := e.running["mysql"]
	if proc == nil || proc.spec.Version != version {
		return "", errors.New("Hãy chạy đúng phiên bản MySQL trước")
	}
	s := proc.spec
	if err := e.pingDB(s); err != nil {
		return "", err
	}
	file := e.key(s)
	old, err := credential(file)
	if err != nil {
		return "", err
	}
	if mode == "check" {
		if old == "" {
			return "empty", nil
		}
		return "protected", nil
	}
	if e.backingUp {
		return "", errors.New("Đang sao lưu. Hãy chờ trước khi đổi mật khẩu")
	}
	switch mode {
	case "generate":
		newPass = "Ds!7" + token()
	case "set":
		if !passwordChars.MatchString(newPass) {
			return "", errors.New("Cần 12–64 ký tự gồm chữ Latin, số hoặc !@%_.+=:-")
		}
	case "disable-local-confirmed":
		newPass = ""
	default:
		return "", errors.New("Cần xác nhận thay đổi mật khẩu")
	}
	if old == newPass {
		return "Mật khẩu không đổi", nil
	}
	db, err := connectWith(s, old)
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	var user, bind, dir string
	err = conn.QueryRowContext(ctx, "SELECT CURRENT_USER(), @@global.bind_address, @@datadir").Scan(&user, &bind, &dir)
	if err != nil {
		return "", err
	}
	actual, aErr := os.Stat(dir)
	expected, bErr := os.Stat(strings.TrimSuffix(file, ".password"))
	if user != "root@localhost" || bind != "127.0.0.1" || aErr != nil || bErr != nil || !os.SameFile(actual, expected) {
		return "", errors.New("Từ chối thay đổi ngoài máy chủ nội bộ do DevStack quản lý")
	}
	err = rotate(file, old, newPass, func(p string) error {
		_, er := conn.ExecContext(ctx, "ALTER USER 'root'@'localhost' IDENTIFIED BY '"+p+"'")
		return er
	}, func(p string) error { return verifyLogin(s, p) })
	if err != nil {
		return "", err
	}
	return "Đã cập nhật và kiểm tra đăng nhập. Hãy đồng bộ phiên HeidiSQL và .env của ứng dụng.", nil
}
func rotate(file, old, next string, change, verify func(string) error) error {
	staged := file + ".next"
	if err := writeFile(staged, []byte(next)); err != nil {
		return err
	}
	if change(next) != nil {
		if verify(old) == nil {
			os.Remove(staged)
			return errors.New("MySQL từ chối thay đổi. Cấu hình cũ vẫn hoạt động")
		}
		return errors.New("Không xác nhận được thay đổi. Giữ nguyên tệp .next để DevStack kiểm tra lại")
	}
	if verify(next) == nil && os.Rename(staged, file) == nil {
		return nil
	}
	if change(old) == nil && verify(old) == nil {
		os.Remove(staged)
		return errors.New("Không thể lưu thay đổi. Đã phục hồi mật khẩu cũ")
	}
	return errors.New("Chưa xác nhận phục hồi. Giữ nguyên tệp .next để DevStack đồng bộ lại")
}
func DotEnv(home, schema string) (string, error) {
	if err := checkDBName(schema); err != nil {
		return "", err
	}
	e, s, err := database(home)
	if err != nil {
		return "", err
	}
	p, err := credential(e.key(s))
	if err != nil {
		return "", err
	}
	if err = verifyLogin(s, p); err != nil {
		return "", err
	}
	return fmt.Sprintf("DB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_PORT=%d\nDB_DATABASE=%s\nDB_USERNAME=root\nDB_PASSWORD=%s\n", s.Ports[0], schema, p), nil
}
func manageAccount(ctx context.Context, c *sql.Conn, r DBRequest) (Grid, error) {
	if r.Action == "accounts" {
		return readGrid(ctx, c, 500, "SELECT User,Host,account_locked FROM mysql.user WHERE Host='localhost' AND LEFT(User,3)='ds_' ORDER BY User")
	}
	if !r.Write || !localUser.MatchString(r.User) {
		return Grid{}, errors.New("Mở khóa và dùng tên ds_ với chữ thường, số, gạch dưới")
	}
	u := "'" + r.User + "'@'localhost'"
	if r.Action == "new-user" {
		if !passwordChars.MatchString(r.Password) {
			return Grid{}, errors.New("Mật khẩu 12–64 ký tự gồm chữ Latin, số hoặc !@%_.+=:-")
		}
		if strings.Contains(r.Schema, "_") { // escape MySQL wildcard grants, except when partial_revokes is enabled
			var partial int
			if err := c.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); err != nil {
				return Grid{}, err
			}
			if partial == 0 {
				r.Schema = strings.ReplaceAll(r.Schema, "_", "\\_")
			}
		}
		if _, err := c.ExecContext(ctx, "CREATE USER "+u+" IDENTIFIED BY '"+r.Password+"'"); err != nil {
			return Grid{}, errors.New("Không tạo được tài khoản. Kiểm tra tên và chính sách mật khẩu")
		}
		if _, err := c.ExecContext(ctx, "GRANT SELECT,INSERT,UPDATE,DELETE ON "+quote(r.Schema)+".* TO "+u); err != nil {
			if _, rollback := c.ExecContext(ctx, "DROP USER "+u); rollback != nil {
				return Grid{}, errors.New("Đã tạo tài khoản nhưng cấp quyền thất bại. Kiểm tra lại tài khoản")
			}
			return Grid{}, errors.New("Cấp quyền thất bại, đã hủy tạo tài khoản")
		}
		return Grid{Text: "Đã cấp quyền đọc và ghi dữ liệu cho " + r.User}, nil
	}
	q := "ACCOUNT LOCK"
	if r.Action == "unlock-user" {
		q = "ACCOUNT UNLOCK"
	} else if r.Action != "lock-user" {
		return Grid{}, errors.New("Thao tác không hợp lệ")
	}
	_, err := c.ExecContext(ctx, "ALTER USER "+u+" "+q)
	return Grid{Text: "Đã cập nhật " + r.User}, err
}
