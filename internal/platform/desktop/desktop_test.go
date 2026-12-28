package desktop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestExplicitActions(t *testing.T) {
	var launched string
	failed := errors.New("clipboard unavailable")
	a := Actions{
		launch: func(ctx context.Context, url string) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("missing timeout")
			}
			launched = url
			return nil
		},
		write: func(_ context.Context, text string) error {
			if text != "5678" {
				t.Error("unexpected clipboard text")
			}
			return failed
		},
	}
	ctx := t.Context()
	if err := a.Open(ctx, 0); !errors.Is(err, domain.ErrInvalid) || launched != "" {
		t.Fatalf("opened invalid port: %q, %v", launched, err)
	}
	if err := a.Open(ctx, 8080); err != nil || launched != "http://localhost:8080" {
		t.Fatal(launched, err)
	}
	if err := a.Open(ctx, 65535); err != nil || launched != "http://localhost:65535" {
		t.Fatal(launched, err)
	}
	if err := a.Copy(ctx, "5678"); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "\x00", "abc\x00def"} {
		if err := a.Copy(ctx, bad); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("accepted unsafe text %q: %v", bad, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := a.Open(canceled, 42); !errors.Is(err, context.Canceled) || launched != "http://localhost:65535" {
		t.Fatal(err)
	}
	if err := a.Copy(canceled, "5678"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestActionFailuresAndCancellation(t *testing.T) {
	t.Run("zero-value actions return unsupported without panicking", func(t *testing.T) {
		var empty Actions
		if err := empty.Open(t.Context(), 8080); !errors.Is(err, domain.ErrUnsupported) {
			t.Fatalf("expected ErrUnsupported, got %v", err)
		}
		if err := empty.Copy(t.Context(), "8080"); !errors.Is(err, domain.ErrUnsupported) {
			t.Fatalf("expected ErrUnsupported, got %v", err)
		}
	})

	t.Run("launch failure propagates error", func(t *testing.T) {
		boom := errors.New("browser unavailable")
		a := Actions{
			launch: func(_ context.Context, _ string) error { return boom },
		}
		if err := a.Open(t.Context(), 3000); !errors.Is(err, boom) {
			t.Fatalf("expected %v, got %v", boom, err)
		}
	})

	t.Run("cancellation during action overrides generic error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		a := Actions{
			launch: func(_ context.Context, _ string) error {
				cancel()
				return errors.New("killed")
			},
		}
		if err := a.Open(ctx, 3000); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})

	t.Run("deadline exceeded during action reported", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		a := Actions{
			write: func(c context.Context, _ string) error {
				<-c.Done()
				return errors.New("stalled")
			},
		}
		if err := a.Copy(ctx, "http://localhost:3000"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	})
}

func TestValidateLocalURL(t *testing.T) {
	for _, good := range []string{
		"http://localhost:1",
		"http://localhost:80",
		"http://localhost:8080",
		"http://localhost:65535",
	} {
		got, err := validateLocalURL(good)
		if err != nil || got != good {
			t.Errorf("validateLocalURL(%q) = (%q, %v)", good, got, err)
		}
	}
	for _, bad := range []string{
		"",
		"http://localhost:0",
		"http://localhost:65536",
		"http://localhost:080",
		"http://localhost:+80",
		"http://localhost:8080/path",
		"http://localhost:8080?x=1",
		"http://localhost:8080#frag",
		"http://localhost:8080@example.com",
		"https://localhost:8080",
		"http://127.0.0.1:8080",
		"http://example.com:8080",
		"file:///C:/Windows/win.ini",
		"cmd.exe",
		"http://localhost:8080\x00",
	} {
		if got, err := validateLocalURL(bad); !errors.Is(err, domain.ErrInvalid) || got != "" {
			t.Errorf("validateLocalURL(%q) = (%q, %v), want ErrInvalid", bad, got, err)
		}
	}
}
