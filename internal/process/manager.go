// Package process revalidates individual confirmed targets and observes exit.
package process

import (
	"context"
	"fmt"
	"time"

	"github.com/Ricrdoss/KillPort/internal/discovery"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/platform"
)

type Manager struct {
	adapter platform.Adapter
	timeout time.Duration
}

func New(adapter platform.Adapter, timeout time.Duration) *Manager {
	return &Manager{adapter: adapter, timeout: timeout}
}

// Stop executes exactly one requested operation. The caller must pass the
// frozen, confirmed snapshot, never a new lookup by port after confirmation.
func (m *Manager) Stop(ctx context.Context, target domain.Listener, mode domain.TerminationMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mode != domain.Graceful && mode != domain.Force {
		return domain.ErrInvalid
	}
	if m.timeout <= 0 {
		return fmt.Errorf("%w: invalid stop timeout", domain.ErrInvalid)
	}
	if err := ValidateTarget(target); err != nil {
		return err
	}
	if target.Port != 0 {
		rows, err := discovery.List(ctx, m.adapter)
		if err != nil {
			return fmt.Errorf("verify listener: %w", err)
		}
		if !owns(rows, target) {
			return fmt.Errorf("%w: PID %d no longer owns TCP port %d", domain.ErrChanged, target.PID, target.Port)
		}
	}
	live, err := m.adapter.GetProcess(ctx, target.PID)
	if err != nil {
		return fmt.Errorf("verify PID %d: %w", target.PID, err)
	}
	if err := safe(target.PID, live); err != nil {
		return err
	}
	if !live.StartedAt.Equal(target.Process.StartedAt) || live.Name != target.Process.Name || live.Executable != target.Process.Executable {
		return fmt.Errorf("%w: PID %d", domain.ErrChanged, target.PID)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.adapter.Terminate(ctx, live, mode); err != nil {
		return fmt.Errorf("%s stop of PID %d: %w", mode, live.PID, err)
	}
	return m.wait(ctx, live)
}
