package components

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Footer chooses the most descriptive shortcut set that fits. Separate
// shortcuts with two spaces and the key from its description with one.
func (s Styles) Footer(width int, choices ...string) string {
	for _, choice := range choices {
		if ansi.StringWidth(choice) > width {
			continue
		}
		hints := strings.Split(choice, "  ")
		for i, hint := range hints {
			key, action, _ := strings.Cut(hint, " ")
			hints[i] = s.Title.Render(key) + " " + s.Muted.Render(action)
		}
		return strings.Join(hints, "  ")
	}
	return ""
}
