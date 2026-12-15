package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Create writes a new note and commits it. The actor decides the folder:
// agent notes go to agent/, human notes to human/.
func (s *Store) Create(o CreateOpts) (Note, error) {
	if o.Actor != Agent && o.Actor != Human {
		return Note{}, fmt.Errorf("%w: unknown actor %q", ErrNotAllowed, o.Actor)
	}
	tags, err := CanonicalTags(o.Tags)
	if err != nil {
		return Note{}, err
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	title := strings.TrimSpace(o.Title)

	unlock, err := s.git.Lock()
	if err != nil {
		return Note{}, err
	}
	defer unlock()

	slug := Slug(title)
	rel := RelPath(o.Actor, now, slug)
	for i := 2; s.exists(rel); i++ {
		rel = RelPath(o.Actor, now, fmt.Sprintf("%s-%d", slug, i))
	}

	n := Note{
		Rel:     rel,
		Tags:    tags,
		Title:   title,
		Created: now,
		Updated: now,
		Body:    o.Body,
		Author:  o.Actor,
	}
	if err := s.write(n); err != nil {
		return Note{}, err
	}
	if err := s.git.Commit([]string{rel}, "note: add "+rel); err != nil {
		return Note{}, err
	}
	return n, nil
}

// Update replaces a note body after the permission and stale checks.
func (s *Store) Update(w WriteOpts, ref string, body []byte) (Note, error) {
	unlock, err := s.git.Lock()
	if err != nil {
		return Note{}, err
	}
	defer unlock()

	rel, err := Resolve(s.repo, ref)
	if err != nil {
		return Note{}, err
	}
	if err := authorize(w.Actor, rel, w.AllowHuman); err != nil {
		return Note{}, err
	}
	n, err := s.readRel(rel)
	if err != nil {
		return Note{}, err
	}
	if err := staleErr(n, w); err != nil {
		return Note{}, err
	}
	if w.Title != nil {
		title := strings.TrimSpace(*w.Title)
		if title == "" {
			return Note{}, ErrTitleRequired
		}
		n.Title = title
	}
	if w.Tags != nil {
		tags, err := CanonicalTags(w.Tags)
		if err != nil {
			return Note{}, err
		}
		n.Tags = tags
	}
	n.Body = body
	n.Updated = time.Now().UTC()
	if err := s.write(n); err != nil {
		return Note{}, err
	}
	if err := s.git.Commit([]string{rel}, "note: update "+rel); err != nil {
		return Note{}, err
	}
	return n, nil
}

type mergePlan struct {
	rel  string
	note Note
	orig []byte
}

// MergeTag replaces old with new on every note carrying old, in one commit.
// Every affected note is checked before any file is written; a failed write or
// commit restores the original files.
func (s *Store) MergeTag(old, new string, w WriteOpts) ([]string, error) {
	oldTag, err := CanonicalTag(old)
	if err != nil {
		return nil, err
	}
	newTag, err := CanonicalTag(new)
	if err != nil {
		return nil, err
	}
	if oldTag == newTag {
		return nil, fmt.Errorf("store: merge tags: old and new are the same tag %q", oldTag)
	}
	if w.Actor != Agent && w.Actor != Human {
		return nil, fmt.Errorf("%w: unknown actor %q", ErrNotAllowed, w.Actor)
	}

	unlock, err := s.git.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	notes, err := ListNotes(s.repo)
	if err != nil {
		return nil, err
	}
	var affected []Note
	for _, n := range notes {
		if !hasTag(n.Tags, oldTag) {
			continue
		}
		if err := authorize(w.Actor, n.Rel, w.AllowHuman); err != nil {
			return nil, err
		}
		affected = append(affected, n)
	}
	rels := make([]string, len(affected))
	for i, n := range affected {
		rels[i] = n.Rel
	}
	if w.DryRun || len(affected) == 0 {
		return rels, nil
	}

	now := time.Now().UTC()
	plans := make([]mergePlan, 0, len(affected))
	for _, n := range affected {
		orig, err := os.ReadFile(filepath.Join(s.repo, filepath.FromSlash(n.Rel)))
		if err != nil {
			return nil, err
		}
		tags := make([]string, 0, len(n.Tags))
		for _, t := range n.Tags {
			if t == oldTag {
				t = newTag
			}
			tags = append(tags, t)
		}
		canon, err := CanonicalTags(tags)
		if err != nil {
			return nil, err
		}
		n.Tags = canon
		n.Updated = now
		plans = append(plans, mergePlan{rel: n.Rel, note: n, orig: orig})
	}

	for i := range plans {
		if err := s.write(plans[i].note); err != nil {
			if rerr := restoreMergeFiles(s.repo, plans[:i]); rerr != nil {
				return nil, fmt.Errorf("%w (restore failed: %v)", err, rerr)
			}
			return nil, err
		}
	}
	if err := s.git.Commit(rels, fmt.Sprintf("tag: merge %s into %s", oldTag, newTag)); err != nil {
		if rerr := restoreMergeFiles(s.repo, plans); rerr != nil {
			return nil, fmt.Errorf("%w (restore failed: %v)", err, rerr)
		}
		return nil, err
	}
	return rels, nil
}

func restoreMergeFiles(repo string, plans []mergePlan) error {
	var first error
	for _, p := range plans {
		path := filepath.Join(repo, filepath.FromSlash(p.rel))
		if err := os.WriteFile(path, p.orig, 0o644); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Delete removes a note that git tracks, so history always keeps a copy.
func (s *Store) Delete(w WriteOpts, ref string) error {
	unlock, err := s.git.Lock()
	if err != nil {
		return err
	}
	defer unlock()

	rel, err := Resolve(s.repo, ref)
	if err != nil {
		return err
	}
	if err := authorize(w.Actor, rel, w.AllowHuman); err != nil {
		return err
	}
	n, err := s.readRel(rel)
	if err != nil {
		return err
	}
	if err := staleErr(n, w); err != nil {
		return err
	}
	tracked, err := s.git.Tracked(rel)
	if err != nil {
		return err
	}
	if !tracked {
		return fmt.Errorf("%w: %s", ErrUntracked, rel)
	}
	if err := os.Remove(filepath.Join(s.repo, filepath.FromSlash(rel))); err != nil {
		return err
	}
	return s.git.Commit([]string{rel}, "note: delete "+rel)
}

func authorize(a Actor, rel string, allowHuman bool) error {
	switch a {
	case Human:
		return nil
	case Agent:
		if actorFromRel(rel) == Human && !allowHuman {
			return fmt.Errorf("%w: agent may not write human/ notes without --allow-human-write", ErrNotAllowed)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown actor %q", ErrNotAllowed, a)
	}
}

func staleErr(n Note, w WriteOpts) error {
	if w.Force || w.IfUpdated.IsZero() {
		return nil
	}
	if !n.Updated.Equal(w.IfUpdated) {
		return fmt.Errorf("%w: on disk %s, editor loaded %s; reread or pass --force",
			ErrStale, n.Updated.Format(time.RFC3339), w.IfUpdated.Format(time.RFC3339))
	}
	return nil
}

func (s *Store) readRel(rel string) (Note, error) {
	data, err := os.ReadFile(filepath.Join(s.repo, filepath.FromSlash(rel)))
	if err != nil {
		return Note{}, err
	}
	return Parse(rel, data)
}

func (s *Store) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(s.repo, filepath.FromSlash(rel)))
	return err == nil
}

func (s *Store) write(n Note) error { return writeNoteFile(s.repo, n) }

// writeNoteFile writes a note atomically (temp file + rename).
func writeNoteFile(repo string, n Note) error {
	path := filepath.Join(repo, filepath.FromSlash(n.Rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".abyss-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(n.Format()); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
