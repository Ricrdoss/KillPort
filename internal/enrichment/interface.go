// Package enrichment gathers process metadata once per PID in a snapshot.
package enrichment

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// ProcessProvider reads live identity and metadata without caching. On error
// the result can still contain useful fields but cannot authorize a signal.
type ProcessProvider interface {
	GetProcess(context.Context, domain.ProcessID) (domain.ProcessInfo, error)
}
