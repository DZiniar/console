package sqlguard

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuardCheck(t *testing.T) {
	guard := Guard{}
	allowed := []string{
		"SELECT 1",
		"SELECT * FROM orders;",
		"WITH totals AS (SELECT region, SUM(total_cents) AS n FROM orders GROUP BY region) SELECT * FROM totals",
		"SELECT 'drop table orders' AS warning",
		`SELECT "update" FROM orders`,
		"SELECT subject FROM tickets WHERE subject = 'it''s fine'",
		"(SELECT 1)",
	}
	for _, query := range allowed {
		if err := guard.Check(query); err != nil {
			t.Errorf("Check(%q) = %v, want nil", query, err)
		}
	}

	rejected := map[string]string{
		"empty":              "",
		"line comment":       "SELECT 1 -- ignore",
		"block comment":      "SELECT 1 /* ignore */",
		"stacked":            "SELECT 1; DROP TABLE orders",
		"double semicolon":   "SELECT 1;;",
		"delete":             "DELETE FROM orders",
		"insert":             "INSERT INTO orders (id) VALUES (1)",
		"pragma":             "PRAGMA query_only = OFF",
		"attach":             "ATTACH DATABASE 'x' AS x",
		"mutating with":      "WITH x AS (SELECT 1) DELETE FROM orders",
		"load extension":     "SELECT load_extension('evil')",
		"not a select":       "VALUES (1)",
		"unterminated quote": "SELECT 'oops",
	}
	for name, query := range rejected {
		if err := guard.Check(query); err == nil {
			t.Errorf("%s: Check(%q) = nil, want error", name, query)
		}
	}
}

func TestGuardLength(t *testing.T) {
	guard := Guard{MaxLength: 20}
	if err := guard.Check("SELECT 'this query is far too long'"); err == nil {
		t.Fatal("expected long query to be rejected")
	}
}

func TestQueryReadOnlyAndBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	writeDB(t, path, `CREATE TABLE numbers (n INTEGER); INSERT INTO numbers (n) VALUES (1), (2), (3);`)

	engine, err := Open("test", path)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	engine.MaxRows = 2

	result, err := engine.Query(context.Background(), "SELECT n FROM numbers ORDER BY n")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(result.Rows); got != 2 {
		t.Fatalf("rows = %d, want 2", got)
	}
	if !result.Truncated {
		t.Fatal("expected truncated result")
	}
	if len(result.Columns) != 1 || result.Columns[0] != "n" {
		t.Fatalf("columns = %v", result.Columns)
	}

	if _, err := engine.Query(context.Background(), "DELETE FROM numbers"); err == nil {
		t.Fatal("guard should reject a delete")
	}

	if _, err := engine.db.Exec("CREATE TABLE nope (n INTEGER)"); err == nil {
		t.Fatal("read-only handle should refuse writes")
	}
}

func TestOpenMissingDatabase(t *testing.T) {
	if _, err := Open("missing", filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Fatal("expected missing database to fail")
	}
}

func TestGuardRejectsCommentsInsideQuotesOnly(t *testing.T) {
	guard := Guard{}
	if err := guard.Check("SELECT '-- not a comment' AS value"); err != nil {
		t.Fatalf("quoted comment text should be allowed: %v", err)
	}
	if err := guard.Check("SELECT 1 -- actual comment"); err == nil {
		t.Fatal("actual comment should be rejected")
	}
}

func writeDB(t *testing.T, path, script string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(script); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(script) == "" {
		t.Fatal("empty script")
	}
}
