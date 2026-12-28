package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestPresentation(t *testing.T) {
	rows := []domain.Listener{{
		Port: 80, Endpoints: []domain.Endpoint{{Address: "127.0.0.1"}, {Address: "::1"}},
		Process: domain.ProcessInfo{Warnings: []string{"access denied\n\x1b[2J"}, CWD: "/tmp/abc\tdef"},
	}}
	var out bytes.Buffer
	if err := Table(&out, rows); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.ContainsAny(text, "\x1b\t") || strings.Count(text, "\n") != 2 {
		t.Fatalf("unsafe output %q", text)
	}
	for _, s := range []string{"<unknown>", "127.0.0.1:80, [::1]:80", "access denied"} {
		if !strings.Contains(text, s) {
			t.Error(text, s)
		}
	}
	out.Reset()
	if err := Table(&out, nil); err != nil || !strings.Contains(out.String(), "No matching") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := ListJSON(&out, rows); err != nil || !json.Valid(out.Bytes()) || strings.Contains(out.String(), "\x1b") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := ListJSON(&out, nil); err != nil || out.String() != "[]\n" {
		t.Fatal(err, out.String())
	}
}

func TestTableWideUnicodeAlignment(t *testing.T) {
	rows := []domain.Listener{
		{
			Port:      80,
			PID:       42,
			Endpoints: []domain.Endpoint{{Address: "127.0.0.1"}},
			Process: domain.ProcessInfo{
				Name:        "日本語表示",
				MemoryBytes: 512 << 10,
				Uptime:      4 * time.Minute,
				Git:         domain.GitInfo{Root: "/work/プロジェクト", Branch: "開発"},
			},
		},
		{
			Port:      3000,
			PID:       12345,
			Endpoints: []domain.Endpoint{{Address: "::1"}},
			Process: domain.ProcessInfo{
				Name:        "node",
				MemoryBytes: (1 << 30) - 1,
				Uptime:      72 * time.Hour,
				CWD:         "/work/api",
			},
		},
		{
			Port:      8080,
			PID:       900,
			Endpoints: []domain.Endpoint{{Address: "0.0.0.0"}},
			Process: domain.ProcessInfo{
				Name:        "srv-💻",
				MemoryBytes: (1 << 20) - 1,
				Uptime:      59*time.Second + 999*time.Millisecond,
				CWD:         "/work/cafe\u0301",
			},
		},
		{
			Port:      9000,
			PID:       7,
			Endpoints: []domain.Endpoint{{Address: "127.0.0.1"}},
			Process: domain.ProcessInfo{
				Name:        "e\u0301-worker",
				MemoryBytes: 1 << 40,
				Uptime:      500 * time.Millisecond,
				Git:         domain.GitInfo{Root: "/work/repo", Detached: true},
			},
		},
	}

	var out bytes.Buffer
	if err := Table(&out, rows); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != len(rows)+1 {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(rows)+1, out.String())
	}

	expectedTokens := [][]string{
		{"PORT", "PROCESS", "PID", "MEMORY", "UPTIME", "PROJECT", "ADDRESS"},
		{"80", "日本語表示", "42", "512 KB", "4m", "プロジェクト (開発)", "127.0.0.1:80"},
		{"3000", "node", "12345", "1.0 GB", "3d", "api", "[::1]:3000"},
		{"8080", "srv-💻", "900", "1 MB", "59s", "cafe\u0301", "0.0.0.0:8080"},
		{"9000", "e\u0301-worker", "7", "1.0 TB", "0s", "repo (detached)", "127.0.0.1:9000"},
	}

	headerOffsets := columnDisplayOffsets(t, lines[0], expectedTokens[0])
	for rowIdx := 1; rowIdx < len(lines); rowIdx++ {
		gotOffsets := columnDisplayOffsets(t, lines[rowIdx], expectedTokens[rowIdx])
		for col := range headerOffsets {
			if gotOffsets[col] != headerOffsets[col] {
				t.Errorf("row %d col %d (%q) starts at display cell %d, want %d\nheader: %q\nrow:    %q",
					rowIdx, col, expectedTokens[rowIdx][col], gotOffsets[col], headerOffsets[col], lines[0], lines[rowIdx])
			}
		}
	}
}

func TestTableWarningsAndMissingMetadata(t *testing.T) {
	rows := []domain.Listener{
		{
			Port:    80,
			PID:     0,
			Process: domain.ProcessInfo{},
		},
		{
			Port:    443,
			PID:     -1,
			Process: domain.ProcessInfo{Name: "proxy", Warnings: []string{"Permission denied reading process metadata"}},
		},
		{
			Port:      8080,
			PID:       123,
			Endpoints: []domain.Endpoint{{Address: "127.0.0.1"}},
			Process:   domain.ProcessInfo{Name: "api", Warnings: []string{"first", "", "second"}},
		},
	}

	var out bytes.Buffer
	if err := Table(&out, rows); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines:\n%s", len(lines), out.String())
	}
	for i, line := range lines {
		if strings.HasSuffix(line, " ") {
			t.Errorf("line %d has trailing space: %q", i, line)
		}
	}

	headerOffsets := columnDisplayOffsets(t, lines[0], []string{"PORT", "PROCESS", "PID", "MEMORY", "UPTIME", "PROJECT", "ADDRESS"})
	row1 := columnDisplayOffsets(t, lines[1], []string{"80", "<unknown>", "—", "—", "—", "—", "—"})
	row2 := columnDisplayOffsets(t, lines[2], []string{"443", "proxy", "—", "—", "—", "—", "—  Warning: Permission denied reading process metadata"})
	row3 := columnDisplayOffsets(t, lines[3], []string{"8080", "api", "123", "—", "—", "—", "127.0.0.1:8080  Warning: first, second"})
	for col := range headerOffsets {
		if row1[col] != headerOffsets[col] || row2[col] != headerOffsets[col] || row3[col] != headerOffsets[col] {
			t.Errorf("column %d misaligned: header=%d row1=%d row2=%d row3=%d\n%s",
				col, headerOffsets[col], row1[col], row2[col], row3[col], out.String())
		}
	}
}

func TestTableSanitizesControlAndInvalidInput(t *testing.T) {
	rows := []domain.Listener{
		{
			Port:      3000,
			PID:       101,
			Endpoints: []domain.Endpoint{{Address: "127.0.0.1\x1b[2J\u202e"}},
			Process: domain.ProcessInfo{
				Name:     "srv\x1b]0;evil\x07\n\r\t\u009b\u202e\xff",
				CWD:      "/tmp/proj\u2028\u2029\x00name",
				Warnings: []string{"warn\x1b[31m\nnext\u2066\xfe"},
			},
		},
		{
			Port:      3001,
			PID:       102,
			Endpoints: []domain.Endpoint{{Address: "127.0.0.1"}},
			Process:   domain.ProcessInfo{Name: "clean", CWD: "/tmp/ok"},
		},
	}

	var out bytes.Buffer
	if err := Table(&out, rows); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !utf8.ValidString(text) {
		t.Fatalf("table output is not valid UTF-8: %q", text)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("control chars broke line count: got %d lines\n%q", len(lines), text)
	}
	for i, line := range lines {
		for _, r := range line {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
				t.Fatalf("line %d leaked unsafe rune %U: %q", i, r, line)
			}
		}
	}

	// Sanitized control bytes still align subsequent columns accurately.
	headerAddrCol := ansi.StringWidth(lines[0][:strings.Index(lines[0], "ADDRESS")])
	row1AddrCol := ansi.StringWidth(lines[1][:strings.Index(lines[1], "127.0.0.1")])
	row2AddrCol := ansi.StringWidth(lines[2][:strings.Index(lines[2], "127.0.0.1:3001")])
	if row1AddrCol != headerAddrCol || row2AddrCol != headerAddrCol {
		t.Fatalf("sanitized row misaligned ADDRESS column: header=%d row1=%d row2=%d\n%s",
			headerAddrCol, row1AddrCol, row2AddrCol, text)
	}
}

func TestJSONSchemaAndNilSlices(t *testing.T) {
	t.Run("ListJSON normalizes nil endpoints without mutating caller slice", func(t *testing.T) {
		rows := []domain.Listener{{
			Port:        3000,
			Protocol:    domain.ProtocolTCP,
			PID:         42,
			KnownOwners: 3,
			Process: domain.ProcessInfo{
				PID:          42,
				Name:         "api",
				IsAccessible: true,
				Warnings:     []string{"warn\x1b[2J"},
			},
		}}
		var out bytes.Buffer
		if err := ListJSON(&out, rows); err != nil {
			t.Fatal(err)
		}
		if rows[0].Endpoints != nil {
			t.Fatal("ListJSON mutated caller's Endpoints slice")
		}
		raw := out.String()
		if strings.Contains(raw, "\x1b") {
			t.Fatalf("raw escape byte leaked into JSON: %q", raw)
		}
		if strings.Contains(raw, `"endpoints":null`) || !strings.Contains(raw, `"endpoints":[]`) {
			t.Fatalf("expected non-null empty endpoints array in JSON: %s", raw)
		}
		if strings.Contains(strings.ToLower(raw), "knownowners") || strings.Contains(strings.ToLower(raw), "known_owners") {
			t.Fatalf("KnownOwners leaked into JSON: %s", raw)
		}

		var decoded []domain.Listener
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if len(decoded) != 1 || decoded[0].Port != 3000 || decoded[0].Protocol != domain.ProtocolTCP ||
			decoded[0].PID != 42 || decoded[0].Endpoints == nil || len(decoded[0].Endpoints) != 0 ||
			decoded[0].Process.Name != "api" || !decoded[0].Process.IsAccessible ||
			len(decoded[0].Process.Warnings) != 1 || decoded[0].Process.Warnings[0] != "warn\x1b[2J" {
			t.Fatalf("unexpected decoded listener: %+v", decoded)
		}
	})

	t.Run("Operation WriteJSON normalizes nil results and preserves schema", func(t *testing.T) {
		op := Operation{
			Mode:  domain.Force,
			Port:  3000,
			Error: "cancelled",
		}
		var out bytes.Buffer
		if err := op.WriteJSON(&out); err != nil {
			t.Fatal(err)
		}
		if op.Results != nil {
			t.Fatal("WriteJSON mutated caller's Results slice")
		}
		raw := out.String()
		if strings.Contains(raw, `"results":null`) || !strings.Contains(raw, `"results":[]`) {
			t.Fatalf("expected non-null empty results array: %s", raw)
		}
		if strings.Contains(raw, `"pid"`) {
			t.Fatalf("zero pid should be omitted: %s", raw)
		}

		var decoded Operation
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid operation JSON: %v", err)
		}
		if decoded.Mode != domain.Force || decoded.Port != 3000 || decoded.Error != "cancelled" ||
			decoded.Results == nil || len(decoded.Results) != 0 {
			t.Fatalf("unexpected decoded operation: %+v", decoded)
		}
	})

	t.Run("Operation WriteJSON encodes mixed results", func(t *testing.T) {
		op := Operation{
			Mode: domain.Graceful,
			PID:  555,
			Results: []Result{
				{PID: 555, Success: true},
				{PID: 556, Success: false, Error: "permission denied"},
			},
		}
		var out bytes.Buffer
		if err := op.WriteJSON(&out); err != nil {
			t.Fatal(err)
		}
		raw := out.String()
		if strings.Contains(raw, `"port"`) {
			t.Fatalf("zero port should be omitted: %s", raw)
		}
		var decoded Operation
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Mode != domain.Graceful || decoded.PID != 555 || decoded.Error != "" ||
			len(decoded.Results) != 2 || !decoded.Results[0].Success || decoded.Results[0].Error != "" ||
			decoded.Results[1].Success || decoded.Results[1].Error != "permission denied" {
			t.Fatalf("unexpected decoded operation: %+v", decoded)
		}
	})
}

func columnDisplayOffsets(t *testing.T, line string, tokens []string) []int {
	t.Helper()
	offsets := make([]int, len(tokens))
	searchFrom := 0
	for i, tok := range tokens {
		rel := strings.Index(line[searchFrom:], tok)
		if rel < 0 {
			t.Fatalf("token %q (col %d) not found after byte %d in %q", tok, i, searchFrom, line)
		}
		idx := searchFrom + rel
		offsets[i] = ansi.StringWidth(line[:idx])
		searchFrom = idx + len(tok)
	}
	return offsets
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestOutputFailures(t *testing.T) {
	rows := []domain.Listener{{Port: 80}}
	w := failWriter{}
	if Table(w, nil) == nil || Table(w, rows) == nil || ListJSON(w, rows) == nil || (Operation{}).WriteJSON(w) == nil {
		t.Error("write failure ignored")
	}
}
