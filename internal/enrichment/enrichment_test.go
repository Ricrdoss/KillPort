package enrichment

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type lookupFunc func(context.Context, domain.ProcessID) (domain.ProcessInfo, error)

func (f lookupFunc) GetProcess(ctx context.Context, pid domain.ProcessID) (domain.ProcessInfo, error) {
	return f(ctx, pid)
}

var _ ProcessProvider = lookupFunc(nil)

func sample(pid domain.ProcessID) domain.ProcessInfo {
	return domain.ProcessInfo{PID: pid, Name: "test", StartedAt: time.Unix(1000, 0), IsAccessible: true}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
