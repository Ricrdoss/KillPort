package qa_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/Ricrdoss/KillPort/internal/cli"
	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/output"
	"github.com/Ricrdoss/KillPort/internal/service"
)

func TestMissingExecutableAbortsEntireSelection(t *testing.T) {
	const pid = 2147483645
	a := newFakeAdapter()
	start := time.Unix(100, 0)
	a.setListener(pid, 3000, "127.0.0.1", "server", sampleProcess(pid, "server", start))
	second := sampleProcess(pid+1, "worker", start)
	second.Executable = ""
	a.setListener(pid+1, 3000, "::1", second.Name, second)
	code, out, diag := runCLI(t.Context(), config.Defaults(), a, strings.NewReader(""),
		"kill", "3000", "--all", "--force", "--yes", "--json")
	var op output.Operation
	if code != 7 || diag == "" || json.Unmarshal([]byte(out), &op) != nil ||
		op.Error == "" || op.Results == nil || len(op.Results) != 0 || len(a.termCalls()) != 0 {
		t.Fatalf("expected refusal before any attempt, got exit %d, output %s, stops %v", code, out, a.termCalls())
	}
}

func TestStopRequiresCompletedPrompt(t *testing.T) {
	const pid = 2147483645
	for _, scenario := range []string{"canceled before reply", "read failed", "write failed", "oversized reply"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a := newFakeAdapter()
			a.setListener(pid, 3000, "127.0.0.1", "server", sampleProcess(pid, "server", time.Unix(100, 0)))
			var input io.Reader = strings.NewReader("yes\n")
			diag := io.Discard
			switch scenario {
			case "canceled before reply":
				input = &hookReader{beforeRead: cancel, r: strings.NewReader("yes\n")}
			case "read failed":
				input = io.MultiReader(strings.NewReader("yes"), iotest.ErrReader(io.ErrUnexpectedEOF))
			case "write failed":
				r, w := io.Pipe()
				_ = r.Close()
				defer func() { _ = w.Close() }()
				diag = w
			case "oversized reply":
				input = strings.NewReader("yes" + strings.Repeat(" ", 4096) + "\n")
			}
			var out bytes.Buffer
			deps := cli.Dependencies{API: service.New(a, config.Defaults())}
			code := cli.Run(ctx, []string{"kill", "3000", "--force", "--json"}, input, &out, diag, deps)
			var op output.Operation
			if code == 0 || json.Unmarshal(out.Bytes(), &op) != nil || op.Error == "" || len(a.termCalls()) != 0 {
				t.Fatalf("expected refusal, got exit %d, output %s, stops %v", code, out.String(), a.termCalls())
			}
		})
	}
}

func TestCancelWhileAwaitingConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const pid = 2147483645
		a := newFakeAdapter()
		a.setListener(pid, 3000, "127.0.0.1", "server", sampleProcess(pid, "server", time.Unix(100, 0)))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		reader, writer := io.Pipe()
		defer func() { _ = writer.Close() }()
		done := make(chan int, 1)
		go func() {
			code, _, _ := runCLI(ctx, config.Defaults(), a, reader, "kill", "3000", "--force")
			done <- code
		}()
		// Wait for the confirmation read without relying on wall-clock timing.
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("command returned before confirmation or cancellation")
		default:
		}
		cancel()
		synctest.Wait()
		select {
		case code := <-done:
			if code == 0 || len(a.termCalls()) != 0 {
				t.Fatalf("canceled confirmation returned %d, stops=%v", code, a.termCalls())
			}
		default:
			t.Error("canceled command still waiting for a reply")
		}
	})
}

// A scan, a manual refresh and a target lookup share an adapter. Display
// filtering must never mutate the target snapshot or another caller's rows.
func TestConcurrentDisplayAndTargetSnapshots(t *testing.T) {
	const pid = 2147483645
	a := newFakeAdapter()
	p := sampleProcess(pid, "server", time.Unix(100, 0))
	p.CWD = t.TempDir()
	for _, host := range []string{"127.0.0.1", "::1"} {
		a.setListener(pid, 3000, host, "server", p)
	}
	cfg := config.Defaults()
	cfg.ShowIPv6, cfg.MemoryDisplay = false, false
	api := service.New(a, cfg)
	for i := range 12 {
		t.Run("snapshot", func(t *testing.T) {
			t.Parallel()
			if i%3 == 0 {
				rows, err := api.Targets(t.Context(), 3000, 0)
				if err != nil || len(rows) != 1 || len(rows[0].Endpoints) != 2 || rows[0].Process.PID != pid {
					t.Fatalf("display filters changed target resolution: %v", err)
				}
				return
			}
			opts := service.ListOptions{Process: "SeRv", Refresh: i%3 == 1}
			rows, err := api.List(t.Context(), opts)
			if err != nil || len(rows) != 1 || len(rows[0].Endpoints) != 1 ||
				rows[0].Endpoints[0].Family != domain.IPv4 || rows[0].Process.MemoryBytes != 0 {
				t.Fatalf("display settings lost during parallel lookup: %v", err)
			}
		})
	}
}

func TestProcessArgumentsStayInExplicitJSONListing(t *testing.T) {
	const pid = 2147483645
	a := newFakeAdapter()
	p := sampleProcess(pid, "server", time.Unix(100, 0))
	p.Args = []string{"server", "", "two words", "private-value", "a\nb", "\x1b[2J"}
	p.Command = "server --token private-value"
	a.setListener(pid, 3000, "127.0.0.1", "server", p)
	cfg := config.Defaults()
	cfg.GitDetection = false
	code, out, diag := runCLI(t.Context(), cfg, a, strings.NewReader(""), "list", "--json")
	var rows []domain.Listener
	if code != 0 || diag != "" || strings.Contains(out, "\x1b") || json.Unmarshal([]byte(out), &rows) != nil ||
		len(rows) != 1 || !slices.Equal(rows[0].Process.Args, p.Args) || rows[0].Process.Command != p.Command {
		t.Fatalf("argument round trip failed, exit %d", code)
	}
	for _, args := range [][]string{
		{"list"},
		{"list", "--no-enrich", "--process", "SeRv", "--json"},
		{"kill", "3000", "--yes", "--json"},
	} {
		code, out, diag = runCLI(t.Context(), cfg, a, strings.NewReader(""), args...)
		if code != 0 || out == "" || diag != "" || strings.Contains(out, "private-value") {
			t.Errorf("%v returned exit %d or exposed private arguments", args, code)
		}
	}
}

func TestUnreadableCoOwnerReportsGroupSize(t *testing.T) {
	a := newFakeAdapter()
	for _, pid := range []domain.ProcessID{200, 201} {
		a.setListener(pid, 3000, "127.0.0.1", "server", sampleProcess(pid, "server", time.Unix(100, 0)))
	}
	a.procErrs[201] = domain.ErrPermission
	code, _, diag := runCLI(t.Context(), config.Defaults(), a, strings.NewReader(""), "kill", "3000", "--yes")
	if code != 4 || !strings.Contains(diag, "2 owners") || !strings.Contains(diag, "PID 201") || len(a.termCalls()) != 0 {
		t.Fatalf("shared port refusal, exit %d, diagnostic %q, stops %v", code, diag, a.termCalls())
	}
}
