//go:build darwin || linux

package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func openURL(ctx context.Context, url string) error {
	target, err := validateLocalURL(url)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	launcher := "xdg-open"
	if runtime.GOOS == "darwin" {
		launcher = "/usr/bin/open"
	}
	cmd := exec.CommandContext(ctx, launcher, target)
	// xdg-open can exec the browser itself. Once launched, cancellation
	// must never kill the browser. Reap the child when it eventually exits.
	cmd.Cancel = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return nil
	}
}

// Run the helper directly on Unix so a missing or stuck display server can
// time out. Never put clipboard text on another process's command line.
func writeClipboard(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch {
	case runtime.GOOS == "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/pbcopy")
	case os.Getenv("WAYLAND_DISPLAY") != "" && available("wl-copy"):
		cmd = exec.CommandContext(ctx, "wl-copy")
	case available("xclip"):
		cmd = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-in")
	case available("xsel"):
		cmd = exec.CommandContext(ctx, "xsel", "--clipboard", "--input")
	default:
		return errors.New("install wl-clipboard, xclip or xsel for clipboard access")
	}
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

func available(name string) bool { _, err := exec.LookPath(name); return err == nil }
