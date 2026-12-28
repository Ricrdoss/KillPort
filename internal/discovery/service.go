package discovery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func List(ctx context.Context, provider ListenerProvider) ([]domain.Listener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := provider.ListListeners(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && !errors.Is(err, domain.ErrPartial) {
		return nil, fmt.Errorf("read TCP listeners: %w", err)
	}
	rows, invalid := group(raw)
	if invalid && err == nil {
		err = fmt.Errorf("%w: malformed listener data", domain.ErrPartial)
	}
	return rows, err
}
