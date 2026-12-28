package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func (m *model) key(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC {
		return tea.Quit
	}
	// Ignore hidden controls and inputs after a shrink, while keeping
	// the resize screen's quit and cancel keys responsive.
	if m.tooSmall() {
		if msg.Paste {
			return nil
		}
		switch msg.String() {
		case "q":
			return tea.Quit
		case "esc":
			m.escape()
		}
		return nil
	}
	if m.filter.Focused() {
		return m.edit(msg)
	}
	if msg.Paste {
		return nil
	}
	key := msg.String()
	if key == "q" {
		return tea.Quit
	}
	if key == "esc" {
		m.escape()
		return nil
	}
	if m.move(key) {
		return nil
	}
	if m.confirm != nil {
		switch key {
		case "y":
			return m.stop()
		case "n":
			m.confirm = nil
		}
		return nil
	}
	if m.screen == help {
		if key == "?" || key == "enter" {
			m.screen, m.scroll = list, 0
		}
		return nil
	}
	switch key {
	case "?":
		m.screen, m.scroll = help, 0
	case "/":
		m.screen, m.scroll = list, 0
		return m.filter.Focus()
	case "r":
		return m.refresh(true)
	}
	row, ok := m.current()
	if !ok {
		return nil
	}
	switch key {
	case "enter":
		if m.screen == inspect {
			m.screen = list
		} else {
			m.screen = inspect
		}
		m.scroll = 0
	case "o", "c", "C":
		return m.desktopAction(key, row)
	case "x":
		return m.ask(row, domain.Graceful)
	case "X":
		return m.ask(row, domain.Force)
	}
	return nil
}

func (m *model) escape() {
	switch {
	case m.confirm != nil:
		m.confirm = nil
	case m.screen != list:
		m.screen, m.scroll = list, 0
	default:
		m.clearFilter()
	}
}

func (m *model) move(key string) bool {
	switch key {
	case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
	default:
		return false
	}
	pos := &m.selected
	page, last := m.layout().page, len(m.visible)-1
	if m.confirm != nil || m.screen != list {
		panel := m.panel()
		pos = &m.scroll
		if m.confirm != nil {
			pos = &m.confirm.scroll
		}
		page = panel.page(m.height)
		last = max(0, len(panel.body)-page)
		*pos = min(*pos, last)
	}
	switch key {
	case "up", "k":
		*pos--
	case "down", "j":
		*pos++
	case "pgup":
		*pos -= page
	case "pgdown":
		*pos += page
	case "home":
		*pos = 0
	case "end":
		*pos = last
	}
	*pos = max(0, min(*pos, last))
	return true
}
