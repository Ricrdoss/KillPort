package tui

import (
	"os"

	"github.com/charmbracelet/lipgloss"

	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

func newStyles(theme string) components.Styles {
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor || theme == "plain" {
		return components.Styles{}
	}
	// Leave the background and ordinary text to the terminal. Use its own
	// palette on basic ANSI terminals and mid-tones on richer displays.
	color := func(rgb, indexed, basic string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.CompleteColor{
			TrueColor: rgb, ANSI256: indexed, ANSI: basic,
		})
	}
	// Only the active row owns its background. Pair both colors so the
	// selection remains legible on light and dark terminal themes.
	selection := color("#D5E9FF", "195", "15").Background(lipgloss.CompleteColor{
		TrueColor: "#213B59", ANSI256: "24", ANSI: "4",
	})
	return components.Styles{
		Accent:   color("#589FF4", "75", "12").Bold(true),
		Title:    lipgloss.NewStyle().Bold(true),
		Selected: selection.Bold(true),
		Muted:    color("#8895A7", "245", "8"),
		Border:   color("#526176", "60", "8"),
		Success:  color("#49B590", "72", "2"),
		Warning:  color("#D69B40", "172", "3"),
		Error:    color("#E56961", "167", "1").Bold(true),
	}
}
