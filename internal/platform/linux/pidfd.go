package linux

import (
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// MatchesPIDFD verifies the pidfd's owner as seen by this procfs mount.
// NSpid may contain other namespaces' numbers and cannot substitute for Pid.
func MatchesPIDFD(fdinfo string, expected domain.ProcessID) bool {
	matched := false
	for line := range strings.Lines(fdinfo) {
		value, ok := strings.CutPrefix(line, "Pid:")
		if !ok {
			continue
		}
		pid, err := domain.ParsePID(strings.TrimSpace(value))
		if matched || err != nil || pid != expected {
			return false
		}
		matched = true
	}
	return matched
}
