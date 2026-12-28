package enrichment

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestEnrichKeepsPartialRows(t *testing.T) {
	var calls atomic.Int32
	svc := New(lookupFunc(func(_ context.Context, id domain.ProcessID) (domain.ProcessInfo, error) {
		calls.Add(1)
		switch id {
		case 2:
			return domain.ProcessInfo{PID: id, Name: "restricted"}, domain.ErrPermission
		case 3:
			return domain.ProcessInfo{}, domain.ErrNotFound
		case 4:
			return sample(5), nil
		}
		return sample(id), nil
	}), false)
	rows := []domain.Listener{{PID: 1}, {PID: 1}, {PID: 2}, {PID: 3, Process: domain.ProcessInfo{Name: "gone"}}, {PID: 4}, {PID: 0}}
	if err := svc.Enrich(t.Context(), rows, false); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 || rows[0].Process.Uptime < time.Hour || rows[1].Process.Name != "test" || rows[2].Process.Name != "restricted" || rows[3].Process.Name != "gone" {
		t.Fatal(calls.Load(), rows)
	}
	for i, reason := range []string{"Permission denied", "exited", "changed"} {
		p := rows[i+2].Process
		if p.IsAccessible || p.PID != rows[i+2].PID || !strings.Contains(strings.Join(p.Warnings, ""), reason) {
			t.Error(p)
		}
	}
}

func TestBoundedWorkersAndCancellation(t *testing.T) {
	var count atomic.Int32
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	svc := New(lookupFunc(func(ctx context.Context, id domain.ProcessID) (domain.ProcessInfo, error) {
		n := count.Add(1)
		if n == maxWorkers {
			cancel()
		}
		<-ctx.Done()
		return domain.ProcessInfo{}, ctx.Err()
	}), true)
	rows := make([]domain.Listener, 100)
	for i := range rows {
		rows[i].PID = domain.ProcessID(i + 1)
	}
	if err := svc.Enrich(ctx, rows, false); !errors.Is(err, context.Canceled) || count.Load() != maxWorkers {
		t.Fatal(count.Load(), err)
	}
}

func TestConcurrentRefresh(t *testing.T) {
	cwd := t.TempDir()
	svc := New(lookupFunc(func(_ context.Context, id domain.ProcessID) (domain.ProcessInfo, error) {
		p := sample(id)
		p.CWD = cwd
		return p, nil
	}), true)
	for i := range 12 {
		t.Run("scan", func(t *testing.T) {
			t.Parallel()
			if err := svc.Enrich(t.Context(), []domain.Listener{{PID: 22}, {PID: 33}}, i%2 == 0); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProcessSlicesAreIndependentAcrossPorts(t *testing.T) {
	svc := New(lookupFunc(func(_ context.Context, id domain.ProcessID) (domain.ProcessInfo, error) {
		return domain.ProcessInfo{PID: id, Args: []string{"node"}, Warnings: []string{"unavailable"}}, nil
	}), false)
	rows := []domain.Listener{{PID: 20, Port: 3000}, {PID: 20, Port: 8000}}
	if err := svc.Enrich(t.Context(), rows, false); err != nil {
		t.Fatal(err)
	}
	rows[0].Process.Args[0] = "changed"
	rows[0].Process.Warnings[0] = "changed"
	if rows[1].Process.Args[0] != "node" || rows[1].Process.Warnings[0] != "unavailable" {
		t.Fatal("changing one listener mutated a different row")
	}
}

func TestOmitMemoryKeepsOtherWarnings(t *testing.T) {
	rows := []domain.Listener{{Process: domain.ProcessInfo{
		MemoryBytes: 512,
		Warnings:    []string{"memory: unavailable", "command: permission denied"},
	}}}
	OmitMemory(rows)
	got := rows[0].Process
	if got.MemoryBytes != 0 || len(got.Warnings) != 1 || got.Warnings[0] != "command: permission denied" {
		t.Fatalf("unexpected metadata after hiding RSS: %+v", got)
	}
}
