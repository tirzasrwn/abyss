package store

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"abyss/internal/gitx"
)

type Actor string

const (
	Agent Actor = "agent"
	Human Actor = "human"
)

// Note is one markdown note in the repo.
type Note struct {
	Rel     string
	Project string
	Title   string
	Created time.Time
	Updated time.Time
	Body    []byte
	Author  Actor
}

type Filter struct {
	Project string
	Author  Actor
}

type ProjectCount struct {
	Project string
	Count   int
}

type CreateOpts struct {
	Project    string
	Title      string
	Body       []byte
	Actor      Actor
	AllowHuman bool
	Now        time.Time
}

type WriteOpts struct {
	Actor      Actor
	AllowHuman bool
	IfUpdated  time.Time
	Force      bool
}

var (
	ErrProjectRequired = errors.New("store: project is required")
	ErrNotAllowed      = errors.New("store: not allowed")
	ErrStale           = errors.New("store: note changed since it was read")
	ErrUntracked       = errors.New("store: note is not tracked by git")
	ErrAmbiguousRef    = errors.New("store: ambiguous ref")
)

type Store struct {
	repo string
	git  *gitx.Repo
}

func Open(repo string, git *gitx.Repo) (*Store, error) {
	return &Store{repo: repo, git: git}, nil
}

func (s *Store) Create(o CreateOpts) (Note, error) { return Note{}, ErrNotAllowed }

func (s *Store) Update(w WriteOpts, ref string, body []byte) (Note, error) {
	return Note{}, ErrNotAllowed
}

func (s *Store) Delete(w WriteOpts, ref string) error { return ErrNotAllowed }

func (s *Store) ReadActor(a Actor, ref string) (Note, error) {
	rel, err := Resolve(s.repo, ref)
	if err != nil {
		return Note{}, err
	}
	data, err := os.ReadFile(filepath.Join(s.repo, filepath.FromSlash(rel)))
	if err != nil {
		return Note{}, err
	}
	return Parse(rel, data)
}

func (s *Store) List(f Filter) ([]Note, error) {
	notes, err := ListNotes(s.repo)
	if err != nil {
		return nil, err
	}
	out := notes[:0]
	for _, n := range notes {
		if f.Project != "" && n.Project != f.Project {
			continue
		}
		if f.Author != "" && n.Author != f.Author {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

func (s *Store) Projects() ([]ProjectCount, error) {
	notes, err := ListNotes(s.repo)
	if err != nil {
		return nil, err
	}
	return CountProjects(notes), nil
}
