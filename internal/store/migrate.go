package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// MigrationChange is one note the migration rewrote.
type MigrationChange struct {
	Rel      string
	Project  string   // old project value, canonical when it was valid
	Tags     []string // resulting tags
	Untagged bool     // no tags or project, so it got the untagged fallback
}

// MigrationReport describes what a project→tags migration changed.
type MigrationReport struct {
	Changed  []string // notes whose frontmatter was rewritten
	Untagged []string // notes that had neither tags nor project
	Notes    []MigrationChange
	DryRun   bool
}

// MigrateTags rewrites legacy notes so they carry tags instead of project. It
// keeps created/updated, body bytes and unknown frontmatter keys intact, and
// makes exactly one commit unless dry is set or nothing needs changing.
func MigrateTags(repo string, git interface {
	Lock() (func(), error)
	Commit(paths []string, msg string) error
}, dry bool) (MigrationReport, error) {
	unlock, err := git.Lock()
	if err != nil {
		return MigrationReport{}, err
	}
	defer unlock()

	notes, err := ListNotes(repo)
	if err != nil {
		return MigrationReport{}, err
	}
	rep := MigrationReport{DryRun: dry}
	var paths []string
	for _, n := range notes {
		path := filepath.Join(repo, filepath.FromSlash(n.Rel))
		data, err := os.ReadFile(path)
		if err != nil {
			return rep, err
		}
		fm, _, _ := splitFrontmatter(data)
		project, hasProject := oldProject(fm)
		if len(n.Tags) > 0 && !hasProject {
			continue // already migrated
		}
		tags := n.Tags
		untagged := false
		if len(tags) == 0 {
			tags = []string{"untagged"}
			untagged = true
			rep.Untagged = append(rep.Untagged, n.Rel)
		}
		rep.Changed = append(rep.Changed, n.Rel)
		rep.Notes = append(rep.Notes, MigrationChange{
			Rel:      n.Rel,
			Project:  project,
			Tags:     tags,
			Untagged: untagged,
		})
		if dry {
			continue
		}
		next := n
		next.Tags = tags
		next.Extra = withoutProject(n.Extra)
		if err := writeNoteFile(repo, next); err != nil {
			return rep, err
		}
		paths = append(paths, n.Rel)
	}
	if dry || len(paths) == 0 {
		return rep, nil
	}
	sort.Strings(paths)
	if err := git.Commit(paths, fmt.Sprintf("migrate: project → tags (%d notes)", len(paths))); err != nil {
		return rep, err
	}
	return rep, nil
}

// oldProject reports the legacy project value and whether the key exists at
// all. Presence matters: an empty or invalid project must still be rewritten
// away even when the note already has tags.
func oldProject(fm []byte) (string, bool) {
	var all map[string]any
	if err := yaml.Unmarshal(fm, &all); err != nil {
		return "", false
	}
	v, ok := all["project"]
	if !ok {
		return "", false
	}
	value := ""
	if v != nil {
		value = strings.TrimSpace(fmt.Sprint(v))
	}
	if canonical, err := CanonicalTag(value); err == nil {
		return canonical, true
	}
	return value, true
}

func withoutProject(extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return nil
	}
	out := make(map[string]any, len(extra))
	for k, v := range extra {
		if k == "project" {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// writeNoteFile is the atomic write shared by mutations and migration.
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
