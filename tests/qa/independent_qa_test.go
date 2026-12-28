package qa_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/cli"
	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/output"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type termCall struct {
	pid  domain.ProcessID
	mode domain.TerminationMode
}

type fakeAdapter struct {
	mu          sync.Mutex
	listeners   []domain.RawListener
	listErr     error
	listCalls   int
	procs       map[domain.ProcessID]domain.ProcessInfo
	procErrs    map[domain.ProcessID]error
	procHook    func(pid domain.ProcessID, call int) (domain.ProcessInfo, error, bool)
	procCalls   map[domain.ProcessID]int
	termErrs    map[domain.ProcessID]error
	termHook    func(p domain.ProcessInfo, mode domain.TerminationMode)
	terminated  []termCall
	liveAfter   map[domain.ProcessID]func(poll int) (domain.ProcessInfo, error)
	afterPolls  map[domain.ProcessID]int
	signalState map[domain.ProcessID]bool
}

func newFakeAdapter() *fakeAdapter {
	return &fakeAdapter{
		procs:       make(map[domain.ProcessID]domain.ProcessInfo),
		procErrs:    make(map[domain.ProcessID]error),
		procCalls:   make(map[domain.ProcessID]int),
		termErrs:    make(map[domain.ProcessID]error),
		liveAfter:   make(map[domain.ProcessID]func(int) (domain.ProcessInfo, error)),
		afterPolls:  make(map[domain.ProcessID]int),
		signalState: make(map[domain.ProcessID]bool),
	}
}

func (f *fakeAdapter) ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	return slices.Clone(f.listeners), f.listErr
}

func (f *fakeAdapter) GetProcess(ctx context.Context, pid domain.ProcessID) (domain.ProcessInfo, error) {
	if err := ctx.Err(); err != nil {
		return domain.ProcessInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.procCalls[pid]++
	call := f.procCalls[pid]
	if f.signalState[pid] {
		f.afterPolls[pid]++
		if fn, ok := f.liveAfter[pid]; ok {
			return fn(f.afterPolls[pid])
		}
		return domain.ProcessInfo{}, domain.ErrNotFound
	}
	if f.procHook != nil {
		if info, err, handled := f.procHook(pid, call); handled {
			return info, err
		}
	}
	if err, ok := f.procErrs[pid]; ok {
		return f.procs[pid], err
	}
	p, ok := f.procs[pid]
	if !ok {
		return domain.ProcessInfo{}, domain.ErrNotFound
	}
	return p, nil
}

func (*fakeAdapter) CheckMode(domain.TerminationMode) error { return nil }

func (f *fakeAdapter) Terminate(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.terminated = append(f.terminated, termCall{pid: p.PID, mode: mode})
	if f.termHook != nil {
		f.termHook(p, mode)
	}
	if err := f.termErrs[p.PID]; err != nil {
		return err
	}
	f.signalState[p.PID] = true
	return nil
}

func (f *fakeAdapter) termCalls() []termCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.terminated)
}

func (f *fakeAdapter) setListener(pid domain.ProcessID, port domain.Port, addr string, rawName string, info domain.ProcessInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listeners = append(f.listeners, domain.RawListener{
		Port:     port,
		Protocol: domain.ProtocolTCP,
		PID:      pid,
		Endpoint: domain.Endpoint{Address: addr},
		Name:     rawName,
	})
	if pid.Valid() {
		f.procs[pid] = info
	}
}

func sampleProcess(pid domain.ProcessID, name string, started time.Time) domain.ProcessInfo {
	return domain.ProcessInfo{
		PID:          pid,
		Name:         name,
		Command:      name + " --serve",
		Args:         []string{name, "--serve"},
		Executable:   "/usr/local/bin/" + name,
		CWD:          "/workspace/" + name,
		MemoryBytes:  64 << 20,
		StartedAt:    started,
		IsAccessible: true,
	}
}

// hookReader mutates adapter state when the confirmation prompt reads user input,
// simulating changes that occur while the operator reviews the prompt.
type hookReader struct {
	beforeRead func()
	once       sync.Once
	r          *strings.Reader
}

func (h *hookReader) Read(p []byte) (int, error) {
	h.once.Do(func() {
		if h.beforeRead != nil {
			h.beforeRead()
		}
	})
	return h.r.Read(p)
}

func runCLI(ctx context.Context, cfg config.Config, adapter *fakeAdapter, in io.Reader, args ...string) (int, string, string) {
	var out, diag bytes.Buffer
	api := service.New(adapter, cfg)
	code := cli.Run(ctx, args, in, &out, &diag, cli.Dependencies{API: api})
	return code, out.String(), diag.String()
}

func TestStaleConfirmationsRejectedBeforeSignal(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		args     []string
		mutate   func(f *fakeAdapter)
		wantCode int
		wantText string
	}{
		{
			name: "pid reused with newer start time",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.StartedAt = p.StartedAt.Add(time.Nanosecond)
				f.procs[200] = p
			},
			wantCode: 7,
			wantText: domain.ErrChanged.Error(),
		},
		{
			name: "process executable changed via exec",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.Executable = "/usr/local/bin/other"
				f.procs[200] = p
			},
			wantCode: 7,
			wantText: domain.ErrChanged.Error(),
		},
		{
			name: "process name changed after confirmation",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.Name = "renamed"
				f.procs[200] = p
			},
			wantCode: 7,
			wantText: domain.ErrChanged.Error(),
		},
		{
			name: "port ownership transferred to new pid while original lives",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 201, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
				}
				f.procs[201] = sampleProcess(201, "replacement", baseTime.Add(time.Second))
			},
			wantCode: 7,
			wantText: "no longer owns TCP port 3000",
		},
		{
			name: "confirmed dual-stack endpoint dropped before stop",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
				}
			},
			wantCode: 7,
			wantText: domain.ErrChanged.Error(),
		},
		{
			name: "target becomes system process after confirmation",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.System = true
				f.procs[200] = p
			},
			wantCode: 7,
			wantText: domain.ErrUnsafe.Error(),
		},
		{
			name: "target becomes inaccessible after confirmation",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.IsAccessible = false
				f.procs[200] = p
			},
			wantCode: 4,
			wantText: domain.ErrPermission.Error(),
		},
		{
			name: "discovery degrades to partial during stop revalidation",
			args: []string{"kill", "3000", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.listErr = domain.ErrPartial
			},
			wantCode: 6,
			wantText: domain.ErrPartial.Error(),
		},
		{
			name: "direct pid reused before confirmation completes",
			args: []string{"kill", "--pid", "200", "--json"},
			mutate: func(f *fakeAdapter) {
				f.mu.Lock()
				defer f.mu.Unlock()
				p := f.procs[200]
				p.StartedAt = p.StartedAt.Add(time.Millisecond)
				f.procs[200] = p
			},
			wantCode: 7,
			wantText: domain.ErrChanged.Error(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAdapter()
			p := sampleProcess(200, "api", baseTime)
			f.setListener(200, 3000, "127.0.0.1", "api", p)
			f.setListener(200, 3000, "::1", "api", p)

			in := &hookReader{
				beforeRead: func() { tc.mutate(f) },
				r:          strings.NewReader("y\n"),
			}
			cfg := config.Defaults()
			cfg.TerminationTimeout = 200 * time.Millisecond

			code, out, diag := runCLI(t.Context(), cfg, f, in, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d; out=%q diag=%q", code, tc.wantCode, out, diag)
			}
			if calls := f.termCalls(); len(calls) != 0 {
				t.Fatalf("stale target must never be signaled, got %+v", calls)
			}
			var op output.Operation
			if err := json.Unmarshal([]byte(out), &op); err != nil {
				t.Fatalf("invalid JSON %q: %v", out, err)
			}
			if len(op.Results) != 1 || op.Results[0].Success || !strings.Contains(op.Results[0].Error, tc.wantText) {
				t.Fatalf("unexpected operation result: %+v (diag=%q)", op, diag)
			}
			if tc.args[1] == "--pid" && f.listCalls != 0 {
				t.Fatalf("direct --pid stop should not scan listeners, got %d scans", f.listCalls)
			}
		})
	}
}

func TestConfirmationFreezesSnapshotAgainstNewOwners(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	f := newFakeAdapter()
	f.setListener(200, 3000, "127.0.0.1", "worker-a", sampleProcess(200, "worker-a", baseTime))
	f.setListener(201, 3000, "127.0.0.1", "worker-b", sampleProcess(201, "worker-b", baseTime))

	in := &hookReader{
		beforeRead: func() {
			// A third process binds port 3000 while the operator reads the prompt.
			f.setListener(202, 3000, "127.0.0.1", "newcomer", sampleProcess(202, "newcomer", baseTime.Add(time.Second)))
		},
		r: strings.NewReader("yes\n"),
	}
	cfg := config.Defaults()
	cfg.TerminationTimeout = 200 * time.Millisecond

	code, out, diag := runCLI(t.Context(), cfg, f, in, "kill", "3000", "--all", "--json")
	if code != 0 {
		t.Fatalf("code=%d out=%q diag=%q", code, out, diag)
	}
	calls := f.termCalls()
	if len(calls) != 2 || calls[0].pid != 200 || calls[1].pid != 201 {
		t.Fatalf("expected only frozen confirmed PIDs [200 201], got %+v", calls)
	}
	if strings.Contains(diag, "PID 202") {
		t.Fatalf("prompt should not have included newcomer PID 202: %q", diag)
	}
}

func TestRedirectedStderrRefusesConfirmation(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	f := newFakeAdapter()
	f.setListener(200, 3000, "127.0.0.1", "api", sampleProcess(200, "api", time.Unix(1000, 0)))

	var out bytes.Buffer
	api := service.New(f, config.Defaults())
	code := cli.Run(t.Context(), []string{"kill", "3000"}, strings.NewReader("y\n"), &out, w, cli.Dependencies{API: api})
	if closeErr := w.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	diagBytes, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 || len(f.termCalls()) != 0 || !strings.Contains(string(diagBytes), "--yes") {
		t.Fatalf("redirected stderr should refuse prompt: code=%d calls=%+v diag=%q", code, f.termCalls(), string(diagBytes))
	}
}

func TestHiddenAndProtectedOwners(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("ipv6-only hidden owner blocks single kill and joins all", func(t *testing.T) {
		f := newFakeAdapter()
		f.setListener(200, 3000, "127.0.0.1", "v4app", sampleProcess(200, "v4app", baseTime))
		f.setListener(201, 3000, "::1", "v6app", sampleProcess(201, "v6app", baseTime))

		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		cfg.TerminationTimeout = 200 * time.Millisecond

		// Display list hides the IPv6-only owner.
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--port", "3000", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var listed []domain.Listener
		if err := json.Unmarshal([]byte(out), &listed); err != nil {
			t.Fatal(err)
		}
		if len(listed) != 1 || listed[0].PID != 200 {
			t.Fatalf("expected only IPv4 owner in list, got %+v", listed)
		}

		// Target resolution must ignore ShowIPv6=false and detect both owners.
		code, _, diag = runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes")
		if code != 2 || len(f.termCalls()) != 0 || !strings.Contains(diag, "2 owners") {
			t.Fatalf("expected ambiguity refusal for hidden IPv6 owner: code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}

		// With --all, both owners are explicitly targeted and stopped.
		code, out, diag = runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("kill --all failed: code=%d out=%q diag=%q", code, out, diag)
		}
		if calls := f.termCalls(); len(calls) != 2 || calls[0].pid != 200 || calls[1].pid != 201 {
			t.Fatalf("expected both owners stopped, got %+v", calls)
		}
	})

	t.Run("system hidden owner blocks both single and all kills in preflight", func(t *testing.T) {
		f := newFakeAdapter()
		f.setListener(200, 3000, "127.0.0.1", "userapp", sampleProcess(200, "userapp", baseTime))
		sysProc := sampleProcess(201, "svchost.exe", baseTime)
		sysProc.System = true
		f.setListener(201, 3000, "127.0.0.1", "svchost.exe", sysProc)

		cfg := config.Defaults()
		cfg.ShowSystemProcesses = false

		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--port", "3000", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var listed []domain.Listener
		if err := json.Unmarshal([]byte(out), &listed); err != nil {
			t.Fatal(err)
		}
		if len(listed) != 1 || listed[0].PID != 200 {
			t.Fatalf("expected system owner hidden from list, got %+v", listed)
		}

		// Without --all: ambiguity error (2 owners).
		code, _, diag = runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes")
		if code != 2 || len(f.termCalls()) != 0 || !strings.Contains(diag, "2 owners") {
			t.Fatalf("expected 2-owner refusal, got code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}

		// With --all: preflight rejects protected system owner BEFORE stopping userapp (PID 200).
		code, _, diag = runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes")
		if code != 7 || len(f.termCalls()) != 0 || !strings.Contains(diag, domain.ErrUnsafe.Error()) {
			t.Fatalf("expected preflight ErrUnsafe with 0 kills, got code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}
	})

	t.Run("unresolved pid 0 hidden owner blocks single and all kills", func(t *testing.T) {
		f := newFakeAdapter()
		f.setListener(200, 3000, "127.0.0.1", "userapp", sampleProcess(200, "userapp", baseTime))
		f.setListener(0, 3000, "127.0.0.1", "", domain.ProcessInfo{})

		cfg := config.Defaults()
		code, _, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes")
		if code != 2 || len(f.termCalls()) != 0 || !strings.Contains(diag, "2 owners") {
			t.Fatalf("expected 2-owner refusal with PID 0, got code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}

		code, _, diag = runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes")
		if code != 7 || len(f.termCalls()) != 0 || !strings.Contains(diag, domain.ErrUnsafe.Error()) {
			t.Fatalf("expected preflight ErrUnsafe for PID 0, got code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}
	})

	t.Run("protected group member aborts all-kill before first signal", func(t *testing.T) {
		selfPID := domain.ProcessID(os.Getpid())
		cases := []struct {
			name     string
			secondID domain.ProcessID
			setup    func(*fakeAdapter)
			wantCode int
		}{
			{
				name:     "init pid 1",
				secondID: 1,
				setup: func(f *fakeAdapter) {
					p := sampleProcess(1, "init", baseTime)
					p.System = true
					f.setListener(1, 3000, "127.0.0.1", "init", p)
				},
				wantCode: 7,
			},
			{
				name:     "self process",
				secondID: selfPID,
				setup: func(f *fakeAdapter) {
					f.setListener(selfPID, 3000, "127.0.0.1", "killport", sampleProcess(selfPID, "killport", baseTime))
				},
				wantCode: 7,
			},
			{
				name:     "inaccessible owner",
				secondID: 250,
				setup: func(f *fakeAdapter) {
					f.setListener(250, 3000, "127.0.0.1", "rootd", domain.ProcessInfo{PID: 250, Name: "rootd"})
					f.procErrs[250] = domain.ErrPermission
				},
				wantCode: 4,
			},
			{
				name:     "zero started_at",
				secondID: 251,
				setup: func(f *fakeAdapter) {
					p := sampleProcess(251, "mystery", time.Time{})
					f.setListener(251, 3000, "127.0.0.1", "mystery", p)
				},
				wantCode: 7,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				f := newFakeAdapter()
				// Choose a valid PID lower than or distinct from secondID so ordering exercises both positions.
				goodPID := domain.ProcessID(200)
				if goodPID == selfPID {
					goodPID = 202
				}
				f.setListener(goodPID, 3000, "127.0.0.1", "good", sampleProcess(goodPID, "good", baseTime))
				tc.setup(f)

				code, _, diag := runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "kill", "3000", "--all", "--yes")
				if code != tc.wantCode || len(f.termCalls()) != 0 {
					t.Fatalf("expected code=%d and 0 signals, got code=%d calls=%+v diag=%q", tc.wantCode, code, f.termCalls(), diag)
				}
			})
		}
	})

	t.Run("pid 1 stays filtered as system when GetProcess returns empty ProcessInfo on error", func(t *testing.T) {
		f := newFakeAdapter()
		f.listeners = []domain.RawListener{
			{Port: 80, Protocol: domain.ProtocolTCP, PID: 1, Endpoint: domain.Endpoint{Address: "0.0.0.0"}},
			{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
		}
		f.procErrs[1] = domain.ErrPermission // zero-value ProcessInfo{} in f.procs[1]
		f.procs[200] = sampleProcess(200, "app", baseTime)

		cfg := config.Defaults()
		cfg.ShowSystemProcesses = false
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var rows []domain.Listener
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.PID == 1 {
				t.Fatalf("PID 1 leaked past ShowSystemProcesses=false after GetProcess error: %+v", row)
			}
		}
	})
}

// Regression test for Bug 1: enrichment falls back to RawListener.Name when
// GetProcess leaves Name as "<unknown>", causing cli kill --all preflight to
// pass and terminate PID A before failing on PID B inside Manager.Stop.
func TestPreflightRejectsUnidentifiableOwnerDespiteRawListenerName(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	f := newFakeAdapter()
	f.setListener(200, 3000, "127.0.0.1", "web", sampleProcess(200, "web", baseTime))

	// Simulates platform.system.GetProcess when executable & name lookup fail on
	// an otherwise accessible process, while discovery (e.g. macOS lsof) supplied RawListener.Name.
	unidentified := domain.ProcessInfo{
		PID:          201,
		Name:         "<unknown>",
		StartedAt:    baseTime,
		IsAccessible: true,
		Warnings:     []string{"executable: unavailable", "name: unavailable"},
	}
	f.setListener(201, 3000, "127.0.0.1", "helper", unidentified)

	cfg := config.Defaults()
	cfg.TerminationTimeout = 200 * time.Millisecond
	code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes", "--json")
	if len(f.termCalls()) != 0 {
		t.Fatalf("preflight should reject group before terminating any PID, but terminated %+v (code=%d out=%q diag=%q)", f.termCalls(), code, out, diag)
	}
	if code != 7 {
		t.Fatalf("expected exit code 7 (ErrUnsafe), got %d; out=%q diag=%q", code, out, diag)
	}
}

// Regression test for Bug 2: service.Targets uses enrichment.Enrich which turns
// ErrNotFound and ErrChanged from GetProcess into IsAccessible=false warnings,
// causing cli kill PORT to exit 4 (ErrPermission) instead of 3 or 7.
func TestKillPortPreservesInspectionErrorClassification(t *testing.T) {
	cases := []struct {
		name     string
		setup    func(*fakeAdapter)
		wantCode int
		wantErr  error
	}{
		{
			name: "owner exits between listener discovery and process inspection",
			setup: func(f *fakeAdapter) {
				f.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
				}
				f.procErrs[200] = domain.ErrNotFound
			},
			wantCode: 3,
			wantErr:  domain.ErrNotFound,
		},
		{
			name: "owner identity changes during target inspection",
			setup: func(f *fakeAdapter) {
				f.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
				}
				f.procErrs[200] = domain.ErrChanged
			},
			wantCode: 7,
			wantErr:  domain.ErrChanged,
		},
		{
			name: "mismatched pid returned during target inspection",
			setup: func(f *fakeAdapter) {
				f.listeners = []domain.RawListener{
					{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
				}
				f.procs[200] = sampleProcess(201, "other", time.Unix(1000, 0))
			},
			wantCode: 7,
			wantErr:  domain.ErrChanged,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAdapter()
			tc.setup(f)
			code, out, diag := runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "kill", "3000", "--yes", "--json")
			if len(f.termCalls()) != 0 {
				t.Fatalf("unexpected termination calls: %+v", f.termCalls())
			}
			if code != tc.wantCode {
				t.Fatalf("expected exit code %d (%v), got %d; out=%q diag=%q", tc.wantCode, tc.wantErr, code, out, diag)
			}
		})
	}
}

func TestProcessIdentityAndWaitSemantics(t *testing.T) {
	baseUTC := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("equivalent timestamp in different timezone matches identity", func(t *testing.T) {
		f := newFakeAdapter()
		pUTC := sampleProcess(200, "api", baseUTC)
		f.setListener(200, 3000, "127.0.0.1", "api", pUTC)
		f.procHook = func(pid domain.ProcessID, call int) (domain.ProcessInfo, error, bool) {
			if pid == 200 && call >= 2 {
				pLocal := pUTC
				pLocal.StartedAt = baseUTC.In(time.FixedZone("UTC+2", 2*3600))
				return pLocal, nil, true
			}
			return domain.ProcessInfo{}, nil, false
		}
		cfg := config.Defaults()
		cfg.TerminationTimeout = 200 * time.Millisecond
		code, _, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes")
		if code != 0 || diag != "" || len(f.termCalls()) != 1 {
			t.Fatalf("expected success with equivalent timezone timestamp: code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}
	})

	t.Run("pid reuse during wait succeeds without signaling replacement", func(t *testing.T) {
		f := newFakeAdapter()
		p := sampleProcess(200, "api", baseUTC)
		f.setListener(200, 3000, "127.0.0.1", "api", p)
		f.liveAfter[200] = func(poll int) (domain.ProcessInfo, error) {
			if poll == 1 {
				return p, nil
			}
			reused := sampleProcess(200, "unrelated", baseUTC.Add(time.Second))
			return reused, nil
		}
		cfg := config.Defaults()
		cfg.TerminationTimeout = 500 * time.Millisecond
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes")
		if code != 0 || diag != "" || !strings.Contains(out, "Stopped PID 200") {
			t.Fatalf("expected clean exit on PID reuse during wait: code=%d out=%q diag=%q", code, out, diag)
		}
		if calls := f.termCalls(); len(calls) != 1 || calls[0].mode != domain.Graceful {
			t.Fatalf("must send exactly one signal, got %+v", calls)
		}
	})

	t.Run("graceful timeout fails without escalating to force", func(t *testing.T) {
		f := newFakeAdapter()
		p := sampleProcess(200, "stubborn", baseUTC)
		f.setListener(200, 3000, "127.0.0.1", "stubborn", p)
		f.liveAfter[200] = func(int) (domain.ProcessInfo, error) { return p, nil }

		cfg := config.Defaults()
		cfg.TerminationTimeout = 100 * time.Millisecond
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--yes", "--json")
		if code != 7 || !strings.Contains(diag, "did not exit") {
			t.Fatalf("expected exit 7 timeout, got code=%d out=%q diag=%q", code, out, diag)
		}
		if calls := f.termCalls(); len(calls) != 1 || calls[0].mode != domain.Graceful {
			t.Fatalf("graceful timeout must not escalate to force: %+v", calls)
		}
	})

	t.Run("direct pid mismatched ProcessInfo PID rejected as ErrChanged", func(t *testing.T) {
		f := newFakeAdapter()
		f.procs[200] = sampleProcess(999, "wrong", baseUTC)
		code, _, diag := runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "kill", "--pid", "200", "--yes")
		if code != 7 || len(f.termCalls()) != 0 || !strings.Contains(diag, domain.ErrChanged.Error()) {
			t.Fatalf("expected ErrChanged exit 7, got code=%d calls=%+v diag=%q", code, f.termCalls(), diag)
		}
	})
}

func TestFiltersAndSortingIntegrated(t *testing.T) {
	now := time.Now().UTC()
	f := newFakeAdapter()

	pNode := sampleProcess(300, "NodeServer", now.Add(-2*time.Hour))
	pNode.MemoryBytes = 100 << 20
	pNode.CWD = "/work/zeta"

	pGo := sampleProcess(150, "go-api", now.Add(-10*time.Minute))
	pGo.MemoryBytes = 250 << 20
	pGo.CWD = "/work/alpha"

	pMapped := sampleProcess(400, "mapped-v6", now.Add(-5*time.Hour))
	pMapped.MemoryBytes = 50 << 20

	pSys := sampleProcess(500, "node-sys", now.Add(-10*time.Hour))
	pSys.System = true

	// Dual-stack listener on 3000, IPv4-only on 4000, IPv4-mapped IPv6 on 5000, system on 6000.
	f.setListener(300, 3000, "127.0.0.1", "NodeServer", pNode)
	f.setListener(300, 3000, "::1", "NodeServer", pNode)
	f.setListener(150, 4000, "127.0.0.1", "go-api", pGo)
	f.setListener(400, 5000, "::ffff:127.0.0.1", "mapped-v6", pMapped)
	f.setListener(500, 6000, "127.0.0.1", "node-sys", pSys)

	t.Run("show_ipv6=false strips ipv6 endpoints and drops ipv4-mapped ipv6 listeners", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		cfg.ShowSystemProcesses = false

		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var rows []domain.Listener
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || rows[0].Port != 3000 || rows[1].Port != 4000 {
			t.Fatalf("expected only ports 3000 and 4000, got %+v", rows)
		}
		if len(rows[0].Endpoints) != 1 || rows[0].Endpoints[0].Family != domain.IPv4 {
			t.Fatalf("dual-stack row kept IPv6 endpoint: %+v", rows[0].Endpoints)
		}
	})

	t.Run("no-enrich with process filter hides system processes and strips metadata", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.ShowSystemProcesses = false

		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--no-enrich", "--process", "NODE", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var rows []domain.Listener
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].PID != 300 {
			t.Fatalf("expected only non-system NodeServer (PID 300), got %+v", rows)
		}
		p := rows[0].Process
		if p.Command != "" || p.CWD != "" || p.Executable != "" || p.MemoryBytes != 0 || !p.StartedAt.IsZero() {
			t.Fatalf("--no-enrich --process leaked extra metadata: %+v", p)
		}
	})

	t.Run("sort orders and memory_display=false zeroing", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.ShowSystemProcesses = false
		for _, tc := range []struct {
			sort     string
			wantPIDs []domain.ProcessID
		}{
			{"port", []domain.ProcessID{300, 150, 400}},
			{"pid", []domain.ProcessID{150, 300, 400}},
			{"process", []domain.ProcessID{150, 400, 300}},
			{"memory", []domain.ProcessID{150, 300, 400}},
			{"uptime", []domain.ProcessID{400, 300, 150}},
			{"project", []domain.ProcessID{150, 400, 300}},
		} {
			code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--sort", tc.sort, "--json")
			if code != 0 || diag != "" {
				t.Fatalf("sort=%s failed: code=%d diag=%q", tc.sort, code, diag)
			}
			var rows []domain.Listener
			if err := json.Unmarshal([]byte(out), &rows); err != nil {
				t.Fatal(err)
			}
			got := make([]domain.ProcessID, len(rows))
			for i, r := range rows {
				got[i] = r.PID
			}
			if !slices.Equal(got, tc.wantPIDs) {
				t.Errorf("sort=%s got PIDs %v, want %v", tc.sort, got, tc.wantPIDs)
			}
		}

		// With MemoryDisplay=false, memory bytes are zeroed in output while
		// preserving memory sort order (PID 150 > 300 > 400).
		cfg.MemoryDisplay = false
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "list", "--sort", "memory", "--json")
		if code != 0 || diag != "" {
			t.Fatalf("list failed: code=%d diag=%q", code, diag)
		}
		var rows []domain.Listener
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Process.MemoryBytes != 0 {
				t.Fatalf("expected zeroed memory when MemoryDisplay=false: %+v", r)
			}
		}
		if len(rows) != 3 || rows[0].PID != 150 || rows[1].PID != 300 || rows[2].PID != 400 {
			t.Fatalf("expected memory sort order preserved when memory display is hidden, got %+v", rows)
		}
	})
}

func TestPartialResultsAndErrorHandlingIntegrated(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("malformed listeners trigger ErrPartial on list and block kill", func(t *testing.T) {
		f := newFakeAdapter()
		f.listeners = []domain.RawListener{
			{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 0, Protocol: domain.ProtocolTCP, PID: 201, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 4000, Protocol: "udp", PID: 202, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 5000, Protocol: domain.ProtocolTCP, PID: -5, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 6000, Protocol: domain.ProtocolTCP, PID: 203, Endpoint: domain.Endpoint{Address: "not-an-ip"}},
		}
		f.procs[200] = sampleProcess(200, "api", baseTime)

		code, out, diag := runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "list", "--json")
		if code != 6 || !strings.Contains(diag, "malformed listener data") {
			t.Fatalf("expected exit 6 ErrPartial on list, got code=%d out=%q diag=%q", code, out, diag)
		}
		var rows []domain.Listener
		if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0].PID != 200 {
			t.Fatalf("expected valid row preserved in JSON, got err=%v rows=%+v", err, rows)
		}

		// Even when a port filter matches zero rows, partial discovery must still exit 6.
		code, out, diag = runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "list", "--port", "9999", "--json")
		if code != 6 || strings.TrimSpace(out) != "[]" || !strings.Contains(diag, domain.ErrPartial.Error()) {
			t.Fatalf("expected exit 6 and empty JSON array, got code=%d out=%q diag=%q", code, out, diag)
		}

		// Kill refuses any partial discovery snapshot without terminating.
		code, out, diag = runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "kill", "3000", "--yes", "--json")
		if code != 6 || len(f.termCalls()) != 0 || !json.Valid([]byte(out)) || !strings.Contains(diag, domain.ErrPartial.Error()) {
			t.Fatalf("expected kill refusal exit 6, got code=%d calls=%+v out=%q diag=%q", code, f.termCalls(), out, diag)
		}
	})

	t.Run("enrichment errors keep list exit 0 with sanitized warnings", func(t *testing.T) {
		f := newFakeAdapter()
		f.listeners = []domain.RawListener{
			{Port: 3000, Protocol: domain.ProtocolTCP, PID: 200, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 3001, Protocol: domain.ProtocolTCP, PID: 201, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
			{Port: 3002, Protocol: domain.ProtocolTCP, PID: 202, Endpoint: domain.Endpoint{Address: "127.0.0.1"}},
		}
		f.procs[200] = domain.ProcessInfo{PID: 200, Name: "bad\x1b[31mname\n"}
		f.procErrs[200] = domain.ErrPermission
		f.procErrs[201] = domain.ErrNotFound
		f.procs[202] = sampleProcess(999, "wrong", baseTime) // PID mismatch -> ErrChanged warning

		code, out, diag := runCLI(t.Context(), config.Defaults(), f, strings.NewReader(""), "list")
		if code != 0 || diag != "" {
			t.Fatalf("expected list exit 0, got code=%d diag=%q", code, diag)
		}
		if strings.Contains(out, "\x1b") {
			t.Fatalf("table output leaked escape sequence: %q", out)
		}
		for _, want := range []string{"Permission denied reading process metadata", "Process exited during inspection", "Process changed during inspection"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing warning %q in table:\n%s", want, out)
			}
		}
	})

	t.Run("multi-owner partial stop and mixed error precedence", func(t *testing.T) {
		f := newFakeAdapter()
		f.setListener(200, 3000, "127.0.0.1", "worker-a", sampleProcess(200, "worker-a", baseTime))
		f.setListener(201, 3000, "127.0.0.1", "worker-b", sampleProcess(201, "worker-b", baseTime))
		f.termErrs[201] = domain.ErrPermission

		cfg := config.Defaults()
		cfg.TerminationTimeout = 200 * time.Millisecond

		// Text mode prints only stopped PID to stdout and reports partial failure with exit 6.
		code, out, diag := runCLI(t.Context(), cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes")
		if code != 6 || !strings.Contains(out, "Stopped PID 200 (graceful).") || strings.Contains(out, "Stopped PID 201") {
			t.Fatalf("unexpected partial stop text output: code=%d out=%q diag=%q", code, out, diag)
		}
		if !strings.Contains(diag, "1 of 2 stopped") || !strings.Contains(diag, "PID 201") {
			t.Fatalf("unexpected partial stop diagnostics: %q", diag)
		}

		// Both fail with mixed errors (ErrPermission vs ErrChanged) -> deterministic precedence exit 4.
		f2 := newFakeAdapter()
		f2.setListener(200, 3000, "127.0.0.1", "worker-a", sampleProcess(200, "worker-a", baseTime))
		f2.setListener(201, 3000, "127.0.0.1", "worker-b", sampleProcess(201, "worker-b", baseTime))
		f2.termErrs[200] = domain.ErrChanged
		f2.termErrs[201] = domain.ErrPermission

		code, out, diag = runCLI(t.Context(), cfg, f2, strings.NewReader(""), "kill", "3000", "--all", "--yes", "--json")
		if code != 4 {
			t.Fatalf("expected exit 4 (ErrPermission precedence over ErrChanged), got %d; out=%q diag=%q", code, out, diag)
		}
		var op output.Operation
		if err := json.Unmarshal([]byte(out), &op); err != nil || len(op.Results) != 2 || op.Results[0].Success || op.Results[1].Success {
			t.Fatalf("unexpected JSON operation: err=%v op=%+v", err, op)
		}
	})

	t.Run("cancellation mid-batch skips remaining targets", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		f := newFakeAdapter()
		f.setListener(200, 3000, "127.0.0.1", "worker-a", sampleProcess(200, "worker-a", baseTime))
		f.setListener(201, 3000, "127.0.0.1", "worker-b", sampleProcess(201, "worker-b", baseTime))
		f.liveAfter[200] = func(int) (domain.ProcessInfo, error) {
			cancel()
			return domain.ProcessInfo{}, domain.ErrNotFound
		}

		cfg := config.Defaults()
		cfg.TerminationTimeout = 200 * time.Millisecond
		code, out, diag := runCLI(ctx, cfg, f, strings.NewReader(""), "kill", "3000", "--all", "--yes", "--json")
		if code != 6 && code != 7 && code != 1 {
			t.Fatalf("unexpected exit code %d: out=%q diag=%q", code, out, diag)
		}
		for _, call := range f.termCalls() {
			if call.pid == 201 {
				t.Fatalf("cancelled batch must not signal PID 201: %+v", f.termCalls())
			}
		}
		if !json.Valid([]byte(out)) {
			t.Fatalf("expected valid JSON on cancellation: %q", out)
		}
	})

	t.Run("untrusted escape sequences sanitized in kill prompt and error diagnostics", func(t *testing.T) {
		f := newFakeAdapter()
		p := sampleProcess(200, "srv\x1b[2J\u202e", baseTime)
		p.Command = "srv --arg=\x1b[31mred\nnext"
		f.setListener(200, 3000, "127.0.0.1", p.Name, p)
		f.termErrs[200] = errors.New("boom\x1b[2J\nline2")

		cfg := config.Defaults()
		cfg.TerminationTimeout = 200 * time.Millisecond
		code, _, diag := runCLI(t.Context(), cfg, f, strings.NewReader("y\n"), "kill", strconv.Itoa(3000))
		if code != 7 {
			t.Fatalf("expected exit 7, got %d; diag=%q", code, diag)
		}
		if strings.ContainsAny(diag, "\x1b\u202e") {
			t.Fatalf("control/bidi characters leaked into diagnostics: %q", diag)
		}
	})
}
