package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// A successful signal is not proof of exit. Never send another signal on
// timeout or if the PID is reused while waiting for the original owner.
func (m *Manager) wait(parent context.Context, expected domain.ProcessInfo) error {
	ctx, cancel := context.WithTimeout(parent, m.timeout)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		current, err := m.adapter.GetProcess(ctx, expected.PID)
		if ctx.Err() != nil {
			break
		}
		switch {
		case errors.Is(err, domain.ErrNotFound), errors.Is(err, os.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("cannot verify exit of PID %d: %w", expected.PID, err)
		case current.PID != expected.PID || current.StartedAt.IsZero():
			return fmt.Errorf("%w: cannot verify exit of PID %d", domain.ErrTermination, expected.PID)
		case !current.StartedAt.Equal(expected.StartedAt):
			return nil
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if err := parent.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%w: PID %d did not exit within %s", domain.ErrTermination, expected.PID, m.timeout)
}
