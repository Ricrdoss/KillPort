package platform

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"

	"github.com/Ricrdoss/KillPort/internal/domain"
	win "github.com/Ricrdoss/KillPort/internal/platform/windows"
)

type system struct {
	loadCritical sync.Once
	isCritical   *windows.LazyProc
}

func (*system) ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	return win.ListListeners(ctx)
}

func systemImage(path string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "csrss.exe", "smss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe", "lsaiso.exe", "svchost.exe", "dwm.exe":
		return true
	}
	return false
}

// QueryFullProcessImageName accepts less access than gopsutil's Exe.
func executable(_ context.Context, p *process.Process) (string, error) {
	h, err := openProcess(domain.ProcessID(p.Pid), 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	b := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(b))
	if err := windows.QueryFullProcessImageName(h, 0, &b[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(b[:size]), nil
}

func processName(ctx context.Context, p *process.Process, exe string) (string, error) {
	if exe != "" {
		return filepath.Base(exe), nil
	}
	return p.NameWithContext(ctx)
}

func workingDirectory(ctx context.Context, p *process.Process) (string, error) {
	path, err := p.CwdWithContext(ctx)
	if err != nil || path != "" {
		return path, err
	}
	// gopsutil may report an empty directory on denial. Distinguish that
	// from a process that simply has no working directory to display.
	return "", probeMetadataAccess(p)
}

func probeMetadataAccess(p *process.Process) error {
	h, err := openProcess(domain.ProcessID(p.Pid), windows.PROCESS_VM_READ|windows.PROCESS_QUERY_INFORMATION)
	if err == nil {
		_ = windows.CloseHandle(h)
	}
	return err
}

func arguments(ctx context.Context, p *process.Process) ([]string, error) {
	raw, err := p.CmdlineWithContext(ctx)
	if err != nil {
		return nil, err
	}
	// CommandLineToArgvW on an empty string returns the calling program!
	if raw == "" {
		return nil, probeMetadataAccess(p)
	}
	return windows.DecomposeCommandLine(raw)
}

func openProcess(pid domain.ProcessID, access uint32) (windows.Handle, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|access, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	// Windows may ignore low bits in a supplied PID. Require an exact match.
	id, err := windows.GetProcessId(h)
	if err != nil || id != uint32(pid) {
		_ = windows.CloseHandle(h)
		if err != nil {
			return 0, err
		}
		return 0, domain.ErrNotFound
	}
	return h, nil
}

func handleIdentity(h windows.Handle, canWait bool) (time.Time, error) {
	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &start, &exit, &kernel, &user); err != nil {
		return time.Time{}, err
	}
	// GetProcessTimes leaves exit undefined on a running process.
	if canWait {
		state, err := windows.WaitForSingleObject(h, 0)
		if err != nil {
			return time.Time{}, err
		}
		switch state {
		case windows.WAIT_OBJECT_0:
			return time.Time{}, domain.ErrNotFound
		case uint32(windows.WAIT_TIMEOUT):
		default:
			return time.Time{}, fmt.Errorf("unexpected process wait result %d", state)
		}
	} else {
		// Query-only access can still provide metadata. The destructive path
		// always requires SYNCHRONIZE, even for programs using exit code 259.
		const stillActive = 259
		var code uint32
		if err := windows.GetExitCodeProcess(h, &code); err != nil {
			return time.Time{}, err
		}
		if code != stillActive {
			return time.Time{}, domain.ErrNotFound
		}
	}
	if start == (windows.Filetime{}) {
		return time.Time{}, domain.ErrPermission
	}
	return time.Unix(0, start.Nanoseconds()).UTC(), nil
}

// Both preflight and delivery must positively establish that the handle
// represents a non-critical process in an interactive session.
func (s *system) protected(h windows.Handle, pid domain.ProcessID) (bool, error) {
	s.loadCritical.Do(func() {
		s.isCritical = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessCritical")
	})
	if err := s.isCritical.Find(); err != nil {
		return true, fmt.Errorf("%w: IsProcessCritical unavailable", domain.ErrUnsafe)
	}
	var critical int32
	ok, _, callErr := s.isCritical.Call(uintptr(h), uintptr(unsafe.Pointer(&critical)))
	if ok == 0 {
		return true, fmt.Errorf("%w: cannot verify process criticality: %w", domain.ErrUnsafe, callErr)
	}
	if critical != 0 || pid == 4 {
		return true, nil
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(uint32(pid), &session); err != nil {
		return true, fmt.Errorf("%w: cannot verify process session: %w", domain.ErrUnsafe, err)
	}
	return session == 0, nil
}

func (s *system) identify(pid domain.ProcessID) (identity, error) {
	h, err := openProcess(pid, windows.SYNCHRONIZE)
	canWait := true
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		canWait = false
		h, err = openProcess(pid, 0)
	}
	if err != nil {
		var session uint32
		knownSystem := pid == 4 || (windows.ProcessIdToSessionId(uint32(pid), &session) == nil && session == 0)
		return identity{system: knownSystem}, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	start, err := handleIdentity(h, canWait)
	if err != nil {
		return identity{}, err
	}
	protected, err := s.protected(h, pid)
	return identity{started: start, system: protected}, err
}

func (*system) CheckMode(mode domain.TerminationMode) error {
	switch mode {
	case domain.Graceful:
		return fmt.Errorf("%w: Windows cannot gracefully stop arbitrary processes", domain.ErrUnsupported)
	case domain.Force:
		return nil
	default:
		return domain.ErrInvalid
	}
}

func (s *system) signal(ctx context.Context, p domain.ProcessInfo, mode domain.TerminationMode) error {
	if err := s.CheckMode(mode); err != nil {
		return err
	}
	h, err := openProcess(p.PID, windows.PROCESS_TERMINATE|windows.SYNCHRONIZE)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	start, err := handleIdentity(h, true)
	if err != nil {
		return err
	}
	if !start.Equal(p.StartedAt) {
		return domain.ErrChanged
	}
	protected, err := s.protected(h, p.PID)
	if err != nil {
		return err
	}
	if protected || systemImage(p.Executable) {
		return domain.ErrUnsafe
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err = windows.TerminateProcess(h, 1)
	// A process that exits between the last check and delivery can also
	// return ACCESS_DENIED. Inspect the same handle, never a new PID lookup.
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if _, check := handleIdentity(h, true); errors.Is(check, domain.ErrNotFound) {
			return check
		}
	}
	return err
}
