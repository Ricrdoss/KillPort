//go:build windows

package windows

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestReadTableRetriesAndErrors(t *testing.T) {
	t.Run("grows buffer and succeeds on retry", func(t *testing.T) {
		table := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 3000, 123))
		calls := 0
		got, err := readTable(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			calls++
			if family != windows.AF_INET {
				t.Fatalf("unexpected family %d", family)
			}
			if calls == 1 {
				*size = initialTableBytes + 128
				return windows.ERROR_INSUFFICIENT_BUFFER
			}
			if len(buf) < initialTableBytes+128 {
				t.Fatalf("buffer did not grow: %d", len(buf))
			}
			copy(buf, table)
			*size = uint32(len(table))
			return windows.ERROR_SUCCESS
		}, windows.AF_INET)
		if err != nil || calls != 2 || len(got) != 1 || got[0].Port != 3000 || got[0].PID != 123 {
			t.Fatalf("got %v, err=%v, calls=%d", got, err, calls)
		}
	})

	t.Run("table changing repeatedly fails after max attempts", func(t *testing.T) {
		calls := 0
		_, err := readTable(t.Context(), func(buf []byte, size *uint32, _ uint32) windows.Errno {
			calls++
			*size = uint32(len(buf) + 64)
			return windows.ERROR_INSUFFICIENT_BUFFER
		}, windows.AF_INET)
		if err == nil || !strings.Contains(err.Error(), "changed repeatedly") || calls != maxTableAttempts {
			t.Fatalf("expected repeated-change error after %d calls, got err=%v calls=%d", maxTableAttempts, err, calls)
		}
	})

	t.Run("invalid reported table sizes rejected immediately", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			code windows.Errno
			size uint32
		}{
			{"insufficient zero", windows.ERROR_INSUFFICIENT_BUFFER, 0},
			{"insufficient below header", windows.ERROR_INSUFFICIENT_BUFFER, 3},
			{"insufficient too large", windows.ERROR_INSUFFICIENT_BUFFER, maxTableBytes + 1},
			{"success exceeds buffer", windows.ERROR_SUCCESS, initialTableBytes + 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				calls := 0
				_, err := readTable(t.Context(), func(_ []byte, size *uint32, _ uint32) windows.Errno {
					calls++
					*size = tc.size
					return tc.code
				}, windows.AF_INET)
				if err == nil || !strings.Contains(err.Error(), "invalid TCP table size") || calls != 1 {
					t.Fatalf("expected invalid size error in 1 call, got err=%v calls=%d", err, calls)
				}
			})
		}
	})

	t.Run("success with truncated reported size rejected", func(t *testing.T) {
		table := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 3000, 123))
		_, err := readTable(t.Context(), func(buf []byte, size *uint32, _ uint32) windows.Errno {
			copy(buf, table)
			*size = uint32(len(table) - 1)
			return windows.ERROR_SUCCESS
		}, windows.AF_INET)
		if err == nil || !strings.Contains(err.Error(), "truncated TCP table") {
			t.Fatalf("expected truncated error, got %v", err)
		}
	})
}

func TestListListenersCombinesFamiliesAndErrors(t *testing.T) {
	v4Valid := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 3000, 10))
	v4ZeroPort := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 0, 10))
	v6Valid := buildTable(buildV6Row(2, [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, 0, 8080, 20))
	empty := []byte{0, 0, 0, 0}

	t.Run("ignores ipv6 unsupported when ipv4 succeeds", func(t *testing.T) {
		got, err := listListeners(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			if family == windows.AF_INET6 {
				return windows.ERROR_NOT_SUPPORTED
			}
			copy(buf, v4Valid)
			*size = uint32(len(v4Valid))
			return windows.ERROR_SUCCESS
		})
		if err != nil || len(got) != 1 || got[0].Port != 3000 {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("ipv4 valid with ipv6 failure returns partial", func(t *testing.T) {
		got, err := listListeners(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			if family == windows.AF_INET {
				copy(buf, v4Valid)
				*size = uint32(len(v4Valid))
				return windows.ERROR_SUCCESS
			}
			return windows.ERROR_ACCESS_DENIED
		})
		if !errors.Is(err, domain.ErrPartial) || len(got) != 1 || got[0].Port != 3000 {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("zero port listening row propagates partial", func(t *testing.T) {
		got, err := listListeners(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			if family == windows.AF_INET {
				copy(buf, v4ZeroPort)
				*size = uint32(len(v4ZeroPort))
				return windows.ERROR_SUCCESS
			}
			copy(buf, v6Valid)
			*size = uint32(len(v6Valid))
			return windows.ERROR_SUCCESS
		})
		if !errors.Is(err, domain.ErrPartial) || len(got) != 1 || got[0].Port != 8080 {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("only zero port listening row does not silently return empty success", func(t *testing.T) {
		got, err := listListeners(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			if family == windows.AF_INET {
				copy(buf, v4ZeroPort)
				*size = uint32(len(v4ZeroPort))
				return windows.ERROR_SUCCESS
			}
			copy(buf, empty)
			*size = uint32(len(empty))
			return windows.ERROR_SUCCESS
		})
		if !errors.Is(err, domain.ErrPartial) || len(got) != 0 {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("zero valid rows with hard failure does not mask as partial", func(t *testing.T) {
		got, err := listListeners(t.Context(), func(buf []byte, size *uint32, family uint32) windows.Errno {
			if family == windows.AF_INET {
				copy(buf, v4ZeroPort)
				*size = uint32(len(v4ZeroPort))
				return windows.ERROR_SUCCESS
			}
			*size = 2
			return windows.ERROR_SUCCESS
		})
		if err == nil || errors.Is(err, domain.ErrPartial) || len(got) != 0 {
			t.Fatalf("expected hard error, got %v, %v", got, err)
		}
	})

	t.Run("access denied maps to ErrPermission", func(t *testing.T) {
		_, err := listListeners(t.Context(), func(_ []byte, _ *uint32, _ uint32) windows.Errno {
			return windows.ERROR_ACCESS_DENIED
		})
		if !errors.Is(err, domain.ErrPermission) {
			t.Fatalf("expected ErrPermission, got %v", err)
		}
	})

	t.Run("cancellation stops before and between family reads", func(t *testing.T) {
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		calls := 0
		if _, err := listListeners(canceled, func(_ []byte, _ *uint32, _ uint32) windows.Errno {
			calls++
			return windows.ERROR_SUCCESS
		}); !errors.Is(err, context.Canceled) || calls != 0 {
			t.Fatalf("pre-canceled: err=%v calls=%d", err, calls)
		}

		ctx, cancelDuring := context.WithCancel(t.Context())
		calls = 0
		_, err := listListeners(ctx, func(buf []byte, size *uint32, family uint32) windows.Errno {
			calls++
			cancelDuring()
			copy(buf, v4Valid)
			*size = uint32(len(v4Valid))
			return windows.ERROR_SUCCESS
		})
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("mid-query cancel: err=%v calls=%d", err, calls)
		}
	})
}
