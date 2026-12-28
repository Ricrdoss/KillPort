package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTableAlignsWideNames(t *testing.T) {
	cols := []Column{{"PROCESS", 7, false}, {"PID", 5, true}}
	lines := (Styles{}).ProcessList(cols, [][]string{{"日本語表示", "1234"}, {"go", "56"}}, 0)
	for _, line := range lines {
		if ansi.StringWidth(line) != 16 {
			t.Errorf("unaligned line %q", line)
		}
	}
	if !strings.HasPrefix(lines[1], "› 日本語…") {
		t.Fatalf("selection or truncation lost %q", lines)
	}
}

func TestCompleteWrappedCommand(t *testing.T) {
	command := "server 'a  b' --" + strings.Repeat("画", 35) + " --last"
	lines := (Styles{}).Fields(34, true, []Field{{Label: "Command", Value: command}})
	var got strings.Builder
	for _, line := range lines {
		if ansi.StringWidth(line) > 34 {
			t.Errorf("overflow in %q", line)
		}
		got.WriteString(line[12:])
	}
	if got.String() != command {
		t.Fatalf("lost command text %q", got.String())
	}
}

func TestPathsWrapAtDirectoryBoundaries(t *testing.T) {
	for _, path := range []string{
		"/opt/services/api-server/releases/2026/bin/api-server",
		"C:\\Program Files\\Example Apps\\bin\\api-server.exe",
	} {
		lines := (Styles{}).Fields(42, true, []Field{{Label: "Executable", Value: path}})
		var got strings.Builder
		for i, line := range lines {
			if ansi.StringWidth(line) > 42 {
				t.Fatalf("path overflow: %q", line)
			}
			if i != len(lines)-1 && !strings.HasSuffix(line, "/") && !strings.HasSuffix(line, "\\") {
				t.Errorf("split a short path component: %q", line)
			}
			got.WriteString(line[12:])
		}
		if got.String() != path {
			t.Errorf("wrapped path = %q, want %q", got.String(), path)
		}
	}
}
