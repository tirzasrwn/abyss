package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

type Ident struct {
	Name  string
	Email string
}

type Repo struct {
	Dir   string
	Ident Ident

	lockPath string
	mu       sync.Mutex
}

type ConflictError struct {
	Files []string

	cause error
}

func (e *ConflictError) Error() string {
	if len(e.Files) > 0 {
		return "gitx: rebase conflict: " + strings.Join(e.Files, ", ")
	}
	if e.cause != nil {
		return "gitx: sync failed: " + e.cause.Error()
	}
	return "gitx: rebase conflict"
}

func (e *ConflictError) Unwrap() error { return e.cause }

var ErrDirty = errors.New("gitx: worktree has uncommitted changes")

// gitError keeps git's stderr so callers can classify push and pull failures.
type gitError struct {
	args   []string
	stderr string
	err    error
}

func (e *gitError) Error() string {
	msg := "git " + strings.Join(e.args, " ")
	if s := strings.TrimSpace(e.stderr); s != "" {
		return msg + ": " + e.err.Error() + ": " + s
	}
	return msg + ": " + e.err.Error()
}

func (e *gitError) Unwrap() error { return e.err }

func Open(dir string) (*Repo, error) {
	r := &Repo{Dir: dir}
	out, err := r.run("rev-parse", "--is-inside-work-tree")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) != "true" {
		return nil, fmt.Errorf("gitx: %s is not a git work tree", dir)
	}
	if err := r.ensureLockPath(); err != nil {
		return nil, err
	}
	return r, nil
}

func Init(dir, remote string, id Ident, env []string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if _, err := runGit(context.Background(), "", id, false, nil, "init", "-b", "main", dir); err != nil {
		return err
	}
	if remote == "" {
		return nil
	}
	if _, err := runGit(context.Background(), dir, id, false, nil, "remote", "get-url", "origin"); err != nil {
		_, err = runGit(context.Background(), dir, id, false, nil, "remote", "add", "origin", remote)
		return err
	}
	_, err := runGit(context.Background(), dir, id, false, nil, "remote", "set-url", "origin", remote)
	return err
}

func Clone(dir, remote string, id Ident, env []string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	_, err := runGit(context.Background(), "", id, true, env, "clone", remote, dir)
	return err
}

func (r *Repo) Commit(paths []string, msg string) error {
	if len(paths) == 0 {
		return errors.New("gitx: commit needs at least one path")
	}
	add := append([]string{"add", "--"}, paths...)
	if _, err := r.run(add...); err != nil {
		return err
	}
	_, err := r.run("commit", "-m", msg)
	return err
}

func (r *Repo) Tracked(rel string) (bool, error) {
	_, err := r.run("ls-files", "--error-unmatch", "--", rel)
	if err == nil {
		return true, nil
	}
	var ge *gitError
	var ee *exec.ExitError
	if errors.As(err, &ge) && errors.As(ge.err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func (r *Repo) Clean() (bool, []string, error) {
	out, err := r.run("status", "--porcelain", "-z")
	if err != nil {
		return false, nil, err
	}
	var files []string
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		files = append(files, e[3:])
		if e[0] == 'R' || e[0] == 'C' {
			// Rename/copy entries carry the source path in the next field.
			i++
		}
	}
	return len(files) == 0, files, nil
}

func (r *Repo) Sync(ctx context.Context, env []string) error {
	unlock, err := r.Lock()
	if err != nil {
		return err
	}
	defer unlock()

	clean, files, err := r.Clean()
	if err != nil {
		return err
	}
	if !clean {
		return fmt.Errorf("%w: %s", ErrDirty, strings.Join(files, ", "))
	}

	branch, err := r.branch()
	if err != nil {
		return err
	}

	if err := r.pull(ctx, env, branch); err != nil {
		return r.rebaseFailure(err)
	}
	if err := r.push(ctx, env, branch); err != nil {
		if !pushRejected(err) {
			return err
		}
		if err := r.pull(ctx, env, branch); err != nil {
			return r.rebaseFailure(err)
		}
		if err := r.push(ctx, env, branch); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) Lock() (func(), error) {
	r.mu.Lock()
	if err := r.ensureLockPath(); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	f, err := os.OpenFile(r.lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		r.mu.Unlock()
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		r.mu.Unlock()
		return nil, fmt.Errorf("gitx: lock %s: %w", r.lockPath, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			r.mu.Unlock()
		})
	}, nil
}

func (r *Repo) ensureLockPath() error {
	if r.lockPath != "" {
		return nil
	}
	out, err := r.run("rev-parse", "--git-dir")
	if err != nil {
		return err
	}
	gd := strings.TrimSpace(out)
	if gd == "" {
		return fmt.Errorf("gitx: %s: empty git dir", r.Dir)
	}
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(r.Dir, gd)
	}
	gd, err = filepath.Abs(gd)
	if err != nil {
		return err
	}
	r.lockPath = filepath.Join(gd, "abyss.lock")
	return nil
}

func (r *Repo) branch() (string, error) {
	out, err := r.run("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return "", fmt.Errorf("gitx: sync needs a checked-out branch: %w", err)
	}
	branch := strings.TrimSpace(out)
	if branch == "" {
		return "", errors.New("gitx: sync needs a checked-out branch")
	}
	return branch, nil
}

func (r *Repo) hasUpstream() bool {
	_, err := r.run("rev-parse", "--verify", "--quiet", "@{u}")
	return err == nil
}

func (r *Repo) pull(ctx context.Context, env []string, branch string) error {
	args := []string{"pull", "--rebase", "--no-autostash"}
	if !r.hasUpstream() {
		args = append(args, "origin", branch)
	}
	_, err := r.runCtx(ctx, env, true, args...)
	if err == nil || pullSkippable(err) {
		return nil
	}
	return err
}

func (r *Repo) push(ctx context.Context, env []string, branch string) error {
	args := []string{"push"}
	if !r.hasUpstream() {
		args = append(args, "-u", "origin", branch)
	}
	_, err := r.runCtx(ctx, env, true, args...)
	return err
}

func (r *Repo) rebaseFailure(cause error) error {
	var files []string
	if out, err := r.run("diff", "--name-only", "--diff-filter=U"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				files = append(files, line)
			}
		}
	}
	_, _ = r.run("rebase", "--abort")
	return &ConflictError{Files: files, cause: cause}
}

// A pull with no upstream ref (empty remote) is a no-op, not a conflict.
func pullSkippable(err error) bool {
	var ge *gitError
	if !errors.As(err, &ge) {
		return false
	}
	s := strings.ToLower(ge.stderr)
	for _, needle := range []string{
		"couldn't find remote ref",
		"no such ref was fetched",
		"no tracking information",
		"no upstream configured",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func pushRejected(err error) bool {
	var ge *gitError
	if !errors.As(err, &ge) {
		return false
	}
	s := strings.ToLower(ge.stderr)
	for _, needle := range []string{"rejected", "non-fast-forward", "non-fast forward", "fetch first"} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func (r *Repo) run(args ...string) (string, error) {
	return r.runCtx(context.Background(), nil, false, args...)
}

func (r *Repo) runCtx(ctx context.Context, env []string, network bool, args ...string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return runGit(ctx, r.Dir, r.Ident, network, env, args...)
}

// runGit runs git with the pinned identity and hooks disabled. Seatbelts:
// stdin is never connected, so a credential prompt cannot block the caller.
func runGit(ctx context.Context, dir string, id Ident, network bool, env []string, args ...string) (string, error) {
	base := make([]string, 0, len(args)+8)
	if dir != "" {
		base = append(base, "-C", dir)
	}
	base = append(base,
		"-c", "user.name="+id.Name,
		"-c", "user.email="+id.Email,
		"-c", "core.hooksPath=/dev/null",
	)
	base = append(base, args...)

	cmd := exec.CommandContext(ctx, "git", base...)
	if network {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), &gitError{args: args, stderr: stderr.String(), err: err}
	}
	return stdout.String(), nil
}
