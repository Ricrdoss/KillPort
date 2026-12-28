package tui

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type qaAdapter struct {
	mu          sync.Mutex
	listeners   []domain.RawListener
	listErr     error
	procs       map[domain.ProcessID]domain.ProcessInfo
	procErrs    map[domain.ProcessID]error
	termErrs    map[domain.ProcessID]error
	terminated  []domain.ProcessID
	modes       []domain.TerminationMode
	signalState map[domain.ProcessID]bool
}

func newQAAdapter() *qaAdapter {
	return &qaAdapter{
		procs:       make(map[domain.ProcessID]domain.ProcessInfo),
		procErrs:    make(map[domain.ProcessID]error),
		termErrs:    make(map[domain.ProcessID]error),
		signalState: make(map[domain.ProcessID]bool),
	}
}

func (a *qaAdapter) ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.listeners), a.listErr
}

func (a *qaAdapter) GetProcess(ctx context.Context, pid domain.ProcessID) (domain.ProcessInfo, error) {
	if err := ctx.Err(); err != nil {
		return domain.ProcessInfo{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.signalState[pid] {
		return domain.ProcessInfo{}, domain.ErrNotFound
	}
	if err, ok := a.procErrs[pid]; ok {
		return a.procs[pid], err
	}
	p, ok := a.procs[pid]
	if !ok {
		return domain.ProcessInfo{}, domain.ErrNotFound
	}
	return p, nil
}

func (*qaAdapter) CheckMode(domain.TerminationMode) error { return nil }

func (a *qaAdapter) Terminate(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.terminated = append(a.terminated, p.PID)
	a.modes = append(a.modes, mode)
	if err := a.termErrs[p.PID]; err != nil {
		return err
	}
	a.signalState[p.PID] = true
	return nil
}

func (a *qaAdapter) add(pid domain.ProcessID, port domain.Port, addr string, info domain.ProcessInfo) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listeners = append(a.listeners, domain.RawListener{
		Port:     port,
		Protocol: domain.ProtocolTCP,
		PID:      pid,
		Endpoint: domain.Endpoint{Address: addr},
		Name:     info.Name,
	})
	if pid.Valid() {
		a.procs[pid] = info
	}
}

func (a *qaAdapter) calls() ([]domain.ProcessID, []domain.TerminationMode) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.terminated), slices.Clone(a.modes)
}

func qaProc(pid domain.ProcessID, name string, started time.Time) domain.ProcessInfo {
	return domain.ProcessInfo{
		PID:          pid,
		Name:         name,
		Command:      name + " --dev",
		Args:         []string{name, "--dev"},
		Executable:   "/bin/" + name,
		CWD:          "/work/" + name,
		MemoryBytes:  32 << 20,
		StartedAt:    started,
		IsAccessible: true,
	}
}

func setupIntegrated(t *testing.T, cfg config.Config, a *qaAdapter) *model {
	t.Helper()
	cfg.Theme = "plain"
	cfg.GitDetection = false
	if cfg.TerminationTimeout == 0 {
		cfg.TerminationTimeout = 200 * time.Millisecond
	}
	api := service.New(a, cfg)
	m := newModel(t.Context(), api, cfg, &fakeDesktop{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	cmd := m.refresh(false)
	if cmd == nil {
		t.Fatal("initial refresh returned nil")
	}
	m.Update(cmd())
	return m
}

func TestTUIStaleConfirmationRejectedByRealService(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("pid reused between confirmation open and y press", func(t *testing.T) {
		a := newQAAdapter()
		a.add(200, 3000, "127.0.0.1", qaProc(200, "api", base))
		m := setupIntegrated(t, config.Defaults(), a)

		press(m, "X")
		if m.confirm == nil {
			t.Fatal("expected confirmation modal")
		}

		// Background refresh sees PID 200 reused with a newer start time.
		a.mu.Lock()
		p := a.procs[200]
		p.StartedAt = p.StartedAt.Add(time.Millisecond)
		a.procs[200] = p
		a.mu.Unlock()
		m.Update(m.refresh(false)())

		stopCmd := press(m, "y")
		if stopCmd == nil {
			t.Fatal("expected async stop command")
		}
		_, next := m.Update(stopCmd())
		if next == nil || m.stopping || m.busy != "" {
			t.Fatalf("unexpected model state after failed stop: stopping=%v busy=%q next=%v", m.stopping, m.busy, next)
		}
		pids, _ := a.calls()
		if len(pids) != 0 {
			t.Fatalf("reused PID must never be signaled, got %v", pids)
		}
		checkText(t, m.View(), "Stop failed for PID 200", domain.ErrChanged.Error())
	})

	t.Run("port reassigned to another pid while confirmation open", func(t *testing.T) {
		a := newQAAdapter()
		a.add(200, 3000, "127.0.0.1", qaProc(200, "old-srv", base))
		m := setupIntegrated(t, config.Defaults(), a)

		press(m, "x")
		if m.confirm == nil {
			t.Fatal("expected confirmation modal")
		}

		// PID 200 drops port 3000; PID 201 binds port 3000.
		a.mu.Lock()
		a.listeners = []domain.RawListener{
			{Port: 3000, Protocol: domain.ProtocolTCP, PID: 201, Endpoint: domain.Endpoint{Address: "127.0.0.1"}, Name: "new-srv"},
		}
		a.procs[201] = qaProc(201, "new-srv", base.Add(time.Second))
		a.mu.Unlock()
		m.Update(m.refresh(false)())

		m.Update(press(m, "y")())
		pids, _ := a.calls()
		if len(pids) != 0 {
			t.Fatalf("reassigned port must not signal old or new owner, got %v", pids)
		}
		checkText(t, m.View(), "Stop failed for PID 200", "no longer owns TCP port 3000")
	})
}

func TestTUIDualStackWithIPv6HiddenConfirmedStop(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("stops cleanly when shown ipv4 endpoint remains owned", func(t *testing.T) {
		a := newQAAdapter()
		p := qaProc(200, "dual", base)
		a.add(200, 3000, "127.0.0.1", p)
		a.add(200, 3000, "::1", p)

		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		m := setupIntegrated(t, cfg, a)

		press(m, "x")
		m.Update(press(m, "y")())
		pids, modes := a.calls()
		if len(pids) != 1 || pids[0] != 200 || modes[0] != domain.Graceful {
			t.Fatalf("expected graceful stop of PID 200, got pids=%v modes=%v", pids, modes)
		}
		checkText(t, m.View(), "Stopped PID 200")
	})

	t.Run("refuses when shown ipv4 endpoint is dropped leaving only hidden ipv6", func(t *testing.T) {
		a := newQAAdapter()
		p := qaProc(200, "dual", base)
		a.add(200, 3000, "127.0.0.1", p)
		a.add(200, 3000, "::1", p)

		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		m := setupIntegrated(t, cfg, a)

		press(m, "x")
		// Drop the IPv4 listener before user confirms.
		a.mu.Lock()
		a.listeners = []domain.RawListener{
			{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "::1"}, Name: "dual"},
		}
		a.mu.Unlock()

		m.Update(press(m, "y")())
		pids, _ := a.calls()
		if len(pids) != 0 {
			t.Fatalf("expected refusal when shown IPv4 endpoint vanished, got %v", pids)
		}
		checkText(t, m.View(), "Stop failed for PID 200", domain.ErrChanged.Error())
	})
}

func TestTUIProtectedAndInaccessibleTargetsNeverSignaled(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	selfPID := domain.ProcessID(os.Getpid())

	cases := []struct {
		name     string
		pid      domain.ProcessID
		setup    func(*qaAdapter)
		wantText string
	}{
		{
			name: "system process",
			pid:  200,
			setup: func(a *qaAdapter) {
				p := qaProc(200, "svchost.exe", base)
				p.System = true
				a.add(200, 3000, "127.0.0.1", p)
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "self process",
			pid:  selfPID,
			setup: func(a *qaAdapter) {
				a.add(selfPID, 3000, "127.0.0.1", qaProc(selfPID, "killport", base))
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "init pid 1",
			pid:  1,
			setup: func(a *qaAdapter) {
				p := qaProc(1, "init", base)
				p.System = true
				a.add(1, 3000, "127.0.0.1", p)
			},
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "inaccessible process",
			pid:  250,
			setup: func(a *qaAdapter) {
				a.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 250, Endpoint: domain.Endpoint{Address: "127.0.0.1"}, Name: "rootd"},
				}
				a.procs[250] = domain.ProcessInfo{PID: 250, Name: "rootd"}
				a.procErrs[250] = domain.ErrPermission
			},
			wantText: domain.ErrPermission.Error(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newQAAdapter()
			tc.setup(a)
			cfg := config.Defaults()
			cfg.ShowSystemProcesses = true
			m := setupIntegrated(t, cfg, a)

			press(m, "X")
			if m.confirm != nil {
				if cmd := press(m, "y"); cmd != nil {
					m.Update(cmd())
				}
			}
			pids, _ := a.calls()
			if len(pids) != 0 {
				t.Fatalf("protected/inaccessible PID %d must never be signaled, got %v", tc.pid, pids)
			}
			checkText(t, m.View(), tc.wantText)
		})
	}
}

// Verify TUI confirmation surfaces hidden system and IPv6-only co-owners via
// KnownOwners even when display preferences exclude them from the table.
func TestTUIConfirmationCountsHiddenCoOwners(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("hidden system co-owner", func(t *testing.T) {
		a := newQAAdapter()
		a.add(200, 3000, "127.0.0.1", qaProc(200, "api", base))
		sys := qaProc(201, "svchost.exe", base)
		sys.System = true
		a.add(201, 3000, "127.0.0.1", sys)

		cfg := config.Defaults()
		cfg.ShowSystemProcesses = false
		m := setupIntegrated(t, cfg, a)
		if len(m.visible) != 1 {
			t.Fatalf("expected only user row visible, got %d", len(m.visible))
		}
		press(m, "x")
		if m.confirm == nil {
			t.Fatal("expected confirmation modal")
		}
		checkText(t, m.View(), "2 owners found", "selected PID only")
	})

	t.Run("hidden ipv6-only co-owner", func(t *testing.T) {
		a := newQAAdapter()
		a.add(200, 3000, "127.0.0.1", qaProc(200, "v4api", base))
		a.add(201, 3000, "::1", qaProc(201, "v6api", base))

		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		m := setupIntegrated(t, cfg, a)
		if len(m.visible) != 1 {
			t.Fatalf("expected only IPv4 row visible, got %d", len(m.visible))
		}
		press(m, "x")
		if m.confirm == nil {
			t.Fatal("expected confirmation modal")
		}
		checkText(t, m.View(), "2 owners found", "selected PID only")
	})
}

func TestTUIPartialAndFailedScansIntegrated(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a := newQAAdapter()
	a.add(200, 3000, "127.0.0.1", qaProc(200, "node", base))
	a.add(201, 3000, "127.0.0.1", qaProc(201, "go", base))

	m := setupIntegrated(t, config.Defaults(), a)

	// Filter hides PID 201 ("go"), but confirmation must still report 2 owners and stop only PID 200.
	press(m, "/")
	press(m, "node")
	special(m, tea.KeyEnter)
	press(m, "x")
	checkText(t, m.View(), "PID 200", "2 owners", "selected PID only")

	// Inject a malformed listener record -> discovery returns ErrPartial -> clears confirmation & disables stops.
	a.mu.Lock()
	a.listeners = append(a.listeners, domain.RawListener{Port: 8080, Protocol: "udp", PID: 202, Endpoint: domain.Endpoint{Address: "127.0.0.1"}})
	a.mu.Unlock()
	m.Update(m.refresh(false)())
	if m.confirm != nil {
		t.Fatal("partial scan did not cancel open confirmation")
	}
	checkText(t, m.View(), "Partial results", "stops disabled")

	// Stops must also remain disabled from inspect screen.
	special(m, tea.KeyEnter)
	if m.screen != inspect {
		t.Fatal("expected inspect screen")
	}
	press(m, "x")
	press(m, "X")
	if m.confirm != nil {
		t.Fatal("partial results allowed stop from inspect screen")
	}

	// Clean refresh restores actions and stops ONLY PID 200.
	a.mu.Lock()
	a.listeners = a.listeners[:2]
	a.mu.Unlock()
	m.Update(press(m, "r")())
	if m.warning != "" {
		t.Fatalf("expected warning cleared after clean refresh, got %q", m.warning)
	}
	press(m, "x")
	if m.confirm == nil {
		t.Fatal("expected confirmation restored after clean refresh")
	}
	m.Update(press(m, "y")())
	pids, modes := a.calls()
	if len(pids) != 1 || pids[0] != 200 || modes[0] != domain.Graceful {
		t.Fatalf("expected only PID 200 stopped gracefully, got pids=%v modes=%v", pids, modes)
	}
}
