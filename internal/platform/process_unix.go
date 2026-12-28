//go:build darwin || linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func executable(ctx context.Context, p *process.Process) (string, error) {
	return p.ExeWithContext(ctx)
}

func processName(ctx context.Context, p *process.Process, _ string) (string, error) {
	return p.NameWithContext(ctx)
}

func workingDirectory(ctx context.Context, p *process.Process) (string, error) {
	return p.CwdWithContext(ctx)
}

func arguments(ctx context.Context, p *process.Process) ([]string, error) {
	return p.CmdlineSliceWithContext(ctx)
}

func systemImage(path string) bool {
	switch path {
	case "/sbin/launchd", "/sbin/init", "/usr/sbin/init", "/usr/sbin/sshd", "/usr/bin/dbus-daemon":
		return true
	}
	if runtime.GOOS == "darwin" && (strings.HasPrefix(path, "/usr/libexec/") || strings.HasPrefix(path, "/usr/sbin/")) {
		return true
	}
	return strings.HasPrefix(path, "/System/") || strings.HasPrefix(path, "/usr/lib/systemd/") || strings.HasPrefix(path, "/lib/systemd/")
}

func unixError(err error) error {
	if errors.Is(err, unix.ESRCH) {
		return domain.ErrNotFound
	}
	if errors.Is(err, unix.ENOSYS) {
		return domain.ErrUnsupported
	}
	return err
}

func (*system) CheckMode(mode domain.TerminationMode) error {
	if mode != domain.Graceful && mode != domain.Force {
		return domain.ErrInvalid
	}
	return nil
}

func (s *system) verifiedSignal(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) (unix.Signal, error) {
	if !filepath.IsAbs(p.Executable) || systemImage(p.Executable) {
		return 0, fmt.Errorf("%w: protected or unknown executable", domain.ErrUnsafe)
	}
	// exec can replace a process image without changing its PID or start
	// time. Read the path again immediately before the final identity check.
	current, err := executable(localProcessContext(ctx), &process.Process{Pid: int32(p.PID)})
	if err != nil {
		return 0, fmt.Errorf("%w: cannot verify executable: %w", domain.ErrUnsafe, err)
	}
	if current != p.Executable {
		return 0, domain.ErrChanged
	}
	id, err := s.identify(p.PID)
	if err != nil {
		return 0, err
	}
	if id.system {
		return 0, domain.ErrUnsafe
	}
	if !id.started.Equal(p.StartedAt) {
		return 0, domain.ErrChanged
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if mode == domain.Force {
		return unix.SIGKILL, nil
	}
	return unix.SIGTERM, nil
}
