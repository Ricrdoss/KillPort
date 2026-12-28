// Package components contains stateless, terminal-cell-aware TUI renderers.
package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Styles is a terminal palette. Its zero value renders plain text.
type Styles struct {
	Accent, Title, Selected, Muted, Border, Success, Warning, Error lipgloss.Style
}

// Rule separates regions without enclosing their contents in boxes.
func (s Styles) Rule(width int) string {
	return s.Border.Render(strings.Repeat("─", max(0, width)))
}

// Split aligns two labels while reserving space for the right-hand label.
func Split(width int, left, right string) string {
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		left = ansi.Truncate(left, width-ansi.StringWidth(right)-1, "…")
		gap = width - ansi.StringWidth(left) - ansi.StringWidth(right)
	}
	return left + strings.Repeat(" ", max(1, gap)) + right
}

// Header uses a single line in compact windows. The scan timestamp stays
// visible during background refreshes so the layout doesn't flash every tick.
func (s Styles) Header(width, ports int, refresh string, warning, framed bool) []string {
	brand := s.brand()
	count := fmt.Sprintf("%d TCP ports", ports)
	if ports == 1 {
		count = "1 TCP port"
	}
	if framed {
		width -= 6
	}
	if width < 40 {
		count = fmt.Sprintf("%d TCP", ports)
	}
	status := s.Muted.Render(refresh)
	if width >= 51 && refresh != "Scanning" {
		live := s.Success.Render("●") + " Live"
		if warning {
			live = s.Warning.Render("● Check scan")
		}
		status = live + "  " + status
	}
	right := count + "   " + status
	subtitle := "   /   Local listeners"
	if ansi.StringWidth(brand+subtitle+right)+3 <= width {
		brand += s.Muted.Render(subtitle)
	}
	line := Split(width, brand, right)
	if !framed {
		return []string{line}
	}
	return s.Frame(width, []string{line})
}

// Frame draws a rounded border with two cells of padding on each side.
func (s Styles) Frame(inner int, lines []string) []string {
	edge := strings.Repeat("─", inner+4)
	out := []string{s.Border.Render("╭" + edge + "╮")}
	bar := s.Border.Render("│")
	for _, line := range lines {
		line = ansi.Truncate(line, inner, "…")
		out = append(out, bar+"  "+line+strings.Repeat(" ", inner-ansi.StringWidth(line)+2)+bar)
	}
	return append(out, s.Border.Render("╰"+edge+"╯"))
}

func (s Styles) brand() string {
	return s.Accent.Render(">_") + s.Title.Render(" KillPort")
}

// Heading keeps a panel's identity visible when its body scrolls.
func (s Styles) Heading(width int, title, info string, framed bool) []string {
	if framed {
		width -= 6
	}
	left := s.Title.Render(title)
	prefix := s.brand() + s.Muted.Render("   /   ")
	if ansi.StringWidth(prefix+left+info)+1 <= width {
		left = prefix + left
	}
	if info != "" && ansi.StringWidth(left)+ansi.StringWidth(info)+1 > width {
		left = s.Accent.Render(">_")
	}
	line := Split(width, left, info)
	if framed {
		return s.Frame(width, []string{line})
	}
	return []string{line, s.Rule(width)}
}
