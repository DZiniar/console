package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DZiniar/console/internal/agent"
	"github.com/DZiniar/console/internal/chart"
	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/store"
)

type entry struct {
	role string
	text string
}

type streamState struct {
	events     []agent.Event
	index      int
	entryIndex int
	pending    []rune
}

// Config wires the console to its store and agent.
type Config struct {
	Store      *store.Store
	Agent      *agent.Agent
	DemoDir    string
	ContentDir string
}

// Model is the Bubble Tea console state.
type Model struct {
	ctx        context.Context
	store      *store.Store
	agent      *agent.Agent
	demoDir    string
	contentDir string

	width  int
	height int

	input        []rune
	cursor       int
	history      []string
	historyIndex int

	entries   []entry
	threadID  string
	status    string
	busy      bool
	scroll    int
	stream    *streamState
	charts    bool
	demoReady bool
}

type agentResultMsg struct {
	events []agent.Event
}

type tickMsg struct{}

const helpText = `Commands

  /help             show this help
  /new              start a new thread
  /threads          list saved threads
  /open <id>        open a thread by id or unique prefix
  /sql [db] <query> run one read-only query
                    db: commerce, support or recruiting
  /docs <query>     search the four bundled notes
  /chart            toggle charts in replies
  /seed             regenerate notes and demo databases
  /quit             exit

Enter sends a question. Esc or Ctrl+C quits. Up and down recall history.
Question routing is local and deterministic; no network or model key is used.`

// New builds a console and restores the most recent saved thread.
func New(cfg Config) Model {
	m := Model{
		ctx:        context.Background(),
		store:      cfg.Store,
		agent:      cfg.Agent,
		demoDir:    cfg.DemoDir,
		contentDir: cfg.ContentDir,
		width:      80,
		height:     24,
		status:     "ready",
		charts:     true,
	}
	if m.agent == nil {
		m.agent = agent.New(cfg.DemoDir, cfg.ContentDir)
	}
	m.charts = m.agent.Charts
	if _, err := os.Stat(demo.FilePath(cfg.DemoDir, demo.Commerce)); err == nil {
		m.demoReady = true
	}
	if m.store != nil {
		m.loadLatest()
	}
	return m
}

// Init satisfies tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update handles terminal events and streamed agent events.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = maxInt(40, msg.Width)
		m.height = maxInt(12, msg.Height)
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case agentResultMsg:
		if len(msg.events) == 0 {
			m.busy = false
			m.status = "ready"
			return m, nil
		}
		m.stream = &streamState{events: msg.events, entryIndex: -1}
		m.status = "streaming reply"
		return m, tickCmd()
	case tickMsg:
		if m.stream == nil {
			return m, nil
		}
		return m.advanceStream()
	}
	return m, nil
}

func tickCmd() tea.Cmd {
	return tea.Tick(18*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) advanceStream() (tea.Model, tea.Cmd) {
	for {
		st := m.stream
		if st == nil {
			return m, nil
		}

		if len(st.pending) > 0 {
			n := 7
			if n > len(st.pending) {
				n = len(st.pending)
			}
			m.ensureAssistant()
			m.entries[st.entryIndex].text += string(st.pending[:n])
			st.pending = st.pending[n:]
			m.scroll = 0
			return m, tickCmd()
		}

		if st.index >= len(st.events) {
			m.finishStream()
			return m, nil
		}

		event := st.events[st.index]
		st.index++
		switch event.Kind {
		case agent.EventStatus:
			m.status = event.Text
		case agent.EventTool:
			m.status = event.Text
			m.appendEntry(entry{role: "tool", text: event.Text})
		case agent.EventText:
			if event.Text == "" {
				continue
			}
			m.ensureAssistant()
			if m.entries[st.entryIndex].text != "" {
				m.entries[st.entryIndex].text += "\n\n"
			}
			st.pending = []rune(event.Text)
		case agent.EventChart:
			if event.Chart == nil {
				continue
			}
			m.ensureAssistant()
			if m.entries[st.entryIndex].text != "" {
				m.entries[st.entryIndex].text += "\n\n"
			}
			m.entries[st.entryIndex].text += chart.Render(*event.Chart, 26)
			m.scroll = 0
		case agent.EventError:
			m.status = "error"
			m.appendEntry(entry{role: "error", text: event.Text})
		case agent.EventDone:
			m.finishStream()
			return m, nil
		}
	}
}

func (m *Model) ensureAssistant() {
	if m.stream == nil || m.stream.entryIndex >= 0 {
		return
	}
	m.entries = append(m.entries, entry{role: "assistant"})
	m.stream.entryIndex = len(m.entries) - 1
}

func (m *Model) finishStream() {
	if m.stream != nil && m.stream.entryIndex >= 0 && m.stream.entryIndex < len(m.entries) {
		content := strings.TrimSpace(m.entries[m.stream.entryIndex].text)
		if content != "" {
			m.saveMessage("assistant", content)
		}
	}
	m.stream = nil
	m.busy = false
	m.status = "ready"
	m.scroll = 0
}

func (m *Model) submit() (tea.Model, tea.Cmd) {
	line := strings.TrimSpace(string(m.input))
	m.input = nil
	m.cursor = 0
	if line == "" {
		return m, nil
	}
	m.addHistory(line)
	if strings.HasPrefix(line, "/") {
		return m.runCommand(line)
	}

	m.appendEntry(entry{role: "user", text: line})
	if err := m.ensureThread(line); err != nil {
		m.appendEntry(entry{role: "error", text: "Could not create thread: " + err.Error()})
	} else {
		m.saveMessage("user", line)
	}

	question := line
	console := m.agent
	ctx := m.ctx
	cmd := m.startStream(func() []agent.Event {
		return console.Answer(ctx, question)
	})
	return m, cmd
}

func (m *Model) runCommand(line string) (tea.Model, tea.Cmd) {
	fields := strings.Fields(line)
	command := strings.ToLower(fields[0])
	argument := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))

	switch command {
	case "/quit", "/exit":
		return m, tea.Quit
	case "/help":
		m.appendEntry(entry{role: "user", text: line})
		m.appendEntry(entry{role: "system", text: helpText})
		return m, nil
	case "/new":
		m.threadID = ""
		m.entries = nil
		m.stream = nil
		m.busy = false
		m.scroll = 0
		m.status = "new thread"
		m.appendEntry(entry{role: "system", text: "New thread. Previous conversations are still saved; /threads lists them."})
		return m, nil
	case "/threads":
		m.appendEntry(entry{role: "user", text: line})
		m.showThreads()
		return m, nil
	case "/open":
		if argument == "" {
			m.appendEntry(entry{role: "user", text: line})
			m.appendEntry(entry{role: "error", text: "Usage: /open <id or unique prefix>"})
			return m, nil
		}
		if err := m.openThread(argument); err != nil {
			m.appendEntry(entry{role: "user", text: line})
			m.appendEntry(entry{role: "error", text: err.Error()})
		}
		return m, nil
	case "/chart":
		m.appendEntry(entry{role: "user", text: line})
		m.agent.Charts = !m.agent.Charts
		m.charts = m.agent.Charts
		state := "on"
		if !m.charts {
			state = "off"
		}
		m.appendEntry(entry{role: "system", text: "Charts are now " + state + "."})
		return m, nil
	case "/seed":
		m.appendEntry(entry{role: "user", text: line})
		report, err := demo.Seed(m.demoDir, m.contentDir)
		if err != nil {
			m.appendEntry(entry{role: "error", text: "Seed failed: " + err.Error()})
			return m, nil
		}
		m.demoReady = true
		m.appendEntry(entry{role: "system", text: fmt.Sprintf(
			"Seeded %d notes and %d orders, %d tickets, %d candidates in %s.",
			report.Documents, report.Orders, report.Tickets, report.Candidates, report.DemoDir,
		)})
		return m, nil
	case "/sql":
		m.appendEntry(entry{role: "user", text: line})
		database, query := splitDatabase(argument)
		if query == "" {
			m.appendEntry(entry{role: "error", text: "Usage: /sql [commerce|support|recruiting] <SELECT query>"})
			return m, nil
		}
		m.saveMessage("user", line)
		console := m.agent
		ctx := m.ctx
		cmd := m.startStream(func() []agent.Event {
			return console.RunSQL(ctx, database, query, true)
		})
		return m, cmd
	case "/docs":
		m.appendEntry(entry{role: "user", text: line})
		if argument == "" {
			m.appendEntry(entry{role: "error", text: "Usage: /docs <query>"})
			return m, nil
		}
		m.saveMessage("user", line)
		console := m.agent
		ctx := m.ctx
		cmd := m.startStream(func() []agent.Event {
			return console.Documents(ctx, argument)
		})
		return m, cmd
	default:
		m.appendEntry(entry{role: "user", text: line})
		m.appendEntry(entry{role: "error", text: "Unknown command " + command + ". Type /help for the command list."})
		return m, nil
	}
}

func (m *Model) startStream(run func() []agent.Event) tea.Cmd {
	m.busy = true
	m.status = "thinking"
	m.stream = nil
	m.scroll = 0
	return func() tea.Msg {
		return agentResultMsg{events: run()}
	}
}

func (m *Model) ensureThread(question string) error {
	if m.threadID != "" {
		return nil
	}
	if m.store == nil {
		return fmt.Errorf("conversation store is unavailable")
	}
	title := strings.Join(strings.Fields(question), " ")
	runes := []rune(title)
	if len(runes) > 72 {
		title = string(runes[:71]) + "…"
	}
	thread, err := m.store.CreateThread(m.ctx, title)
	if err != nil {
		return err
	}
	m.threadID = thread.ID
	return nil
}

func (m *Model) saveMessage(role, content string) {
	if m.store == nil || m.threadID == "" || strings.TrimSpace(content) == "" {
		return
	}
	if _, err := m.store.AppendMessage(m.ctx, m.threadID, role, content); err != nil {
		m.appendEntry(entry{role: "error", text: "Could not save message: " + err.Error()})
	}
}

func (m *Model) appendEntry(e entry) {
	m.entries = append(m.entries, e)
	m.scroll = 0
}

func (m *Model) loadLatest() {
	thread, ok, err := m.store.LatestThread(m.ctx)
	if err != nil {
		m.appendEntry(entry{role: "error", text: "Could not load saved threads: " + err.Error()})
		return
	}
	if !ok {
		return
	}
	m.threadID = thread.ID
	m.loadMessages(thread.ID)
}

func (m *Model) loadMessages(threadID string) {
	messages, err := m.store.Messages(m.ctx, threadID)
	if err != nil {
		m.appendEntry(entry{role: "error", text: "Could not load thread: " + err.Error()})
		return
	}
	m.entries = nil
	for _, message := range messages {
		m.entries = append(m.entries, entry{role: message.Role, text: message.Content})
	}
	m.scroll = 0
}

func (m *Model) showThreads() {
	if m.store == nil {
		m.appendEntry(entry{role: "error", text: "Conversation store is unavailable."})
		return
	}
	threads, err := m.store.ListThreads(m.ctx, 12)
	if err != nil {
		m.appendEntry(entry{role: "error", text: "Could not list threads: " + err.Error()})
		return
	}
	if len(threads) == 0 {
		m.appendEntry(entry{role: "system", text: "No saved threads yet. Ask a question to create one."})
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Saved threads (%d):\n", len(threads))
	for _, thread := range threads {
		fmt.Fprintf(&b, "  %-16s %-10s %s (%d msgs)\n",
			thread.ID, shortAgo(thread.UpdatedAt), truncateText(thread.Title, 44), thread.MessageCount)
	}
	b.WriteString("\nUse /open <id> to restore a conversation.")
	m.appendEntry(entry{role: "system", text: b.String()})
}

func (m *Model) openThread(id string) error {
	if m.store == nil {
		return fmt.Errorf("conversation store is unavailable")
	}
	thread, err := m.store.ResolveThread(m.ctx, id)
	if err != nil {
		switch {
		case err == store.ErrNotFound:
			return fmt.Errorf("No thread matches %q.", id)
		case err == store.ErrAmbiguous:
			return fmt.Errorf("More than one thread starts with %q. Use a longer id.", id)
		default:
			return fmt.Errorf("Could not open thread: %v", err)
		}
	}
	m.threadID = thread.ID
	m.loadMessages(thread.ID)
	m.appendEntry(entry{role: "system", text: fmt.Sprintf("Opened %s — %s", thread.ID, thread.Title)})
	return nil
}

func splitDatabase(argument string) (database, query string) {
	argument = strings.TrimSpace(argument)
	fields := strings.SplitN(argument, " ", 2)
	if len(fields) == 0 {
		return "", ""
	}
	candidate := strings.ToLower(fields[0])
	if agent.IsDatabase(candidate) {
		database = candidate
		if len(fields) == 2 {
			query = strings.TrimSpace(fields[1])
		}
		return database, query
	}
	return "", argument
}

func shortAgo(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	delta := time.Since(t)
	switch {
	case delta < time.Minute:
		return "just now"
	case delta < time.Hour:
		return fmt.Sprintf("%dm ago", int(delta.Minutes()))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(delta.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(delta.Hours()/24))
	}
}

func truncateText(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit <= 1 {
		return string(runes[:limit])
	}
	return string(runes[:limit-1]) + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
