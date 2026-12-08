package sqlguard

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Result is a bounded tabular query result.
type Result struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
	Elapsed   time.Duration
}

// Engine is a read-only handle to one demo database.
type Engine struct {
	Name    string
	MaxRows int
	db      *sql.DB
}

// DefaultMaxRows caps how many rows a query can return to the console.
const DefaultMaxRows = 200

// Open opens a SQLite file in read-only mode and enables query_only.
func Open(name, path string) (*Engine, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("%s database path: %w", name, err)
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("%s database: %w", name, err)
	}

	dsn := "file:" + filepath.ToSlash(abs) + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", name, err)
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to %s database: %w", name, err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable query_only on %s database: %w", name, err)
	}
	return &Engine{Name: name, MaxRows: DefaultMaxRows, db: db}, nil
}

// Close releases the read-only handle.
func (e *Engine) Close() error { return e.db.Close() }

// Query validates and executes one read-only statement.
func (e *Engine) Query(ctx context.Context, raw string) (Result, error) {
	start := time.Now()
	if err := (Guard{}).Check(raw); err != nil {
		return Result{}, err
	}

	rows, err := e.db.QueryContext(ctx, raw)
	if err != nil {
		return Result{}, fmt.Errorf("%s query: %w", e.Name, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return Result{}, fmt.Errorf("read columns: %w", err)
	}
	limit := e.MaxRows
	if limit <= 0 {
		limit = DefaultMaxRows
	}

	result := Result{Columns: columns}
	for rows.Next() {
		if len(result.Rows) == limit {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return Result{}, fmt.Errorf("scan row: %w", err)
		}
		for i, value := range values {
			if raw, ok := value.([]byte); ok {
				values[i] = string(raw)
			}
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return Result{}, fmt.Errorf("read rows: %w", err)
	}
	result.Elapsed = time.Since(start)
	return result, nil
}
