package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/output"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type killOptions struct {
	pids                  []string
	force, yes, all, json bool
}

func killCommand(deps Dependencies) *cobra.Command {
	var opts killOptions
	cmd := &cobra.Command{
		Use:     "kill PORT | --pid PID",
		Short:   "Stop a verified process by TCP port or PID",
		Long:    "Request a graceful stop, or use --force to terminate immediately. Windows supports force only. Multiple owners require --all. Review the target before using --yes.",
		Example: "  killport kill 3000\n  killport kill --pid 1234 --force",
		RunE: func(cmd *cobra.Command, args []string) error {
			op := output.Operation{Mode: domain.Graceful, Results: []output.Result{}}
			if opts.force {
				op.Mode = domain.Force
			}
			err := opts.run(cmd, args, deps, &op)
			if opts.json {
				if err != nil {
					op.Error = diagnostic(err)
				}
				if writeErr := op.WriteJSON(cmd.OutOrStdout()); writeErr != nil {
					return errors.Join(err, writeErr)
				}
			} else {
				for _, result := range op.Results {
					if result.Success {
						if _, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "Stopped PID %d (%s).\n", result.PID, op.Mode); writeErr != nil {
							return errors.Join(err, writeErr)
						}
					}
				}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&opts.pids, "pid", nil, "select one process by `PID` instead of port")
	f.BoolVar(&opts.all, "all", false, "target every identified process on the specified port")
	f.BoolVar(&opts.force, "force", false, "force termination, risking unsaved data")
	f.BoolVar(&opts.yes, "yes", false, "approve this selection and mode without prompting")
	f.BoolVar(&opts.json, "json", false, "write structured operation results")
	return cmd
}

func (o killOptions) run(cmd *cobra.Command, args []string, deps Dependencies, op *output.Operation) error {
	var err error
	switch {
	case len(args) == 1 && len(o.pids) == 0:
		op.Port, err = domain.ParsePort(args[0])
	case len(o.pids) == 1 && len(args) == 0 && !o.all:
		op.PID, err = domain.ParsePID(o.pids[0])
	default:
		return fmt.Errorf("%w: specify one PORT (optionally --all) or one --pid PID", domain.ErrInvalid)
	}
	if err != nil {
		return err
	}
	if deps.ConfigError != nil {
		return deps.ConfigError
	}
	rows, err := deps.API.Targets(cmd.Context(), op.Port, op.PID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return domain.ErrNotFound
	}
	// Refuse a truncated or inconsistent snapshot before evaluating selection rules.
	seen := make(map[domain.ProcessID]struct{}, len(rows))
	for _, row := range rows {
		if row.Port != op.Port || (op.PID != 0 && row.PID != op.PID) || row.KnownOwners < 0 || row.KnownOwners > len(rows) {
			return fmt.Errorf("%w: could not identify every selected owner", domain.ErrUnsafe)
		}
		if _, dup := seen[row.PID]; dup {
			return fmt.Errorf("%w: could not identify every selected owner", domain.ErrUnsafe)
		}
		seen[row.PID] = struct{}{}
	}
	if len(rows) > 1 && !o.all {
		return fmt.Errorf("%w: found %d owners, select one with --pid or explicitly authorize all with PORT --all", domain.ErrInvalid, len(rows))
	}
	// Refuse a partially identified group before stopping even the first PID.
	for _, row := range rows {
		if err := deps.API.CheckStop(row, op.Mode); err != nil {
			return err
		}
	}
	if err := cmd.Context().Err(); err != nil {
		return err
	}
	if !o.yes {
		if err := confirm(cmd.Context(), cmd.InOrStdin(), cmd.ErrOrStderr(), rows, op.Mode); err != nil {
			return err
		}
	}
	return stopTargets(cmd.Context(), deps.API, rows, op)
}

// Keep the confirmed snapshot. Stop rechecks identity and listener ownership
// for each row, without ever expanding to new owners of the same port.
func stopTargets(ctx context.Context, api service.API, rows []domain.Listener, op *output.Operation) error {
	var failures []error
	for _, row := range rows {
		err := ctx.Err()
		if err == nil {
			err = api.Stop(ctx, row, op.Mode)
		}
		result := output.Result{PID: row.PID, Success: err == nil}
		if err != nil {
			result.Error = diagnostic(err)
			failures = append(failures, fmt.Errorf("PID %d: %w", row.PID, err))
		}
		op.Results = append(op.Results, result)
	}
	if len(failures) == 0 {
		return nil
	}
	if len(failures) < len(rows) {
		return fmt.Errorf("%w: %d of %d stopped (%w)", domain.ErrPartial, len(rows)-len(failures), len(rows), errors.Join(failures...))
	}
	err := errors.Join(failures...)
	if exitCode(err) == 1 {
		return fmt.Errorf("%w: %w", domain.ErrTermination, err)
	}
	return err
}
