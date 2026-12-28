package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/process"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type fakeAPI struct {
	rows             []domain.Listener
	lists            []service.ListOptions
	stops            []domain.Listener
	modes            []domain.TerminationMode
	listErr, stopErr error
}

func (f *fakeAPI) List(ctx context.Context, opts service.ListOptions) ([]domain.Listener, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	f.lists = append(f.lists, opts)
	return f.rows, f.listErr
}

func (*fakeAPI) Targets(context.Context, domain.Port, domain.ProcessID) ([]domain.Listener, error) {
	panic("UI must act only on the confirmed snapshot")
}

func (*fakeAPI) CheckStop(row domain.Listener, _ domain.TerminationMode) error {
	return process.ValidateTarget(row)
}

func (f *fakeAPI) Stop(_ context.Context, row domain.Listener, mode domain.TerminationMode) error {
	f.stops = append(f.stops, row)
	f.modes = append(f.modes, mode)
	return f.stopErr
}

type fakeDesktop struct {
	opened domain.Port
	copied string
	err    error
}

func (f *fakeDesktop) Open(_ context.Context, port domain.Port) error {
	f.opened = port
	return f.err
}

func (f *fakeDesktop) Copy(_ context.Context, value string) error {
	f.copied = value
	return f.err
}

func syntheticPID(base domain.ProcessID) domain.ProcessID {
	if int(base) == os.Getpid() {
		return base + 1000
	}
	return base
}

func listener(port domain.Port, id domain.ProcessID, name string) domain.Listener {
	return domain.Listener{
		Port: port, PID: id, Protocol: domain.ProtocolTCP,
		Endpoints: []domain.Endpoint{{Address: "127.0.0.1", Family: domain.IPv4}, {Address: "::1", Family: domain.IPv6}},
		Process: domain.ProcessInfo{
			Name: name, PID: id, Command: name + " ./dev --watch", Executable: "/bin/" + name,
			CWD: "/work/backend/src", MemoryBytes: 42 << 20, Uptime: 15 * time.Minute,
			Git:          domain.GitInfo{IsRepository: true, Root: "/work/backend", Branch: "main"},
			IsAccessible: true, StartedAt: time.Unix(100, 0), Args: []string{name, "./dev", "--watch"},
		},
	}
}

func setup(t *testing.T, rows ...domain.Listener) (*model, *fakeAPI, *fakeDesktop) {
	t.Helper()
	cfg := config.Defaults()
	cfg.Theme = "plain"
	api := &fakeAPI{rows: rows}
	desk := &fakeDesktop{}
	m := newModel(t.Context(), api, cfg, desk)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m.Update(listMsg{rows: rows, at: time.Unix(1000, 0)})
	return m, api, desk
}

func press(m *model, key string) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return cmd
}

func special(m *model, key tea.KeyType) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: key})
	return cmd
}

func checkText(t *testing.T, view string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(view, part) {
			t.Errorf("missing %q in\n%s", part, view)
		}
	}
}

func TestAlternateScreenCleanup(t *testing.T) {
	for _, key := range []string{"q", "\x03"} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			m := newModel(ctx, &fakeAPI{}, config.Defaults(), &fakeDesktop{})
			var output bytes.Buffer
			err := m.run(tea.WithInput(strings.NewReader(key)), tea.WithOutput(&output), tea.WithoutSignalHandler())
			if err != nil {
				t.Fatal(err)
			}
			// Check the renderer's real escape sequences without modifying a TTY.
			trace := output.String()
			start := strings.Index(trace, "\x1b[?1049h")
			exit := strings.Index(trace, "\x1b[?1049l")
			if start < 0 || exit <= start || !strings.Contains(trace[start:], "\x1b[?25h") {
				t.Fatalf("alternate screen or cursor not restored: %q", trace)
			}
		})
	}
}

func TestInitialAndEmpty(t *testing.T) {
	api := &fakeAPI{}
	m := newModel(t.Context(), api, config.Defaults(), &fakeDesktop{})
	if m.View() != "" {
		t.Fatal("rendered before first window size")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	init := m.Init()
	checkText(t, m.View(), "KillPort", "Scanning TCP listeners")
	if len(api.lists) != 0 {
		t.Fatal("synchronous list in Init")
	}
	commands := init().(tea.BatchMsg)
	if len(commands) != 2 {
		t.Fatal("expected one scan and one timer")
	}
	m.Update(commands[0]())
	checkText(t, m.View(), "0 TCP ports", "No listening TCP ports", "r Refresh")
	if len(api.lists) != 1 || api.lists[0] != (service.ListOptions{Sort: "port"}) {
		t.Fatalf("unexpected initial options %+v", api.lists)
	}
	for _, k := range []string{"x", "X", "c", "C", "o", "j", "k"} {
		if press(m, k) != nil || m.confirm != nil {
			t.Fatalf("empty list acted on %q", k)
		}
	}
	special(m, tea.KeyEnter)
	if m.screen != list {
		t.Fatal("empty detail screen")
	}
}

func TestNavigationAndSelection(t *testing.T) {
	a, b := listener(80, 15, "server"), listener(80, 98, "other")
	c := listener(8080, 15, "server")
	m, _, _ := setup(t, a, b, c)
	for _, test := range []struct {
		key  string
		want int
	}{
		{"k", 0}, {"j", 1}, {"j", 2}, {"j", 2}, {"k", 1},
	} {
		press(m, test.key)
		if m.selected != test.want {
			t.Fatalf("%s selected %d, want %d", test.key, m.selected, test.want)
		}
	}
	special(m, tea.KeyUp)
	special(m, tea.KeyDown)
	checkText(t, m.View(), "2 TCP ports", "PID 98")
	m.Update(listMsg{rows: []domain.Listener{c, a, b}})
	if m.selected != 2 {
		t.Fatal("lost selected listener after reorder")
	}
	special(m, tea.KeyEnter)
	m.Update(listMsg{rows: []domain.Listener{c, a}})
	if m.selected != 1 || m.screen != list {
		t.Fatal("did not clamp selection and close vanished detail")
	}
	m.Update(listMsg{})
	if m.selected != 0 || m.top != 0 {
		t.Fatal("cursor outside empty table")
	}
}

func TestLiveFilterAndEscape(t *testing.T) {
	a, b := listener(3000, 44, "node"), listener(5000, 55, "python")
	b.Process.Command = "python uvicorn"
	b.Process.CWD = "/work/portal/web"
	b.Process.Git = domain.GitInfo{Root: "/work/portal", Branch: "feature"}
	for _, query := range []string{"5000", "55", "PYTH", "VICORN", "portal/we", "PoRtAl", "FEATURE"} {
		m, _, _ := setup(t, a, b)
		press(m, "j")
		press(m, "/")
		press(m, query)
		row, ok := m.current()
		if !ok || row.PID != 55 || len(m.visible) != 1 || !reflect.DeepEqual(m.rows, []domain.Listener{a, b}) {
			t.Fatalf("%q changed data or lost selection", query)
		}
		special(m, tea.KeyEnter)
		if m.filter.Focused() || m.filter.Value() != query || m.screen != list {
			t.Fatal("Enter should apply the query")
		}
		special(m, tea.KeyEnter)
		special(m, tea.KeyEsc)
		if m.screen != list || len(m.visible) != 1 {
			t.Fatal("Esc from inspection cleared filter")
		}
		special(m, tea.KeyEsc)
		if len(m.visible) != 2 || m.selected != 1 {
			t.Fatal("clearing filter lost selected row")
		}
	}
}

func TestTypingNeverInvokesShortcuts(t *testing.T) {
	m, api, desk := setup(t, listener(3000, 55, "xXyqrojkcC/"))
	press(m, "/")
	for _, k := range "xXyqrojkcC/" {
		if press(m, string(k)) != nil || m.confirm != nil {
			t.Fatalf("filter triggered %q", k)
		}
	}
	checkText(t, m.View(), "xXyqrojkcC/", "Enter Apply", "Esc Clear")
	press(m, "!")
	checkText(t, m.View(), "No matches")
	special(m, tea.KeyBackspace)
	if len(m.visible) != 1 {
		t.Fatal("backspace did not re-filter")
	}
	special(m, tea.KeyEsc)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("X"), Paste: true})
	if m.confirm != nil || m.filter.Focused() || m.filter.Value() != "" || len(api.stops) != 0 || desk.opened != 0 || desk.copied != "" {
		t.Fatal("pasted a shortcut or filter side effects")
	}
	for _, cmd := range []tea.Cmd{press(m, "q"), special(m, tea.KeyCtrlC)} {
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatal("missing quit command")
		}
	}
}

func TestRefreshCoalescesWithoutBlockingInput(t *testing.T) {
	m, api, _ := setup(t, listener(3000, 1, "a"), listener(4000, 2, "b"))
	m.cfg.DefaultSort = "pid"
	_, tick := m.Update(tickMsg{})
	scan := tick().(tea.BatchMsg)[0]
	m.Update(tickMsg{})
	press(m, "j")
	if !m.loading || m.queued || m.selected != 1 || len(api.lists) != 0 {
		t.Fatal("automatic scan blocked input or queued a second scan")
	}
	for range 2 {
		if press(m, "r") != nil || !m.queued {
			t.Fatal("manual scans should be coalesced")
		}
	}
	_, next := m.Update(scan())
	if next == nil || !m.loading || m.queued {
		t.Fatal("pending refresh lost")
	}
	m.Update(next())
	if m.loading || len(api.lists) != 2 || api.lists[0].Refresh || !api.lists[1].Refresh || api.lists[1].Sort != "pid" {
		t.Fatalf("unexpected scan sequence %+v", api.lists)
	}
	ctx, cancel := context.WithCancel(t.Context())
	m.ctx = ctx
	stop := m.tick()
	refresh := press(m, "r")
	cancel()
	if stop() != nil || !errors.Is(refresh().(listMsg).err, context.Canceled) {
		t.Fatal("command cancellation was not propagated")
	}
}

func TestPartialOrFailedScanDisablesStops(t *testing.T) {
	m, api, _ := setup(t, listener(3000, 40, "node"))
	press(m, "X")
	api.listErr = fmt.Errorf("%w: IPv6\x1b[2J\nfailed", domain.ErrPartial)
	api.rows = []domain.Listener{listener(443, 50, "nginx")}
	m.Update(m.refresh(false)())
	checkText(t, m.View(), "Partial results", "stops disabled", "nginx", "IPv6�[2J�failed")
	if m.confirm != nil || press(m, "y") != nil {
		t.Fatal("pending confirmation survived partial scan")
	}
	for _, k := range []string{"x", "X"} {
		press(m, k)
		if m.confirm != nil {
			t.Fatalf("partial results allowed %s", k)
		}
	}
	api.listErr = errors.New("access denied")
	m.Update(press(m, "r")())
	checkText(t, m.View(), "Refresh failed", "nginx", "access denied")
	press(m, "x")
	if m.confirm != nil {
		t.Fatal("stale snapshot allowed stop")
	}
	api.listErr = nil
	m.Update(press(m, "r")())
	press(m, "x")
	if m.confirm == nil || m.warning != "" {
		t.Fatal("successful refresh did not restore actions")
	}
}

func TestTinyScreenQuitEscapeAndIgnoreHiddenInput(t *testing.T) {
	p1, p2 := syntheticPID(41001), syntheticPID(41002)

	t.Run("filter focused before shrink ignores hidden input and supports q, Esc, Ctrl+C", func(t *testing.T) {
		m, api, desk := setup(t, listener(3000, p1, "node"), listener(5000, p2, "python"))
		press(m, "/")
		press(m, "node")
		if !m.filter.Focused() || m.filter.Value() != "node" || len(m.visible) != 1 {
			t.Fatal("filter setup failed")
		}

		m.Update(tea.WindowSizeMsg{Width: 34, Height: 8})
		checkText(t, m.View(), "Resize to 34×9 · q Quit")

		// Hidden inputs must not mutate the filter, selection, confirmation, or side effects.
		for _, k := range []string{"a", "x", "X", "r", "o", "c", "C", "?", "/", "j", "k"} {
			if cmd := press(m, k); cmd != nil {
				t.Fatalf("tiny screen returned command for %q", k)
			}
		}
		for _, k := range []tea.KeyType{tea.KeyBackspace, tea.KeyEnter, tea.KeyUp, tea.KeyDown} {
			if cmd := special(m, k); cmd != nil {
				t.Fatalf("tiny screen returned command for key %v", k)
			}
		}
		if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q"), Paste: true}); cmd != nil {
			t.Fatal("pasted q should be ignored on tiny screen")
		}
		if !m.filter.Focused() || m.filter.Value() != "node" || len(m.visible) != 1 || m.confirm != nil || len(api.lists) != 0 || len(api.stops) != 0 || desk.opened != 0 || desk.copied != "" {
			t.Fatalf("hidden input mutated state: focused=%v val=%q visible=%d confirm=%v",
				m.filter.Focused(), m.filter.Value(), len(m.visible), m.confirm)
		}

		// Both q and Ctrl+C must quit even though the filter was focused before shrinking.
		for _, cmd := range []tea.Cmd{press(m, "q"), special(m, tea.KeyCtrlC)} {
			if cmd == nil {
				t.Fatal("expected quit command on tiny screen")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatalf("expected tea.QuitMsg, got %T", cmd())
			}
		}

		// Esc clears and blurs the hidden filter.
		if cmd := special(m, tea.KeyEsc); cmd != nil {
			t.Fatal("Esc on tiny screen should not return a command")
		}
		if m.filter.Focused() || m.filter.Value() != "" || len(m.visible) != 2 {
			t.Fatalf("Esc did not clear hidden filter: focused=%v val=%q visible=%d",
				m.filter.Focused(), m.filter.Value(), len(m.visible))
		}
	})

	t.Run("confirmation and sub-screens on tiny screen allow q, Esc, Ctrl+C only", func(t *testing.T) {
		m, api, _ := setup(t, listener(3000, p1, "node"))
		press(m, "x")
		if m.confirm == nil {
			t.Fatal("expected confirmation modal")
		}
		m.Update(tea.WindowSizeMsg{Width: 20, Height: 4})
		for _, k := range []string{"y", "n", "j", "k"} {
			if cmd := press(m, k); cmd != nil {
				t.Fatalf("tiny screen confirm acted on %q", k)
			}
		}
		if m.confirm == nil || len(api.stops) != 0 {
			t.Fatal("tiny screen mutated hidden confirmation")
		}
		if cmd := press(m, "q"); cmd == nil {
			t.Fatal("q failed to quit from tiny confirmation screen")
		} else if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("expected tea.QuitMsg, got %T", cmd())
		}
		special(m, tea.KeyEsc)
		if m.confirm != nil {
			t.Fatal("Esc failed to cancel hidden confirmation")
		}

		m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
		special(m, tea.KeyEnter)
		if m.screen != inspect {
			t.Fatal("expected inspect screen")
		}
		m.Update(tea.WindowSizeMsg{Width: 20, Height: 4})
		if cmd := special(m, tea.KeyEnter); cmd != nil || m.screen != inspect {
			t.Fatal("tiny screen allowed Enter on hidden inspect screen")
		}
		special(m, tea.KeyEsc)
		if m.screen != list {
			t.Fatal("Esc failed to exit hidden inspect screen")
		}
	})
}

func TestFilterSelectsNearestSurvivingSourceRow(t *testing.T) {
	var rows []domain.Listener
	for i, name := range []string{"a", "b", "c", "api-1", "api-2", "api-3"} {
		rows = append(rows, listener(domain.Port(3000+i), domain.ProcessID(100+i), name))
	}
	m, _, _ := setup(t, rows...)
	m.selected = 2
	press(m, "/")
	press(m, "api-")
	if got, ok := m.current(); !ok || got.Process.Name != "api-1" {
		t.Fatalf("nearest selection = %q", got.Process.Name)
	}
}
