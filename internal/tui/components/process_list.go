package components

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Column defines a label and its width in terminal cells.
type Column struct {
	Label string
	Width int
	Right bool
}

// ProcessList aligns the visible slice of a table, including wide glyphs.
// A marker keeps the active row identifiable without color.
func (s Styles) ProcessList(cols []Column, rows [][]string, selected int) []string {
	line := func(cells []string, selected bool) string {
		fields := make([]string, len(cols))
		for i, c := range cols {
			value := c.Label
			if cells != nil {
				value = domain.SafeText(cells[i])
			}
			value = ansi.Truncate(value, c.Width, "…")
			pad := strings.Repeat(" ", max(0, c.Width-ansi.StringWidth(value)))
			if c.Right {
				fields[i] = pad + value
			} else {
				fields[i] = value + pad
			}
			if cells != nil && !selected {
				switch c.Label {
				case "PORT":
					fields[i] = s.Accent.Render(fields[i])
				case "PID", "MEMORY", "UPTIME", "ADDRESS":
					fields[i] = s.Muted.Render(fields[i])
				}
			}
		}
		return strings.Join(fields, "  ")
	}
	lines := []string{s.Muted.Render("  " + line(nil, false))}
	for i, cells := range rows {
		if i == selected {
			lines = append(lines, s.Selected.Render("› "+line(cells, true)))
		} else {
			lines = append(lines, "  "+line(cells, false))
		}
	}
	return lines
}
