package service

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/process"
)

// CheckStop validates a snapshot and the requested platform capability
// before either interface asks for approval. Stop still checks live data.
func (s *ports) CheckStop(target domain.Listener, mode domain.TerminationMode) error {
	if err := process.ValidateTarget(target); err != nil {
		return err
	}
	return s.adapter.CheckMode(mode)
}

func (s *ports) Stop(ctx context.Context, confirmed domain.Listener, mode domain.TerminationMode) error {
	return process.New(s.adapter, s.cfg.TerminationTimeout).Stop(ctx, confirmed, mode)
}
