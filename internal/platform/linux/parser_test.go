package linux

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

const (
	tcpHeader   = "sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	tcp6Header  = "sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	validV4Row  = "   0: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000 0 30001 1 0000000000000000 100 0 0 10 0\n"
	validV6Row  = "   0: 00000000000000000000000001000000:13F5 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 100041 1 0000000000000000 100 0 0 10 0\n"
	fixtureRoot = "../../../tests/fixtures/linux/"
)

func TestProcfs(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		v6      bool
		want    []string
		inodes  []uint64
		partial bool
	}{
		{"tcp", false, []string{"127.0.0.1:3000", "0.0.0.0:8080"}, []uint64{30001, 30102}, false},
		{"tcp6", true, []string{"[::1]:5109", "[::]:65535", "[::ffff:127.0.0.1]:80"}, []uint64{100041, 100042, 100043}, false},
		{"tcp_malformed", false, []string{"127.0.0.1:3000", "0.0.0.0:8080"}, []uint64{30001, 30102}, true},
		{"tcp6_malformed", true, []string{"[::1]:5109", "[::]:65535", "[::ffff:127.0.0.1]:80"}, []uint64{100041, 100042, 100043}, true},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			f, err := os.Open(fixtureRoot + tc.fixture)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			rows, err := parseTable(t.Context(), f, tc.v6, binary.LittleEndian)
			if tc.partial {
				if !errors.Is(err, domain.ErrPartial) {
					t.Fatalf("expected ErrPartial, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(rows) != len(tc.want) {
				t.Fatalf("got %d rows %v, want %d", len(rows), rows, len(tc.want))
			}
			for i, s := range rows {
				r := s.listener
				if r.Endpoint.HostPort(r.Port) != tc.want[i] || r.Protocol != domain.ProtocolTCP || s.inode != tc.inodes[i] {
					t.Errorf("row %d: got %+v, want %s inode=%d", i, s, tc.want[i], tc.inodes[i])
				}
			}
		})
	}
}

func TestParseTableMalformedAndNoFalsePositives(t *testing.T) {
	t.Run("no false positives on headers non-listen states and zero inode", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			v6     bool
			input  string
			wantN  int
			inode0 bool
		}{
			{
				name:  "empty",
				input: "",
			},
			{
				name:  "header and blank lines only",
				input: tcpHeader + "\n   \n",
			},
			{
				name:  "ipv6 header and non-listen states",
				v6:    true,
				input: tcp6Header + "   0: 00000000000000000000000001000000:0016 00000000000000000000000001000000:C350 01 00000000:00000000 00:00000000 00000000 0 0 100 1\n   1: 00000000000000000000000001000000:0016 00000000000000000000000001000000:C351 06 00000000:00000000 00:00000000 00000000 0 0 0 1\n",
			},
			{
				name: "established time_wait close_wait and short non-listen rows",
				input: tcpHeader +
					"   0: 00000000:0016 0100007F:00FF 01 00000000:00000000 00:00000000 00000000 0 0 99998 1\n" +
					"   1: 00000000:0016 0100007F:00FF 06 00000000:00000000 00:00000000 00000000 0 0 0 1\n" +
					"   2: 00000000:0016 0100007F:00FF 08\n" +
					"   3: bad:bad bad:bad 06 00:00 00:00 00 0 0 bad-inode\n",
			},
			{
				name:   "listen row with zero inode is valid unresolved owner",
				input:  tcpHeader + "   0: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 0 1\n",
				wantN:  1,
				inode0: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rows, err := parseTable(t.Context(), strings.NewReader(tc.input), tc.v6, binary.LittleEndian)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if len(rows) != tc.wantN {
					t.Fatalf("got %d rows %+v, want %d", len(rows), rows, tc.wantN)
				}
				if tc.inode0 && rows[0].inode != 0 {
					t.Fatalf("expected inode 0, got %d", rows[0].inode)
				}
			})
		}
	})

	t.Run("malformed explicit LISTEN rows return ErrPartial and keep valid rows", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			v6   bool
			line string
		}{
			{"truncated 4 fields", false, "   1: 0100007F:0BB8 00000000:0000 0A\n"},
			{"truncated 9 fields missing inode", false, "   1: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0\n"},
			{"missing colon", false, "   1: 0100007F0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"short port hex", false, "   1: 0100007F:BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"long port hex", false, "   1: 0100007F:00BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"zero port", false, "   1: 00000000:0000 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"non-hex port", false, "   1: 00000000:Zzzz 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"non-hex v4 addr", false, "   1: 00g00000:1234 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"short v4 addr", false, "   1: 010000:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"v6 addr in v4 table", false, "   1: 00000000000000000000000001000000:13F5 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 30002\n"},
			{"v4 addr in v6 table", true, "   1: 00000000:0BB8 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 100044\n"},
			{"non-numeric inode", false, "   1: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 bad-inode\n"},
			{"negative inode", false, "   1: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 -1\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				header, validRow := tcpHeader, validV4Row
				if tc.v6 {
					header, validRow = tcp6Header, validV6Row
				}
				// Alongside a valid listener: keeps valid row and returns ErrPartial.
				rows, err := parseTable(t.Context(), strings.NewReader(header+validRow+tc.line), tc.v6, binary.LittleEndian)
				if !errors.Is(err, domain.ErrPartial) {
					t.Fatalf("with valid row: expected ErrPartial, got %v", err)
				}
				if len(rows) != 1 {
					t.Fatalf("with valid row: got %d rows %+v, want 1", len(rows), rows)
				}
				// Malformed listener only: returns ErrPartial with 0 valid rows.
				rows, err = parseTable(t.Context(), strings.NewReader(header+tc.line), tc.v6, binary.LittleEndian)
				if !errors.Is(err, domain.ErrPartial) {
					t.Fatalf("malformed only: expected ErrPartial, got %v", err)
				}
				if len(rows) != 0 {
					t.Fatalf("malformed only: got %d rows %+v, want 0", len(rows), rows)
				}
			})
		}
	})

	t.Run("reader errors", func(t *testing.T) {
		boom := errors.New("read failed")
		rows, err := parseTable(t.Context(), &chunkReader{chunks: []string{tcpHeader + validV4Row}, err: boom}, false, binary.LittleEndian)
		if !errors.Is(err, domain.ErrPartial) || !errors.Is(err, boom) || len(rows) != 1 {
			t.Fatalf("mid-stream error: rows=%+v err=%v", rows, err)
		}
		rows, err = parseTable(t.Context(), &chunkReader{err: boom}, false, binary.LittleEndian)
		if !errors.Is(err, boom) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("initial error: rows=%+v err=%v", rows, err)
		}
	})
}

func TestJoinOwners(t *testing.T) {
	l1 := domain.RawListener{Protocol: domain.ProtocolTCP, Port: 3000, Endpoint: domain.Endpoint{Address: "127.0.0.1", Family: domain.IPv4}}
	l2 := domain.RawListener{Protocol: domain.ProtocolTCP, Port: 8080, Endpoint: domain.Endpoint{Address: "0.0.0.0", Family: domain.IPv4}}
	l3 := domain.RawListener{Protocol: domain.ProtocolTCP, Port: 9090, Endpoint: domain.Endpoint{Address: "::1", Family: domain.IPv6}}

	rows := joinOwners(
		[]socket{{listener: l1, inode: 67}, {listener: l2, inode: 98}, {listener: l3, inode: 0}},
		map[uint64][]domain.ProcessID{67: {12, 300}, 0: {999}},
	)
	if len(rows) != 4 {
		t.Fatalf("got %d rows %+v, want 4", len(rows), rows)
	}
	if rows[0].PID != 12 || rows[0].Port != 3000 || rows[1].PID != 300 || rows[1].Port != 3000 {
		t.Errorf("multiple owners mismatch: %+v", rows[:2])
	}
	if rows[2].PID != 0 || rows[2].Port != 8080 {
		t.Errorf("ownership loss mismatch: %+v", rows[2])
	}
	if rows[3].PID != 0 || rows[3].Port != 9090 {
		t.Errorf("zero inode must stay unresolved: %+v", rows[3])
	}
}

func TestDiscoverProcTree(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"net", "2/fd", "18/fd", "19/fd", "22", "self/fd"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, root, "tcp", "tcp")
	writeFixture(t, root, "tcp6", "tcp6")

	// Ownership loss: no matching socket symlinks -> all listeners preserved with PID 0.
	rows, err := discover(t.Context(), root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("got %d rows %+v, want 5", len(rows), rows)
	}
	for _, r := range rows {
		if r.PID != 0 {
			t.Errorf("expected PID 0 on ownership loss, got %+v", r)
		}
	}

	// Multiple owners, duplicate fds in one process, numeric PID ordering (2 before 18, 19),
	// non-socket / malformed symlinks ignored, and unmatched socket stays PID 0.
	symlinks := []struct {
		rel    string
		target string
	}{
		{"2/fd/3", "socket:[30001]"},
		{"18/fd/7", "socket:[30001]"},
		{"18/fd/8", "socket:[30001]"},
		{"18/fd/9", "pipe:[55555]"},
		{"18/fd/10", "socket:[not-a-number]"},
		{"19/fd/10", "socket:[30001]"},
		{"19/fd/11", "socket:[100041]"},
		{"self/fd/3", "socket:[30102]"},
	}
	for _, s := range symlinks {
		if err := os.Symlink(s.target, filepath.Join(root, s.rel)); err != nil {
			t.Logf("symlinks unavailable on this host: %v", err)
			return
		}
	}
	rows, err = discover(t.Context(), root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// inode 30001 -> PIDs 2, 18, 19; inode 30102 -> PID 0; inode 100041 -> PID 19; 100042 & 100043 -> PID 0.
	want := []struct {
		port domain.Port
		pid  domain.ProcessID
	}{
		{3000, 2},
		{3000, 18},
		{3000, 19},
		{8080, 0},
		{5109, 19},
		{65535, 0},
		{80, 0},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows %+v, want %d", len(rows), rows, len(want))
	}
	for i, w := range want {
		if rows[i].Port != w.port || rows[i].PID != w.pid {
			t.Errorf("row %d: got port=%d pid=%d, want port=%d pid=%d", i, rows[i].Port, rows[i].PID, w.port, w.pid)
		}
	}
}

func TestDiscoverPartialCases(t *testing.T) {
	t.Run("malformed tcp with clean tcp6 keeps valid listeners and returns ErrPartial", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net"), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "tcp", "tcp_malformed")
		writeFixture(t, root, "tcp6", "tcp6")

		rows, err := discover(t.Context(), root)
		if !errors.Is(err, domain.ErrPartial) {
			t.Fatalf("expected ErrPartial, got %v", err)
		}
		if len(rows) != 5 {
			t.Fatalf("got %d valid rows %+v, want 5", len(rows), rows)
		}
	})

	t.Run("clean tcp with malformed tcp6 keeps valid listeners and returns ErrPartial", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net"), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "tcp", "tcp")
		writeFixture(t, root, "tcp6", "tcp6_malformed")

		rows, err := discover(t.Context(), root)
		if !errors.Is(err, domain.ErrPartial) {
			t.Fatalf("expected ErrPartial, got %v", err)
		}
		if len(rows) != 5 {
			t.Fatalf("got %d valid rows %+v, want 5", len(rows), rows)
		}
	})

	t.Run("malformed-only tcp returns ErrPartial even with zero valid rows", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net"), 0700); err != nil {
			t.Fatal(err)
		}
		data := tcpHeader + "   0: 0100007F:0BB8 00000000:0000 0A\n"
		if err := os.WriteFile(filepath.Join(root, "net", "tcp"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		rows, err := discover(t.Context(), root)
		if !errors.Is(err, domain.ErrPartial) {
			t.Fatalf("expected ErrPartial, got %v", err)
		}
		if len(rows) != 0 {
			t.Fatalf("expected 0 rows, got %+v", rows)
		}
	})

	t.Run("missing tcp with valid tcp6 returns tcp6 listeners and ErrPartial", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net"), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "tcp6", "tcp6")

		rows, err := discover(t.Context(), root)
		if !errors.Is(err, domain.ErrPartial) || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrPartial wrapping ErrNotExist, got %v", err)
		}
		if len(rows) != 3 {
			t.Fatalf("got %d rows %+v, want 3", len(rows), rows)
		}
	})

	t.Run("valid tcp with unreadable tcp6 returns tcp listeners and ErrPartial", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net", "tcp6"), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "tcp", "tcp")

		rows, err := discover(t.Context(), root)
		if !errors.Is(err, domain.ErrPartial) {
			t.Fatalf("expected ErrPartial, got %v", err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d rows %+v, want 2", len(rows), rows)
		}
	})

	t.Run("missing tcp and tcp6 returns non-partial ErrNotExist", func(t *testing.T) {
		root := t.TempDir()
		rows, err := discover(t.Context(), root)
		if !errors.Is(err, os.ErrNotExist) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("got rows=%+v err=%v", rows, err)
		}
	})

	t.Run("findOwners surfaces proc root read error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		_, err := findOwners(t.Context(), missing, []socket{{inode: 30001}})
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrNotExist, got %v", err)
		}
	})
}

func TestCancellation(t *testing.T) {
	t.Run("parseTable pre-cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		for _, input := range []string{"", tcpHeader + validV4Row} {
			rows, err := parseTable(ctx, strings.NewReader(input), false, binary.LittleEndian)
			if !errors.Is(err, context.Canceled) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
				t.Fatalf("input %q: got rows=%+v err=%v", input, rows, err)
			}
		}
	})

	t.Run("parseTable cancelled mid-scan", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		r := &chunkReader{
			chunks: []string{tcpHeader + validV4Row, validV4Row},
			onChunk: func(i int) {
				if i == 1 {
					cancel()
				}
			},
		}
		rows, err := parseTable(ctx, r, false, binary.LittleEndian)
		if !errors.Is(err, context.Canceled) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("mid-scan cancel: got rows=%+v err=%v", rows, err)
		}
	})

	t.Run("findOwners pre-cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		owners, err := findOwners(ctx, t.TempDir(), []socket{{inode: 30001}})
		if !errors.Is(err, context.Canceled) || owners != nil {
			t.Fatalf("got owners=%v err=%v", owners, err)
		}
	})

	t.Run("discover canceled and deadline exceeded", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "net"), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "tcp", "tcp")

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if rows, err := discover(ctx, root); !errors.Is(err, context.Canceled) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("canceled: got rows=%+v err=%v", rows, err)
		}

		dctx, dcancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
		defer dcancel()
		if rows, err := discover(dctx, root); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, domain.ErrPartial) || len(rows) != 0 {
			t.Fatalf("deadline exceeded: got rows=%+v err=%v", rows, err)
		}
	})
}

func writeFixture(t *testing.T, root, dest, src string) {
	t.Helper()
	data, err := os.ReadFile(fixtureRoot + src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "net", dest), data, 0600); err != nil {
		t.Fatal(err)
	}
}

type chunkReader struct {
	chunks  []string
	pos     int
	err     error
	onChunk func(int)
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.chunks) {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	if r.onChunk != nil {
		r.onChunk(r.pos)
	}
	n := copy(p, r.chunks[r.pos])
	r.chunks[r.pos] = r.chunks[r.pos][n:]
	if len(r.chunks[r.pos]) == 0 {
		r.pos++
	}
	return n, nil
}

func TestBigEndianProcfsAddresses(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		v6   bool
		want string
	}{
		{"7F000001", false, "127.0.0.1"},
		{"00000000000000000000000000000001", true, "::1"},
	} {
		got, ok := decodeAddress(tc.raw, tc.v6, binary.BigEndian)
		if !ok || got.Address != tc.want {
			t.Fatalf("decoded %s as %s, expected %s", tc.raw, got.Address, tc.want)
		}
	}
}
