package linux

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// ListListeners reads both local TCP tables before resolving their owners.
func ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	return discover(ctx, "/proc")
}

func discover(ctx context.Context, root string) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v4, err4 := readTable(ctx, root, "tcp")
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v6, err6 := readTable(ctx, root, "tcp6")
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if errors.Is(err6, os.ErrNotExist) {
		err6 = nil
	} // IPv6 disabled in this kernel.
	sockets := append(v4, v6...)
	owners, err := findOwners(ctx, root, sockets)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows := joinOwners(sockets, owners)
	if failure := errors.Join(err4, err6, err); failure != nil {
		if len(rows) > 0 {
			if errors.Is(failure, domain.ErrPartial) {
				return rows, fmt.Errorf("procfs: %w", failure)
			}
			return rows, fmt.Errorf("%w: procfs: %w", domain.ErrPartial, failure)
		}
		if errors.Is(failure, os.ErrPermission) {
			if errors.Is(failure, domain.ErrPartial) {
				return nil, fmt.Errorf("procfs: %w: %w", domain.ErrPermission, failure)
			}
			return nil, fmt.Errorf("procfs: %w", domain.ErrPermission)
		}
		return nil, fmt.Errorf("procfs: %w", failure)
	}
	return rows, nil
}
