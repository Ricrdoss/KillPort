package process

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// ValidateTarget performs non-destructive preflight checks on one snapshot.
// Callers selecting a group can reject it before the first signal. Stop always
// repeats these checks on fresh metadata after confirmation.
func ValidateTarget(target domain.Listener) error {
	if target.Port == 0 {
		if target.Protocol != "" || len(target.Endpoints) != 0 {
			return domain.ErrUnsafe
		}
	} else if target.Protocol != domain.ProtocolTCP || len(target.Endpoints) == 0 {
		return domain.ErrUnsafe
	}
	return safe(target.PID, target.Process)
}

func safe(pid domain.ProcessID, p domain.ProcessInfo) error {
	if !pid.Valid() || pid <= 1 || int(pid) == os.Getpid() || p.System || pid != p.PID {
		return fmt.Errorf("%w: protected or invalid PID %d", domain.ErrUnsafe, pid)
	}
	if !p.IsAccessible {
		return fmt.Errorf("%w: cannot inspect PID %d", domain.ErrPermission, pid)
	}
	if p.StartedAt.IsZero() || strings.TrimSpace(p.Name) == "" || p.Name == "<unknown>" || strings.TrimSpace(p.Executable) == "" {
		return fmt.Errorf("%w: cannot identify PID %d", domain.ErrUnsafe, pid)
	}
	return nil
}

// An IPv4-only display can hide IPv6 endpoints. Every endpoint that was
// actually shown must still belong to the same owner.
func owns(rows []domain.Listener, target domain.Listener) bool {
	for _, row := range rows {
		if row.Port != target.Port || row.PID != target.PID || row.Protocol != target.Protocol {
			continue
		}
		for _, e := range target.Endpoints {
			if !slices.Contains(row.Endpoints, e) {
				return false
			}
		}
		return true
	}
	return false
}
