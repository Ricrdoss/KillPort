package tui

import (
	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func newFilter() textinput.Model {
	input := textinput.New()
	input.CharLimit = 256
	input.Cursor.SetMode(cursor.CursorStatic)
	// Accept terminal bracketed paste. Never read the system clipboard here.
	input.KeyMap.Paste.Unbind()
	return input
}

func (m *model) edit(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		m.clearFilter()
	case tea.KeyEnter:
		m.filter.Blur()
	case tea.KeyUp, tea.KeyDown:
		m.move(msg.String())
	default:
		before := m.filter.Value()
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(msg)
		if before != m.filter.Value() {
			m.rebuild(m.rows)
		}
		return cmd
	}
	return nil
}

func (m *model) clearFilter() {
	m.filter.Blur()
	m.filter.Reset()
	m.rebuild(m.rows)
}

// Rebuild only the index. Keep the same listener, or a nearby visible row
// when the filter excluded it or it disappeared from the latest snapshot.
func (m *model) rebuild(rows []domain.Listener) {
	prev, hadSelection := m.current()
	prevIndex := 0
	if hadSelection {
		prevIndex = m.visible[m.selected]
	}
	query := m.filter.Value()
	m.rows = rows
	m.visible = m.visible[:0]
	found := false
	nearest := len(rows) + prevIndex + 1
	for i, row := range rows {
		if query != "" && !row.Matches(query) {
			continue
		}
		// Measure distance in the source list. Visible offsets change when
		// the filter hides rows above the previous selection.
		distance := max(i-prevIndex, prevIndex-i)
		if !found && distance < nearest {
			m.selected, nearest = len(m.visible), distance
		}
		if hadSelection && prev.Port == row.Port && prev.Protocol == row.Protocol && prev.PID == row.PID {
			m.selected = len(m.visible)
			found = true
		}
		m.visible = append(m.visible, i)
	}
	m.selected = max(0, min(m.selected, len(m.visible)-1))
	if !found && m.screen == inspect {
		m.screen, m.scroll = list, 0
	}
}
