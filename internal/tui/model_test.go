package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DZiniar/console/internal/agent"
	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/store"
)

func TestEmptyState(t *testing.T) {
	m := New(Config{
		Agent:      agent.New("/missing/demo", "/missing/content"),
		DemoDir:    "/missing/demo",
		ContentDir: "/missing/content",
	})
	m.width, m.height = 80, 24
	view := m.View()
	for _, fragment := range []string{"Welcome to Console", "Revenue by region", "Demo data missing", "/help"} {
		if !strings.Contains(view, fragment) {
			t.Fatalf("view missing %q:\n%s", fragment, view)
		}
	}
}

func TestInputEditingAndHistory(t *testing.T) {
	m := New(Config{Agent: agent.New("", "")})
	m = typeText(m, "abc")
	if string(m.input) != "abc" || m.cursor != 3 {
		t.Fatalf("input = %q cursor = %d", string(m.input), m.cursor)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = apply(m, tea.KeyMsg{Type: tea.KeyBackspace})
	if string(m.input) != "ac" {
		t.Fatalf("after backspace input = %q", string(m.input))
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if len(m.input) != 0 {
		t.Fatalf("input after ctrl+u = %q", string(m.input))
	}

	m.addHistory("first question")
	m.addHistory("second question")
	m = apply(m, tea.KeyMsg{Type: tea.KeyUp})
	if string(m.input) != "second question" {
		t.Fatalf("history up = %q", string(m.input))
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyUp})
	if string(m.input) != "first question" {
		t.Fatalf("history up again = %q", string(m.input))
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyDown})
	if string(m.input) != "second question" {
		t.Fatalf("history down = %q", string(m.input))
	}
}

func TestHelpCommand(t *testing.T) {
	m := New(Config{Agent: agent.New("", "")})
	m.setInput("/help")
	updated, cmd := m.submit()
	m = updated
	if cmd != nil {
		t.Fatal("help should not start an agent command")
	}
	if len(m.entries) < 2 {
		t.Fatalf("entries = %+v", m.entries)
	}
	last := m.entries[len(m.entries)-1]
	if !strings.Contains(last.text, "/sql") || !strings.Contains(last.text, "/seed") {
		t.Fatalf("help text = %q", last.text)
	}
}

func TestChartToggle(t *testing.T) {
	m := New(Config{Agent: agent.New("", "")})
	m.setInput("/chart")
	updated, _ := m.submit()
	m = updated
	if m.agent.Charts {
		t.Fatal("charts should be off")
	}
	if !strings.Contains(m.entries[len(m.entries)-1].text, "off") {
		t.Fatalf("entries = %+v", m.entries)
	}
}

func TestSubmitStreamsAndPersists(t *testing.T) {
	root := t.TempDir()
	demoDir := filepath.Join(root, "demo")
	contentDir := filepath.Join(root, "content")
	if _, err := demo.Seed(demoDir, contentDir); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(root, "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m := New(Config{
		Store:      st,
		Agent:      agent.New(demoDir, contentDir),
		DemoDir:    demoDir,
		ContentDir: contentDir,
	})
	m.width, m.height = 80, 24

	m.setInput("Revenue by region")
	updated, cmd := m.submit()
	m = updated
	if cmd == nil {
		t.Fatal("expected an agent command")
	}
	if m.threadID == "" {
		t.Fatal("expected a thread to be created")
	}
	if !m.busy {
		t.Fatal("console should be busy")
	}

	result := cmd()
	next, _ := m.Update(result)
	m = next.(Model)
	if m.stream == nil {
		t.Fatal("expected a stream")
	}

	for i := 0; m.busy && i < 10000; i++ {
		updated, _ = m.advanceStream()
		m = updated
	}
	if m.busy {
		t.Fatal("stream did not finish")
	}
	if m.stream != nil {
		t.Fatal("stream should be cleared")
	}

	var assistant string
	for _, e := range m.entries {
		if e.role == "assistant" {
			assistant = e.text
		}
	}
	if !strings.Contains(assistant, "Revenue by region") || !strings.Contains(assistant, "█") {
		t.Fatalf("assistant entry = %q", assistant)
	}

	messages, err := st.Messages(context.Background(), m.threadID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}
	if messages[0].Role != "user" || messages[1].Role != "assistant" {
		t.Fatalf("roles = %q, %q", messages[0].Role, messages[1].Role)
	}
	if !strings.Contains(messages[1].Content, "Revenue by region") {
		t.Fatalf("saved assistant = %q", messages[1].Content)
	}

	view := m.View()
	if !strings.Contains(view, "console ›") || !strings.Contains(view, "ready") {
		t.Fatalf("view:\n%s", view)
	}
}

func TestOpenThreadByPrefix(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	thread, err := st.CreateThread(ctx, "Saved conversation")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendMessage(ctx, thread.ID, "user", "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendMessage(ctx, thread.ID, "assistant", "hi there"); err != nil {
		t.Fatal(err)
	}

	m := New(Config{Store: st, Agent: agent.New("", "")})
	m.width, m.height = 80, 24
	if err := m.openThread(thread.ID[:7]); err != nil {
		t.Fatal(err)
	}
	if m.threadID != thread.ID {
		t.Fatalf("thread = %q, want %q", m.threadID, thread.ID)
	}
	if len(m.entries) != 3 {
		t.Fatalf("entries = %+v", m.entries)
	}
	if m.entries[0].text != "hello" || m.entries[1].text != "hi there" {
		t.Fatalf("entries = %+v", m.entries)
	}
}

func TestSplitDatabase(t *testing.T) {
	cases := []struct {
		argument string
		database string
		query    string
	}{
		{"SELECT 1", "", "SELECT 1"},
		{"support SELECT * FROM tickets", "support", "SELECT * FROM tickets"},
		{"COMMERCE SELECT 1", "commerce", "SELECT 1"},
		{"", "", ""},
	}
	for _, tc := range cases {
		database, query := splitDatabase(tc.argument)
		if database != tc.database || query != tc.query {
			t.Errorf("splitDatabase(%q) = %q, %q; want %q, %q",
				tc.argument, database, query, tc.database, tc.query)
		}
	}
}

func typeText(m Model, text string) Model {
	for _, r := range text {
		m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func apply(m Model, msg tea.Msg) Model {
	updated, _ := m.Update(msg)
	return updated.(Model)
}
