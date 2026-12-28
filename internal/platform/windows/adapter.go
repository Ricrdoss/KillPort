//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

const (
	ownerPIDListener  = 3
	initialTableBytes = 16 << 10
	maxTableBytes     = 128 << 20
	maxTableAttempts  = 5
)

var (
	iphlpapi            = windows.NewLazySystemDLL("iphlpapi.dll")
	getExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
)

type tableQuery func(buf []byte, size *uint32, family uint32) windows.Errno

// ListListeners queries the native owner-PID tables for both address families.
func ListListeners(ctx context.Context) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := getExtendedTcpTable.Find(); err != nil {
		return nil, fmt.Errorf("GetExtendedTcpTable: %w", err)
	}
	return listListeners(ctx, func(buf []byte, size *uint32, family uint32) windows.Errno {
		code, _, _ := getExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(size)),
			0,
			uintptr(family),
			ownerPIDListener,
			0,
		)
		return windows.Errno(code)
	})
}

func listListeners(ctx context.Context, query tableQuery) ([]domain.RawListener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v4, err4 := readTable(ctx, query, windows.AF_INET)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v6, err6 := readTable(ctx, query, windows.AF_INET6)
	if errors.Is(err6, windows.ERROR_NOT_SUPPORTED) {
		err6 = nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows := append(v4, v6...)
	if err := errors.Join(err4, err6); err != nil {
		if len(rows) > 0 {
			if errors.Is(err, domain.ErrPartial) {
				return rows, fmt.Errorf("GetExtendedTcpTable: %w", err)
			}
			return rows, fmt.Errorf("%w: GetExtendedTcpTable: %w", domain.ErrPartial, err)
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, fmt.Errorf("GetExtendedTcpTable: %w", domain.ErrPermission)
		}
		if hard := errors.Join(nonPartial(err4), nonPartial(err6)); hard != nil {
			return nil, fmt.Errorf("GetExtendedTcpTable: %w", hard)
		}
		return nil, fmt.Errorf("GetExtendedTcpTable: %w", err)
	}
	return rows, nil
}

func nonPartial(err error) error {
	if err == nil || errors.Is(err, domain.ErrPartial) {
		return nil
	}
	return err
}

func readTable(ctx context.Context, query tableQuery, family uint32) ([]domain.RawListener, error) {
	buf := make([]byte, initialTableBytes)
	for range maxTableAttempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := uint32(len(buf))
		code := query(buf, &n, family)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch code {
		case windows.ERROR_SUCCESS:
			if n > uint32(len(buf)) {
				return nil, fmt.Errorf("invalid TCP table size %d", n)
			}
			return parseTable(buf[:n], family == windows.AF_INET6)
		case windows.ERROR_INSUFFICIENT_BUFFER:
			if n < 4 || n > maxTableBytes {
				return nil, fmt.Errorf("invalid TCP table size %d", n)
			}
			if int(n) > len(buf) {
				buf = make([]byte, n)
			}
		default:
			return nil, code
		}
	}
	return nil, errors.New("TCP table changed repeatedly while reading")
}
