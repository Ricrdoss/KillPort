//go:build windows

package desktop

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestOpenURLWithWindowsShellExecute(t *testing.T) {
	t.Run("passes explicit open verb and validated local url", func(t *testing.T) {
		var calls int
		var gotVerb, gotFile string
		var gotHwnd windows.Handle
		var gotArgs, gotCwd *uint16
		var gotShow int32

		err := openURLWith(t.Context(), "http://localhost:8080", func(hwnd windows.Handle, verb, file, args, cwd *uint16, showCmd int32) error {
			calls++
			gotHwnd = hwnd
			gotArgs = args
			gotCwd = cwd
			gotShow = showCmd
			if verb != nil {
				gotVerb = windows.UTF16PtrToString(verb)
			}
			if file != nil {
				gotFile = windows.UTF16PtrToString(file)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 1 || gotHwnd != 0 || gotVerb != "open" || gotFile != "http://localhost:8080" || gotArgs != nil || gotCwd != nil || gotShow != windows.SW_SHOWNORMAL {
			t.Fatalf("unexpected ShellExecute args: calls=%d hwnd=%v verb=%q file=%q args=%v cwd=%v show=%d", calls, gotHwnd, gotVerb, gotFile, gotArgs, gotCwd, gotShow)
		}
	})

	t.Run("rejects invalid and non-local targets before ShellExecute", func(t *testing.T) {
		for _, bad := range []string{
			"",
			"http://localhost:0",
			"http://localhost:65536",
			"https://localhost:8080",
			"http://example.com:8080",
			"http://localhost:8080/exec",
			"file:///C:/Windows/System32/cmd.exe",
			"cmd.exe",
		} {
			called := false
			err := openURLWith(t.Context(), bad, func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error {
				called = true
				return nil
			})
			if !errors.Is(err, domain.ErrInvalid) || called {
				t.Fatalf("target %q: err=%v called=%v", bad, err, called)
			}
		}
	})

	t.Run("propagates cancellation and ShellExecute errors", func(t *testing.T) {
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		called := false
		if err := openURLWith(canceled, "http://localhost:3000", func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error {
			called = true
			return nil
		}); !errors.Is(err, context.Canceled) || called {
			t.Fatalf("canceled: err=%v called=%v", err, called)
		}

		boom := errors.New("shell execute failed")
		if err := openURLWith(t.Context(), "http://localhost:3000", func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error {
			return boom
		}); !errors.Is(err, boom) {
			t.Fatalf("expected %v, got %v", boom, err)
		}
	})
}
