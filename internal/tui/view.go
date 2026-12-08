package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	userStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
	assistantStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("114"))
	toolStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	errorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	systemStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	accentStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("110"))
	cursorStyle    = lipgloss.NewStyle().Reverse(true)
	statusOKStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	statusBusy     = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	statusErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

// View renders the whole console.
func (m Model) View() string {
	if m.width < 40 {
		m.width = 40
	}
	if m.height < 12 {
		m.height = 12
	}
	header := m.headerLine()
	separator := dimStyle.Render(strings.Repeat("─", m.width))
	body := m.viewport()
	input := m.inputLine()
	status := m.statusLine()
	return strings.Join([]string{header, separator, body, input, status}, "\n")
}

func (m Model) headerLine() string {
	left := titleStyle.Render("CONSOLE")
	if m.width >= 52 {
		left += dimStyle.Render("  local agent console")
	}
	right := dimStyle.Render("no thread")
	if m.threadID != "" {
		right = dimStyle.Render(m.threadID)
	}
	if m.width >= 72 {
		charts := "charts on"
		if !m.charts {
			charts = "charts off"
		}
		right += dimStyle.Render(" · " + charts)
	}
	return fitSides(left, right, m.width)
}

func (m Model) statusLine() string {
	statusStyle := statusOKStyle
	switch {
	case m.status == "error":
		statusStyle = statusErr
	case m.busy:
		statusStyle = statusBusy
	}
	thread := "no thread"
	if m.threadID != "" {
		thread = m.threadID
	}
	left := statusStyle.Render(m.status) + dimStyle.Render(" · "+thread)
	if m.width >= 92 {
		left += dimStyle.Render(" · charts " + onOff(m.charts))
	}
	hints := "esc quit"
	if m.width >= 68 {
		hints = "/help · esc quit"
	}
	if m.width >= 88 {
		hints = "enter send · /help · esc quit"
	}
	return fitSides(left, dimStyle.Render(hints), m.width)
}

func (m Model) inputLine() string {
	prompt := accentStyle.Bold(true).Render("› ")
	available := m.width - lipgloss.Width(prompt) - 1
	if available < 8 {
		available = 8
	}
	if m.busy && len(m.input) == 0 {
		return prompt + dimStyle.Render("agent is working…")
	}

	start := 0
	if m.cursor > available {
		start = m.cursor - available
	}
	end := start + available
	if end > len(m.input) {
		end = len(m.input)
	}
	before := string(m.input[start:m.cursor])
	after := string(m.input[m.cursor:end])
	return prompt + before + cursorStyle.Render("▌") + after
}

func (m Model) viewport() string {
	area := maxInt(1, m.height-4)
	lines := m.transcriptLines(m.width)
	if len(lines) > area {
		maxScroll := len(lines) - area
		scroll := m.scroll
		if scroll < 0 {
			scroll = 0
		}
		if scroll > maxScroll {
			scroll = maxScroll
		}
		start := len(lines) - area - scroll
		lines = lines[start : start+area]
	}
	for len(lines) < area {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m Model) transcriptLines(width int) []string {
	if len(m.entries) == 0 {
		return m.emptyState(width)
	}
	var lines []string
	for _, e := range m.entries {
		lines = append(lines, m.renderEntry(e, width)...)
		lines = append(lines, "")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (m Model) renderEntry(e entry, width int) []string {
	prefix := "console › "
	prefixStyle := assistantStyle
	contentStyle := lipgloss.NewStyle()

	switch e.role {
	case "user":
		prefix, prefixStyle = "you › ", userStyle
	case "tool":
		prefix, prefixStyle = "· ", toolStyle
		contentStyle = toolStyle
	case "system":
		prefix, prefixStyle = "· ", systemStyle
		contentStyle = systemStyle
	case "error":
		prefix, prefixStyle = "! ", errorStyle
		contentStyle = errorStyle
	}

	contentWidth := width - lipgloss.Width(prefix)
	if contentWidth < 12 {
		contentWidth = 12
	}
	wrapped := wrapText(e.text, contentWidth)
	if len(wrapped) == 0 {
		wrapped = []string{""}
	}
	lines := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, prefixStyle.Render(prefix)+contentStyle.Render(line))
		} else {
			lines = append(lines, strings.Repeat(" ", lipgloss.Width(prefix))+contentStyle.Render(line))
		}
	}
	return lines
}

func (m Model) emptyState(width int) []string {
	lines := []string{
		titleStyle.Render("Welcome to Console"),
		dimStyle.Render("Local agent console. No network, no key."),
		"",
		"Ask about the demo data, or try:",
		"",
		"  " + accentStyle.Render("Revenue by region"),
		"  " + accentStyle.Render("Orders by status"),
		"  " + accentStyle.Render("Average response by team"),
		"  " + accentStyle.Render("Candidates by source"),
		"  " + accentStyle.Render("Security note on secrets"),
		"",
	}
	if !m.demoReady {
		lines = append(lines,
			errorStyle.Render("Demo data missing. Run /seed first."),
			"",
		)
	}
	lines = append(lines, "Type /help for commands. Esc quits.")
	return lines
}

func fitSides(left, right string, width int) string {
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	if leftWidth+rightWidth+1 > width {
		right = ""
		rightWidth = 0
	}
	if leftWidth > width {
		return left
	}
	gap := width - leftWidth - rightWidth
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func wrapText(text string, width int) []string {
	if width < 8 {
		width = 8
	}
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		raw = strings.TrimRight(raw, "\r")
		if lipgloss.Width(raw) <= width {
			out = append(out, raw)
			continue
		}
		words := strings.Fields(raw)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			if lipgloss.Width(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				for _, piece := range hardSplit(word, width) {
					out = append(out, piece)
				}
				continue
			}
			if line == "" {
				line = word
			} else if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func hardSplit(word string, width int) []string {
	runes := []rune(word)
	var pieces []string
	for len(runes) > width {
		pieces = append(pieces, string(runes[:width]))
		runes = runes[width:]
	}
	if len(runes) > 0 {
		pieces = append(pieces, string(runes))
	}
	return pieces
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}
