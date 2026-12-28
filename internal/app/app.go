package app

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/Ricrdoss/KillPort/internal/cli"
	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/platform"
	"github.com/Ricrdoss/KillPort/internal/platform/desktop"
	"github.com/Ricrdoss/KillPort/internal/service"
	"github.com/Ricrdoss/KillPort/internal/tui"
)

func execute(ctx context.Context, args []string, in io.Reader, out, diagnostics io.Writer, version, commit, date string) int {
	path, err := config.Path()
	cfg := config.Defaults()
	if err == nil {
		cfg, err = config.Load(path)
	}
	api := service.New(platform.New(), cfg)
	deps := cli.Dependencies{
		API: api, ConfigPath: path, ConfigError: err,
		Version: version, Commit: commit, Date: date,
		TUI: func(ctx context.Context) error {
			input, inputOK := in.(*os.File)
			output, outputOK := out.(*os.File)
			if !inputOK || !outputOK || !term.IsTerminal(input.Fd()) || !term.IsTerminal(output.Fd()) {
				return errors.New("interactive mode requires a terminal. Use 'killport list' or 'killport list --json' for redirected output")
			}
			err := tui.Run(ctx, api, cfg, desktop.New())
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		},
	}
	return cli.Run(ctx, args, in, out, diagnostics, deps)
}
