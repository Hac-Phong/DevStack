package stack

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type DBRequest struct {
	Server                                           string
	User, Password, Session                          string
	Action, Schema, Table, Filter, Sort, SQL, Format string
	Page                                             int
	Desc, Write                                      bool
	Values, Key                                      map[string]*string
}
type Grid struct {
	Columns []string
	Rows    [][]*string
	Primary []string
	More    bool
	Text    string
}

var dbName = regexp.MustCompile("^[a-zA-Z0-9_]{1,64}$")
var readQuery = regexp.MustCompile("(?i)^(SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|WITH)\\s")

func quote(s string) string { return "\x60" + strings.ReplaceAll(s, "\x60", "\x60\x60") + "\x60" }
func checkDBName(s string) error {
	if !dbName.MatchString(s) || slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema"}, strings.ToLower(s)) {
		return errors.New("Chỉ dùng database ứng dụng có tên gồm chữ, số và dấu _")
	}
	return nil
}
func database(home string) (*Engine, Service, error) {
	c, err := load(home)
	if err != nil {
		return nil, Service{}, err
	}
	if c.MySQL == "" {
		return nil, Service{}, errors.New("Chọn MySQL trong Cài đặt trước")
	}
	return &Engine{home: home}, Service{Kind: "mysql", ID: "mysql", Version: c.MySQL, Ports: []int{c.DBPort}}, nil
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readGrid(ctx context.Context, q querier, limit int, query string, args ...any) (Grid, error) {
	var g Grid
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	g.Columns, err = rows.Columns()
	if err != nil {
		return g, err
	}
	size := 0
	for rows.Next() {
		if len(g.Rows) >= limit {
			g.More = true
			break
		}
		row := make([]*string, len(g.Columns))
		dest := make([]any, len(row))
		for i := range row {
			dest[i] = &row[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return g, err
		}
		for i, v := range row {
			if v != nil {
				if !utf8.ValidString(*v) {
					return g, fmt.Errorf("Dữ liệu nhị phân tại %s. Dùng HEX() hoặc HeidiSQL", g.Columns[i])
				}
				size += len(*v)
			}
		}
		if size > 8<<20 {
			return Grid{}, errors.New("Kết quả vượt 8 MiB, hãy thu hẹp truy vấn")
		}
		g.Rows = append(g.Rows, row)
	}
	return g, rows.Err()
}
func DB(home string, r DBRequest, file string) (Grid, error) {
	if r.Server == "mariadb" {
		return mariaDB(home, r, file)
	}
	if r.Server != "" && r.Server != "mysql" {
		return Grid{}, errors.New("Kết nối chưa được hỗ trợ")
	}
	if r.Action == "heidi" {
		return launchHeidi(home, r.Schema)
	}
	e, s, err := database(home)
	if err != nil {
		return Grid{}, err
	}
	if r.Action == "connect-heidi" {
		return autoHeidi(e, s, r)
	}
	if r.Action == "backup" || r.Action == "restore" {
		return e.dump(s, r, file)
	}
	db, err := e.sqlConn(s)
	if err != nil {
		return Grid{}, err
	}
	return browseDB(db, r, file)
}

func mariaDB(home string, r DBRequest, file string) (Grid, error) {
	switch r.Action {
	case "accounts", "new-user", "lock-user", "unlock-user", "connect-heidi", "env":
		return Grid{}, errors.New("Chức năng chỉ áp dụng cho MySQL")
	}
	cfg, err := load(home)
	if err != nil {
		return Grid{}, err
	}
	m, ok := cfg.Engines["mariadb"]
	if !ok {
		return Grid{}, errors.New("Bật MariaDB trong Dữ liệu mở rộng trước")
	}
	s := Service{Kind: "mariadb", ID: "mariadb", Version: m.Version, Ports: []int{m.Port}}
	e := &Engine{home: home}
	if r.Action == "backup" || r.Action == "restore" {
		if err = checkDBName(r.Schema); err != nil {
			return Grid{}, err
		}
		if r.Action == "restore" && !r.Write {
			return Grid{}, errors.New("Cần xác nhận phục hồi SQL")
		}
		text, err := e.client(s, r.Action, r.Schema, file)
		return Grid{Text: text}, err
	}
	pass, err := credential(e.dataDir(s) + ".password")
	if err != nil {
		return Grid{}, err
	}
	db, err := connectWith(s, pass)
	if err != nil {
		return Grid{}, err
	}
	return browseDB(db, r, file)
}

func browseDB(db *sql.DB, r DBRequest, file string) (Grid, error) {
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return Grid{}, err
	}
	defer conn.Close()
	return browse(ctx, conn, r, file)
}
func browse(ctx context.Context, c *sql.Conn, r DBRequest, file string) (Grid, error) {
	if r.Action == "schemas" {
		return readGrid(ctx, c, 1000, "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME NOT IN ('mysql','sys','information_schema','performance_schema') ORDER BY SCHEMA_NAME")
	}
	if err := checkDBName(r.Schema); err != nil {
		return Grid{}, err
	}
	switch r.Action {
	case "accounts", "new-user", "lock-user", "unlock-user":
		return manageAccount(ctx, c, r)
	}
	if r.Action == "create" && r.Write {
		_, err := c.ExecContext(ctx, "CREATE DATABASE "+quote(r.Schema)+" CHARACTER SET utf8mb4")
		return Grid{Text: "Đã tạo " + r.Schema}, err
	}
	if r.Action == "tables" {
		return readGrid(ctx, c, 5000, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=? ORDER BY TABLE_NAME", r.Schema)
	}
	if r.Action == "query" {
		if _, err := c.ExecContext(ctx, "USE "+quote(r.Schema)); err != nil {
			return Grid{}, err
		}
		q := strings.TrimSpace(r.SQL)
		if len(q) == 0 || len(q) > 1<<20 {
			return Grid{}, errors.New("Câu SQL trống hoặc quá dài")
		}
		if !r.Write {
			if !readQuery.MatchString(q) {
				return Grid{}, errors.New("Đang chỉ đọc. Dùng SELECT, SHOW, DESCRIBE hoặc EXPLAIN")
			}
			tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
			if err != nil {
				return Grid{}, err
			}
			defer tx.Rollback()
			return readGrid(ctx, tx, 500, q)
		}
		if readQuery.MatchString(q) {
			return readGrid(ctx, c, 500, q)
		}
		res, err := c.ExecContext(ctx, q)
		if err != nil {
			return Grid{}, err
		}
		n, _ := res.RowsAffected()
		return Grid{Text: fmt.Sprintf("Đã thực thi · %d dòng bị ảnh hưởng", n)}, nil
	}
	if r.Table == "" || len(r.Table) > 256 {
		return Grid{}, errors.New("Hãy chọn bảng")
	}
	table := quote(r.Schema) + "." + quote(r.Table)
	meta, err := readGrid(ctx, c, 4096, "SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_KEY,COLUMN_DEFAULT,EXTRA FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", r.Schema, r.Table)
	if err != nil {
		return Grid{}, err
	}
	if len(meta.Rows) == 0 {
		return Grid{}, errors.New("Không tìm thấy bảng")
	}
	if r.Action == "structure" {
		return meta, nil
	}
	if r.Action == "keys" {
		return readGrid(ctx, c, 2048, "SELECT CONSTRAINT_NAME,COLUMN_NAME,REFERENCED_TABLE_NAME,REFERENCED_COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY CONSTRAINT_NAME,ORDINAL_POSITION", r.Schema, r.Table)
	}
	var cols, primary []string
	for _, row := range meta.Rows {
		cols = append(cols, *row[0])
		if row[3] != nil && *row[3] == "PRI" {
			primary = append(primary, *row[0])
		}
	}
	if r.Action == "rows" {
		if r.Page < 0 || r.Page > 10000000 {
			return Grid{}, errors.New("Trang không hợp lệ")
		}
		q := "SELECT * FROM " + table
		var args []any
		if r.Filter != "" {
			var terms []string
			for _, col := range cols {
				terms = append(terms, "CAST("+quote(col)+" AS CHAR) LIKE ?")
				args = append(args, "%"+r.Filter+"%")
			}
			q += " WHERE " + strings.Join(terms, " OR ")
		}
		var order []string
		if slices.Contains(cols, r.Sort) {
			dir := " ASC"
			if r.Desc {
				dir = " DESC"
			}
			order = append(order, quote(r.Sort)+dir)
		}
		for _, k := range primary {
			if k != r.Sort {
				order = append(order, quote(k))
			}
		}
		if len(order) > 0 {
			q += " ORDER BY " + strings.Join(order, ", ")
		}
		g, err := readGrid(ctx, c, 50, q+" LIMIT 51 OFFSET "+strconv.Itoa(r.Page*50), args...)
		g.Primary = primary
		return g, err
	}
	if !r.Write {
		return Grid{}, errors.New("Cần xác nhận quyền ghi")
	}
	if r.Action == "import" {
		f, err := os.Open(file)
		if err != nil {
			return Grid{}, err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.Size() > 8<<20 {
			return Grid{}, errors.New("Tối đa 8 MiB cho CSV/JSON")
		}
		data, err := readData(f, r.Format)
		if err != nil {
			return Grid{}, err
		}
		tx, err := c.BeginTx(ctx, nil)
		if err != nil {
			return Grid{}, err
		}
		defer tx.Rollback()
		for i, v := range data {
			q, a, er := mutation(table, cols, nil, DBRequest{Action: "insert", Values: v})
			if er != nil {
				return Grid{}, er
			}
			if _, er = tx.ExecContext(ctx, q, a...); er != nil {
				return Grid{}, fmt.Errorf("Dòng %d: %w", i+1, er)
			}
		}
		return Grid{Text: fmt.Sprintf("Đã nhập %d dòng", len(data))}, tx.Commit()
	}
	q, a, err := mutation(table, cols, primary, r)
	if err != nil {
		return Grid{}, err
	}
	res, err := c.ExecContext(ctx, q, a...)
	if err != nil {
		return Grid{}, err
	}
	n, _ := res.RowsAffected()
	return Grid{Text: fmt.Sprintf("Đã cập nhật %d dòng", n)}, nil
}
func mutation(table string, cols, primary []string, r DBRequest) (string, []any, error) {
	var sets, marks, fields, where []string
	var args []any
	if r.Action != "delete" {
		for k := range r.Values {
			if !slices.Contains(cols, k) {
				return "", nil, errors.New("Cột không tồn tại: " + k)
			}
		}
		for _, k := range cols {
			if v, ok := r.Values[k]; ok {
				if r.Action == "update" && slices.Contains(primary, k) {
					return "", nil, errors.New("Không chỉnh khóa chính")
				}
				sets = append(sets, quote(k)+"=?")
				fields = append(fields, quote(k))
				marks = append(marks, "?")
				args = append(args, v)
			}
		}
		if len(args) == 0 {
			return "", nil, errors.New("Chưa có giá trị")
		}
	}
	if r.Action == "insert" {
		return "INSERT INTO " + table + " (" + strings.Join(fields, ",") + ") VALUES (" + strings.Join(marks, ",") + ")", args, nil
	}
	if len(primary) == 0 || len(r.Key) != len(primary) {
		return "", nil, errors.New("Cần đầy đủ khóa chính")
	}
	for _, k := range primary {
		if r.Key[k] == nil {
			return "", nil, errors.New("Thiếu khóa chính")
		}
		where = append(where, quote(k)+"=?")
		args = append(args, *r.Key[k])
	}
	tail := " WHERE " + strings.Join(where, " AND ") + " LIMIT 1"
	switch r.Action {
	case "update":
		return "UPDATE " + table + " SET " + strings.Join(sets, ",") + tail, args, nil
	case "delete":
		return "DELETE FROM " + table + tail, args, nil
	}
	return "", nil, errors.New("Thao tác không hợp lệ")
}
func readData(f io.Reader, format string) ([]map[string]*string, error) {
	var rows []map[string]*string
	switch format {
	case "json":
		d := json.NewDecoder(f)
		d.UseNumber()
		var raw []map[string]any
		if err := d.Decode(&raw); err != nil {
			return nil, err
		}
		if d.Decode(new(any)) != io.EOF {
			return nil, errors.New("JSON có phần dư")
		}
		for _, item := range raw {
			m := map[string]*string{}
			for k, v := range item {
				switch v.(type) {
				case nil:
					m[k] = nil
				case string, json.Number, bool:
					s := fmt.Sprint(v)
					m[k] = &s
				default:
					return nil, errors.New("Chỉ nhận JSON phẳng")
				}
			}
			rows = append(rows, m)
		}
	case "csv":
		d := csv.NewReader(f)
		keys, err := d.Read()
		if err != nil {
			return nil, err
		}
		for i, k := range keys {
			if k == "" || slices.Contains(keys[:i], k) {
				return nil, errors.New("Tiêu đề CSV rỗng hoặc trùng")
			}
		}
		for {
			record, err := d.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			m := map[string]*string{}
			for i, k := range keys {
				m[k] = &record[i]
			}
			rows = append(rows, m)
		}
	default:
		return nil, errors.New("Định dạng không hợp lệ")
	}
	if len(rows) == 0 || len(rows) > 10000 {
		return nil, errors.New("Chỉ nhận 1–10.000 dòng")
	}
	return rows, nil
}
func SaveGrid(path, format string, g Grid) error {
	var buf bytes.Buffer
	for i, k := range g.Columns {
		if slices.Contains(g.Columns[:i], k) {
			return errors.New("Đặt tên riêng cho các cột SQL bị trùng")
		}
	}
	if format == "csv" {
		w := csv.NewWriter(&buf)
		w.Write(g.Columns)
		for _, row := range g.Rows {
			a := make([]string, len(row))
			for i, v := range row {
				if v != nil {
					a[i] = *v
				}
			}
			w.Write(a)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
	} else if format == "json" {
		a := []map[string]*string{}
		for _, row := range g.Rows {
			if len(row) != len(g.Columns) {
				return errors.New("Số cột không khớp")
			}
			m := map[string]*string{}
			for i, v := range row {
				m[g.Columns[i]] = v
			}
			a = append(a, m)
		}
		if err := json.NewEncoder(&buf).Encode(a); err != nil {
			return err
		}
	} else {
		return errors.New("Chỉ xuất CSV hoặc JSON")
	}
	return writeFile(path, buf.Bytes())
}
func (e *Engine) dump(s Service, r DBRequest, file string) (Grid, error) {
	if err := checkDBName(r.Schema); err != nil {
		return Grid{}, err
	}
	pwd, err := credential(e.key(s))
	if err != nil {
		return Grid{}, err
	}
	temp, err := os.CreateTemp(e.path("run"), "db-client-*.cnf")
	if err != nil {
		return Grid{}, err
	}
	defer os.Remove(temp.Name())
	_, err = fmt.Fprintf(temp, "[client]\nhost=127.0.0.1\nport=%d\nuser=root\npassword=%s\n", s.Ports[0], pwd)
	ce := temp.Close()
	if err != nil {
		return Grid{}, err
	}
	if ce != nil {
		return Grid{}, ce
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	dir := filepath.Dir(e.binary(Package{Kind: "mysql", Version: s.Version}))
	config := "--defaults-file=" + temp.Name()
	var cmd *exec.Cmd
	var out *os.File
	if r.Action == "backup" {
		out, err = os.CreateTemp(filepath.Dir(file), ".backup-*")
		if err != nil {
			return Grid{}, err
		}
		defer os.Remove(out.Name())
		cmd = exec.CommandContext(ctx, filepath.Join(dir, exeName("mysqldump")), config, "--protocol=TCP", "--single-transaction", "--set-gtid-purged=OFF", "--hex-blob", "--routines", "--events", "--triggers", r.Schema)
		cmd.Stdout = out
	} else {
		if !r.Write {
			return Grid{}, errors.New("Cần xác nhận phục hồi SQL")
		}
		in, err := os.Open(file)
		if err != nil {
			return Grid{}, err
		}
		defer in.Close()
		cmd = exec.CommandContext(ctx, filepath.Join(dir, exeName("mysql")), config, "--protocol=TCP", "--binary-mode=1", "--local-infile=0", r.Schema)
		cmd.Stdin = in
	}
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if out != nil {
		ce = out.Close()
		if err == nil {
			err = ce
		}
	}
	if err != nil {
		return Grid{}, fmt.Errorf("%w · %s", err, stderr.String())
	}
	if out != nil {
		if err = os.Rename(out.Name(), file); err != nil {
			return Grid{}, err
		}
	}
	return Grid{Text: "Hoàn tất · " + filepath.Base(file)}, nil
}
