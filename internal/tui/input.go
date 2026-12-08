package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) insert(text string) {
	text = strings.ReplaceAll(text, "\r\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	runes := []rune(text)
	if len(runes) == 0 {
		return
	}
	next := make([]rune, 0, len(m.input)+len(runes))
	next = append(next, m.input[:m.cursor]...)
	next = append(next, runes...)
	next = append(next, m.input[m.cursor:]...)
	m.input = next
	m.cursor += len(runes)
}

func (m *Model) backspace() {
	if m.cursor == 0 {
		return
	}
	m.input = append(m.input[:m.cursor-1], m.input[m.cursor:]...)
	m.cursor--
}

func (m *Model) deleteForward() {
	if m.cursor >= len(m.input) {
		return
	}
	m.input = append(m.input[:m.cursor], m.input[m.cursor+1:]...)
}

func (m *Model) deleteWordBackward() {
	if m.cursor == 0 {
		return
	}
	i := m.cursor
	for i > 0 && m.input[i-1] == ' ' {
		i--
	}
	for i > 0 && m.input[i-1] != ' ' {
		i--
	}
	m.input = append(m.input[:i], m.input[m.cursor:]...)
	m.cursor = i
}

func (m *Model) historyPrev() {
	if len(m.history) == 0 {
		return
	}
	if m.historyIndex > 0 {
		m.historyIndex--
	}
	m.setInput(m.history[m.historyIndex])
}

func (m *Model) historyNext() {
	if len(m.history) == 0 {
		return
	}
	if m.historyIndex < len(m.history)-1 {
		m.historyIndex++
		m.setInput(m.history[m.historyIndex])
		return
	}
	m.historyIndex = len(m.history)
	m.setInput("")
}

func (m *Model) setInput(text string) {
	m.input = []rune(text)
	m.cursor = len(m.input)
}

func (m *Model) addHistory(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if len(m.history) == 0 || m.history[len(m.history)-1] != text {
		m.history = append(m.history, text)
	}
	m.historyIndex = len(m.history)
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC, tea.KeyEsc:
		return m, tea.Quit
	case tea.KeyEnter:
		if m.busy {
			return m, nil
		}
		return m.submit()
	case tea.KeyBackspace:
		m.backspace()
	case tea.KeyDelete:
		m.deleteForward()
	case tea.KeyLeft:
		if m.cursor > 0 {
			m.cursor--
		}
	case tea.KeyRight:
		if m.cursor < len(m.input) {
			m.cursor++
		}
	case tea.KeyHome, tea.KeyCtrlA:
		m.cursor = 0
	case tea.KeyEnd, tea.KeyCtrlE:
		m.cursor = len(m.input)
	case tea.KeyCtrlU:
		m.input = nil
		m.cursor = 0
	case tea.KeyCtrlW:
		m.deleteWordBackward()
	case tea.KeyUp:
		if !m.busy {
			m.historyPrev()
		}
	case tea.KeyDown:
		if !m.busy {
			m.historyNext()
		}
	case tea.KeyPgUp:
		m.scroll += maxInt(1, (m.height-4)/2)
	case tea.KeyPgDown:
		m.scroll -= maxInt(1, (m.height-4)/2)
		if m.scroll < 0 {
			m.scroll = 0
		}
	case tea.KeySpace:
		m.insert(" ")
	case tea.KeyRunes:
		m.insert(string(msg.Runes))
	}
	return m, nil
}
