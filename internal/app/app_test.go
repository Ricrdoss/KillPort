package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ricrdoss/KillPort/internal/config"
)

func TestConfigFailurePreservesDiagnostics(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || !filepath.IsLocal(rel) {
		t.Fatal("configuration path outside test directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("unknown_field: true"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"config", "path"}, 0, path},
		{[]string{"version"}, 0, "test-build"},
		{[]string{"list", "--json"}, 1, "unknown_field"},
		{[]string{}, 1, "unknown_field"},
	} {
		var out, diagnostics bytes.Buffer
		code := execute(t.Context(), tc.args, strings.NewReader(""), &out, &diagnostics, "test-build", "test-commit", "test-date")
		if code != tc.code || !strings.Contains(out.String()+diagnostics.String(), tc.want) || (code != 0 && out.Len() != 0) {
			t.Errorf("args %v: code %d, out %q, err %q", tc.args, code, out.String(), diagnostics.String())
		}
	}
}

func TestRedirectedStreamsDoNotStartInteractiveMode(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	var out, diag bytes.Buffer
	code := execute(t.Context(), nil, strings.NewReader(""), &out, &diag, "test", "", "")
	if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "requires a terminal") {
		t.Fatalf("exit %d, output %q, diagnostic %q", code, out.String(), diag.String())
	}
}
