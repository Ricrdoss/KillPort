//go:build windows

package desktop

import (
	"context"

	"github.com/atotto/clipboard"
	"golang.org/x/sys/windows"
)

type shellExecFunc func(hwnd windows.Handle, verb, file, args, cwd *uint16, showCmd int32) error

func openURL(ctx context.Context, url string) error {
	return openURLWith(ctx, url, windows.ShellExecute)
}

func openURLWith(ctx context.Context, url string, shellExec shellExecFunc) error {
	targetURL, err := validateLocalURL(url)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(targetURL)
	if err != nil {
		return err
	}
	return shellExec(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// The native clipboard backend bounds retries while the clipboard is locked.
func writeClipboard(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return clipboard.WriteAll(text)
}
