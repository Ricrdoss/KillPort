// Package app composes KillPort's adapters, services and user interfaces.
package app

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Run keeps the OS interrupt behavior for CLI commands, including a blocking
// confirmation read. In interactive mode allow Bubble Tea to restore input
// and the previous screen before returning.
func Run(version, commit, date string) int {
	ctx := context.Background()
	if len(os.Args) == 1 {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
	}
	return execute(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, version, commit, date)
}
