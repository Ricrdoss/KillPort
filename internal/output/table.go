package output

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

var tableHeaders = [7]string{"PORT", "PROCESS", "PID", "MEMORY", "UPTIME", "PROJECT", "ADDRESS"}

// Table keeps each owner on one line and aligns columns by terminal cell width.
// Warnings are part of the row even if all of its process metadata is unavailable.
func Table(w io.Writer, rows []domain.Listener) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "No matching TCP listeners.")
		return err
	}

	const columnGap = 2
	type formattedRow struct {
		cells  [7]string
		widths [6]int
	}

	var colWidths [6]int
	var headerWidths [6]int
	for i := range headerWidths {
		headerWidths[i] = ansi.StringWidth(tableHeaders[i])
		colWidths[i] = headerWidths[i]
	}

	formatted := make([]formattedRow, len(rows))
	for i, row := range rows {
		p := row.Process
		name := p.Name
		if name == "" {
			name = "<unknown>"
		}
		pid := "—"
		if row.PID.Valid() {
			pid = strconv.Itoa(int(row.PID))
		}
		addresses := make([]string, 0, len(row.Endpoints))
		for _, ep := range row.Endpoints {
			addresses = append(addresses, ep.HostPort(row.Port))
		}
		last := "—"
		if len(addresses) > 0 {
			last = strings.Join(addresses, ", ")
		}
		warnings := make([]string, 0, len(p.Warnings))
		for _, warning := range p.Warnings {
			if warning != "" {
				warnings = append(warnings, warning)
			}
		}
		if len(warnings) > 0 {
			last += "  Warning: " + strings.Join(warnings, ", ")
		}

		cells := [7]string{
			strconv.Itoa(int(row.Port)),
			domain.SafeText(name),
			pid,
			domain.FormatMemory(p.MemoryBytes),
			domain.FormatUptime(p.Uptime),
			domain.SafeText(p.Project()),
			domain.SafeText(last),
		}
		var widths [6]int
		for col := range widths {
			widths[col] = ansi.StringWidth(cells[col])
			if widths[col] > colWidths[col] {
				colWidths[col] = widths[col]
			}
		}
		formatted[i] = formattedRow{cells: cells, widths: widths}
	}

	var b strings.Builder
	writeRow := func(cells [7]string, widths [6]int) {
		for col := range widths {
			b.WriteString(cells[col])
			b.WriteString(strings.Repeat(" ", colWidths[col]-widths[col]+columnGap))
		}
		b.WriteString(cells[6])
		b.WriteByte('\n')
	}

	writeRow(tableHeaders, headerWidths)
	for _, row := range formatted {
		writeRow(row.cells, row.widths)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
