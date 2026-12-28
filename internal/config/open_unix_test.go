//go:build unix

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLoadRejectsFIFOWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "config.yaml")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}

	fifoLink := filepath.Join(dir, "link-to-fifo.yaml")
	if err := os.Symlink(fifo, fifoLink); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "direct_fifo", path: fifo},
		{name: "symlink_to_fifo", path: fifoLink},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type result struct {
				cfg Config
				err error
			}
			done := make(chan result, 1)
			go func() {
				c, err := Load(tc.path)
				done <- result{cfg: c, err: err}
			}()

			select {
			case res := <-done:
				if res.err == nil {
					t.Fatalf("Load(%s) accepted FIFO", tc.name)
				}
				if !strings.Contains(res.err.Error(), "regular configuration file") {
					t.Errorf("Load(%s) error = %q, want regular file rejection", tc.name, res.err.Error())
				}
				if res.cfg != Defaults() {
					t.Errorf("Load(%s) cfg = %+v, want Defaults()", tc.name, res.cfg)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("Load(%s) blocked on FIFO", tc.name)
			}
		})
	}
}
