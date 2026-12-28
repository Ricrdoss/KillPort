// Package discovery groups raw listening sockets into deterministic snapshots.
package discovery

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// ListenerProvider reads the live TCP listener table. A partial snapshot must
// have an error wrapping domain.ErrPartial and is only suitable for display.
type ListenerProvider interface {
	ListListeners(context.Context) ([]domain.RawListener, error)
}
