package tui

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestBothModesRequireExplicitFrozenConfirmation(t *testing.T) {
	for _, test := range []struct {
		key, title string
		mode       domain.TerminationMode
	}{
		{"x", "Stop process gracefully?", domain.Graceful},
		{"X", "Force kill process?", domain.Force},
	} {
		t.Run(test.key, func(t *testing.T) {
			target := listener(3000, 40, "node")
			target.KnownOwners = 2
			m, api, _ := setup(t, target, listener(3000, 50, "go"))
			press(m, "/")
			press(m, "node")
			special(m, tea.KeyEnter)
			if press(m, test.key) != nil || m.confirm == nil {
				t.Fatal("expected a confirmation prompt")
			}
			checkText(t, m.View(), test.title, "PID 40", "Port 3000", "2 owners",
				"selected PID only", "Executable", "/bin/node", "node ./dev --watch", "data loss", "y Confirm", "Esc Cancel")
			special(m, tea.KeyEnter)
			m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y"), Paste: true})
			press(m, "X")
			if len(api.stops) != 0 || m.confirm == nil || m.confirm.mode != test.mode {
				t.Fatal("unconfirmed stop or mode change")
			}
			// Change both identity and slice-backed data before confirming.
			api.rows[0].Process.Args[0] = "changed"
			api.rows[0].Endpoints[0].Address = "0.0.0.0"
			api.rows = []domain.Listener{listener(3000, 99, "node")}
			m.Update(m.refresh(false)())
			checkText(t, m.View(), "PID 40", "2 owners")
			stop := press(m, "y")
			if stop == nil || len(api.stops) != 0 || press(m, "y") != nil || !m.stopping {
				t.Fatal("stop was synchronous, missing or duplicated")
			}
			press(m, "x")
			if m.confirm != nil {
				t.Fatal("concurrent stop allowed")
			}
			_, next := m.Update(stop())
			want := listener(3000, 40, "node")
			want.KnownOwners = 2
			if len(api.stops) != 1 || !reflect.DeepEqual(api.stops[0], want) || api.modes[0] != test.mode {
				t.Fatalf("wrong stop snapshot %+v %v", api.stops, api.modes)
			}
			if !m.loading || next == nil {
				t.Fatal("stop did not schedule rediscovery")
			}
			checkText(t, m.View(), "Stopped PID 40")
		})
	}
}

func TestCancelAndFailedStop(t *testing.T) {
	m, api, _ := setup(t, listener(3000, 40, "node"))
	press(m, "x")
	special(m, tea.KeyEsc)
	if m.confirm != nil {
		t.Fatal("Esc failed to cancel")
	}
	press(m, "X")
	press(m, "n")
	if m.confirm != nil || len(api.stops) != 0 {
		t.Fatal("n failed to cancel")
	}
	press(m, "x")
	m.Update(tea.WindowSizeMsg{Width: 10, Height: 3})
	if press(m, "y") != nil || m.confirm == nil {
		t.Fatal("accepted hidden confirmation")
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	api.stopErr = domain.ErrUnsupported
	m.Update(press(m, "y")())
	checkText(t, m.View(), "Stop failed for PID 40", domain.ErrUnsupported.Error())
	if len(api.modes) != 1 || api.modes[0] != domain.Graceful {
		t.Fatal("graceful failure escalated")
	}
}

func TestUnknownOwner(t *testing.T) {
	m, _, desktop := setup(t, listener(80, 0, ""))
	for _, k := range []string{"x", "X", "C"} {
		press(m, k)
	}
	if m.confirm != nil || desktop.copied != "" || m.busy != "" {
		t.Fatal("acted on an invalid PID")
	}
	checkText(t, m.View(), "<unknown>", "PID unavailable")
}

func TestDesktopActionsCaptureSelectionAndReportActualResults(t *testing.T) {
	row := listener(3000, 42, "node")
	row.Endpoints[0].Address = "0.0.0.0"
	m, _, desk := setup(t, row, listener(8080, 13, "dev"))
	open := press(m, "o")
	press(m, "j")
	if desk.opened != 0 || press(m, "c") != nil {
		t.Fatal("synchronous or overlapping desktop actions")
	}
	m.Update(open())
	if desk.opened != 3000 {
		t.Fatal("open did not use the captured port")
	}
	checkText(t, m.View(), "Opened http://localhost:3000")
	m.Update(press(m, "c")())
	if desk.copied != "http://localhost:8080" {
		t.Fatalf("copied %q", desk.copied)
	}
	first := m.noticeID
	m.Update(press(m, "C")())
	m.Update(expireMsg(first))
	if desk.copied != "13" {
		t.Fatalf("copied PID %q", desk.copied)
	}
	checkText(t, m.View(), "Copied 13")
	m.Update(expireMsg(m.noticeID))
	if m.notice != "" {
		t.Fatal("notice did not expire")
	}
	desk.err = errors.New("unavailable\x1b[2J\n")
	for _, k := range []string{"o", "c", "C"} {
		m.Update(press(m, k)())
		checkText(t, m.View(), "failed", "unavailable�[2J�")
		if strings.Contains(m.notice, "Copied") || strings.Contains(m.notice, "Opened") {
			t.Fatal("false success notification")
		}
	}
}

func TestAskPreflightRejectsProtectedUnreadableAndUnverifiableTargets(t *testing.T) {
	p1 := syntheticPID(40001)
	p2 := syntheticPID(40002)

	cases := []struct {
		name     string
		row      func() domain.Listener
		wantText string
	}{
		{
			name: "protected init pid 1",
			row: func() domain.Listener {
				return listener(3000, 1, "init")
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "protected system process",
			row: func() domain.Listener {
				r := listener(3000, p1, "system-svc")
				r.Process.System = true
				return r
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "mismatched process metadata pid",
			row: func() domain.Listener {
				r := listener(3000, p1, "worker")
				r.Process.PID = p2
				return r
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "unreadable inaccessible process",
			row: func() domain.Listener {
				r := listener(3000, p1, "rootd")
				r.Process.IsAccessible = false
				return r
			},
			wantText: domain.ErrPermission.Error(),
		},
		{
			name: "unverifiable zero start time",
			row: func() domain.Listener {
				r := listener(3000, p1, "node")
				r.Process.StartedAt = time.Time{}
				return r
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "unverifiable unknown name",
			row: func() domain.Listener {
				return listener(3000, p1, "<unknown>")
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "unverifiable blank name",
			row: func() domain.Listener {
				return listener(3000, p1, "   ")
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "non-tcp protocol",
			row: func() domain.Listener {
				r := listener(3000, p1, "node")
				r.Protocol = "udp"
				return r
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "zero port",
			row: func() domain.Listener {
				return listener(0, p1, "node")
			},
			wantText: "Cannot identify the listener owner",
		},
	}

	for _, tc := range cases {
		for _, key := range []string{"x", "X"} {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				m, api, _ := setup(t, tc.row())
				press(m, key)
				if m.confirm != nil {
					t.Fatalf("%s opened confirmation for invalid target", key)
				}
				if len(api.stops) != 0 || m.stopping || m.busy != "" {
					t.Fatalf("unexpected stop attempt: stops=%d stopping=%v busy=%q", len(api.stops), m.stopping, m.busy)
				}
				checkText(t, m.View(), tc.wantText)
			})
		}
	}
}

func TestConfirmationShowsVerifiedExecutableAndScrolls(t *testing.T) {
	pid := syntheticPID(40010)
	row := listener(8080, pid, "api-server")
	row.KnownOwners = 3
	row.Process.Executable = "/opt/services/api-server/releases/2026/bin/api-server"
	row.Process.Command = "api-server " + strings.Repeat("--flag=value ", 30) + "--tail-arg"
	m, _, _ := setup(t, row)
	m.Update(tea.WindowSizeMsg{Width: 44, Height: 11})

	press(m, "x")
	if m.confirm == nil {
		t.Fatal("expected confirmation modal")
	}
	checkBounds(t, m)
	checkText(t, m.View(), "3 owners found", "selected PID only", "Executable", "/opt/services")

	var seen strings.Builder
	for i := 0; i < 40; i++ {
		checkBounds(t, m)
		seen.WriteString(m.View())
		before := m.confirm.scroll
		special(m, tea.KeyPgDown)
		if m.confirm.scroll == before {
			break
		}
	}
	checkText(t, seen.String(), "api-server", "releases/2026/bin/api-", "--tail-arg")

	// Verify the full wrapped executable text is preserved without truncation.
	special(m, tea.KeyHome)
	var exe strings.Builder
	inExe := false
	for _, line := range strings.Split(m.View(), "\n") {
		content := strings.TrimPrefix(line, " ")
		switch {
		case strings.HasPrefix(content, "Executable"):
			inExe = true
			exe.WriteString(content[12:])
		case inExe && strings.HasPrefix(content, "            "):
			exe.WriteString(content[12:])
		case inExe:
			inExe = false
		}
	}
	if exe.String() != row.Process.Executable {
		t.Fatalf("wrapped executable = %q, want %q", exe.String(), row.Process.Executable)
	}

	row.Process.Executable = ""
	m2, _, _ := setup(t, row)
	press(m2, "X")
	if m2.confirm != nil {
		t.Fatal("cannot confirm a target without a verified executable")
	}
	checkBounds(t, m2)
	checkText(t, m2.View(), "cannot identify PID")
}
