// Package service defines the shared application operations for the CLI and TUI.
package service

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type ListOptions struct {
	Port     domain.Port
	PID      domain.ProcessID
	Process  string
	Sort     string
	NoEnrich bool
	Refresh  bool
}

// API resolves targets independently of display filters. A direct PID target
// carries a zero port. Stop verifies a single previously confirmed snapshot.
type API interface {
	List(context.Context, ListOptions) ([]domain.Listener, error)
	Targets(context.Context, domain.Port, domain.ProcessID) ([]domain.Listener, error)
	CheckStop(domain.Listener, domain.TerminationMode) error
	Stop(context.Context, domain.Listener, domain.TerminationMode) error
}
