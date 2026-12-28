package enrichment

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func inspect(ctx context.Context, provider ProcessProvider, pid domain.ProcessID) domain.ProcessInfo {
	p, err := provider.GetProcess(ctx, pid)
	if p.PID != pid {
		p = domain.ProcessInfo{PID: pid}
		if err == nil {
			err = domain.ErrChanged
		}
	}
	if p.Name == "" {
		p.Name = "<unknown>"
	}
	if err != nil {
		p.IsAccessible = false
		warning := "Process metadata unavailable"
		switch {
		case errors.Is(err, domain.ErrPermission), errors.Is(err, os.ErrPermission):
			warning = "Permission denied reading process metadata"
		case errors.Is(err, domain.ErrNotFound), errors.Is(err, os.ErrNotExist):
			warning = "Process exited during inspection"
		case errors.Is(err, domain.ErrChanged):
			warning = "Process changed during inspection"
		}
		p.Warnings = append(p.Warnings, warning)
	}
	if !p.StartedAt.IsZero() {
		p.Uptime = max(0, time.Since(p.StartedAt))
	}
	return p
}
