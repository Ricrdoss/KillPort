// Package integration exercises native discovery with sockets owned by this
// test process. It never signals a process or depends on a well-known port.
package integration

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

	"github.com/Ricrdoss/KillPort/internal/cli"
	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/platform"
	"github.com/Ricrdoss/KillPort/internal/service"
)

func TestLocalListener(t *testing.T) {
	for _, tc := range []struct {
		network, address string
		family           domain.AddressFamily
	}{{"tcp4", "127.0.0.1:0", domain.IPv4}, {"tcp6", "[::1]:0", domain.IPv6}} {
		t.Run(tc.network, func(t *testing.T) {
			ln, err := net.Listen(tc.network, tc.address)
			if err != nil {
				if tc.network == "tcp6" {
					t.Skipf("IPv6 loopback unavailable: %v", err)
				}
				t.Fatal(err)
			}
			defer func() { _ = ln.Close() }()
			port := ln.Addr().(*net.TCPAddr).Port
			pid := os.Getpid()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()

			cfg := config.Defaults()
			cfg.ShowSystemProcesses = true
			api := service.New(platform.New(), cfg)
			var stdout, stderr bytes.Buffer
			args := []string{"list", "--port", strconv.Itoa(port), "--pid", strconv.Itoa(pid), "--json"}
			code := cli.Run(ctx, args, strings.NewReader(""), &stdout, &stderr, cli.Dependencies{API: api})
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("list failed (%d): %s", code, stderr.String())
			}
			var rows []domain.Listener
			if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 {
				t.Fatalf("expected one listener for own PID %d and port %d, got %d", pid, port, len(rows))
			}
			row := rows[0]
			if row.PID != domain.ProcessID(pid) || int(row.Port) != port || row.Protocol != domain.ProtocolTCP {
				t.Fatal("wrong owner, port or protocol")
			}
			if len(row.Endpoints) != 1 || row.Endpoints[0].Family != tc.family || row.Endpoints[0].HostPort(row.Port) != ln.Addr().String() {
				t.Fatalf("wrong endpoint: %v", row.Endpoints)
			}
			p := row.Process
			if p.PID != row.PID || !p.IsAccessible || p.Name == "" || p.Name == "<unknown>" || p.StartedAt.IsZero() || p.StartedAt.After(time.Now()) {
				t.Fatalf("incomplete identity for own listener: %v", p.Warnings)
			}
			if p.CWD != "" && filepath.IsAbs(p.CWD) {
				wd, err := os.Getwd()
				if err != nil {
					t.Fatal(err)
				}
				actual, err := os.Stat(p.CWD)
				if err != nil {
					t.Fatal(err)
				}
				expected, err := os.Stat(wd)
				if err != nil || !os.SameFile(actual, expected) {
					t.Error("wrong working directory")
				}
			}
			targets, err := api.Targets(ctx, row.Port, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range targets {
				if target.PID == row.PID && target.Process.StartedAt.Equal(p.StartedAt) {
					return
				}
			}
			t.Error("interactive and CLI target identities disagree")
		})
	}
}
