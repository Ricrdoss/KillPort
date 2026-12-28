package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/output"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type uniqueStringFlag struct {
	value string
	count int
}

func (f *uniqueStringFlag) String() string { return f.value }

func (f *uniqueStringFlag) Type() string { return "string" }

func (f *uniqueStringFlag) Set(v string) error {
	f.value = v
	f.count++
	return nil
}

func (f *uniqueStringFlag) single(name string) (string, bool, error) {
	if f.count > 1 {
		return "", false, fmt.Errorf("%w: --%s may only be specified once", domain.ErrInvalid, name)
	}
	return f.value, f.count == 1, nil
}

func listCommand(deps Dependencies) *cobra.Command {
	var opts service.ListOptions
	var json bool
	var port, pid, processName, sortKey uniqueStringFlag
	cmd := &cobra.Command{
		Use: "list", Short: "List listening TCP ports and their owners", Args: noArgs,
		Example: "  killport list --process node --sort memory\n  killport list --port 3000 --json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if v, ok, err := port.single("port"); err != nil {
				return err
			} else if ok {
				opts.Port, err = domain.ParsePort(v)
				if err != nil {
					return err
				}
			}
			if v, ok, err := pid.single("pid"); err != nil {
				return err
			} else if ok {
				opts.PID, err = domain.ParsePID(v)
				if err != nil {
					return err
				}
			}
			if v, ok, err := processName.single("process"); err != nil {
				return err
			} else if ok {
				opts.Process = v
			}
			if v, ok, err := sortKey.single("sort"); err != nil {
				return err
			} else if ok {
				if !domain.ValidSort(v) {
					return fmt.Errorf("%w: unknown sort key %q", domain.ErrInvalid, v)
				}
				opts.Sort = v
			}
			if deps.ConfigError != nil {
				return deps.ConfigError
			}
			rows, listErr := deps.API.List(cmd.Context(), opts)
			if listErr != nil && !errors.Is(listErr, domain.ErrPartial) {
				return listErr
			}
			write := output.Table
			if json {
				write = output.ListJSON
			}
			if err := write(cmd.OutOrStdout(), rows); err != nil {
				return err
			}
			return listErr
		},
	}
	f := cmd.Flags()
	f.Var(&port, "port", "match an exact TCP port")
	f.Var(&pid, "pid", "match an exact process ID")
	f.Var(&processName, "process", "match process names by case-insensitive substring")
	f.Var(&sortKey, "sort", "sort by port, pid, process, memory, uptime or project")
	f.BoolVar(&opts.NoEnrich, "no-enrich", false, "skip optional process metadata")
	f.BoolVar(&json, "json", false, "write a JSON array, including available command lines")
	return cmd
}
