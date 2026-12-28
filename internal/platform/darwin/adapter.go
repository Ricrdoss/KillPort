package darwin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

const lsofPath = "/usr/sbin/lsof"

// ListListeners uses the system lsof and never evaluates shell expressions.
func ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	return listListeners(ctx, runLsof)
}

func runLsof(ctx context.Context) ([]byte, error) {
	cmd := exec.CommandContext(ctx, lsofPath, "-nP", "-iTCP", "-sTCP:LISTEN", "-F0pcftn")
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

func listListeners(ctx context.Context, run func(context.Context) ([]byte, error)) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	data, err := run(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
		return nil, fmt.Errorf("%w: system lsof missing at %s", domain.ErrUnsupported, lsofPath)
	}
	if errors.Is(err, os.ErrPermission) {
		return nil, fmt.Errorf("lsof: %w", domain.ErrPermission)
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(data) == 0 {
			diagnostic := bytes.TrimSpace(exit.Stderr)
			switch {
			case len(diagnostic) == 0:
				return nil, nil
			case bytes.HasPrefix(diagnostic, []byte("lsof: WARNING:")):
				// For example an inaccessible mount. Do not expose paths from
				// stderr or report a definitive empty result.
				return nil, fmt.Errorf("%w: lsof reported a warning", domain.ErrPartial)
			}
		}
		rows, parseErr := parseFields(data)
		if len(rows) > 0 {
			if parseErr != nil {
				return rows, fmt.Errorf("%w (lsof: %w)", parseErr, err)
			}
			return rows, fmt.Errorf("%w: lsof: %w", domain.ErrPartial, err)
		}
		return nil, fmt.Errorf("lsof: %w", err)
	}
	return parseFields(data)
}
