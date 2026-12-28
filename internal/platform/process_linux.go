package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"golang.org/x/sys/unix"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/platform/linux"
)

type system struct {
	boot     sync.Mutex
	bootTime time.Time
}

func (*system) ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	return linux.ListListeners(ctx)
}

func (s *system) bootTimestamp() (time.Time, error) {
	s.boot.Lock()
	defer s.boot.Unlock()
	if !s.bootTime.IsZero() {
		return s.bootTime, nil
	}
	f, err := os.Open("/proc/stat")
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = f.Close() }()
	boot, err := linux.BootTime(f)
	if err == nil {
		s.bootTime = boot
	}
	return boot, err
}

func (s *system) identify(pid domain.ProcessID) (identity, error) {
	boot, err := s.bootTimestamp()
	if err != nil {
		return identity{}, err
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return identity{}, unixError(err)
	}
	// comm (field 2) can contain spaces and closing parentheses.
	line := string(data)
	end := strings.LastIndexByte(line, ')')
	fields := strings.Fields(line[end+1:])
	if end < 0 || len(fields) < 20 {
		return identity{}, errors.New("invalid process stat")
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return identity{}, domain.ErrNotFound
	}
	flags, err := strconv.ParseUint(fields[6], 10, 64) // field 9
	if err != nil {
		return identity{}, err
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64) // field 22
	if err != nil {
		return identity{}, err
	}
	const kernelThread = 0x00200000
	start := boot.Add(time.Duration(ticks) * (time.Second / time.Duration(cpu.ClocksPerSec)))
	return identity{started: start, system: flags&kernelThread != 0}, nil
}

func (s *system) signal(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) error {
	// Bind the PID first. On older kernels fail closed instead of falling back
	// to an unbound kill(2) that could address a newly reused PID.
	fd, err := unix.PidfdOpen(int(p.PID), 0)
	if err != nil {
		return fmt.Errorf("pidfd_open: %w", unixError(err))
	}
	defer func() { _ = unix.Close(fd) }()
	// pidfd_open interprets numbers in our PID namespace. A host /proc
	// mounted inside a container may use different numbers for the same task.
	fdinfo, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
	if err != nil {
		return fmt.Errorf("%w: cannot verify pidfd in procfs: %w", domain.ErrUnsafe, err)
	}
	if !linux.MatchesPIDFD(string(fdinfo), p.PID) {
		return fmt.Errorf("%w: pidfd does not match the procfs PID", domain.ErrUnsafe)
	}
	sig, err := s.verifiedSignal(ctx, p, mode)
	if err != nil {
		return err
	}
	return unixError(unix.PidfdSendSignal(fd, sig, nil, 0))
}
