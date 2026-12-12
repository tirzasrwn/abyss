package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newRemote(t *testing.T) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitOut(t, "", "init", "-q", "--bare", "-b", "main", remote)
	return remote
}

func remoteURL(remote string) string { return "file://" + filepath.ToSlash(remote) }

func cloneInto(t *testing.T, remote string) *Repo {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	id := Ident{Name: "T", Email: "t@e"}
	if err := Clone(dir, remoteURL(remote), id, nil); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	r, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	r.Ident = id
	return r
}

func commitFile(t *testing.T, r *Repo, rel, body, msg string) {
	t.Helper()
	writeFile(t, r.Dir, rel, body)
	if err := r.Commit([]string{rel}, msg); err != nil {
		t.Fatalf("Commit %s: %v", rel, err)
	}
}

func syncNow(t *testing.T, r *Repo) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return r.Sync(ctx, nil)
}

func TestSyncPushesToEmptyRemote(t *testing.T) {
	remote := newRemote(t)
	a := cloneInto(t, remote)
	commitFile(t, a, "notes/first.md", "one\n", "first")

	if err := syncNow(t, a); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	local := gitOut(t, a.Dir, "rev-parse", "HEAD")
	remoteHead := gitOut(t, remote, "rev-parse", "main")
	if local != remoteHead {
		t.Fatalf("remote main = %s, local HEAD = %s", remoteHead, local)
	}
}

func TestSyncRetriesAfterRejectedPush(t *testing.T) {
	remote := newRemote(t)
	a := cloneInto(t, remote)
	commitFile(t, a, "notes/base.md", "base\n", "base")
	if err := syncNow(t, a); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	b := cloneInto(t, remote)
	commitFile(t, b, "notes/from-b.md", "b\n", "from b")
	if err := syncNow(t, b); err != nil {
		t.Fatalf("B Sync: %v", err)
	}

	commitFile(t, a, "notes/from-a.md", "a\n", "from a")

	hook := filepath.Join(remote, "hooks", "pre-receive")
	script := `#!/bin/sh
if [ ! -e "$GIT_DIR/reject-once" ]; then
  : > "$GIT_DIR/reject-once"
  echo "rejected: non-fast-forward" >&2
  exit 1
fi
exit 0
`
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatalf("write hook: %v", err)
	}

	if err := syncNow(t, a); err != nil {
		t.Fatalf("Sync after rejected push: %v", err)
	}
	if _, err := os.Stat(filepath.Join(remote, "reject-once")); err != nil {
		t.Fatal("push was never rejected; retry path not exercised")
	}

	aCommit := gitOut(t, a.Dir, "rev-parse", "HEAD")
	if got := gitOut(t, remote, "rev-parse", "main"); got != aCommit {
		t.Fatalf("remote main = %s, want A HEAD %s", got, aCommit)
	}
	bCommit := gitOut(t, b.Dir, "rev-parse", "HEAD")
	gitOut(t, a.Dir, "merge-base", "--is-ancestor", bCommit, "origin/main")
}

func TestSyncReportsConflictAndAborts(t *testing.T) {
	remote := newRemote(t)
	a := cloneInto(t, remote)
	commitFile(t, a, "notes/shared.md", "one\ntwo\nthree\n", "shared")
	if err := syncNow(t, a); err != nil {
		t.Fatalf("A Sync: %v", err)
	}

	b := cloneInto(t, remote)
	commitFile(t, b, "notes/shared.md", "one\nbee\nthree\n", "b edit")
	if err := syncNow(t, b); err != nil {
		t.Fatalf("B Sync: %v", err)
	}

	commitFile(t, a, "notes/shared.md", "one\naye\nthree\n", "a edit")

	err := syncNow(t, a)
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("Sync error = %v, want *ConflictError", err)
	}
	if len(conflict.Files) == 0 || !strings.Contains(strings.Join(conflict.Files, ","), "notes/shared.md") {
		t.Fatalf("conflict files = %v, want notes/shared.md", conflict.Files)
	}
	if got := gitOut(t, a.Dir, "status", "--porcelain"); got != "" {
		t.Fatalf("tree not clean after abort: %q", got)
	}
	if got := gitOut(t, a.Dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Fatalf("branch after abort = %q, want main", got)
	}
	if got := gitOut(t, a.Dir, "log", "-1", "--format=%s"); got != "a edit" {
		t.Fatalf("HEAD after abort = %q, want A's commit restored", got)
	}
	if got := gitOut(t, a.Dir, "ls-files", "-u"); got != "" {
		t.Fatalf("unmerged entries remain: %s", got)
	}
}

func TestSyncRefusesDirtyTree(t *testing.T) {
	remote := newRemote(t)
	a := cloneInto(t, remote)
	commitFile(t, a, "notes/a.md", "a\n", "a")
	if err := syncNow(t, a); err != nil {
		t.Fatalf("A Sync: %v", err)
	}

	b := cloneInto(t, remote)
	commitFile(t, b, "notes/b.md", "b\n", "b")
	if err := syncNow(t, b); err != nil {
		t.Fatalf("B Sync: %v", err)
	}

	before := gitOut(t, a.Dir, "rev-parse", "HEAD")
	writeFile(t, a.Dir, "dirty.txt", "hand edit\n")

	err := syncNow(t, a)
	if !errors.Is(err, ErrDirty) {
		t.Fatalf("Sync error = %v, want ErrDirty", err)
	}
	if !strings.Contains(err.Error(), "dirty.txt") {
		t.Fatalf("Sync error %q does not name the dirty file", err)
	}
	if after := gitOut(t, a.Dir, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD moved from %s to %s; dirty refusal still pulled", before, after)
	}
}

func TestSyncOfflineReturnsError(t *testing.T) {
	remote := newRemote(t)
	a := cloneInto(t, remote)
	commitFile(t, a, "notes/a.md", "a\n", "a")
	if err := os.RemoveAll(remote); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	err := a.Sync(ctx, nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Sync against a missing remote returned nil")
	}
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		t.Fatalf("offline error reported as a rebase conflict: %v", err)
	}
	if elapsed >= 4*time.Second {
		t.Fatalf("Sync took %v; it likely waited on input", elapsed)
	}
}
