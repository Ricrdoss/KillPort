package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/discovery"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/enrichment"
	"github.com/Ricrdoss/KillPort/internal/platform"
)

type ports struct {
	adapter  platform.Adapter
	cfg      config.Config
	metadata *enrichment.Service
}

// New shares a live adapter between inspection and guarded termination.
// Display preferences never apply to target resolution or safety checks.
func New(adapter platform.Adapter, cfg config.Config) API {
	return &ports{adapter: adapter, cfg: cfg, metadata: enrichment.New(adapter, cfg.GitDetection)}
}

func (s *ports) List(ctx context.Context, opts ListOptions) ([]domain.Listener, error) {
	if opts.Sort == "" {
		opts.Sort = s.cfg.DefaultSort
	}
	if !domain.ValidSort(opts.Sort) || (opts.PID != 0 && !opts.PID.Valid()) {
		return nil, domain.ErrInvalid
	}
	rows, listErr := discovery.List(ctx, s.adapter)
	if listErr != nil && !errors.Is(listErr, domain.ErrPartial) {
		return nil, listErr
	}
	rows = selectRows(rows, opts, s.cfg.ShowIPv6)
	switch {
	case !opts.NoEnrich:
		if err := s.metadata.Enrich(ctx, rows, opts.Refresh); err != nil {
			return nil, err
		}
	case opts.Process != "":
		// A name filter needs a process lookup even on platforms whose TCP
		// tables expose only PIDs. Do not fetch Git or return other metadata.
		if err := enrichment.New(s.adapter, false).Enrich(ctx, rows, false); err != nil {
			return nil, err
		}
		for i, row := range rows {
			p := row.Process
			rows[i].Process = domain.ProcessInfo{PID: p.PID, Name: p.Name, System: p.System, Warnings: p.Warnings}
		}
	}
	name := strings.ToLower(opts.Process)
	rows = slices.DeleteFunc(rows, func(row domain.Listener) bool {
		return (!s.cfg.ShowSystemProcesses && row.Process.System) ||
			(name != "" && !strings.Contains(strings.ToLower(row.Process.Name), name))
	})
	if opts.Sort != "port" {
		domain.Sort(rows, opts.Sort)
	}
	if !s.cfg.MemoryDisplay {
		enrichment.OmitMemory(rows)
	}
	return rows, listErr
}

// Filter cheap socket fields first to avoid unnecessary process queries.
func selectRows(rows []domain.Listener, opts ListOptions, showV6 bool) []domain.Listener {
	out := rows[:0]
	for _, r := range rows {
		if (opts.Port != 0 && opts.Port != r.Port) || (opts.PID != 0 && opts.PID != r.PID) {
			continue
		}
		if !showV6 {
			r.Endpoints = slices.DeleteFunc(r.Endpoints, func(e domain.Endpoint) bool { return e.Family == domain.IPv6 })
			if len(r.Endpoints) == 0 {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}
