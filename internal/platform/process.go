package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/common"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type identity struct {
	started time.Time
	system  bool
}

// Keep metadata and the last pre-signal check in the same procfs, irrespective
// of gopsutil environment overrides from a parent process.
func localProcessContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, common.EnvKey, common.EnvMap{common.HostProcEnvKey: "/proc"})
}

func processError(err error) error {
	switch {
	case errors.Is(err, os.ErrPermission), errors.Is(err, process.ErrorNotPermitted):
		return domain.ErrPermission
	case errors.Is(err, os.ErrNotExist), errors.Is(err, process.ErrorProcessNotRunning):
		return domain.ErrNotFound
	default:
		return err
	}
}

// GetProcess checks the live identity on both sides of non-atomic metadata
// reads. Never attach a replacement process's details to the earlier owner.
func (s *system) GetProcess(ctx context.Context, pid domain.ProcessID) (domain.ProcessInfo, error) {
	base := domain.ProcessInfo{PID: pid, Name: "<unknown>", System: pid == 1}
	if !pid.Valid() {
		return base, domain.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return base, err
	}
	before, err := s.identify(pid)
	base.System = base.System || before.system
	if err != nil {
		return base, processError(err)
	}
	info := base
	info.StartedAt = before.started
	info.IsAccessible = true
	// A fresh struct prevents gopsutil from reusing cached per-PID fields.
	p := &process.Process{Pid: int32(pid)}
	ctx = localProcessContext(ctx)
	info.Executable, err = executable(ctx, p)
	if err != nil || info.Executable == "" {
		warn(&info, "executable", err)
	}
	name, err := processName(ctx, p, info.Executable)
	switch {
	case name != "":
		info.Name = name
	case info.Executable != "":
		info.Name = filepath.Base(info.Executable)
	default:
		warn(&info, "name", err)
	}
	if err := ctx.Err(); err != nil {
		return base, err
	}
	info.Args, err = arguments(ctx, p)
	if err != nil || len(info.Args) == 0 {
		warn(&info, "command", err)
	} else {
		info.Command = formatArgs(info.Args)
	}
	info.CWD, err = workingDirectory(ctx, p)
	if err != nil || info.CWD == "" {
		warn(&info, "working directory", err)
	}
	mem, err := p.MemoryInfoWithContext(ctx)
	if err != nil || mem == nil || mem.RSS == 0 {
		warn(&info, "memory", err)
	} else {
		info.MemoryBytes = mem.RSS
	}
	if err := ctx.Err(); err != nil {
		return base, err
	}
	after, err := s.identify(pid)
	if err != nil {
		return base, processError(err)
	}
	if !before.started.Equal(after.started) {
		return base, domain.ErrChanged
	}
	info.System = info.System || after.system || systemImage(info.Executable)
	return info, nil
}

func warn(p *domain.ProcessInfo, field string, err error) {
	reason := "unavailable"
	if errors.Is(processError(err), domain.ErrPermission) {
		reason = "permission denied"
	}
	p.Warnings = append(p.Warnings, field+": "+reason)
}

func formatArgs(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\\\"'") || !strconv.CanBackquote(a) {
			a = strconv.Quote(a)
		}
		parts[i] = a
	}
	return strings.Join(parts, " ")
}

func (s *system) Terminate(ctx context.Context, expected domain.ProcessInfo, mode domain.TerminationMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mode != domain.Force && mode != domain.Graceful {
		return domain.ErrInvalid
	}
	protected := !expected.PID.Valid() || expected.PID <= 1 || int(expected.PID) == os.Getpid() || expected.System
	if protected || !expected.IsAccessible || expected.StartedAt.IsZero() || strings.TrimSpace(expected.Name) == "" || expected.Name == "<unknown>" || strings.TrimSpace(expected.Executable) == "" {
		return fmt.Errorf("%w: protected or unidentified PID %d", domain.ErrUnsafe, expected.PID)
	}
	return processError(s.signal(ctx, expected, mode))
}
