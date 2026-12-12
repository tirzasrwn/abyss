package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

// MigrationReport describes what a project→tags migration changed.
type MigrationReport struct {
	Changed  []string // notes whose frontmatter was rewritten
	Untagged []string // notes that had neither tags nor project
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
		fm, _, ok := splitFrontmatter(data)
		if !ok {
			continue
		}
		legacy := legacyProject(fm)
		if len(n.Tags) > 0 && legacy == "" {
			continue // already migrated
		}
		tags := n.Tags
		if len(tags) == 0 {
			tags = []string{"untagged"}
			rep.Untagged = append(rep.Untagged, n.Rel)
		}
		rep.Changed = append(rep.Changed, n.Rel)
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

func legacyProject(fm []byte) string {
	var raw struct {
		Project string `yaml:"project"`
	}
	if err := yaml.Unmarshal(fm, &raw); err != nil {
		return ""
	}
	if p, err := CanonicalTag(raw.Project); err == nil {
		return p
	}
	return ""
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
