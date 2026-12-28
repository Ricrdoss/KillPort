package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestVisualSelectionDuringFilteredResize(t *testing.T) {
	rows := make([]domain.Listener, 160)
	for i := range rows {
		name := "web"
		if i%2 == 0 {
			name = "db"
		}
		rows[i] = listener(domain.Port(40000+i), domain.ProcessID(2000000000+i), name)
	}
	m, _, _ := setup(t, rows...)
	special(m, tea.KeyEnd)
	press(m, "/")
	press(m, "web")
	for range 17 {
		special(m, tea.KeyUp)
	}
	// Follow an interior selection, including its ten-digit PID. The preview
	// can repeat these fields on separate lines, so check the table row.
	checkSelection := func() {
		t.Helper()
		checkBounds(t, m)
		row, ok := m.current()
		if !ok || row.PID != 2000000125 {
			t.Fatalf("lost selected listener at %dx%d, got PID %d", m.width, m.height, row.PID)
		}
		for line := range strings.SplitSeq(m.View(), "\n") {
			if strings.Contains(line, "40125") && strings.Contains(line, "web") && strings.Contains(line, "2000000125") {
				return
			}
		}
		t.Fatalf("selected row clipped at %dx%d\n%s", m.width, m.height, m.View())
	}
	for _, size := range []tea.WindowSizeMsg{
		{Width: 140, Height: 40}, {Width: minWidth, Height: minHeight},
		{Width: 80, Height: 24}, {Width: 52, Height: 13},
	} {
		m.Update(size)
		checkSelection()
	}
	special(m, tea.KeyEsc)
	checkSelection()
}

func TestVisualUnicodeFilterCaret(t *testing.T) {
	m, _, _ := setup(t)
	press(m, "/")
	// Learn the plain theme's caret from a short query without assuming
	// which glyph is used or where the filter is placed.
	press(m, "αβ")
	special(m, tea.KeyLeft)
	_, tail, left := strings.Cut(m.View(), "α")
	caret, _, right := strings.Cut(tail, "β")
	if !left || !right || strings.TrimSpace(caret) == "" || strings.Contains(caret, "\n") {
		t.Fatalf("no visible text caret between letters\n%s", m.View())
	}
	special(m, tea.KeyEsc)
	press(m, "/")
	query := strings.Repeat("界", 96) + "α" + strings.Repeat("字", 12)
	press(m, query)
	for range 12 {
		special(m, tea.KeyLeft)
	}
	// A one-cell change in width can move a clipping boundary into the
	// middle of a wide character on either side of the cursor.
	for _, width := range []int{minWidth, minWidth + 1, 79, 80, 81, 119, 120} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 18})
		checkBounds(t, m)
		if m.filter.Value() != query || !strings.Contains(m.View(), "α"+caret) {
			t.Errorf("caret lost beside the insertion point at width %d\n%s", width, m.View())
		}
	}
}
