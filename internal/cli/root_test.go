package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/output"
	"github.com/Ricrdoss/KillPort/internal/process"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type fakeAPI struct {
	rows        []domain.Listener
	query       service.ListOptions
	err         error
	targetCalls int
	port        domain.Port
	pid         domain.ProcessID
	stopped     []domain.Listener
	mode        domain.TerminationMode
	stopErrors  map[domain.ProcessID]error
}

func owner(id domain.ProcessID) domain.Listener {
	return domain.Listener{Port: 3000, PID: id, Protocol: domain.ProtocolTCP,
		Endpoints: []domain.Endpoint{{Address: "::1", Family: domain.IPv6}},
		Process: domain.ProcessInfo{
			PID: id, Name: "node", Command: "node app.js", Executable: "/usr/bin/node", StartedAt: time.Unix(100, 0), IsAccessible: true,
		}}
}

func directOwner(id domain.ProcessID) domain.Listener {
	row := owner(id)
	row.Port = 0
	row.Protocol = ""
	row.Endpoints = nil
	return row
}

func (f *fakeAPI) List(_ context.Context, opts service.ListOptions) ([]domain.Listener, error) {
	f.query = opts
	return f.rows, f.err
}
func (f *fakeAPI) Targets(_ context.Context, port domain.Port, pid domain.ProcessID) ([]domain.Listener, error) {
	f.targetCalls++
	f.port, f.pid = port, pid
	return f.rows, f.err
}
func (*fakeAPI) CheckStop(row domain.Listener, _ domain.TerminationMode) error {
	return process.ValidateTarget(row)
}

func (f *fakeAPI) Stop(_ context.Context, row domain.Listener, mode domain.TerminationMode) error {
	f.stopped = append(f.stopped, row)
	f.mode = mode
	return f.stopErrors[row.PID]
}

func invoke(deps Dependencies, input string, args ...string) (int, string, string) {
	var out, diag bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(input), &out, &diag, deps)
	return code, out.String(), diag.String()
}

func TestDefaultAndMetadata(t *testing.T) {
	count := 0
	d := Dependencies{TUI: func(context.Context) error { count++; return nil },
		ConfigPath: "test-config.yaml", Version: "dev", Commit: "abcdef", Date: "today"}
	if code, out, diag := invoke(d, ""); code != 0 || count != 1 || out+diag != "" {
		t.Fatal(code, count, out, diag)
	}
	d.ConfigError = errors.New("bad YAML")
	for _, args := range [][]string{nil, {"list"}, {"kill", "3000", "--yes"}} {
		if code, out, diag := invoke(d, "", args...); code != 1 || out != "" || !strings.Contains(diag, "bad YAML") {
			t.Error(args, code, out, diag)
		}
	}
	for cmd, want := range map[string][]string{
		"version":          {"KillPort dev", "abcdef", "today", runtime.Version()},
		"config path":      {"test-config.yaml"},
		"--help":           {"killport", "list", "kill"},
		"help":             {"killport", "list", "kill"},
		"help list":        {"--port", "--pid", "--process", "--sort"},
		"help config path": {"configuration path"},
		"help help":        {"Help provides help"},
		"kill --help":      {"--all", "--force", "--yes"},
		"completion bash":  {"killport"}, "completion zsh": {"killport"}, "completion fish": {"killport"}, "completion powershell": {"killport"},
	} {
		code, out, diag := invoke(d, "", strings.Fields(cmd)...)
		for _, s := range want {
			if code != 0 || diag != "" || !strings.Contains(out, s) {
				t.Error(cmd, code, s, diag)
			}
		}
	}
	if count != 1 {
		t.Error("unexpected TUI launch")
	}
}

func TestInvalidArgs(t *testing.T) {
	for _, cmd := range []string{
		"invalid", "config bad", "version x", "completion unknown", "list extra", "list --bad", "list --pid", "list --pid=",
		"list --pid 0", "list --port 0", "list --port 65536", "list --sort random", "list --sort=",
		"list --pid 10 --pid 11", "list --pid 10 --pid 10",
		"list --port 3000 --port 3001", "list --port 3000 --port 3000",
		"list --process node --process go", "list --process node --process node",
		"list --sort port --sort pid", "list --sort port --sort port",
		"help bogus", "help list bogus", "help config bad", "help --bogus", "help -- --bogus",
		"kill", "kill 1 2", "kill 65536", "kill -1", "kill --pid 0", "kill --pid 2147483648", "kill --pid 10 --pid 11",
		"kill 80 --pid 10", "kill --pid 9000042 --all", "kill --all", "kill 80 --yes --bogus",
	} {
		code, out, diag := invoke(Dependencies{}, "yes\n", strings.Fields(cmd)...)
		if code != 2 || out != "" || !strings.HasPrefix(diag, "killport: ") {
			t.Errorf("%s => %d %q %q", cmd, code, out, diag)
		}
	}
	if code, out, diag := invoke(Dependencies{}, "", "help", ""); code != 2 || out != "" || !strings.HasPrefix(diag, "killport: ") {
		t.Errorf("help empty => %d %q %q", code, out, diag)
	}
}

func TestList(t *testing.T) {
	f := &fakeAPI{rows: []domain.Listener{owner(9000042)}}
	d := Dependencies{API: f}
	code, out, diag := invoke(d, "", "list")
	if code != 0 || !strings.Contains(out, "[::1]:3000") || !strings.Contains(out, "node") || diag != "" {
		t.Fatal(code, out, diag)
	}
	code, out, diag = invoke(d, "", "list", "--port", "3000", "--pid", "9000042", "--process", "node,app", "--no-enrich", "--sort", "memory", "--json")
	want := service.ListOptions{Port: 3000, PID: 9000042, Process: "node,app", NoEnrich: true, Sort: "memory"}
	var rows []domain.Listener
	if code != 0 || diag != "" || want != f.query || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0].PID != 9000042 {
		t.Fatal(code, out, diag, f.query)
	}
	f.err = domain.ErrPartial
	code, out, diag = invoke(d, "", "list", "--json")
	if code != 6 || diag == "" || !json.Valid([]byte(out)) || !strings.Contains(out, "3000") {
		t.Fatal(code, out, diag)
	}
	f.rows = nil
	f.err = nil
	code, out, diag = invoke(d, "", "list", "--json")
	if code != 0 || diag != "" || out != "[]\n" {
		t.Fatal(code, out, diag)
	}
	f.err = errors.New("fail\x1b[2J\nthen")
	code, out, diag = invoke(d, "", "list", "--json")
	if code != 1 || out != "" || strings.Contains(diag, "\x1b") || strings.Count(diag, "\n") != 1 {
		t.Fatal(code, out, diag)
	}
}

func TestForcePrompt(t *testing.T) {
	for _, reply := range []string{"", "n\n", "\n", "yes please\n", "yes", "y\n", " YES\r\n"} {
		row := owner(9000042)
		row.Process.Executable += "\x1b[31m\nspoof"
		row.Process.Command += "\x1b[2J\nx"
		f := &fakeAPI{rows: []domain.Listener{row}}
		code, out, diag := invoke(Dependencies{API: f}, reply, "kill", "3000", "--force", "--json")
		var op output.Operation
		if json.Unmarshal([]byte(out), &op) != nil || op.Mode != domain.Force || op.Port != 3000 || op.Results == nil || strings.Contains(diag, "\x1b") {
			t.Fatal(code, out, diag)
		}
		for _, part := range []string{"PID 9000042", "node", "3000", "Executable: /usr/bin/node", "Command: node app.js", "data loss", "[y/N]"} {
			if !strings.Contains(diag, part) {
				t.Error(part, diag)
			}
		}
		if strings.Contains(diag, "\nspoof") {
			t.Errorf("unsanitized newline in executable: %q", diag)
		}
		if reply == "y\n" || reply == " YES\r\n" {
			if code != 0 || f.mode != domain.Force || !reflect.DeepEqual(f.stopped, f.rows) || len(op.Results) != 1 || !op.Results[0].Success {
				t.Fatal(code, out, diag)
			}
		} else if code != 1 || len(f.stopped) != 0 || op.Error == "" {
			t.Fatal(code, out, diag)
		}
	}
}

func TestRedirectedInput(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := io.WriteString(writer, "yes\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	f := &fakeAPI{rows: []domain.Listener{owner(9000042)}}
	var diag bytes.Buffer
	code := Run(t.Context(), []string{"kill", "3000"}, reader, io.Discard, &diag, Dependencies{API: f})
	if code != 1 || len(f.stopped) != 0 || !strings.Contains(diag.String(), "--yes") {
		t.Fatal(code, diag.String())
	}
}

func TestKillByPID(t *testing.T) {
	f := &fakeAPI{rows: []domain.Listener{directOwner(9000042)}}
	code, out, diag := invoke(Dependencies{API: f}, "", "kill", "--pid", "9000042", "--yes")
	if code != 0 || f.pid != 9000042 || f.port != 0 || f.mode != domain.Graceful || len(f.stopped) != 1 || diag != "" || !strings.Contains(out, "PID 9000042") {
		t.Fatal(code, out, diag, f)
	}
}

func TestKillMultiple(t *testing.T) {
	f := &fakeAPI{rows: []domain.Listener{owner(9000042), owner(9000043)}}
	d := Dependencies{API: f}
	code, out, diag := invoke(d, "", "kill", "3000", "--yes")
	if code != 2 || len(f.stopped) > 0 || !strings.Contains(diag, "2 owners") || !strings.Contains(diag, "--all") {
		t.Fatal(code, out, diag)
	}
	code, out, diag = invoke(d, "n\n", "kill", "3000", "--all")
	if code != 1 || len(f.stopped) > 0 || !strings.Contains(diag, "PID 9000043") {
		t.Fatal(code, out, diag)
	}
	f.stopErrors = map[domain.ProcessID]error{9000043: domain.ErrChanged}
	code, out, diag = invoke(d, "", "kill", "3000", "--all", "--yes", "--json")
	var op output.Operation
	if code != 6 || !reflect.DeepEqual(f.stopped, f.rows) || f.targetCalls != 3 || f.port != 3000 || f.pid != 0 ||
		json.Unmarshal([]byte(out), &op) != nil || len(op.Results) != 2 || !op.Results[0].Success || op.Results[1].Error == "" ||
		strings.Contains(diag, "[y/N]") || !strings.Contains(diag, "PID 9000043") {
		t.Fatal(code, out, diag)
	}
}

func TestKillPreflightAndExitCodes(t *testing.T) {
	row := owner(9000042)
	changed := owner(9000043)
	changed.Port++
	inaccessible := owner(9000043)
	inaccessible.Process.IsAccessible = false
	unknown := owner(9000043)
	unknown.Process.StartedAt = time.Time{}
	protected := owner(9000043)
	protected.Process.System = true
	for _, tt := range []struct {
		rows []domain.Listener
		err  error
		want int
	}{
		{nil, nil, 3}, {[]domain.Listener{row}, domain.ErrPartial, 6}, {nil, domain.ErrPermission, 4},
		{[]domain.Listener{row, owner(0)}, nil, 7}, {[]domain.Listener{row, changed}, nil, 7}, {[]domain.Listener{row, inaccessible}, nil, 4},
		{[]domain.Listener{row, unknown}, nil, 7}, {[]domain.Listener{row, protected}, nil, 7},
		{[]domain.Listener{row, owner(domain.ProcessID(os.Getpid()))}, nil, 7},
	} {
		f := &fakeAPI{rows: tt.rows, err: tt.err}
		code, out, diag := invoke(Dependencies{API: f}, "", "kill", "3000", "--yes", "--all", "--json")
		if code != tt.want || diag == "" || !json.Valid([]byte(out)) || len(f.stopped) != 0 {
			t.Fatal(code, out, diag)
		}
	}
	for err, want := range map[error]int{domain.ErrPermission: 4, domain.ErrUnsupported: 5, domain.ErrNotFound: 3, domain.ErrChanged: 7, domain.ErrUnsafe: 7, errors.New("signal failed"): 7} {
		f := &fakeAPI{rows: []domain.Listener{row}, stopErrors: map[domain.ProcessID]error{9000042: err}}
		code, out, diag := invoke(Dependencies{API: f}, "", "kill", "3000", "--yes")
		if code != want || out != "" || !strings.Contains(diag, err.Error()) {
			t.Fatal(code, out, diag)
		}
	}
}

func TestKillInconsistentSnapshot(t *testing.T) {
	oneMissing := owner(9000042)
	oneMissing.KnownOwners = 2
	twoOfThreeA := owner(9000042)
	twoOfThreeA.KnownOwners = 3
	twoOfThreeB := owner(9000043)
	twoOfThreeB.KnownOwners = 3
	negativeOwners := owner(9000042)
	negativeOwners.KnownOwners = -1
	directInconsistent := directOwner(9000042)
	directInconsistent.KnownOwners = 2

	for _, tt := range []struct {
		name string
		rows []domain.Listener
		args []string
	}{
		{"single row claims 2 owners without all", []domain.Listener{oneMissing}, []string{"kill", "3000", "--yes", "--json"}},
		{"single row claims 2 owners with all", []domain.Listener{oneMissing}, []string{"kill", "3000", "--all", "--yes", "--json"}},
		{"two rows claim 3 owners without all", []domain.Listener{twoOfThreeA, twoOfThreeB}, []string{"kill", "3000", "--yes", "--json"}},
		{"two rows claim 3 owners with all", []domain.Listener{twoOfThreeA, twoOfThreeB}, []string{"kill", "3000", "--all", "--yes", "--json"}},
		{"negative known owners", []domain.Listener{negativeOwners}, []string{"kill", "3000", "--all", "--yes", "--json"}},
		{"duplicate pids with all", []domain.Listener{owner(9000042), owner(9000042)}, []string{"kill", "3000", "--all", "--yes", "--json"}},
		{"direct pid claims 2 owners", []domain.Listener{directInconsistent}, []string{"kill", "--pid", "9000042", "--yes", "--json"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAPI{rows: tt.rows}
			code, out, diag := invoke(Dependencies{API: f}, "", tt.args...)
			if code != 7 || diag == "" || !json.Valid([]byte(out)) || len(f.stopped) != 0 {
				t.Fatalf("got code=%d out=%q diag=%q stopped=%d", code, out, diag, len(f.stopped))
			}
		})
	}

	consistent := owner(9000042)
	consistent.KnownOwners = 1
	f := &fakeAPI{rows: []domain.Listener{consistent}}
	if code, _, diag := invoke(Dependencies{API: f}, "", "kill", "3000", "--all", "--yes"); code != 0 || diag != "" || len(f.stopped) != 1 {
		t.Fatalf("consistent snapshot rejected: code=%d diag=%q stopped=%d", code, diag, len(f.stopped))
	}
}

func TestKillPreservesTargetErrorOnOutputFailure(t *testing.T) {
	r, w := io.Pipe()
	_ = r.Close()
	defer func() { _ = w.Close() }()
	f := &fakeAPI{err: domain.ErrNotFound}
	var diag bytes.Buffer
	got := Run(t.Context(), []string{"kill", "3000", "--json"}, strings.NewReader(""), w, &diag, Dependencies{API: f})
	if got != 3 || !strings.Contains(diag.String(), domain.ErrNotFound.Error()) || !strings.Contains(diag.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("exit %d, diagnostic %q", got, diag.String())
	}
}

type forceOnly struct{ *fakeAPI }

func (f forceOnly) CheckStop(row domain.Listener, mode domain.TerminationMode) error {
	if mode == domain.Graceful {
		return domain.ErrUnsupported
	}
	return f.fakeAPI.CheckStop(row, mode)
}

func TestUnsupportedModeDoesNotPrompt(t *testing.T) {
	f := forceOnly{&fakeAPI{rows: []domain.Listener{owner(9000042)}}}
	code, _, diag := invoke(Dependencies{API: f}, "yes\n", "kill", "3000")
	if code != 5 || strings.Contains(diag, "Proceed?") || len(f.stopped) != 0 {
		t.Fatalf("exit %d, diagnostic %q, stops %d", code, diag, len(f.stopped))
	}
}
