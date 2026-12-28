package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func versionCommand(deps Dependencies) *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "Show version and build metadata", Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "KillPort %s\nCommit  %s\nBuilt   %s\nGo      %s\n",
				domain.SafeText(deps.Version), domain.SafeText(deps.Commit), domain.SafeText(deps.Date), runtime.Version())
			return err
		},
	}
}
