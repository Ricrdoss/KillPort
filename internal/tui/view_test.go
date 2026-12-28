package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func checkBounds(t *testing.T, m *model) {
	t.Helper()
	view := m.View()
	if strings.ContainsAny(view, "\x1b\t\r\x07\u202e") {
		t.Fatalf("unsafe control characters in plain view %q", view)
	}
	lines := strings.Split(view, "\n")
	if len(lines) > max(1, m.height) || !m.tooSmall() && len(lines) != m.height {
		t.Fatalf("bad height for %dx%d, got %d lines\n%s", m.width, m.height, len(lines), view)
	}
	for i, line := range lines {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("line %d wider than %d cells: %q", i, m.width, line)
		}
	}
	if !m.tooSmall() && strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatal("footer vanished")
	}
}

func TestLayout(t *testing.T) {
	m, _, _ := setup(t, listener(3000, 40, "node"), listener(5173, 812, "vite"), listener(8080, 2044, "java"))
	for _, sz := range []tea.WindowSizeMsg{
		{Width: 80, Height: 24}, {Width: 38, Height: 14}, {Width: 120, Height: 9},
	} {
		m.Update(sz)
		checkBounds(t, m)
		t.Logf("%dx%d\n%s", sz.Width, sz.Height, m.View())
		checkText(t, m.View(), "KillPort", "3 TCP", "PORT", "PROCESS", "PID", "› 3000", "node")
		if sz.Width == 80 {
			checkText(t, m.View(), "MEMORY", "UPTIME", "PROJECT", "42 MB", "15m", "backend (main)", "Command", "127.0.0.1:3000", "[::1]:3000")
		}
		if sz.Width < 40 && strings.Contains(m.View(), "PROJECT") {
			t.Fatal("narrow view did not collapse columns")
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 26})
	m.cfg.MemoryDisplay = false
	for range 2 {
		if strings.Contains(strings.ToLower(m.View()), "memory") || strings.Contains(m.View(), "42 MB") {
			t.Fatal("disabled memory still displayed")
		}
		special(m, tea.KeyEnter)
	}
}

func TestResizeAcrossScreensAndNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	row := listener(65535, 2147483647, "服务器\x1b[2J\u202e💻")
	row.Process.Command = "danger\r\t\n\x07" + strings.Repeat("测试", 100)
	row.Process.Warnings = []string{"warning\n\x1b[2J"}
	row.Process.CWD = "/dir/\u202e\x1b[2J"
	row.Process.Git.Branch = "e\u0301\u202e"
	row.Endpoints[0].Address = "127.0.0.1\x1b[2J"
	m, _, _ := setup(t, row)
	m.styles = newStyles("auto")
	for _, screen := range []string{"list", "inspect", "X", "?", "/"} {
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 26})
		switch screen {
		case "list":
		case "inspect":
			special(m, tea.KeyEnter)
		case "/":
			press(m, "/")
			press(m, strings.Repeat("界", 230)+"\u202e")
		default:
			press(m, screen)
		}
		for _, width := range []int{0, 1, 8, 24, 33, 34, 39, 51, 65, 78, 111, 130} {
			for _, height := range []int{0, 1, 5, 8, 9, 12, 13, 19, 40} {
				m.Update(tea.WindowSizeMsg{Width: width, Height: height})
				checkBounds(t, m)
				if width >= 24 && m.tooSmall() && height > 0 {
					checkText(t, m.View(), "Resize")
				}
			}
		}
		special(m, tea.KeyEsc)
	}
}

func TestDetailAndLongCommand(t *testing.T) {
	row := listener(3000, 123, "node")
	row.Process.Command = "node " + strings.Repeat("long-argument ", 150) + "last-arg"
	row.Process.Warnings = []string{"working directory: permission denied"}
	row.Process.CWD = ""
	row.Process.Git.Detached = true
	row.Process.Git.Branch = "a1b2c3d"
	m, _, _ := setup(t, row)
	checkText(t, m.View(), "permission denied")
	special(m, tea.KeyEnter)
	m.Update(tea.WindowSizeMsg{Width: 46, Height: 12})
	checkText(t, m.View(), "PID 123", "Port 3000", "Command", "node", "Scroll")
	if strings.Contains(m.View(), "last-arg") {
		t.Fatal("expected long command to require scrolling")
	}
	var seen strings.Builder
	for i := 0; i < 50; i++ {
		checkBounds(t, m)
		seen.WriteString(m.View())
		last := m.scroll
		special(m, tea.KeyPgDown)
		if m.scroll == last {
			break
		}
	}
	checkText(t, seen.String(), "last-arg", "Executable", "/bin/node", "<permission denied>",
		"Git root", "Git branch", "detached: a1b2c3d", "42 MB", "15m", "TCP", "[::1]:3000")
	special(m, tea.KeyHome)
	if m.scroll != 0 {
		t.Fatal("Home failed")
	}
	special(m, tea.KeyEsc)
	press(m, "X")
	special(m, tea.KeyEnd)
	checkText(t, m.View(), "data loss", "last-arg", "y Confirm")
}

func TestScrollingLargeListAndHelp(t *testing.T) {
	rows := make([]domain.Listener, 1000)
	for i := range rows {
		rows[i] = listener(domain.Port(i+1000), domain.ProcessID(i+1), fmt.Sprintf("server-%d", i))
	}
	m, _, _ := setup(t, rows...)
	special(m, tea.KeyEnd)
	checkText(t, m.View(), "› 1999", "1000 of 1000")
	for _, height := range []int{9, 20, 32, 13} {
		m.Update(tea.WindowSizeMsg{Width: 90, Height: height})
		checkBounds(t, m)
		checkText(t, m.View(), "› 1999")
	}
	press(m, "?")
	checkText(t, m.View(), "Keyboard shortcuts")
	special(m, tea.KeyEnd)
	checkText(t, m.View(), "Copy PID", "Ctrl+C")
	special(m, tea.KeyEsc)
	if m.screen != list || m.selected != 999 {
		t.Fatal("help affected table selection")
	}
}

func TestPromptAndPreviewAcrossWindowSizes(t *testing.T) {
	m, _, _ := setup(t, listener(3000, 40, "node"), listener(5173, 812, "vite"))
	press(m, "j")
	for _, size := range []tea.WindowSizeMsg{
		{Width: 120, Height: 25}, {Width: 80, Height: 24}, {Width: 114, Height: 21},
	} {
		m.Update(size)
		checkBounds(t, m)
		view := m.View()
		checkText(t, view, ">_ KillPort", "2 TCP ports", "› 5173", "PID 812", "Command", "/ Filter")
		lines := strings.Split(view, "\n")
		if !strings.Contains(lines[len(lines)-3], "Search by port") {
			t.Errorf("missing bottom prompt at width %d", size.Width)
		}
		if size.Width >= 114 {
			checkText(t, view, "SELECTED PROCESS", "http://localhost:5173")
			m.notify("Copied 812", false)
			checkBounds(t, m)
			checkText(t, m.View(), "SELECTED PROCESS", "Copied 812")
			m.notice = ""
		} else if strings.Contains(view, "SELECTED PROCESS") {
			t.Error("expected stacked preview at 80 columns")
		}
	}
	press(m, "/")
	press(m, "vite")
	checkText(t, m.View(), "vite│", "1 match", "Enter Apply")
	special(m, tea.KeyEnter)
	checkText(t, m.View(), "1 match", "Esc Clear")
}

func TestLargeConfirmationScrollKeepsIdentity(t *testing.T) {
	row := listener(65535, syntheticPID(40101), "node")
	row.Process.Command = "node " + strings.Repeat("long-argument ", 240) + "--last-arg"
	m, _, _ := setup(t, row)
	press(m, "X")
	for _, size := range []tea.WindowSizeMsg{
		{Width: 120, Height: 30}, {Width: 58, Height: 15}, {Width: 36, Height: 10},
	} {
		m.Update(size)
		special(m, tea.KeyEnd)
		checkBounds(t, m)
		checkText(t, m.View(), "PID "+pid(row.PID), "Port 65535", "data loss", "--last-arg", "y Confirm")
	}
}
