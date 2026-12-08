// Package store persists Console conversations in a local SQLite database.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Errors returned by Store lookups.
var (
	ErrNotFound  = errors.New("thread not found")
	ErrAmbiguous = errors.New("thread id is ambiguous")
)

// Store is a small single-user conversation store.
type Store struct {
	db   *sql.DB
	path string
}

// Thread is a saved conversation.
type Thread struct {
	ID           string
	Title        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	MessageCount int
}

// Message is one turn in a thread.
type Message struct {
	ID        int64
	ThreadID  string
	Role      string
	Content   string
	CreatedAt time.Time
}

const schema = `
CREATE TABLE IF NOT EXISTS threads (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS messages (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    thread_id  TEXT NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'system')),
    content    TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_messages_thread ON messages(thread_id, id);
CREATE INDEX IF NOT EXISTS idx_threads_updated ON threads(updated_at DESC);
`

// Open creates the parent directory, opens the database and applies the schema.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is empty")
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// SQLite writes are serialized; a single connection keeps the PRAGMA
	// settings and the in-process locking behaviour predictable.
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: db, path: path}, nil
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

// Path reports the database file path.
func (s *Store) Path() string { return s.path }

// CreateThread inserts an empty conversation and returns it.
func (s *Store) CreateThread(ctx context.Context, title string) (Thread, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled thread"
	}
	title = truncateRunes(title, 80)

	id, err := newThreadID()
	if err != nil {
		return Thread{}, err
	}
	now := time.Now().UTC()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO threads (id, title, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		id, title, formatTime(now), formatTime(now),
	); err != nil {
		return Thread{}, fmt.Errorf("create thread: %w", err)
	}
	return Thread{ID: id, Title: title, CreatedAt: now, UpdatedAt: now}, nil
}

// AppendMessage adds a message and touches the parent thread.
func (s *Store) AppendMessage(ctx context.Context, threadID, role, content string) (Message, error) {
	switch role {
	case "user", "assistant", "system":
	default:
		return Message{}, fmt.Errorf("invalid message role %q", role)
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO messages (thread_id, role, content, created_at) VALUES (?, ?, ?, ?)`,
		threadID, role, content, formatTime(now),
	)
	if err != nil {
		return Message{}, fmt.Errorf("append message: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Message{}, fmt.Errorf("message id: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE threads SET updated_at = ? WHERE id = ?`, formatTime(now), threadID,
	); err != nil {
		return Message{}, fmt.Errorf("touch thread: %w", err)
	}
	return Message{ID: id, ThreadID: threadID, Role: role, Content: content, CreatedAt: now}, nil
}

// Messages returns a thread's messages in insertion order.
func (s *Store) Messages(ctx context.Context, threadID string) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, thread_id, role, content, created_at FROM messages
		 WHERE thread_id = ? ORDER BY id ASC`, threadID,
	)
	if err != nil {
		return nil, fmt.Errorf("load messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var m Message
		var created string
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.Role, &m.Content, &created); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		m.CreatedAt = parseTime(created)
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}
	return messages, nil
}

// ListThreads returns the most recently updated threads.
func (s *Store) ListThreads(ctx context.Context, limit int) ([]Thread, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.title, t.created_at, t.updated_at, COUNT(m.id)
		FROM threads t
		LEFT JOIN messages m ON m.thread_id = t.id
		GROUP BY t.id
		ORDER BY t.updated_at DESC, t.id DESC
		LIMIT ?`, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list threads: %w", err)
	}
	defer rows.Close()

	threads := make([]Thread, 0, limit)
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return nil, err
		}
		threads = append(threads, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate threads: %w", err)
	}
	return threads, nil
}

// GetThread loads one thread by exact id.
func (s *Store) GetThread(ctx context.Context, id string) (Thread, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT t.id, t.title, t.created_at, t.updated_at, COUNT(m.id)
		FROM threads t
		LEFT JOIN messages m ON m.thread_id = t.id
		WHERE t.id = ?
		GROUP BY t.id`, strings.TrimSpace(id),
	)
	t, err := scanThread(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Thread{}, ErrNotFound
	}
	return t, err
}

// ResolveThread accepts an exact id or an unambiguous id prefix.
func (s *Store) ResolveThread(ctx context.Context, id string) (Thread, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Thread{}, ErrNotFound
	}
	if t, err := s.GetThread(ctx, id); err == nil {
		return t, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Thread{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.title, t.created_at, t.updated_at, COUNT(m.id)
		FROM threads t
		LEFT JOIN messages m ON m.thread_id = t.id
		WHERE t.id LIKE ? ESCAPE '\'
		GROUP BY t.id
		ORDER BY t.updated_at DESC
		LIMIT 3`, escapeLike(id)+"%",
	)
	if err != nil {
		return Thread{}, fmt.Errorf("resolve thread: %w", err)
	}
	defer rows.Close()

	var matches []Thread
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return Thread{}, err
		}
		matches = append(matches, t)
	}
	if err := rows.Err(); err != nil {
		return Thread{}, fmt.Errorf("resolve thread: %w", err)
	}
	switch len(matches) {
	case 0:
		return Thread{}, ErrNotFound
	case 1:
		return matches[0], nil
	default:
		return Thread{}, ErrAmbiguous
	}
}

// LatestThread returns the most recently updated thread, if one exists.
func (s *Store) LatestThread(ctx context.Context) (Thread, bool, error) {
	threads, err := s.ListThreads(ctx, 1)
	if err != nil {
		return Thread{}, false, err
	}
	if len(threads) == 0 {
		return Thread{}, false, nil
	}
	return threads[0], true, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanThread(row scanner) (Thread, error) {
	var t Thread
	var created, updated string
	if err := row.Scan(&t.ID, &t.Title, &created, &updated, &t.MessageCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Thread{}, sql.ErrNoRows
		}
		return Thread{}, fmt.Errorf("scan thread: %w", err)
	}
	t.CreatedAt = parseTime(created)
	t.UpdatedAt = parseTime(updated)
	return t, nil
}

func newThreadID() (string, error) {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate thread id: %w", err)
	}
	return "t_" + hex.EncodeToString(buf[:]), nil
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return t
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
