package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func completionCommand() *cobra.Command {
	return &cobra.Command{
		Use: "completion [bash|zsh|fish|powershell]", Short: "Generate a shell completion script",
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				root, out := cmd.Root(), cmd.OutOrStdout()
				switch args[0] {
				case "bash":
					return root.GenBashCompletionV2(out, true)
				case "zsh":
					return root.GenZshCompletion(out)
				case "fish":
					return root.GenFishCompletion(out, true)
				case "powershell":
					return root.GenPowerShellCompletionWithDesc(out)
				}
			}
			return fmt.Errorf("%w: choose bash, zsh, fish or powershell", domain.ErrInvalid)
		},
	}
}
