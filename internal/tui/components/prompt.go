package components

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Prompt keeps the edit cursor and result count out of the scrolling table.
// A negative cursor marks an inactive input.
func (s Styles) Prompt(width int, query string, cursor, matches int) string {
	marker := s.Accent.Render("› ")
	query = domain.SafeText(query)
	hint := s.Title.Render("/") + s.Muted.Render(" Filter")
	if query != "" || cursor >= 0 {
		count := fmt.Sprintf("%d matches", matches)
		if matches == 1 {
			count = "1 match"
		}
		hint = s.Muted.Render(count)
		if cursor < 0 && width >= 50 {
			hint += s.Title.Render("   Esc") + s.Muted.Render(" Clear")
		}
	}
	room := width - ansi.StringWidth(hint) - 6
	var input string
	switch {
	case cursor >= 0:
		runes := []rune(query)
		cursor = min(cursor, len(runes))
		before, after := string(runes[:cursor]), string(runes[cursor:])
		// Leave room for the caret, the next glyph and the ellipsis.
		// A cut through a wide glyph can leave one more cell than requested.
		limit := room - 1 - min(3, ansi.StringWidth(after))
		if n := ansi.StringWidth(before); n > limit {
			cut := n - limit + 1
			if trimmed := ansi.TruncateLeft(before, cut, "…"); ansi.StringWidth(trimmed) <= limit {
				before = trimmed
			} else {
				before = ansi.TruncateLeft(before, cut+1, "…")
			}
		}
		after = ansi.Truncate(after, room-ansi.StringWidth(before)-1, "…")
		input = before + s.Accent.Render("│") + after
	case query != "":
		input = s.Title.Render(ansi.Truncate(query, room, "…"))
	default:
		placeholder := "Search by port, process, PID or project"
		if room < len(placeholder) {
			placeholder = "Search listeners"
		}
		input = s.Muted.Render(placeholder)
	}
	return Split(width, " "+marker+input, hint+" ")
}
