package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

const minWidth, minHeight = 34, 9

func (m *model) tooSmall() bool    { return m.width < minWidth || m.height < minHeight }
func (m *model) contentWidth() int { return max(0, m.width-2) }

func (m *model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if m.tooSmall() {
		return ansi.Truncate(fmt.Sprintf("Resize to %d×%d · q Quit", minWidth, minHeight), m.width, "…")
	}
	var lines []string
	if m.confirm != nil || m.screen != list {
		lines = m.panelView()
	} else {
		lines = m.mainView()
	}
	for i, line := range lines {
		lines[i] = " " + ansi.Truncate(line, m.contentWidth(), "…")
	}
	return strings.Join(lines, "\n")
}

func (m *model) mainView() []string {
	w, s, l := m.contentWidth(), m.styles, m.layout()
	refresh := m.updated.Format("15:04:05")
	if m.updated.IsZero() {
		refresh = "Scanning"
		if m.warning != "" {
			refresh = "Offline"
		}
	}
	lines := s.Header(w, m.ports, refresh, m.warning != "", l.framed)
	if l.gap {
		lines = append(lines, "")
	}
	table := m.table(l.tableWidth, l.page)
	if l.sidebar > 0 {
		side := m.sidebar(l.sidebar, len(table))
		for i, line := range table {
			padding := strings.Repeat(" ", max(0, l.tableWidth-ansi.StringWidth(line)))
			table[i] = line + padding + s.Border.Render("  │  ") + side[i]
		}
	}
	lines = append(lines, table...)
	if l.preview > 0 {
		lines = append(lines, m.preview(l.preview)...)
	}
	lines = append(lines, m.status()...)

	cursor, rule := -1, s.Border
	if m.filter.Focused() {
		cursor, rule = m.filter.Position(), s.Accent
	}
	prompt := s.Prompt(w, m.filter.Value(), cursor, len(m.visible))
	if l.promptRules {
		edge := rule.Render(strings.Repeat("─", w))
		lines = append(lines, edge, prompt, edge)
	} else {
		lines = append(lines, prompt)
	}
	return append(lines, m.footer())
}

func (m *model) status() []string {
	s := m.styles
	var lines []string
	if m.warning != "" {
		lines = append(lines, s.Warning.Render(m.warning))
	}
	switch {
	case m.busy != "":
		lines = append(lines, s.Accent.Render(m.busy))
	case m.notice != "":
		lines = append(lines, m.notice)
	}
	return lines
}

func (m *model) footer() string {
	w, s := m.contentWidth()-1, m.styles
	if m.filter.Focused() {
		return " " + s.Footer(w, "↑↓ Select  Enter Apply  Esc Clear", "Enter Apply  Esc Clear")
	}
	if len(m.visible) == 0 {
		if m.filter.Value() != "" {
			return " " + s.Footer(w, "/ Edit  Esc Clear  r Refresh  q Quit", "/ Edit  Esc Clear  q Quit")
		}
		return " " + s.Footer(w, "r Refresh  ? Keys  q Quit")
	}
	actions := ""
	if m.warning == "" && m.busy == "" {
		actions = "x Stop  X Kill  "
	}
	return " " + s.Footer(w,
		"↑↓ Move  Enter Inspect  o Open  c Copy URL  C Copy PID  "+actions+"r Refresh  ? Keys  q Quit",
		"↑↓ Move  Enter Inspect  o Open  c Copy  "+actions+"? Keys  q Quit",
		"↑↓ Move  Enter Inspect  "+actions+"? Keys  q Quit",
		"↑↓ Move  Enter Inspect  ? Keys  q Quit",
		"Enter Inspect  ? Keys  q Quit")
}

// A panel keeps the identity, warnings and controls pinned while its
// body scrolls. Shrinking the body or growing the window clamps the offset.
type panel struct {
	fixed, body []string
	footer      string
	offset      int
	dialog      bool
	width       int
}

func (p panel) page(height int) int {
	room := height - len(p.fixed) - 1
	if p.dialog {
		room -= 3 // top and bottom edges plus the global shortcut row
	}
	return max(0, room)
}

func (m *model) panelView() []string {
	p := m.panel()
	room := p.page(m.height)
	offset := max(0, min(p.offset, len(p.body)-room))
	lines := append(p.fixed, p.body[offset:min(len(p.body), offset+room)]...)
	if !p.dialog {
		for len(lines) < m.height-1 {
			lines = append(lines, "")
		}
		return append(lines, p.footer)
	}

	lines = m.styles.Frame(p.width, append(lines, p.footer))
	out := make([]string, m.height)
	top := (m.height - 1 - len(lines)) / 2
	padding := strings.Repeat(" ", (m.contentWidth()-p.width-6)/2)
	for i, line := range lines {
		out[top+i] = padding + line
	}
	hints := "q Quit"
	if len(p.body) > room {
		hints = "↑↓ Scroll  PgUp/PgDn Page  q Quit"
	}
	out[m.height-1] = components.Split(m.contentWidth(), m.styles.Muted.Render(">_ KillPort"), m.styles.Footer(m.contentWidth(), hints))
	return out
}

func (m *model) panel() panel {
	if m.confirm != nil {
		return m.confirmationPanel()
	}
	if m.screen == help {
		return m.helpPanel()
	}
	return m.detailPanel()
}

func (m *model) helpPanel() panel {
	s, w := m.styles, m.contentWidth()
	keys := func(left, right string) string {
		return s.Accent.Render(left) + strings.Repeat(" ", 11-ansi.StringWidth(left)) + right
	}
	return panel{
		fixed: s.Heading(w, "Keyboard shortcuts", "", m.layout().framed),
		body: []string{
			"",
			s.Title.Render("Navigation"),
			keys("↑/k ↓/j", "Move or scroll"),
			keys("PgUp/Dn", "Move one page"),
			keys("Home/End", "First or last"),
			keys("/", "Filter live"),
			keys("Enter", "Apply or inspect"),
			keys("Esc", "Back or clear filter"),
			"",
			s.Title.Render("Selected process"),
			keys("o", "Open localhost"),
			keys("c", "Copy localhost URL"),
			keys("C", "Copy PID"),
			keys("x", "Stop gracefully"),
			keys("X", "Force kill"),
			keys("y / n", "Confirm / cancel"),
			"",
			s.Title.Render("Session"),
			keys("r", "Refresh now"),
			keys("?", "Keyboard shortcuts"),
			keys("q", "Quit"),
			keys("Ctrl+C", "Quit from any screen"),
		},
		offset: m.scroll,
		footer: s.Footer(w, "↑↓ Scroll  Esc Back  q Quit"),
	}
}
