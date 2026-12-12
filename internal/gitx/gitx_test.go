package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func newTempRepo(t *testing.T) (*Repo, string) {
	t.Helper()
	dir := t.TempDir()
	gitOut(t, "", "init", "-q", "-b", "main", dir)
	r, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	r.Ident = Ident{Name: "T", Email: "t@e"}
	return r, dir
}

func writeFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCommitIsTrackedAndIdentityApplied(t *testing.T) {
	r, dir := newTempRepo(t)
	writeFile(t, dir, "human/2026/12/2026-12-12-note.md", "# hi\n")

	if err := r.Commit([]string{"human/2026/12/2026-12-12-note.md"}, "add note"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	got := gitOut(t, dir, "log", "-1", "--format=%an <%ae>|%cn <%ce>")
	if got != "T <t@e>|T <t@e>" {
		t.Fatalf("identity = %q, want T <t@e>", got)
	}
	tracked, err := r.Tracked("human/2026/12/2026-12-12-note.md")
	if err != nil {
		t.Fatalf("Tracked: %v", err)
	}
	if !tracked {
		t.Fatal("committed file is not reported as tracked")
	}
}

func TestTrackedFalseForUntracked(t *testing.T) {
	r, dir := newTempRepo(t)
	writeFile(t, dir, "agent/nope.md", "x")
	tracked, err := r.Tracked("agent/nope.md")
	if err != nil {
		t.Fatalf("Tracked: %v", err)
	}
	if tracked {
		t.Fatal("untracked file reported as tracked")
	}
	if tracked, err := r.Tracked("agent/missing.md"); err != nil || tracked {
		t.Fatalf("missing file: tracked=%v err=%v", tracked, err)
	}
}

func TestOpenRejectsNonRepo(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("Open accepted a directory that is not a git work tree")
	}
}

func TestInitCreatesWorkTreeAndRemote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	remote := "file://" + filepath.ToSlash(filepath.Join(t.TempDir(), "remote.git"))
	if err := Init(dir, remote, Ident{Name: "T", Email: "t@e"}, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	r, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if r.Ident.Name != "" {
		t.Fatalf("Open assigned identity %q; caller owns it", r.Ident.Name)
	}
	if got := gitOut(t, dir, "remote", "get-url", "origin"); got != remote {
		t.Fatalf("origin = %q, want %q", got, remote)
	}
}

func TestLockSerializes(t *testing.T) {
	r, _ := newTempRepo(t)

	unlock1, err := r.Lock()
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}

	accepted := make(chan error, 1)
	go func() {
		unlock2, err := r.Lock()
		accepted <- err
		if err == nil {
			unlock2()
		}
	}()

	select {
	case err := <-accepted:
		unlock1()
		t.Fatalf("second Lock did not block (err=%v)", err)
	case <-time.After(200 * time.Millisecond):
	}

	unlock1()
	select {
	case err := <-accepted:
		if err != nil {
			t.Fatalf("second Lock: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second Lock stayed blocked after unlock")
	}
}

func TestCleanReportsDirtyFiles(t *testing.T) {
	r, dir := newTempRepo(t)
	clean, files, err := r.Clean()
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if !clean || len(files) != 0 {
		t.Fatalf("fresh repo: clean=%v files=%v", clean, files)
	}

	writeFile(t, dir, "stray file.md", "x")
	clean, files, err = r.Clean()
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if clean || len(files) != 1 || files[0] != "stray file.md" {
		t.Fatalf("dirty repo: clean=%v files=%v", clean, files)
	}
}

func TestCommitRejectsNoPaths(t *testing.T) {
	r, _ := newTempRepo(t)
	if err := r.Commit(nil, "empty"); err == nil {
		t.Fatal("Commit accepted an empty path list")
	}
}

func TestCommitOnlyCommitsGivenPaths(t *testing.T) {
	r, dir := newTempRepo(t)
	writeFile(t, dir, "notes/one.md", "one\n")
	writeFile(t, dir, "notes/other.md", "other\n")
	gitOut(t, dir, "add", "notes/other.md")

	writeFile(t, dir, "notes/one.md", "one changed\n")
	if err := r.Commit([]string{"notes/one.md"}, "update one"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	if got := gitOut(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "notes/one.md" {
		t.Fatalf("commit touched %q, want only notes/one.md", got)
	}
	if got := gitOut(t, dir, "diff", "--cached", "--name-only"); got != "notes/other.md" {
		t.Fatalf("staged after commit = %q, want notes/other.md still staged", got)
	}
}

func TestCommitStagedDeletion(t *testing.T) {
	r, dir := newTempRepo(t)
	writeFile(t, dir, "notes/gone.md", "bye\n")
	if err := r.Commit([]string{"notes/gone.md"}, "add gone"); err != nil {
		t.Fatalf("Commit add: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "notes/gone.md")); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit([]string{"notes/gone.md"}, "remove gone"); err != nil {
		t.Fatalf("Commit delete: %v", err)
	}
	if got := gitOut(t, dir, "show", "--name-status", "--format=", "HEAD"); got != "D\tnotes/gone.md" {
		t.Fatalf("delete commit = %q, want D notes/gone.md", got)
	}
}

func TestNetworkEnvForcesNoPrompt(t *testing.T) {
	t.Setenv("GIT_TERMINAL_PROMPT", "1")

	env := networkEnv(nil)
	if n := strings.Count(strings.Join(env, "\n"), "GIT_TERMINAL_PROMPT="); n != 1 {
		t.Fatalf("GIT_TERMINAL_PROMPT appears %d times, want 1", n)
	}
	if len(env) == 0 || env[len(env)-1] != "GIT_TERMINAL_PROMPT=0" {
		t.Fatalf("no-prompt default missing: %v", env)
	}

	env = networkEnv([]string{"GIT_TERMINAL_PROMPT=1"})
	if n := strings.Count(strings.Join(env, "\n"), "GIT_TERMINAL_PROMPT="); n != 1 {
		t.Fatalf("caller override duplicated: %v", env)
	}
	if env[len(env)-1] != "GIT_TERMINAL_PROMPT=1" {
		t.Fatalf("caller override lost: %v", env)
	}
}

func TestCloneContextCancelled(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitOut(t, "", "init", "-q", "--bare", "-b", "main", remote)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := CloneContext(ctx, filepath.Join(t.TempDir(), "clone"), "file://"+remote, Ident{Name: "T", Email: "t@e"}, nil)
	if err == nil {
		t.Fatal("cancelled clone succeeded")
	}
}
