package linux

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func readTable(ctx context.Context, root, name string) ([]socket, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(root, "net", name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	rows, err := parseTable(ctx, f, name == "tcp6", binary.NativeEndian)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return rows, fmt.Errorf("net/%s: %w", name, err)
	}
	return rows, nil
}

// Scan each available descriptor directory once. A socket may have been
// inherited by several processes, or be hidden by procfs permissions.
func findOwners(ctx context.Context, root string, rows []socket) (map[uint64][]domain.ProcessID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	owners := make(map[uint64][]domain.ProcessID, len(rows))
	for _, r := range rows {
		if r.inode != 0 {
			owners[r.inode] = nil
		}
	}
	if len(owners) == 0 {
		return owners, nil
	}
	dirs, err := os.ReadDir(root)
	if err != nil {
		return owners, err
	}
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid, err := domain.ParsePID(dir.Name())
		if err != nil || !dir.IsDir() {
			continue
		}
		path := filepath.Join(root, dir.Name(), "fd")
		fds, err := os.ReadDir(path)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			link, err := os.Readlink(filepath.Join(path, fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") || !strings.HasSuffix(link, "]") {
				continue
			}
			inode, err := strconv.ParseUint(link[8:len(link)-1], 10, 64)
			if err != nil {
				continue
			}
			if pids, ok := owners[inode]; ok && (len(pids) == 0 || pids[len(pids)-1] != pid) {
				owners[inode] = append(pids, pid)
			}
		}
	}
	for _, pids := range owners {
		slices.Sort(pids)
	}
	return owners, nil
}

func joinOwners(rows []socket, owners map[uint64][]domain.ProcessID) []domain.RawListener {
	out := make([]domain.RawListener, 0, len(rows))
	for _, r := range rows {
		if r.inode == 0 {
			out = append(out, r.listener)
			continue
		}
		pids := owners[r.inode]
		if len(pids) == 0 {
			out = append(out, r.listener)
			continue
		}
		for _, pid := range pids {
			l := r.listener
			l.PID = pid
			out = append(out, l)
		}
	}
	return out
}
