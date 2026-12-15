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
	Tags    []string
	Title   string
	Created time.Time
	Updated time.Time
	Body    []byte
	Author  Actor
	// Extra holds frontmatter keys this package does not model, so a write or
	// migration never drops them.
	Extra map[string]any
}

type Filter struct {
	Tag    string
	Author Actor
}

type TagCount struct {
	Tag   string
	Count int
}

type CreateOpts struct {
	Tags       []string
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
	// DryRun makes bulk operations validate and report without writing.
	DryRun bool
	// Tags replaces the note's tags when non-nil; nil keeps them.
	Tags []string
	// Title replaces the note title when non-nil.
	Title *string
}

var (
	ErrTagsRequired  = errors.New("store: at least one tag is required")
	ErrTitleRequired = errors.New("store: title is required")
	ErrNotAllowed    = errors.New("store: not allowed")
	ErrStale         = errors.New("store: note changed since it was read")
	ErrUntracked     = errors.New("store: note is not tracked by git")
	ErrAmbiguousRef  = errors.New("store: ambiguous ref")
)

type Store struct {
	repo string
	git  *gitx.Repo
}

func Open(repo string, git *gitx.Repo) (*Store, error) {
	return &Store{repo: repo, git: git}, nil
}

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
		if f.Tag != "" && !hasTag(n.Tags, f.Tag) {
			continue
		}
		if f.Author != "" && n.Author != f.Author {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// Tags lists every tag with its note count.
func (s *Store) Tags() ([]TagCount, error) {
	notes, err := ListNotes(s.repo)
	if err != nil {
		return nil, err
	}
	return CountTags(notes), nil
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}
