package platform

import (
	"context"
	"errors"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestLocalAdapter(t *testing.T) {
	a := New()
	pid := domain.ProcessID(os.Getpid())
	p, err := a.GetProcess(t.Context(), pid)
	if err != nil {
		t.Fatal(err)
	}
	if p.PID != pid || !p.IsAccessible || p.StartedAt.IsZero() || p.StartedAt.After(time.Now().Add(time.Second)) || p.Name == "<unknown>" {
		t.Fatalf("invalid self metadata: %v", p.Warnings)
	}
	if p.Executable == "" || p.Command == "" || len(p.Args) == 0 || p.CWD == "" || p.MemoryBytes == 0 {
		t.Errorf("incomplete self metadata: %v", p.Warnings)
	}
	if again, err := a.GetProcess(t.Context(), pid); err != nil || !p.StartedAt.Equal(again.StartedAt) {
		t.Errorf("unstable creation time: %v", err)
	}
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			address := "127.0.0.1:0"
			if network == "tcp6" {
				address = "[::1]:0"
			}
			ln, err := net.Listen(network, address)
			if err != nil {
				if network == "tcp6" {
					t.Skipf("IPv6 loopback unavailable: %v", err)
				}
				t.Fatal(err)
			}
			defer func() { _ = ln.Close() }()
			port := domain.Port(ln.Addr().(*net.TCPAddr).Port)
			rows, err := a.ListListeners(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.PID == pid && r.Port == port && r.Endpoint.HostPort(port) == ln.Addr().String() {
					return
				}
			}
			t.Errorf("could not find local %s listener owned by the test", network)
		})
	}
}

func TestAdapterGuards(t *testing.T) {
	a := New()
	for _, id := range []domain.ProcessID{-1, 0} {
		if _, err := a.GetProcess(t.Context(), id); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("PID %d: %v", id, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	self := domain.ProcessID(os.Getpid())
	if _, err := a.GetProcess(ctx, self); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := a.ListListeners(ctx); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	p := domain.ProcessInfo{PID: self, IsAccessible: true, Name: "test", StartedAt: time.Now()}
	if err := a.Terminate(ctx, p, domain.Force); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if err := a.Terminate(t.Context(), p, "invalid"); !errors.Is(err, domain.ErrInvalid) {
		t.Error(err)
	}
	if err := a.Terminate(t.Context(), p, domain.Graceful); !errors.Is(err, domain.ErrUnsafe) {
		t.Error(err)
	}
}

func TestMetadataWarnings(t *testing.T) {
	var p domain.ProcessInfo
	warn(&p, "working directory", os.ErrPermission)
	warn(&p, "memory", nil)
	if strings.Join(p.Warnings, ";") != "working directory: permission denied;memory: unavailable" {
		t.Error(p.Warnings)
	}
	if !errors.Is(processError(os.ErrNotExist), domain.ErrNotFound) {
		t.Error("missing process not classified")
	}
	if got := formatArgs([]string{"node", "a b", "", "line\nnext", "\t"}); got != "node \"a b\" \"\" \"line\\nnext\" \"\\t\"" {
		t.Error(got)
	}
}

func TestNativeModeCheck(t *testing.T) {
	a := New()
	if err := a.CheckMode(domain.Force); err != nil {
		t.Fatal(err)
	}
	if err := a.CheckMode("invalid"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("invalid mode: %v", err)
	}
	var want error
	if runtime.GOOS == "windows" {
		want = domain.ErrUnsupported
	}
	if err := a.CheckMode(domain.Graceful); !errors.Is(err, want) {
		t.Errorf("graceful check: got %v, want %v", err, want)
	}
}
