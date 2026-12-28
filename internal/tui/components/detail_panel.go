package components

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Field is one process attribute or warning.
type Field struct {
	Label, Value string
	Warning      bool
}

// Fields renders a compact preview or the fully scrollable detail text.
// Keep command whitespace intact, including spaces inside arguments.
func (s Styles) Fields(width int, full bool, fields []Field) []string {
	const indent = 12
	limit := max(1, width-indent)
	var lines []string
	for _, f := range fields {
		value := domain.SafeText(f.Value)
		if value == "" {
			value = "<unknown>"
		}
		switch {
		case !full:
			value = ansi.Truncate(value, limit, "…")
		case f.Label == "Command":
			value = wrapAfter(value, " ", limit)
		case f.Label == "Executable" || f.Label == "CWD" || f.Label == "Git root":
			separator := "/"
			if strings.Contains(value, "\\") {
				separator = "\\"
			}
			value = wrapAfter(value, separator, limit)
		default:
			value = ansi.Wrap(value, limit, "")
		}
		label := f.Label + strings.Repeat(" ", max(0, indent-ansi.StringWidth(f.Label)))
		for _, part := range strings.Split(value, "\n") {
			line := s.Muted.Render(label) + part
			if f.Warning {
				line = s.Warning.Render(label + part)
			}
			lines = append(lines, line)
			label = strings.Repeat(" ", indent)
		}
	}
	return lines
}

// Prefer argument or path boundaries. Preserve whitespace in quoted values
// and only split individual names that cannot fit on a line.
func wrapAfter(value, separator string, limit int) string {
	var out strings.Builder
	column := 0
	for word := range strings.SplitAfterSeq(value, separator) {
		width := ansi.StringWidth(word)
		if column > 0 && column+width > limit {
			out.WriteByte('\n')
			column = 0
		}
		if width > limit {
			word = ansi.Hardwrap(word, limit, true)
			width = ansi.StringWidth(word[strings.LastIndexByte(word, '\n')+1:])
		}
		out.WriteString(word)
		column += width
	}
	return out.String()
}
