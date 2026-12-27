package stack

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func databaseMock(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	c, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		c.Close()
		db.Close()
	})
	return c, m
}
func columns(m sqlmock.Sqlmock) {
	m.ExpectQuery("SELECT COLUMN_NAME,COLUMN_TYPE").WithArgs("shop", "people").WillReturnRows(sqlmock.NewRows([]string{"COLUMN_NAME", "COLUMN_TYPE", "IS_NULLABLE", "COLUMN_KEY", "COLUMN_DEFAULT", "EXTRA"}).AddRow("id", "int", "NO", "PRI", nil, "").AddRow("name", "varchar(60)", "YES", "", nil, ""))
}
func TestReadOnlySQL(t *testing.T) {
	c, m := databaseMock(t)
	ctx := context.Background()
	m.ExpectExec("USE").WillReturnResult(sqlmock.NewResult(0, 0))
	_, err := browse(ctx, c, DBRequest{Action: "query", Schema: "shop", SQL: "DELETE FROM people"}, "")
	if err == nil {
		t.Fatal("accepted a write")
	}
	m.ExpectExec("USE").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectBegin()
	m.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"a", "b"}).AddRow(1, nil))
	m.ExpectRollback()
	g, err := browse(ctx, c, DBRequest{Action: "query", Schema: "shop", SQL: "SELECT 1, NULL"}, "")
	if err != nil || *g.Rows[0][0] != "1" || g.Rows[0][1] != nil {
		t.Fatal(err, g)
	}
}
func TestPagingAndSearch(t *testing.T) {
	c, m := databaseMock(t)
	columns(m)
	rows := sqlmock.NewRows([]string{"id", "name"})
	for i := 0; i < 51; i++ {
		rows.AddRow(i, "test")
	}
	m.ExpectQuery("SELECT .+ FROM .+ WHERE .+ ORDER BY .+ DESC,.+ LIMIT 51 OFFSET 50").WithArgs("%test%", "%test%").WillReturnRows(rows)
	g, err := browse(context.Background(), c, DBRequest{Action: "rows", Schema: "shop", Table: "people", Page: 1, Filter: "test", Sort: "name", Desc: true}, "")
	if err != nil || len(g.Rows) != 50 || !g.More || g.Primary[0] != "id" {
		t.Fatal(g, err)
	}
}
func TestKeyedMutation(t *testing.T) {
	id := "4"
	val := "Trần Anh"
	for _, op := range []string{"insert", "update", "delete"} {
		c, m := databaseMock(t)
		r := DBRequest{Action: op, Write: true, Schema: "shop", Table: "people", Key: map[string]*string{"id": &id}, Values: map[string]*string{"name": &val}}
		columns(m)
		switch op {
		case "insert":
			m.ExpectExec("INSERT INTO").WithArgs(val).WillReturnResult(sqlmock.NewResult(1, 1))
		case "update":
			m.ExpectExec("UPDATE .* WHERE .* LIMIT 1").WithArgs(val, id).WillReturnResult(sqlmock.NewResult(0, 1))
		case "delete":
			m.ExpectExec("DELETE FROM .* WHERE .* LIMIT 1").WithArgs(id).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		if _, err := browse(context.Background(), c, r, ""); err != nil {
			t.Fatal(err)
		}
		if op != "insert" {
			if _, _, err := mutation("t", []string{"name"}, []string{"id", "tenant"}, r); err == nil {
				t.Fatal("partial composite key")
			}
		}
		columns(m)
		r.Write = false
		if _, err := browse(context.Background(), c, r, ""); err == nil {
			t.Fatal("write accepted")
		}
	}
}
func TestImportRollback(t *testing.T) {
	c, m := databaseMock(t)
	columns(m)
	file := filepath.Join(t.TempDir(), "data.csv")
	os.WriteFile(file, []byte("name\nAlice\nBob\n"), 0600)
	m.ExpectBegin()
	m.ExpectExec("INSERT INTO").WithArgs("Alice").WillReturnResult(sqlmock.NewResult(1, 1))
	m.ExpectExec("INSERT INTO").WithArgs("Bob").WillReturnError(errors.New("conflict"))
	m.ExpectRollback()
	if _, err := browse(context.Background(), c, DBRequest{Schema: "shop", Table: "people", Action: "import", Format: "csv", Write: true}, file); err == nil {
		t.Fatal("expected error")
	}
}
func TestGridFiles(t *testing.T) {
	id := "123456789123456789"
	s := "Hà Nội, VN"
	g := Grid{Columns: []string{"id", "name", "optional"}, Rows: [][]*string{{&id, &s, nil}}}
	for _, f := range []string{"json", "csv"} {
		path := filepath.Join(t.TempDir(), "result."+f)
		if err := SaveGrid(path, f, g); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(path)
		data, err := readData(strings.NewReader(string(b)), f)
		if err != nil || *data[0]["id"] != id || *data[0]["name"] != s || f == "json" && data[0]["optional"] != nil {
			t.Fatal(data, err)
		}
	}
	if _, err := readData(strings.NewReader("id,id\n1,2"), "csv"); err == nil {
		t.Fatal("duplicate columns")
	}
}
