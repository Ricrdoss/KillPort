//go:build darwin || linux

package platform

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestUnixRechecksExecutable(t *testing.T) {
	s := &system{}
	p, err := s.GetProcess(t.Context(), domain.ProcessID(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	// verifiedSignal selects a signal only. Never deliver it.
	if sig, err := s.verifiedSignal(t.Context(), p, domain.Graceful); err != nil || sig != unix.SIGTERM {
		t.Fatalf("valid image: %v, %v", sig, err)
	}
	for path, want := range map[string]error{
		"":                         domain.ErrUnsafe,
		"/sbin/init":               domain.ErrUnsafe,
		"/usr/sbin/sshd":           domain.ErrUnsafe,
		"/usr/bin/dbus-daemon":     domain.ErrUnsafe,
		"/sbin/launchd":            domain.ErrUnsafe,
		"/usr/lib/systemd/systemd": domain.ErrUnsafe,
		"/other/executable":        domain.ErrChanged,
	} {
		p.Executable = path
		if _, err := s.verifiedSignal(t.Context(), p, domain.Force); !errors.Is(err, want) {
			t.Errorf("path %q: got %v, want %v", path, err, want)
		}
	}
}
