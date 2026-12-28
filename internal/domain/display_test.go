package domain

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func TestSafeText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "plain ascii", in: "node server.js --port 3000", want: "node server.js --port 3000"},
		{name: "unicode wide and combining", in: "日本語サーバー 💻 cafe\u0301", want: "日本語サーバー 💻 cafe\u0301"},
		{name: "c0 controls", in: "a\x00\x07\x08\t\n\v\f\r\x1b\x1fb", want: "a\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffdb"},
		{name: "del and c1 controls", in: "x\x7f\u0080\u0085\u0090\u009b\u009c\u009d\u009fy", want: "x\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffdy"},
		{name: "ansi csi and osc", in: "\x1b[31mred\x1b[0m\x1b]0;title\x07", want: "\ufffd[31mred\ufffd[0m\ufffd]0;title\ufffd"},
		{name: "bidi overrides and isolates", in: "a\u200e\u200f\u061c\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069b", want: "a" + strings.Repeat("\ufffd", 12) + "b"},
		{name: "zero width and bom", in: "a\u200b\u200c\u200d\ufeff\u00adb", want: "a\ufffd\ufffd\ufffd\ufffd\ufffdb"},
		{name: "line and paragraph separators", in: "line1\u2028line2\u2029line3", want: "line1\ufffdline2\ufffdline3"},
		{name: "invalid utf8 bytes", in: "ok\xff\xfe\xc3\x28end", want: "ok\ufffd\ufffd\ufffd(end"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SafeText(tc.in)
			if got != tc.want {
				t.Fatalf("SafeText(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("SafeText(%q) produced invalid UTF-8: %q", tc.in, got)
			}
			for _, r := range got {
				if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
					t.Fatalf("SafeText(%q) leaked unsafe rune %U in %q", tc.in, r, got)
				}
			}
		})
	}
}

func TestProcessProject(t *testing.T) {
	tests := []struct {
		name string
		proc ProcessInfo
		want string
	}{
		{name: "empty", proc: ProcessInfo{}, want: "—"},
		{name: "unix cwd", proc: ProcessInfo{CWD: "/dev/apps/api"}, want: "api"},
		{name: "unix cwd trailing slash", proc: ProcessInfo{CWD: "/dev/apps/api/"}, want: "api"},
		{name: "unix root", proc: ProcessInfo{CWD: "/"}, want: "/"},
		{name: "windows cwd", proc: ProcessInfo{CWD: `C:\Users\dev\myapp`}, want: "myapp"},
		{name: "windows cwd trailing backslash", proc: ProcessInfo{CWD: `C:\Users\dev\myapp\`}, want: "myapp"},
		{name: "windows drive root", proc: ProcessInfo{CWD: `C:\`}, want: "C:"},
		{name: "windows unc path", proc: ProcessInfo{CWD: `\\server\share\service`}, want: "service"},
		{name: "git root overrides cwd", proc: ProcessInfo{CWD: "/work/repo/sub", Git: GitInfo{Root: "/work/repo", Branch: "main"}}, want: "repo (main)"},
		{name: "git branch with slash", proc: ProcessInfo{Git: GitInfo{Root: "/work/repo", Branch: "feat/unicode-table"}}, want: "repo (feat/unicode-table)"},
		{name: "git detached with sha", proc: ProcessInfo{Git: GitInfo{Root: "/work/repo", Detached: true, Branch: "a1b2c3d"}}, want: "repo (detached: a1b2c3d)"},
		{name: "git detached empty branch", proc: ProcessInfo{Git: GitInfo{Root: "/work/repo", Detached: true}}, want: "repo (detached)"},
		{name: "unicode project and branch", proc: ProcessInfo{Git: GitInfo{Root: "/work/日本語", Branch: "開発"}}, want: "日本語 (開発)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.proc.Project(); got != tc.want {
				t.Fatalf("Project() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFormatMemoryBoundaries(t *testing.T) {
	const (
		kb = 1 << 10
		mb = 1 << 20
		gb = 1 << 30
		tb = 1 << 40
	)
	tests := []struct {
		name  string
		bytes uint64
		want  string
	}{
		{name: "zero", bytes: 0, want: "—"},
		{name: "one byte", bytes: 1, want: "1 B"},
		{name: "max bytes", bytes: kb - 1, want: "1023 B"},
		{name: "exact 1 kb", bytes: kb, want: "1 KB"},
		{name: "half kb rounds to even 2", bytes: 1536, want: "2 KB"},
		{name: "two and half kb rounds to even 2", bytes: 2560, want: "2 KB"},
		{name: "mid kb", bytes: 512 * kb, want: "512 KB"},
		{name: "just below kb rollover", bytes: 1023*kb + 511, want: "1023 KB"},
		{name: "kb half-to-even rollover to mb", bytes: 1023*kb + 512, want: "1 MB"},
		{name: "mb minus one", bytes: mb - 1, want: "1 MB"},
		{name: "exact 1 mb", bytes: mb, want: "1 MB"},
		{name: "mid mb", bytes: 42 * mb, want: "42 MB"},
		{name: "just below mb rollover", bytes: 1023*mb + 512*kb - 1, want: "1023 MB"},
		{name: "mb half-to-even rollover to gb", bytes: 1023*mb + 512*kb, want: "1.0 GB"},
		{name: "gb minus one", bytes: gb - 1, want: "1.0 GB"},
		{name: "exact 1 gb", bytes: gb, want: "1.0 GB"},
		{name: "fractional gb", bytes: 1288490189, want: "1.2 GB"},
		{name: "just below gb rollover", bytes: tb - gb/20 - 1, want: "1023.9 GB"},
		{name: "gb rollover to tb", bytes: tb - gb/20, want: "1.0 TB"},
		{name: "tb minus one", bytes: tb - 1, want: "1.0 TB"},
		{name: "exact 1 tb", bytes: tb, want: "1.0 TB"},
		{name: "max uint64", bytes: math.MaxUint64, want: "16777216.0 TB"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatMemory(tc.bytes); got != tc.want {
				t.Fatalf("FormatMemory(%d) = %q, want %q", tc.bytes, got, tc.want)
			}
		})
	}
}

func TestFormatUptimeBoundaries(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "min duration", d: math.MinInt64, want: "—"},
		{name: "negative hour", d: -time.Hour, want: "—"},
		{name: "negative nanosecond", d: -1, want: "—"},
		{name: "zero", d: 0, want: "—"},
		{name: "one nanosecond", d: time.Nanosecond, want: "0s"},
		{name: "sub second", d: 999 * time.Millisecond, want: "0s"},
		{name: "exact 1 second", d: time.Second, want: "1s"},
		{name: "just below 1 minute", d: time.Minute - time.Nanosecond, want: "59s"},
		{name: "exact 1 minute", d: time.Minute, want: "1m"},
		{name: "fractional minutes", d: 245 * time.Second, want: "4m"},
		{name: "just below 1 hour", d: time.Hour - time.Nanosecond, want: "59m"},
		{name: "exact 1 hour", d: time.Hour, want: "1h"},
		{name: "just below 1 day", d: 24*time.Hour - time.Nanosecond, want: "23h"},
		{name: "exact 1 day", d: 24 * time.Hour, want: "1d"},
		{name: "multiple days", d: 72 * time.Hour, want: "3d"},
		{name: "max duration", d: math.MaxInt64, want: "106751d"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatUptime(tc.d); got != tc.want {
				t.Fatalf("FormatUptime(%v) = %q, want %q", tc.d, got, tc.want)
			}
		})
	}
}
