package gitx

import (
	"context"
	"errors"
)

type Ident struct {
	Name  string
	Email string
}

type Repo struct {
	Dir   string
	Ident Ident
}

type ConflictError struct {
	Files []string
}

func (e *ConflictError) Error() string { return "gitx: rebase conflict" }

var ErrDirty = errors.New("gitx: worktree has uncommitted changes")

func Open(dir string) (*Repo, error) { return &Repo{Dir: dir}, nil }

func Init(dir, remote string, id Ident, env []string) error {
	return errors.New("gitx: not implemented")
}

func Clone(dir, remote string, id Ident, env []string) error {
	return errors.New("gitx: not implemented")
}

func (r *Repo) Commit(paths []string, msg string) error { return errors.New("gitx: not implemented") }

func (r *Repo) Tracked(rel string) (bool, error) { return false, errors.New("gitx: not implemented") }

func (r *Repo) Clean() (bool, []string, error) {
	return false, nil, errors.New("gitx: not implemented")
}

func (r *Repo) Sync(ctx context.Context, env []string) error {
	return errors.New("gitx: not implemented")
}

func (r *Repo) Lock() (func(), error) { return func() {}, errors.New("gitx: not implemented") }
