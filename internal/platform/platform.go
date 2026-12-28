// Package platform implements native TCP, process and desktop operations.
package platform

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Adapter separates native access from application policy. GetProcess must
// read live data. Terminate must verify creation time again at signal delivery.
type Adapter interface {
	ListListeners(context.Context) ([]domain.RawListener, error)
	GetProcess(context.Context, domain.ProcessID) (domain.ProcessInfo, error)
	CheckMode(domain.TerminationMode) error
	Terminate(context.Context, domain.ProcessInfo, domain.TerminationMode) error
}
