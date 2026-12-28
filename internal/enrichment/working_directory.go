package enrichment

import (
	"context"
	"sync"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Cache negative results too. Long-lived servers may switch branches between
// refreshes, so an entry expires even when its process identity stays stable.
const gitLifetime = 30 * time.Second

type gitEntry struct {
	start   time.Time
	cwd     string
	expires time.Time
	info    domain.GitInfo
}

type gitCache struct {
	mu         sync.Mutex
	generation uint64
	entries    map[domain.ProcessID]gitEntry
}

func (c *gitCache) begin(refresh bool) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if refresh {
		clear(c.entries)
		c.generation++
	} else {
		now := time.Now()
		for id, entry := range c.entries {
			if !now.Before(entry.expires) {
				delete(c.entries, id)
			}
		}
	}
	return c.generation
}

func (c *gitCache) lookup(ctx context.Context, p domain.ProcessInfo, generation uint64) domain.GitInfo {
	if p.StartedAt.IsZero() {
		return readGit(ctx, p.CWD)
	}
	c.mu.Lock()
	entry, ok := c.entries[p.PID]
	c.mu.Unlock()
	if ok && p.StartedAt.Equal(entry.start) && entry.cwd == p.CWD && time.Now().Before(entry.expires) {
		return entry.info
	}
	info := readGit(ctx, p.CWD)
	c.mu.Lock()
	defer c.mu.Unlock()
	// A manual refresh supersedes concurrent scans still reading the old HEAD.
	if generation == c.generation && ctx.Err() == nil {
		c.entries[p.PID] = gitEntry{p.StartedAt, p.CWD, time.Now().Add(gitLifetime), info}
	}
	return info
}
