package enrichment

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func repository(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(dir, ".git", "HEAD")
	writeFile(t, head, "ref: refs/heads/feature/dev\n")
	return dir, head
}

func TestGitCaching(t *testing.T) {
	root, head := repository(t)
	p := sample(123)
	p.CWD = filepath.Join(root, "subfolder")
	if err := os.Mkdir(p.CWD, 0700); err != nil {
		t.Fatal(err)
	}
	svc := New(lookupFunc(func(context.Context, domain.ProcessID) (domain.ProcessInfo, error) { return p, nil }), true)
	check := func(refresh bool, want string) {
		t.Helper()
		rows := []domain.Listener{{PID: p.PID}}
		if err := svc.Enrich(t.Context(), rows, refresh); err != nil {
			t.Fatal(err)
		}
		info := rows[0].Process.Git
		if info.Root != root || !info.IsRepository || info.Branch != want || info.Detached != (want == "abcdef0") {
			t.Fatal(info)
		}
	}
	check(false, "feature/dev")
	writeFile(t, head, "ref: refs/heads/develop")
	check(false, "feature/dev")
	check(true, "develop")
	writeFile(t, head, "ref: refs/heads/main")
	p.StartedAt = p.StartedAt.Add(time.Nanosecond)
	check(false, "main")
	writeFile(t, head, strings.Repeat("abcdef01", 5))
	p.CWD = root
	check(false, "abcdef0")
	writeFile(t, head, "ref: refs/heads/changed")
	entry := svc.git.entries[p.PID]
	entry.expires = time.Now().Add(-time.Second)
	svc.git.entries[p.PID] = entry
	check(false, "changed")
}

func TestGitWorktreeAndInvalidFiles(t *testing.T) {
	root, head := repository(t)
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(work, ".git")
	writeFile(t, marker, "gitdir: ../.git\n")
	if info := readGit(t.Context(), work); info.Root != work || info.Branch != "feature/dev" {
		t.Fatal(info)
	}
	for _, bad := range []string{"ref: refs/heads/bad\nline", strings.Repeat("a", 4097), strings.Repeat("x", 40), ""} {
		writeFile(t, head, bad)
		if info := readGit(t.Context(), work); info.IsRepository {
			t.Error(info)
		}
	}
	for _, bad := range []string{"", "gitdir: //network/share", "untrusted", "gitdir: some\nfile"} {
		writeFile(t, marker, bad)
		if info := readGit(t.Context(), work); info.IsRepository {
			t.Error(info)
		}
	}
	if localAbsolute("relative") || localAbsolute("//host/share") {
		t.Fatal("nonlocal path accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if readGit(ctx, root).IsRepository {
		t.Error("cancellation ignored")
	}
}

func TestGitRequiresLocalRegularFiles(t *testing.T) {
	if readGit(t.Context(), "relative").IsRepository {
		t.Fatal("looked up relative path")
	}
	root, head := repository(t)
	link := filepath.Join(root, ".git", "link")
	if err := os.Symlink(head, link); err == nil && readSmall(link) != "" {
		t.Fatal("followed symbolic link")
	}
	if readSmall(filepath.Dir(head)) != "" {
		t.Fatal("read a directory")
	}
}

func TestGitRejectsRedirectedParents(t *testing.T) {
	root, _ := repository(t)
	tmp := t.TempDir()
	link := filepath.Join(tmp, "redirect")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if readGit(t.Context(), link).IsRepository {
		t.Error("followed a redirected process directory")
	}
	writeFile(t, filepath.Join(tmp, ".git"), "gitdir: redirect/.git\n")
	if readGit(t.Context(), tmp).IsRepository {
		t.Error("followed a redirected gitdir")
	}
}

func TestGitAbsoluteWorktree(t *testing.T) {
	root, _ := repository(t)
	work := t.TempDir()
	writeFile(t, filepath.Join(work, ".git"), "gitdir: "+filepath.ToSlash(filepath.Join(root, ".git"))+"\n")
	if info := readGit(t.Context(), work); info.Root != work || info.Branch != "feature/dev" {
		t.Fatalf("local worktree unavailable: %+v", info)
	}
}
