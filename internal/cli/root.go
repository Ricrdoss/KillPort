// Package cli adapts the application services to Cobra and scriptable exit codes.
package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/service"
)

// Dependencies keeps UI startup separate from running a command. Configuration
// errors affect only the interactive view, list and kill.
type Dependencies struct {
	API                   service.API
	TUI                   func(context.Context) error
	ConfigPath            string
	ConfigError           error
	Version, Commit, Date string
}

// Run accepts arguments without argv[0]. It never exits the calling process.
func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, deps Dependencies) int {
	root := &cobra.Command{
		Use:           "killport",
		Short:         "Inspect and manage local TCP listeners",
		Long:          "Inspect and manage local TCP listeners. Run killport without arguments for the interactive view.",
		Args:          noArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.ConfigError != nil {
				return deps.ConfigError
			}
			return deps.TUI(cmd.Context())
		},
	}
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	root.SetArgs(append([]string{}, args...))
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	})
	root.SetHelpCommand(helpCommand())
	root.AddCommand(listCommand(deps), killCommand(deps), versionCommand(deps), configCommand(deps), completionCommand())
	err := root.ExecuteContext(ctx)
	if err != nil {
		// Preserve the operation's exit code if stderr is also unavailable.
		_, _ = fmt.Fprintln(errOut, "killport:", diagnostic(err))
	}
	return exitCode(err)
}

func helpCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Long:  "Help provides help for any command in the application.",
		RunE: func(cmd *cobra.Command, args []string) error {
			target := cmd.Root()
			for _, name := range args {
				var next *cobra.Command
				for _, sub := range target.Commands() {
					if !sub.Hidden && (sub.Name() == name || sub.HasAlias(name)) {
						next = sub
						break
					}
				}
				if next == nil {
					return fmt.Errorf("%w: unknown help topic %q", domain.ErrInvalid, strings.Join(args, " "))
				}
				target = next
			}
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
}

func noArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.NoArgs(cmd, args); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	}
	return nil
}

func configCommand(deps Dependencies) *cobra.Command {
	config := &cobra.Command{
		Use: "config", Short: "Locate the optional configuration file", Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	config.AddCommand(&cobra.Command{
		Use: "path", Short: "Print the resolved configuration path", Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.ConfigPath == "" {
				if deps.ConfigError != nil {
					return deps.ConfigError
				}
				return fmt.Errorf("cannot resolve configuration path")
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), domain.SafeText(deps.ConfigPath))
			return err
		},
	})
	return config
}
