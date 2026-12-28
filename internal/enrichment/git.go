package enrichment

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Only inspect .git and HEAD. No Git hooks, repository configuration,
// credentials, index scans or process-controlled commands are involved.
func readGit(ctx context.Context, cwd string) domain.GitInfo {
	if !localAbsolute(cwd) {
		return domain.GitInfo{}
	}
	for dir := filepath.Clean(cwd); ctx.Err() == nil; dir = filepath.Dir(dir) {
		marker := filepath.Join(dir, ".git")
		f, err := openGitPath(marker)
		if err == nil {
			return readMarker(dir, f)
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(dir) == dir {
			break
		}
	}
	return domain.GitInfo{}
}

func readMarker(dir string, f *os.File) domain.GitInfo {
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return domain.GitInfo{}
	}
	target := filepath.Join(dir, ".git")
	if !st.IsDir() {
		// Linked worktrees and submodules use a gitdir file, sometimes relative.
		var ok bool
		target, ok = strings.CutPrefix(readRegular(f, st), "gitdir: ")
		if !ok || target == "" || strings.ContainsAny(target, "\r\n\x00") {
			return domain.GitInfo{}
		}
		if filepath.VolumeName(target) == "" && !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		if !localAbsolute(target) {
			return domain.GitInfo{}
		}
	}
	return headInfo(dir, readSmall(filepath.Join(target, "HEAD")))
}

func localAbsolute(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}

func readSmall(path string) string {
	f, err := openGitPath(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	return readRegular(f, st)
}

// Validate the open handle, not a path that could have changed since lookup.
func readRegular(f *os.File, st os.FileInfo) string {
	const limit = 4096
	if !st.Mode().IsRegular() || st.Size() > limit {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func headInfo(dir, head string) domain.GitInfo {
	if branch, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok && branch != "" && !strings.ContainsFunc(branch, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return domain.GitInfo{IsRepository: true, Root: dir, Branch: branch}
	}
	if len(head) == 40 || len(head) == 64 {
		if _, err := hex.DecodeString(head); err == nil {
			return domain.GitInfo{IsRepository: true, Root: dir, Branch: head[:7], Detached: true}
		}
	}
	return domain.GitInfo{}
}
