//go:build darwin || linux

package enrichment

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"
)

// Walk component by component. O_NOFOLLOW applies only to the last component
// of an openat call. Keep directories pinned until their child is opened.
func openGitPath(path string) (*os.File, error) {
	if !localAbsolute(path) {
		return nil, os.ErrInvalid
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "darwin" && (strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/")) {
		// Darwin's standard /var and /tmp aliases point into /private.
		path = "/private" + path
	}
	const flags = unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_NOCTTY
	dir, err := unix.Open("/", flags|unix.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dir) }()
	rest := strings.TrimPrefix(path, "/")
	for {
		name, tail, more := strings.Cut(rest, "/")
		if !more {
			// Avoid opening devices. O_NONBLOCK also handles a FIFO swapped in
			// after this check. The caller verifies the resulting handle.
			var st unix.Stat_t
			if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				return nil, err
			}
			if kind := st.Mode & unix.S_IFMT; kind != unix.S_IFREG && kind != unix.S_IFDIR {
				return nil, os.ErrInvalid
			}
			fd, err := unix.Openat(dir, name, flags, 0)
			if err != nil {
				return nil, err
			}
			return os.NewFile(uintptr(fd), path), nil
		}
		child, err := unix.Openat(dir, name, flags|unix.O_DIRECTORY, 0)
		if err != nil {
			return nil, os.ErrInvalid
		}
		_ = unix.Close(dir)
		dir = child
		rest = tail
	}
}
