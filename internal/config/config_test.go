package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaultsAndMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "config.yaml")

	if c, err := Load(missing); err != nil || c != Defaults() {
		t.Fatalf("missing config = (%+v, %v), want (%+v, nil)", c, err, Defaults())
	}

	if c, err := Load(dir); err == nil || c != Defaults() {
		t.Fatalf("directory config = (%+v, %v), want error with defaults", c, err)
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "empty", body: ""},
		{name: "whitespace", body: "   \n  \r\n  "},
		{name: "comment_only", body: "# killport preferences\n# refresh_interval: 5s\n"},
		{name: "empty_mapping", body: "{}\n"},
		{name: "single_doc_empty_mapping", body: "---\n{}\n...\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatalf("Load(%q) returned unexpected error: %v", tc.name, err)
			}
			if c != Defaults() {
				t.Fatalf("Load(%q) = %+v, want defaults %+v", tc.name, c, Defaults())
			}
		})
	}
}

func TestLoadValidOverridesAndBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	full := strings.Join([]string{
		"---",
		"refresh_interval: 250ms",
		"termination_timeout: 100ms",
		"show_ipv6: false",
		"show_system_processes: true",
		"git_detection: false",
		"memory_display: false",
		"default_sort: project",
		"confirm_force_kill: true",
		"theme: plain",
		"...",
	}, "\n")
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	want := Config{
		RefreshInterval:     250 * time.Millisecond,
		TerminationTimeout:  100 * time.Millisecond,
		ShowIPv6:            false,
		ShowSystemProcesses: true,
		GitDetection:        false,
		MemoryDisplay:       false,
		DefaultSort:         "project",
		ConfirmForceKill:    true,
		Theme:               "plain",
	}
	got, err := Load(path)
	if err != nil || got != want {
		t.Fatalf("full override = (%+v, %v), want (%+v, nil)", got, err, want)
	}

	upper := "refresh_interval: 1h\ntermination_timeout: 1m\n"
	if err := os.WriteFile(path, []byte(upper), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil || got.RefreshInterval != time.Hour || got.TerminationTimeout != time.Minute || !got.ShowIPv6 || !got.ConfirmForceKill {
		t.Fatalf("upper bounds = (%+v, %v)", got, err)
	}

	// Exact 64 KiB boundary succeeds.
	prefix := "theme: plain\n# "
	exact := prefix + strings.Repeat("a", maxConfigBytes-len(prefix))
	if err := os.WriteFile(path, []byte(exact), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil || got.Theme != "plain" {
		t.Fatalf("exact 64 KiB config = (%+v, %v), want theme=plain", got, err)
	}

	// 64 KiB + 1 byte fails clearly.
	if err := os.WriteFile(path, []byte(exact+"b"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err == nil || !strings.Contains(err.Error(), "64 KiB") || got != Defaults() {
		t.Fatalf("oversized config = (%+v, %v), want size error with defaults", got, err)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		// Unknown, non-string, and merge keys.
		{name: "unknown_key", body: "bad: value\n", wantErr: "unknown configuration key"},
		{name: "unknown_key_null_val", body: "bad: null\n", wantErr: "unknown configuration key"},
		{name: "unknown_key_case", body: "Theme: plain\n", wantErr: "unknown configuration key"},
		{name: "non_string_key", body: "123: value\n", wantErr: "configuration key must be a string"},
		{name: "merge_key", body: "<<:\n  theme: plain\n", wantErr: "merge keys are not supported"},

		// Duplicate keys.
		{name: "duplicate_theme", body: "theme: auto\ntheme: plain\n", wantErr: "duplicate configuration key"},
		{name: "duplicate_bool", body: "show_ipv6: true\nshow_ipv6: false\n", wantErr: "duplicate configuration key"},
		{name: "duplicate_confirm", body: "confirm_force_kill: true\nconfirm_force_kill: false\n", wantErr: "duplicate configuration key"},

		// Multiple documents.
		{name: "multi_doc_mapping", body: "theme: plain\n---\n{}\n", wantErr: "single YAML document"},
		{name: "multi_doc_trailing_sep", body: "theme: plain\n---\n", wantErr: "single YAML document"},
		{name: "multi_doc_end_and_start", body: "theme: plain\n...\n---\ntheme: auto\n", wantErr: "single YAML document"},
		{name: "multi_doc_confirm_bypass", body: "confirm_force_kill: true\n---\nconfirm_force_kill: false\n", wantErr: "single YAML document"},

		// Top-level null or non-mapping roots.
		{name: "root_null", body: "null\n", wantErr: "cannot be null"},
		{name: "root_tilde", body: "~\n", wantErr: "cannot be null"},
		{name: "root_bare_doc_sep", body: "---\n", wantErr: "cannot be null"},
		{name: "root_sequence", body: "- theme\n", wantErr: "YAML mapping"},
		{name: "root_scalar", body: "plain\n", wantErr: "YAML mapping"},
		{name: "root_custom_tag", body: "!custom\ntheme: plain\n", wantErr: "YAML mapping"},

		// Null settings on every field (including booleans).
		{name: "null_refresh_interval", body: "refresh_interval: null\n", wantErr: "cannot be null"},
		{name: "tilde_termination_timeout", body: "termination_timeout: ~\n", wantErr: "cannot be null"},
		{name: "empty_show_ipv6", body: "show_ipv6:\n", wantErr: "cannot be null"},
		{name: "null_show_ipv6", body: "show_ipv6: null\n", wantErr: "cannot be null"},
		{name: "null_show_system_processes", body: "show_system_processes: null\n", wantErr: "cannot be null"},
		{name: "null_git_detection", body: "git_detection: ~\n", wantErr: "cannot be null"},
		{name: "null_memory_display", body: "memory_display:\n", wantErr: "cannot be null"},
		{name: "null_default_sort", body: "default_sort: null\n", wantErr: "cannot be null"},
		{name: "null_confirm_force_kill", body: "confirm_force_kill: null\n", wantErr: "cannot be null"},
		{name: "empty_confirm_force_kill", body: "confirm_force_kill:\n", wantErr: "cannot be null"},
		{name: "null_theme", body: "theme: ~\n", wantErr: "cannot be null"},

		// Never bypass confirmation.
		{name: "confirm_false", body: "confirm_force_kill: false\n", wantErr: "confirm_force_kill must be true"},
		{name: "confirm_FALSE", body: "confirm_force_kill: FALSE\n", wantErr: "confirm_force_kill must be true"},
		{name: "confirm_string", body: "confirm_force_kill: \"true\"\n", wantErr: "must be a boolean"},
		{name: "confirm_int", body: "confirm_force_kill: 1\n", wantErr: "must be a boolean"},

		// Invalid values, bounds, and types.
		{name: "refresh_negative", body: "refresh_interval: -1s\n", wantErr: "refresh_interval must be between"},
		{name: "refresh_too_low", body: "refresh_interval: 249ms\n", wantErr: "refresh_interval must be between"},
		{name: "refresh_too_high", body: "refresh_interval: 1h1ns\n", wantErr: "refresh_interval must be between"},
		{name: "refresh_bare_int", body: "refresh_interval: 1000000000\n", wantErr: "duration string"},
		{name: "refresh_empty_str", body: "refresh_interval: \"\"\n", wantErr: "invalid refresh_interval"},
		{name: "timeout_zero", body: "termination_timeout: 0s\n", wantErr: "termination_timeout must be between"},
		{name: "timeout_too_low", body: "termination_timeout: 99ms\n", wantErr: "termination_timeout must be between"},
		{name: "timeout_too_high", body: "termination_timeout: 1m1ns\n", wantErr: "termination_timeout must be between"},
		{name: "timeout_bare_int", body: "termination_timeout: 500\n", wantErr: "duration string"},
		{name: "bool_string", body: "show_ipv6: \"false\"\n", wantErr: "must be a boolean"},
		{name: "bool_yes", body: "git_detection: yes\n", wantErr: "must be a boolean"},
		{name: "bool_int", body: "memory_display: 0\n", wantErr: "must be a boolean"},
		{name: "sort_invalid", body: "default_sort: random\n", wantErr: "invalid default_sort"},
		{name: "sort_int", body: "default_sort: 123\n", wantErr: "must be a string"},
		{name: "theme_invalid", body: "theme: dark\n", wantErr: "theme must be auto or plain"},
		{name: "theme_bool", body: "theme: true\n", wantErr: "must be a string"},
		{name: "theme_sequence", body: "theme: [auto]\n", wantErr: "scalar value"},
		{name: "malformed_yaml", body: "theme: [\n", wantErr: "yaml"},
		{name: "nul_byte", body: "theme: auto\x00\n", wantErr: "control characters"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(path)
			if err == nil {
				t.Fatalf("Load accepted invalid config %q: %+v", tc.body, c)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
			// On any error, Load must return safe Defaults (never ConfirmForceKill=false).
			if c != Defaults() || !c.ConfirmForceKill {
				t.Errorf("on error returned %+v, want Defaults() %+v", c, Defaults())
			}
		})
	}
}

func TestLoadSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real-config.yaml")
	if err := os.WriteFile(target, []byte("refresh_interval: 5s\ntheme: plain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on Windows without privilege: %v", err)
		}
		t.Fatal(err)
	}

	got, err := Load(link)
	if err != nil {
		t.Fatalf("Load valid symlink failed: %v", err)
	}
	if got.RefreshInterval != 5*time.Second || got.Theme != "plain" || !got.ConfirmForceKill {
		t.Fatalf("Load valid symlink = %+v", got)
	}

	broken := filepath.Join(dir, "broken.yaml")
	if err := os.Symlink(filepath.Join(dir, "does-not-exist.yaml"), broken); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(broken); err == nil || got != Defaults() {
		t.Fatalf("Load broken symlink = (%+v, %v), want error with defaults", got, err)
	}

	dirLink := filepath.Join(dir, "dir-link.yaml")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(dirLink); err == nil || got != Defaults() {
		t.Fatalf("Load symlink to directory = (%+v, %v), want error with defaults", got, err)
	}
}
