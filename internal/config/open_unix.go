//go:build unix

package config

import (
	"os"
	"syscall"
)

// openConfigFile opens a user configuration path without blocking on FIFOs or
// devices while still following valid user symlinks. Callers must verify the
// opened descriptor with Stat before reading.
func openConfigFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}
