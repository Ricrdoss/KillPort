package tui

import (
	"fmt"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

// A single geometry calculation drives both rendering and page navigation.
// The table always has a column header and at least one selectable row.
type listLayout struct {
	framed, gap, promptRules           bool
	tableWidth, page, preview, sidebar int
}

func (m *model) layout() listLayout {
	w := m.contentWidth()
	l := listLayout{
		tableWidth:  w,
		framed:      m.height >= 15 && w >= 48,
		gap:         m.height >= 22,
		promptRules: m.height >= 17,
	}
	// Branding, table labels, filter prompt, shortcut row and notifications.
	l.page = m.height - 4
	if l.framed {
		l.page -= 2
	}
	if l.gap {
		l.page--
	}
	if l.promptRules {
		l.page -= 2
	}
	// A transient notice should not switch a split view to a stacked one.
	available := l.page
	l.page -= len(m.status())
	if len(m.visible) > 0 {
		switch {
		case w >= 112 && available >= 13:
			l.sidebar = min(54, w*35/100)
			l.tableWidth -= l.sidebar + 5 // two spaces on each side of the divider
		case l.page >= 8:
			l.preview = min(7, l.page/2)
			l.page -= l.preview
		}
	}
	l.page = max(1, l.page)
	return l
}

func (m *model) keepVisible() {
	page := m.layout().page
	m.top = max(m.top, m.selected-page+1)
	m.top = max(0, min(m.top, m.selected, len(m.visible)-page))
}

func (m *model) table(width, page int) []string {
	// Always fit the selector, a five-digit port, a name and a full PID.
	free := width - 2 - 5 - 10 - 4
	uptime := free >= 19
	if uptime {
		free -= 8
	}
	memory := m.cfg.MemoryDisplay && free >= 21
	if memory {
		free -= 10
	}
	address := free >= 74
	if address {
		free -= 25
	}
	nameWidth := free
	project := free >= 23
	if project {
		nameWidth = min(26, free*2/5)
	}
	cols := []components.Column{
		{Label: "PORT", Width: 5},
		{Label: "PROCESS", Width: nameWidth},
		{Label: "PID", Width: 10, Right: true},
	}
	if memory {
		cols = append(cols, components.Column{Label: "MEMORY", Width: 8, Right: true})
	}
	if uptime {
		cols = append(cols, components.Column{Label: "UPTIME", Width: 6, Right: true})
	}
	if project {
		cols = append(cols, components.Column{Label: "PROJECT", Width: free - nameWidth - 2})
	}
	if address {
		cols = append(cols, components.Column{Label: "ADDRESS", Width: 23})
	}

	var rows [][]string
	for _, idx := range m.visible[m.top:min(len(m.visible), m.top+page)] {
		row := m.rows[idx]
		p := row.Process
		cells := []string{fmt.Sprint(row.Port), name(p), pid(row.PID)}
		if memory {
			cells = append(cells, domain.FormatMemory(p.MemoryBytes))
		}
		if uptime {
			cells = append(cells, domain.FormatUptime(p.Uptime))
		}
		if project {
			cells = append(cells, p.Project())
		}
		if address {
			cells = append(cells, addresses(row))
		}
		rows = append(rows, cells)
	}
	lines := m.styles.ProcessList(cols, rows, m.selected-m.top)
	if len(rows) == 0 {
		if page >= 5 {
			lines = append(lines, "")
		}
		lines = append(lines, "  "+m.styles.Title.Render(m.emptyState()))
	}
	for len(lines) < page+1 {
		lines = append(lines, "")
	}
	return lines
}

func (m *model) emptyState() string {
	switch {
	case m.loading && m.updated.IsZero():
		return "Scanning TCP listeners…"
	case m.warning != "":
		return "No results · r Retry"
	case m.filter.Value() != "":
		return "No matches · Esc clears filter"
	default:
		return "No listening TCP ports"
	}
}
