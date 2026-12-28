package enrichment

import (
	"context"
	"slices"
	"sync"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

const maxWorkers = 8

type Service struct {
	provider ProcessProvider
	git      *gitCache
}

func New(provider ProcessProvider, detectGit bool) *Service {
	s := &Service{provider: provider}
	if detectGit {
		s.git = &gitCache{entries: make(map[domain.ProcessID]gitEntry)}
	}
	return s
}

// Enrich fills a caller-owned snapshot. Provider failures are recorded on
// individual rows. Cancellation invalidates the entire snapshot.
func (s *Service) Enrich(ctx context.Context, rows []domain.Listener, refresh bool) error {
	indices := make(map[domain.ProcessID]int)
	var pids []domain.ProcessID
	for _, row := range rows {
		if _, ok := indices[row.PID]; !ok && row.PID.Valid() {
			indices[row.PID] = len(pids)
			pids = append(pids, row.PID)
		}
	}
	var generation uint64
	if s.git != nil {
		generation = s.git.begin(refresh)
	}
	results := make([]domain.ProcessInfo, len(pids))
	workers := min(maxWorkers, len(pids))
	var wg sync.WaitGroup
	for start := range workers {
		wg.Go(func() {
			for i := start; i < len(pids) && ctx.Err() == nil; i += workers {
				p := inspect(ctx, s.provider, pids[i])
				if s.git != nil && p.IsAccessible && p.CWD != "" {
					p.Git = s.git.lookup(ctx, p, generation)
				}
				results[i] = p
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, row := range rows {
		if index, ok := indices[row.PID]; ok {
			p := results[index]
			if p.Name == "<unknown>" && row.Process.Name != "" {
				p.Name = row.Process.Name
			}
			p.Args = slices.Clone(p.Args)
			p.Warnings = slices.Clone(p.Warnings)
			p.System = p.System || row.Process.System
			rows[i].Process = p
		}
	}
	return nil
}
