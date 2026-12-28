//go:build darwin || linux

package enrichment

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestGitRejectsFIFO(t *testing.T) {
	marker := filepath.Join(t.TempDir(), ".git")
	if err := unix.Mkfifo(marker, 0600); err != nil {
		t.Fatal(err)
	}
	if f, err := openGitPath(marker); err == nil {
		_ = f.Close()
		t.Fatal("opened FIFO")
	}
}
