// Package desktop provides explicit, local browser and clipboard actions.
package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Actions accepts a port, never a URL supplied by a process.
type Actions struct {
	launch func(context.Context, string) error
	write  func(context.Context, string) error
}

func New() Actions { return Actions{launch: openURL, write: writeClipboard} }

func (a Actions) Open(ctx context.Context, port domain.Port) error {
	target, err := localURL(port)
	if err != nil {
		return err
	}
	return run(ctx, "open browser", a.launch, target)
}

func (a Actions) Copy(ctx context.Context, text string) error {
	if text == "" || strings.ContainsRune(text, 0) {
		return fmt.Errorf("%w: nothing valid to copy", domain.ErrInvalid)
	}
	return run(ctx, "write clipboard", a.write, text)
}

func localURL(port domain.Port) (string, error) {
	if port == 0 {
		return "", fmt.Errorf("%w: port zero", domain.ErrInvalid)
	}
	return validateLocalURL(domain.Listener{Port: port}.URL())
}

func validateLocalURL(raw string) (string, error) {
	const prefix = "http://localhost:"
	portText, ok := strings.CutPrefix(raw, prefix)
	if !ok {
		return "", fmt.Errorf("%w: non-local browser target", domain.ErrInvalid)
	}
	port, err := domain.ParsePort(portText)
	if err != nil {
		return "", fmt.Errorf("%w: invalid browser port", domain.ErrInvalid)
	}
	canonical := fmt.Sprintf("%s%d", prefix, port)
	if canonical != raw {
		return "", fmt.Errorf("%w: non-canonical browser target", domain.ErrInvalid)
	}
	return canonical, nil
}

func run(ctx context.Context, action string, fn func(context.Context, string) error, text string) error {
	if fn == nil {
		return fmt.Errorf("%s: %w", action, domain.ErrUnsupported)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := fn(ctx, text); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}
