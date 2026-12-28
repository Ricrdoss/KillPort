//go:build !unix

package config

import (
	"fmt"
	"os"
)

// openConfigFile opens a user configuration path on non-Unix platforms.
// Checking Stat first avoids opening devices or named pipes before Load
// verifies the opened descriptor via f.Stat.
func openConfigFile(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected a regular configuration file", path)
	}
	return os.Open(path)
}
