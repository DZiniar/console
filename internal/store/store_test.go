package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestThreadPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "console.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	first, err := st.CreateThread(ctx, "  Revenue by region  ")
	if err != nil {
		t.Fatal(err)
	}
	if first.Title != "Revenue by region" {
		t.Fatalf("title = %q", first.Title)
	}
	if _, err := st.AppendMessage(ctx, first.ID, "user", "Revenue by region"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendMessage(ctx, first.ID, "assistant", "APAC leads."); err != nil {
		t.Fatal(err)
	}

	messages, err := st.Messages(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}
	if messages[0].Role != "user" || messages[1].Role != "assistant" {
		t.Fatalf("roles = %q, %q", messages[0].Role, messages[1].Role)
	}
	if messages[1].Content != "APAC leads." {
		t.Fatalf("content = %q", messages[1].Content)
	}

	loaded, err := st.GetThread(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MessageCount != 2 {
		t.Fatalf("message count = %d, want 2", loaded.MessageCount)
	}
	if loaded.CreatedAt.IsZero() || loaded.UpdatedAt.IsZero() {
		t.Fatal("timestamps should be populated")
	}

	resolved, err := st.ResolveThread(ctx, first.ID[:8])
	if err != nil {
		t.Fatalf("resolve prefix: %v", err)
	}
	if resolved.ID != first.ID {
		t.Fatalf("resolved %q, want %q", resolved.ID, first.ID)
	}

	second, err := st.CreateThread(ctx, "Second thread")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendMessage(ctx, second.ID, "user", "hello"); err != nil {
		t.Fatal(err)
	}
	threads, err := st.ListThreads(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 2 || threads[0].ID != second.ID {
		t.Fatalf("threads = %+v", threads)
	}
	latest, ok, err := st.LatestThread(ctx)
	if err != nil || !ok || latest.ID != second.ID {
		t.Fatalf("latest = %+v, %v, %v", latest, ok, err)
	}

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	messages, err = reopened.Messages(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("after reopen messages = %d, want 2", len(messages))
	}
}

func TestThreadErrors(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	if _, err := st.GetThread(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetThread missing = %v, want ErrNotFound", err)
	}
	if _, err := st.ResolveThread(ctx, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveThread empty = %v, want ErrNotFound", err)
	}
	thread, err := st.CreateThread(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if thread.Title != "Untitled thread" {
		t.Fatalf("title = %q", thread.Title)
	}
	if _, err := st.AppendMessage(ctx, thread.ID, "narrator", "hi"); err == nil {
		t.Fatal("invalid role should fail")
	}
	if _, err := st.AppendMessage(ctx, "missing", "user", "hi"); err == nil {
		t.Fatal("missing thread should fail due to foreign key")
	}
}

func TestLongTitle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	thread, err := st.CreateThread(context.Background(), strings.Repeat("word ", 40))
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(thread.Title)) > 80 {
		t.Fatalf("title is %d runes", len([]rune(thread.Title)))
	}
}
