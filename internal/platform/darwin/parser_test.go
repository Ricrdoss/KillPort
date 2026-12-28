package darwin

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestParseFieldsFixture(t *testing.T) {
	data, err := os.ReadFile("../../../tests/fixtures/darwin/lsof.txt")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseFields(bytes.ReplaceAll(data, []byte("\\0"), []byte{0}))
	if err != nil {
		t.Fatalf("unexpected error for valid fixture: %v", err)
	}
	want := []struct {
		pid      domain.ProcessID
		name     string
		hostPort string
		family   domain.AddressFamily
	}{
		{473, "node", "127.0.0.1:3000", domain.IPv4},
		{473, "node", "[::1]:3000", domain.IPv6},
		{201, "Web Server", "[::]:5173", domain.IPv6},
		{201, "Web Server", "0.0.0.0:8080", domain.IPv4},
		{812, "postgres", "[::ffff:127.0.0.1]:5432", domain.IPv6},
		{812, "postgres", "[fe80::1%en0]:5432", domain.IPv6},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows (%v), want %d", len(rows), rows, len(want))
	}
	for i, r := range rows {
		w := want[i]
		if r.PID != w.pid || r.Name != w.name || r.Protocol != domain.ProtocolTCP ||
			r.Endpoint.Family != w.family || r.Endpoint.HostPort(r.Port) != w.hostPort {
			t.Errorf("row %d: got %+v, want %+v", i, r, w)
		}
	}
}

func TestParseFieldsEmpty(t *testing.T) {
	rows, err := parseFields(nil)
	if err != nil || len(rows) != 0 {
		t.Fatalf("got (%v, %v), want (nil, nil)", rows, err)
	}
}

func TestNamesSafeAndCannotInjectPID(t *testing.T) {
	input := "p501\x00cfoo\np999\x00\nf1\x00tIPv6\x00n[fe80::1%en0]:8080\x00\n" +
		"p502\x00cGoogle Chrome (Dev)\x00\nf2\x00tIPv4\x00n127.0.0.1:9222\x00\n" +
		"p503\x00cbad\x1b[31m\u202ename\x00\nf3\x00tIPv4\x00n*:3001\x00\n"
	rows, err := parseFields([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows: %+v", len(rows), rows)
	}
	if rows[0].PID != 501 || rows[0].Name != "foo\ufffdp999" || rows[0].Endpoint.Address != "fe80::1%en0" {
		t.Errorf("row 0: %+v", rows[0])
	}
	if rows[1].PID != 502 || rows[1].Name != "Google Chrome (Dev)" || rows[1].Endpoint.HostPort(rows[1].Port) != "127.0.0.1:9222" {
		t.Errorf("row 1: %+v", rows[1])
	}
	if rows[2].PID != 503 || rows[2].Name != "bad\ufffd[31m\ufffdname" || rows[2].Endpoint.HostPort(rows[2].Port) != "0.0.0.0:3001" {
		t.Errorf("row 2: %+v", rows[2])
	}
}

func TestParseFieldsMalformedAndTruncatedReturnErrPartial(t *testing.T) {
	validRow := "p473\x00cnode\x00\nf18\x00tIPv4\x00n127.0.0.1:3000\x00\n"
	cases := []struct {
		name     string
		input    string
		wantRows []string
	}{
		{
			name: "invalid host port zero port overflow missing type invalid pid",
			input: validRow +
				"p999\x00cbroken\x00\n" +
				"f10\x00tIPv6\x00ninvalid:554\x00\n" +
				"f11\x00tIPv4\x00n*:0\x00\n" +
				"f12\x00tIPv4\x00n*:808080\x00\n" +
				"f13\x00n*:999\x00\n" +
				"pabc\x00cnopid\x00\n" +
				"f14\x00tIPv4\x00n*:3000\x00\n" +
				"p201\x00cWeb Server\x00\nf22\x00tIPv6\x00n*:5173\x00\n",
			wantRows: []string{"127.0.0.1:3000", "[::]:5173"},
		},
		{
			name:     "truncated mid-field without NUL",
			input:    validRow + "f19\x00tIPv6\x00n[::1]:30",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "truncated after process header with no file records",
			input:    validRow + "p500\x00cpython\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "truncated file record missing address",
			input:    validRow + "f19\x00tIPv4\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "family mismatch IPv4 type with IPv6 addr and IPv6 type with IPv4 addr",
			input:    validRow + "f19\x00tIPv4\x00n[::1]:3001\x00\nf20\x00tIPv6\x00n127.0.0.1:3002\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "non-LISTEN connection address and non-TCP type",
			input:    validRow + "f19\x00tIPv4\x00n127.0.0.1:3000->10.0.0.2:50000\x00\nf20\x00tUNIX\x00n/tmp/sock\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "duplicate address field in one file record",
			input:    validRow + "f19\x00tIPv4\x00n127.0.0.1:3001\x00n127.0.0.1:3002\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "missing pid before command name does not misattribute next socket",
			input:    validRow + "cother\x00\nf19\x00tIPv4\x00n127.0.0.1:4000\x00\np201\x00cok\x00\nf20\x00tIPv4\x00n127.0.0.1:5000\x00\n",
			wantRows: []string{"127.0.0.1:3000", "127.0.0.1:5000"},
		},
		{
			name:     "orphan file record before any pid",
			input:    "f10\x00tIPv4\x00n127.0.0.1:9000\x00\n" + validRow,
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "empty fd value and unknown field tag",
			input:    validRow + "f\x00tIPv4\x00n127.0.0.1:3001\x00\nf19\x00tIPv4\x00xbad\x00n127.0.0.1:3002\x00\n",
			wantRows: []string{"127.0.0.1:3000"},
		},
		{
			name:     "completely unrecognized non-NUL output",
			input:    "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n",
			wantRows: nil,
		},
		{
			name:     "lone newline with no fields",
			input:    "\n",
			wantRows: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := parseFields([]byte(tc.input))
			if !errors.Is(err, domain.ErrPartial) {
				t.Fatalf("expected domain.ErrPartial, got err=%v rows=%+v", err, rows)
			}
			if len(rows) != len(tc.wantRows) {
				t.Fatalf("got %d rows (%+v), want %d (%v)", len(rows), rows, len(tc.wantRows), tc.wantRows)
			}
			for i, wantHP := range tc.wantRows {
				if got := rows[i].Endpoint.HostPort(rows[i].Port); got != wantHP {
					t.Errorf("row %d: got %s, want %s", i, got, wantHP)
				}
			}
		})
	}
}

func TestListListenersAdapter(t *testing.T) {
	t.Run("missing lsof returns ErrUnsupported", func(t *testing.T) {
		_, err := listListeners(t.Context(), func(context.Context) ([]byte, error) {
			return nil, &os.PathError{Op: "fork/exec", Path: lsofPath, Err: os.ErrNotExist}
		})
		if !errors.Is(err, domain.ErrUnsupported) {
			t.Fatalf("got %v, want ErrUnsupported", err)
		}
	})

	t.Run("permission error returns ErrPermission", func(t *testing.T) {
		_, err := listListeners(t.Context(), func(context.Context) ([]byte, error) {
			return nil, &os.PathError{Op: "fork/exec", Path: lsofPath, Err: os.ErrPermission}
		})
		if !errors.Is(err, domain.ErrPermission) {
			t.Fatalf("got %v, want ErrPermission", err)
		}
	})

	t.Run("canceled context returns context error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		called := false
		_, err := listListeners(ctx, func(context.Context) ([]byte, error) {
			called = true
			return nil, nil
		})
		if !errors.Is(err, context.Canceled) || called {
			t.Fatalf("got err=%v called=%v", err, called)
		}
	})

	t.Run("exit 1 with empty stdout and stderr means no matches", func(t *testing.T) {
		rows, err := listListeners(t.Context(), helperRunner(t, "exit1_empty"))
		if err != nil || len(rows) != 0 {
			t.Fatalf("got (%v, %v), want (nil, nil)", rows, err)
		}
	})

	t.Run("mount warning with no matching listeners is partial", func(t *testing.T) {
		rows, err := listListeners(t.Context(), helperRunner(t, "exit1_warning"))
		if !errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("got (%v, %v), want partial scan", rows, err)
		}
	})

	t.Run("exit 1 with stderr and no stdout is an error", func(t *testing.T) {
		rows, err := listListeners(t.Context(), helperRunner(t, "exit1_stderr"))
		if err == nil || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("got (%v, %v), want hard error", rows, err)
		}
	})

	t.Run("exit 1 with usable stdout returns rows and ErrPartial", func(t *testing.T) {
		rows, err := listListeners(t.Context(), helperRunner(t, "exit1_partial"))
		if !errors.Is(err, domain.ErrPartial) || len(rows) != 1 || rows[0].Port != 3000 {
			t.Fatalf("got (%+v, %v), want 1 row + ErrPartial", rows, err)
		}
	})

	t.Run("exit 0 with corrupt record returns usable rows and ErrPartial", func(t *testing.T) {
		rows, err := listListeners(t.Context(), func(context.Context) ([]byte, error) {
			return []byte("p473\x00cnode\x00\nf18\x00tIPv4\x00n127.0.0.1:3000\x00\nf19\x00tIPv6\x00n[::1]:30"), nil
		})
		if !errors.Is(err, domain.ErrPartial) || len(rows) != 1 || rows[0].Port != 3000 {
			t.Fatalf("got (%+v, %v), want 1 row + ErrPartial", rows, err)
		}
	})
}

func helperRunner(t *testing.T, mode string) func(context.Context) ([]byte, error) {
	t.Helper()
	return func(ctx context.Context) ([]byte, error) {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLsofHelperProcess$")
		cmd.Env = append(os.Environ(), "KILLPORT_LSOF_HELPER="+mode)
		return cmd.Output()
	}
}

func TestLsofHelperProcess(t *testing.T) {
	switch os.Getenv("KILLPORT_LSOF_HELPER") {
	case "":
		return
	case "exit1_empty":
		os.Exit(1)
	case "exit1_stderr":
		_, _ = os.Stderr.WriteString("lsof: unexpected failure\n")
		os.Exit(1)
	case "exit1_warning":
		_, _ = os.Stderr.WriteString("lsof: WARNING: cannot stat\n")
		os.Exit(1)
	case "exit1_partial":
		_, _ = os.Stdout.Write([]byte("p473\x00cnode\x00\nf18\x00tIPv4\x00n127.0.0.1:3000\x00\n"))
		_, _ = os.Stderr.WriteString("lsof: WARNING: incomplete\n")
		os.Exit(1)
	default:
		os.Exit(2)
	}
}
