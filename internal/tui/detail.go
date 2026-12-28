package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

func name(p domain.ProcessInfo) string {
	if p.Name == "" {
		return "<unknown>"
	}
	return p.Name
}

func pid(id domain.ProcessID) string {
	if !id.Valid() {
		return "—"
	}
	return fmt.Sprint(id)
}

func addresses(row domain.Listener) string {
	if len(row.Endpoints) == 0 {
		return "—"
	}
	addrs := make([]string, len(row.Endpoints))
	for i, ep := range row.Endpoints {
		addrs[i] = ep.HostPort(row.Port)
	}
	return strings.Join(addrs, ", ")
}

func (m *model) fields(row domain.Listener, full bool) []components.Field {
	p := row.Process
	cwd := p.CWD
	var fields []components.Field
	if full {
		fields = append(fields, components.Field{Label: "Process", Value: name(p)})
	}
	for _, warning := range p.Warnings {
		if cwd == "" && (warning == "working directory: permission denied" ||
			strings.HasPrefix(warning, "Permission denied reading process")) {
			cwd = "<permission denied>"
		}
		fields = append(fields, components.Field{Label: "Warning", Value: warning, Warning: true})
	}
	if !p.IsAccessible && len(p.Warnings) == 0 {
		fields = append(fields, components.Field{Label: "Warning", Value: "Limited process access", Warning: true})
	}
	fields = append(fields,
		components.Field{Label: "Command", Value: p.Command},
		components.Field{Label: "CWD", Value: cwd},
		components.Field{Label: "Address", Value: addresses(row)},
		components.Field{Label: "Project", Value: p.Project()},
		components.Field{Label: "Executable", Value: p.Executable},
	)
	if !full {
		return fields
	}
	fields = append(fields,
		components.Field{Label: "Protocol", Value: strings.ToUpper(string(row.Protocol))},
		components.Field{Label: "URL", Value: row.URL()},
	)
	if m.cfg.MemoryDisplay {
		fields = append(fields, components.Field{Label: "Memory", Value: domain.FormatMemory(p.MemoryBytes)})
	}
	fields = append(fields, components.Field{Label: "Uptime", Value: domain.FormatUptime(p.Uptime)})
	if !p.StartedAt.IsZero() {
		fields = append(fields, components.Field{Label: "Started", Value: p.StartedAt.Local().Format("2006-01-02 15:04:05 MST")})
	}
	if p.Git.IsRepository || p.Git.Root != "" {
		branch := p.Git.Branch
		if p.Git.Detached {
			branch = "detached: " + branch
		}
		fields = append(fields,
			components.Field{Label: "Git root", Value: p.Git.Root},
			components.Field{Label: "Git branch", Value: branch},
		)
	}
	return fields
}

func (m *model) position() string {
	return fmt.Sprintf("%d of %d", m.selected+1, len(m.visible))
}

func (m *model) preview(height int) []string {
	row, _ := m.current()
	s, w := m.styles, m.contentWidth()
	left := s.Title.Render(domain.SafeText(name(row.Process))) + s.Muted.Render("  ·  PID "+pid(row.PID))
	right := s.Muted.Render(m.position())
	lines := []string{s.Rule(w), "  " + components.Split(w-3, left, right)}
	fields := m.fields(row, false)
	for _, field := range s.Fields(w-3, false, fields[:min(len(fields), height-2)]) {
		lines = append(lines, "  "+field)
	}
	return lines
}

// On wide terminals the same preview sits beside the list, with room for
// wrapped commands. Full metadata stays available in the scrollable detail.
func (m *model) sidebar(width, height int) []string {
	row, _ := m.current()
	s := m.styles
	lines := []string{
		components.Split(width, s.Muted.Render("SELECTED PROCESS"), s.Muted.Render(m.position())),
		components.Split(width, s.Title.Render(domain.SafeText(name(row.Process))), s.Muted.Render("PID "+pid(row.PID))),
		s.Accent.Render(row.URL()),
	}
	for _, field := range m.fields(row, false) {
		if len(lines)+3 > height {
			break
		}
		label := s.Muted.Render(field.Label)
		if field.Warning {
			label = s.Warning.Render(field.Label)
		}
		value := domain.SafeText(field.Value)
		if value == "" {
			value = "<unknown>"
		}
		limit := 2
		if field.Label == "Command" && height >= 20 {
			limit = 3
		}
		limit = min(limit, height-len(lines)-2)
		lines = append(lines, "", label)
		for range limit - 1 {
			if ansi.StringWidth(value) <= width {
				break
			}
			part := ansi.Truncate(value, width, "")
			lines = append(lines, part)
			value = strings.TrimPrefix(value, part)
		}
		lines = append(lines, ansi.Truncate(value, width, "…"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

func (m *model) detailPanel() panel {
	row, _ := m.current()
	w, s := m.contentWidth(), m.styles
	info := fmt.Sprintf("PID %s   Port %d", pid(row.PID), row.Port)
	heading := s.Heading(w, "Process details", info, m.layout().framed)
	if m.height >= 18 {
		heading = append(heading, "")
	}
	return panel{
		fixed:  append(heading, m.status()...),
		body:   s.Fields(w, true, m.fields(row, true)),
		offset: m.scroll,
		footer: s.Footer(w,
			"↑↓ Scroll  PgUp/PgDn Page  o Open  c Copy URL  C Copy PID  Esc Back  q Quit",
			"↑↓ Scroll  o Open  c URL  C PID  Esc Back  q Quit",
			"↑↓ Scroll  Esc Back  q Quit"),
	}
}
