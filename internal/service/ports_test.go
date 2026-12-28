package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
)

type fake struct {
	calls atomic.Int32
	err   error
}

func (f *fake) ListListeners(context.Context) ([]domain.RawListener, error) {
	var rows []domain.RawListener
	for _, in := range []struct {
		id   domain.ProcessID
		port domain.Port
		host string
	}{{20, 3000, "::1"}, {20, 3000, "127.0.0.1"}, {30, 3000, "::"}, {40, 3000, "0.0.0.0"}, {0, 3000, "127.0.0.2"}, {20, 4000, "::"}, {10, 5000, "0.0.0.0"}} {
		rows = append(rows, domain.RawListener{PID: in.id, Port: in.port, Protocol: domain.ProtocolTCP, Endpoint: domain.Endpoint{Address: in.host}})
	}
	return rows, f.err
}

func (f *fake) GetProcess(_ context.Context, id domain.ProcessID) (domain.ProcessInfo, error) {
	f.calls.Add(1)
	if id == 50 {
		return domain.ProcessInfo{}, domain.ErrNotFound
	}
	return domain.ProcessInfo{PID: id, Name: "Node", Executable: "/bin/Node", Command: "node ./test.js", StartedAt: time.Unix(1000, 0), IsAccessible: true, System: id == 40, MemoryBytes: uint64(id)}, nil
}

func (*fake) CheckMode(domain.TerminationMode) error { return nil }

func (*fake) Terminate(context.Context, domain.ProcessInfo, domain.TerminationMode) error {
	panic("unexpected termination")
}

func TestList(t *testing.T) {
	for _, tc := range []struct {
		opts        ListOptions
		want, calls int
	}{
		{ListOptions{Port: 3000}, 2, 2},
		{ListOptions{PID: 20, Process: "nOd"}, 1, 1},
		{ListOptions{Process: "python"}, 0, 3},
		{ListOptions{NoEnrich: true, PID: 20}, 1, 0},
		{ListOptions{NoEnrich: true, PID: 20, Process: "Node"}, 1, 1},
		{ListOptions{Port: 4000}, 0, 0},
	} {
		f := &fake{}
		cfg := config.Defaults()
		cfg.ShowIPv6 = false
		cfg.MemoryDisplay = false
		rows, err := New(f, cfg).List(t.Context(), tc.opts)
		if err != nil || len(rows) != tc.want || int(f.calls.Load()) != tc.calls {
			t.Error(tc, rows, err, f.calls.Load())
		}
		for _, row := range rows {
			if len(row.Endpoints) != 1 || row.Process.MemoryBytes != 0 || (tc.opts.NoEnrich && row.Process.Command != "") {
				t.Error(row)
			}
		}
	}
}

func TestSortAndSharedOwnersBeforeDisplayFilters(t *testing.T) {
	cfg := config.Defaults()
	cfg.ShowIPv6 = false
	cfg.MemoryDisplay = false
	rows, err := New(&fake{}, cfg).List(t.Context(), ListOptions{Sort: "memory"})
	if err != nil || len(rows) != 3 || rows[0].PID != 20 || rows[0].Process.MemoryBytes != 0 {
		t.Fatal(rows, err)
	}
	// PID 30 is IPv6-only, 40 is protected, and 0 is an unresolved socket.
	if rows[0].KnownOwners != 3 || rows[1].KnownOwners != 1 {
		t.Fatal("incorrect pre-filter owner counts", rows)
	}
}

func TestSortAndPartial(t *testing.T) {
	f := &fake{err: domain.ErrPartial}
	cfg := config.Defaults()
	cfg.DefaultSort = "memory"
	cfg.ShowSystemProcesses = true
	svc := New(f, cfg)
	rows, err := svc.List(t.Context(), ListOptions{})
	if !errors.Is(err, domain.ErrPartial) || len(rows) != 6 || rows[0].PID != 40 || f.calls.Load() != 4 {
		t.Fatal(rows, err)
	}
	if _, err := svc.Targets(t.Context(), 3000, 0); !errors.Is(err, domain.ErrPartial) {
		t.Error(err)
	}
	if _, err := svc.List(t.Context(), ListOptions{Sort: "bad"}); !errors.Is(err, domain.ErrInvalid) {
		t.Error(err)
	}
}

func TestTargetsIgnoreDisplayPreferences(t *testing.T) {
	cfg := config.Defaults()
	cfg.ShowIPv6 = false
	svc := New(&fake{}, cfg)
	rows, err := svc.Targets(t.Context(), 3000, 0)
	if err != nil || len(rows) != 4 || rows[0].PID != 0 || rows[2].PID != 30 || !rows[3].Process.System {
		t.Fatal(rows, err)
	}
	if err := svc.Stop(t.Context(), rows[3], domain.Force); !errors.Is(err, domain.ErrUnsafe) {
		t.Fatal("system target not rejected", err)
	}
	rows, err = svc.Targets(t.Context(), 0, 99)
	if err != nil || len(rows) != 1 || rows[0].PID != 99 || rows[0].Port != 0 {
		t.Fatal(rows, err)
	}
	for _, tc := range []struct {
		port domain.Port
		pid  domain.ProcessID
		want error
	}{{0, 0, domain.ErrInvalid}, {80, 99, domain.ErrInvalid}, {0, -1, domain.ErrInvalid}, {123, 0, domain.ErrNotFound}, {0, 50, domain.ErrNotFound}} {
		if _, err := svc.Targets(t.Context(), tc.port, tc.pid); !errors.Is(err, tc.want) {
			t.Error(tc, err)
		}
	}
}
