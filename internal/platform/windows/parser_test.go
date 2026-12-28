package windows

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func buildV4Row(state uint32, ip [4]byte, port uint16, pid uint32) []byte {
	row := make([]byte, 24)
	binary.LittleEndian.PutUint32(row[0:], state)
	copy(row[4:8], ip[:])
	binary.BigEndian.PutUint16(row[8:], port)
	binary.LittleEndian.PutUint32(row[20:], pid)
	return row
}

func buildV6Row(state uint32, ip [16]byte, scope uint32, port uint16, pid uint32) []byte {
	row := make([]byte, 56)
	copy(row[0:16], ip[:])
	binary.LittleEndian.PutUint32(row[16:], scope)
	binary.BigEndian.PutUint16(row[20:], port)
	binary.LittleEndian.PutUint32(row[48:], state)
	binary.LittleEndian.PutUint32(row[52:], pid)
	return row
}

func buildTable(rows ...[]byte) []byte {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows)))
	for _, r := range rows {
		buf = append(buf, r...)
	}
	return buf
}

func TestParseTable(t *testing.T) {
	for _, tc := range []struct {
		file    string
		v6      bool
		want    []string
		pids    []domain.ProcessID
		partial bool
	}{
		{"tcp4", false, []string{"127.0.0.1:3000", "0.0.0.0:445", "10.0.0.1:443"}, []domain.ProcessID{8920, 4, 0}, true},
		{"tcp6", true, []string{"[::1]:65535", "[::]:80", "[::ffff:127.0.0.1]:5000", "[fe80::1%5]:3389"}, []domain.ProcessID{1036, 500, 4044, 3344}, false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile("../../../tests/fixtures/windows/" + tc.file + ".hex")
			if err != nil {
				t.Fatal(err)
			}
			b, err := hex.DecodeString(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseTable(b, tc.v6)
			if tc.partial {
				if !errors.Is(err, domain.ErrPartial) {
					t.Fatalf("expected ErrPartial, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("rows %v", got)
			}
			for i, r := range got {
				if r.Endpoint.HostPort(r.Port) != tc.want[i] || r.PID != tc.pids[i] || r.Protocol != domain.ProtocolTCP || (r.Endpoint.Family == domain.IPv6) != tc.v6 {
					t.Errorf("%+v", r)
				}
			}
			for _, bad := range [][]byte{nil, {1, 2, 3}, {255, 255, 255, 255}, b[:len(b)-1]} {
				if _, err := parseTable(bad, tc.v6); err == nil {
					t.Error("accepted truncated TCP table")
				}
			}
		})
	}
}

func TestParseTableEdgeCases(t *testing.T) {
	t.Run("empty and padded valid tables", func(t *testing.T) {
		for _, v6 := range []bool{false, true} {
			got, err := parseTable([]byte{0, 0, 0, 0}, v6)
			if err != nil || len(got) != 0 {
				t.Fatalf("empty v6=%v: got %v, %v", v6, got, err)
			}
		}
		padded := append(buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 8080, 42)), make([]byte, 32)...)
		got, err := parseTable(padded, false)
		if err != nil || len(got) != 1 || got[0].Port != 8080 || got[0].PID != 42 {
			t.Fatalf("padded: got %v, %v", got, err)
		}
	})

	t.Run("zero port listening rows report partial", func(t *testing.T) {
		v4Only := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 0, 100))
		got, err := parseTable(v4Only, false)
		if !errors.Is(err, domain.ErrPartial) || len(got) != 0 {
			t.Fatalf("v4 zero port: got %v, %v", got, err)
		}

		v6Mixed := buildTable(
			buildV6Row(2, [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, 0, 0, 100),
			buildV6Row(2, [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, 0, 443, 200),
		)
		got, err = parseTable(v6Mixed, true)
		if !errors.Is(err, domain.ErrPartial) || len(got) != 1 || got[0].Port != 443 || got[0].PID != 200 {
			t.Fatalf("v6 zero port: got %v, %v", got, err)
		}

		nonListenZeroPort := buildTable(buildV4Row(5, [4]byte{127, 0, 0, 1}, 0, 100))
		got, err = parseTable(nonListenZeroPort, false)
		if err != nil || len(got) != 0 {
			t.Fatalf("non-listen zero port should be ignored cleanly: got %v, %v", got, err)
		}
	})

	t.Run("out of range owner pid reports partial and clears pid", func(t *testing.T) {
		buf := buildTable(buildV4Row(2, [4]byte{127, 0, 0, 1}, 9000, 0x80000000))
		got, err := parseTable(buf, false)
		if !errors.Is(err, domain.ErrPartial) || len(got) != 1 || got[0].PID != 0 || got[0].Port != 9000 {
			t.Fatalf("invalid pid: got %v, %v", got, err)
		}
	})
}
