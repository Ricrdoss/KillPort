package platform

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/platform/darwin"
)

type system struct{}

func (*system) ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	return darwin.ListListeners(ctx)
}

func (*system) identify(pid domain.ProcessID) (identity, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
	if errors.Is(err, unix.EIO) {
		// The sysctl returns a zero-length result when the PID has vanished.
		if check := unix.Kill(int(pid), 0); check != nil {
			return identity{}, unixError(check)
		}
	}
	if err != nil {
		return identity{}, unixError(err)
	}
	const zombie = 5 // SZOMB in sys/proc.h
	if k.Proc.P_stat == zombie || k.Proc.P_pid != int32(pid) {
		return identity{}, domain.ErrNotFound
	}
	t := k.Proc.P_starttime
	if t.Sec <= 0 {
		return identity{}, domain.ErrPermission
	}
	// XNU copies p_flag into the public extern_proc returned by kern.proc.pid.
	const systemProcess = 0x00000200 // P_SYSTEM in sys/proc.h
	return identity{
		started: time.Unix(t.Sec, int64(t.Usec)*1000).UTC(),
		system:  k.Proc.P_flag&systemProcess != 0,
	}, nil
}

func (s *system) signal(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) error {
	// macOS has no pidfd equivalent. Keep this final check adjacent to kill.
	sig, err := s.verifiedSignal(ctx, p, mode)
	if err != nil {
		return err
	}
	return unixError(unix.Kill(int(p.PID), sig))
}
