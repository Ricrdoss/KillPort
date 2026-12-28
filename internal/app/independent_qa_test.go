package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Exercise the actual composition root, including config resolution and the
// native adapter. Inspect only a loopback socket belonging to this test.
func TestConfiguredNativeList(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(home, path); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("configuration path outside the test directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	pid := os.Getpid()
	args := []string{"list", "--json", "--port", strconv.Itoa(port), "--pid", strconv.Itoa(pid)}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for _, memory := range []bool{false, true} {
		contents := []byte("# preserve this comment\nshow_system_processes: true\ngit_detection: false\nmemory_display: " + strconv.FormatBool(memory) + "\n")
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		code := execute(ctx, args, strings.NewReader(""), &out, &diag, "test", "test", "test")
		if code != 0 || diag.Len() != 0 {
			t.Fatalf("list exited %d, diagnostics %q", code, diag.String())
		}
		var rows []domain.Listener
		if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 {
			t.Fatalf("expected one JSON row, got %d, error %v", len(rows), err)
		}
		row := rows[0]
		if int(row.PID) != pid || int(row.Port) != port || len(row.Endpoints) != 1 ||
			row.Endpoints[0].HostPort(row.Port) != ln.Addr().String() {
			t.Fatal("wrong listener returned by combined PID and port filters")
		}
		if row.Process.Git.IsRepository || (row.Process.MemoryBytes > 0) != memory {
			t.Fatalf("listing ignored configuration with memory_display=%t", memory)
		}
		if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, contents) {
			t.Fatalf("list did not preserve the configuration file: %v", err)
		}
	}
}
