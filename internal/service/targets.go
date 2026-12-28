package service

import (
	"context"
	"fmt"

	"github.com/Ricrdoss/KillPort/internal/discovery"
	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Targets never uses display filters or cached process data. Preserve every
// owner, including inaccessible ones, so confirmation cannot hide ambiguity.
func (s *ports) Targets(ctx context.Context, port domain.Port, pid domain.ProcessID) ([]domain.Listener, error) {
	if (port == 0) == (pid == 0) || (pid != 0 && !pid.Valid()) {
		return nil, domain.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows := []domain.Listener{{PID: pid}}
	if port != 0 {
		snapshot, err := discovery.List(ctx, s.adapter)
		if err != nil {
			return nil, err
		}
		rows = selectRows(snapshot, ListOptions{Port: port}, true)
		if len(rows) == 0 {
			return nil, fmt.Errorf("TCP port %d: %w", port, domain.ErrNotFound)
		}
	}
	// A socket's label can help render the list but cannot identify its owner.
	// Keep unknown owners in the group and preserve each inspection error.
	for i, row := range rows {
		if row.PID == 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := s.adapter.GetProcess(ctx, row.PID)
		if err == nil && p.PID != row.PID {
			err = domain.ErrChanged
		}
		if err != nil {
			if row.KnownOwners > 1 {
				return nil, fmt.Errorf("TCP port %d has %d owners, cannot verify PID %d: %w", port, row.KnownOwners, row.PID, err)
			}
			return nil, fmt.Errorf("inspect PID %d: %w", row.PID, err)
		}
		p.System = p.System || row.Process.System
		rows[i].Process = p
	}
	return rows, nil
}
