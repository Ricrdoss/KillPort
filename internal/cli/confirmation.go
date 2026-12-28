package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// A redirected file is never approval. Require --yes in unattended use,
// including when the prompt itself would be redirected to a log.
func confirm(ctx context.Context, in io.Reader, diagnostics io.Writer, rows []domain.Listener, mode domain.TerminationMode) error {
	if redirected(in) || redirected(diagnostics) {
		return errors.New("confirmation needs an interactive terminal; use --yes to approve the selected operation")
	}
	var prompt strings.Builder
	action := "Gracefully stop"
	if mode == domain.Force {
		action = "Force kill"
		prompt.WriteString("Forced termination may cause data loss.\n")
	}
	noun := "process"
	if len(rows) != 1 {
		noun = "processes"
	}
	fmt.Fprintf(&prompt, "%s %d %s?\n", action, len(rows), noun)
	for _, row := range rows {
		fmt.Fprintf(&prompt, "  PID %d  %s", row.PID, domain.SafeText(row.Process.Name))
		if row.Port != 0 {
			fmt.Fprintf(&prompt, "  TCP port %d", row.Port)
		}
		executable := row.Process.Executable
		if executable == "" {
			executable = "<unknown>"
		}
		command := row.Process.Command
		if command == "" {
			command = "<unknown>"
		}
		fmt.Fprintf(&prompt, "\n    Executable: %s\n    Command: %s\n", domain.SafeText(executable), domain.SafeText(command))
	}
	prompt.WriteString("Proceed? [y/N] ")
	if _, err := io.WriteString(diagnostics, prompt.String()); err != nil {
		return fmt.Errorf("write confirmation: %w", err)
	}
	// Close a cancellable input stream to unblock a pending read without
	// leaving a goroutine waiting to consume a later reply.
	if r, ok := in.(io.ReadCloser); ok && ctx.Done() != nil {
		stop := context.AfterFunc(ctx, func() { _ = r.Close() })
		defer stop()
	}
	line, err := bufio.NewReaderSize(in, 64).ReadSlice('\n')
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		switch strings.ToLower(strings.TrimSpace(string(line))) {
		case "y", "yes":
			return nil
		}
	}
	return errors.New("cancelled without confirmation")
}

func redirected(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && !term.IsTerminal(f.Fd())
}
