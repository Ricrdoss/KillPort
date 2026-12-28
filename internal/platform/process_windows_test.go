package platform

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestWindowsNeverRedirectsAliasedPIDs(t *testing.T) {
	pid := domain.ProcessID(os.Getpid())
	if _, err := New().GetProcess(t.Context(), pid^1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("accepted a different low-bit PID: %v", err)
	}
}

func TestWindowsGracefulUnsupported(t *testing.T) {
	var s system
	if err := s.signal(t.Context(), domain.ProcessInfo{}, domain.Graceful); !errors.Is(err, domain.ErrUnsupported) {
		t.Error(err)
	}
}

func TestWindowsProtection(t *testing.T) {
	if !systemImage("C:/Windows/System32/DWM.EXE") || systemImage("dwm.exe.bak") {
		t.Fatal("unexpected system image classification")
	}
	var s system
	pid := domain.ProcessID(os.Getpid())
	if protected, err := s.protected(0, pid); !protected || !errors.Is(err, domain.ErrUnsafe) {
		t.Errorf("invalid criticality query did not fail closed: %t, %v", protected, err)
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(uint32(pid), &session); err != nil {
		t.Fatal(err)
	}
	id, err := s.identify(pid)
	if err != nil || id.system != (session == 0) {
		t.Fatalf("unexpected protection for own process: %t, %v", id.system, err)
	}
}

func TestWindowsHandleLiveness(t *testing.T) {
	if os.Getenv("KILLPORT_TEST_WAIT_FOR_EOF") == "1" {
		var buf [1]byte
		_, _ = os.Stdin.Read(buf[:])
		return
	}
	h, err := openProcess(domain.ProcessID(os.Getpid()), windows.SYNCHRONIZE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	start, err := handleIdentity(h, true)
	if err != nil || start.IsZero() {
		t.Fatalf("live handle: %v", err)
	}
	if query, err := handleIdentity(h, false); err != nil || !query.Equal(start) {
		t.Fatalf("query-only liveness mismatch: %v", err)
	}
	// Keep a handle to an ordinary, naturally exiting test helper so that
	// the process object is still available for inspection after exit.
	cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsHandleLiveness$")
	cmd.Env = append(os.Environ(), "KILLPORT_TEST_WAIT_FOR_EOF=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child, err := openProcess(domain.ProcessID(cmd.Process.Pid), windows.SYNCHRONIZE)
	_ = input.Close()
	if err != nil {
		_ = cmd.Wait()
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(child) }()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	for _, canWait := range []bool{true, false} {
		if _, err := handleIdentity(child, canWait); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("exited process, wait access %t: %v", canWait, err)
		}
	}
}
