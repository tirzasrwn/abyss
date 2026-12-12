package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ListNotes walks only human/ and agent/, skipping dot directories and
// collecting .md files, sorted by repo-relative path.
func ListNotes(repo string) ([]Note, error) {
	rels, err := listRels(repo)
	if err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(rels))
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		n, err := Parse(rel, data)
		if err != nil {
			return nil, fmt.Errorf("store: %s: %w", rel, err)
		}
		notes = append(notes, n)
	}
	return notes, nil
}

// Resolve maps a repo-relative path or unique suffix to a note path.
func Resolve(repo, ref string) (string, error) {
	ref = filepath.ToSlash(ref)
	if filepath.IsAbs(ref) || hasDotDot(ref) {
		return "", fmt.Errorf("store: invalid ref %q", ref)
	}
	rels, err := listRels(repo)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, rel := range rels {
		if matchRef(rel, ref) {
			matches = append(matches, rel)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("store: %s: %w", ref, os.ErrNotExist)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%w: %s", ErrAmbiguousRef, strings.Join(matches, ", "))
	}
}

// CountProjects tallies notes per project, sorted by count desc then name.
func CountProjects(notes []Note) []ProjectCount {
	counts := make(map[string]int)
	for _, n := range notes {
		counts[n.Project]++
	}
	out := make([]ProjectCount, 0, len(counts))
	for project, count := range counts {
		out = append(out, ProjectCount{Project: project, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Project < out[j].Project
	})
	return out
}

func listRels(repo string) ([]string, error) {
	var rels []string
	for _, root := range []string{"human", "agent"} {
		dir := filepath.Join(repo, root)
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() {
				if p != dir && strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".md") {
				rel, err := filepath.Rel(repo, p)
				if err != nil {
					return err
				}
				rels = append(rels, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(rels)
	return rels, nil
}

func matchRef(rel, ref string) bool {
	if rel == ref || strings.HasSuffix(rel, "/"+ref) {
		return true
	}
	if !strings.HasSuffix(ref, ".md") {
		return rel == ref+".md" || strings.HasSuffix(rel, "/"+ref+".md")
	}
	return false
}

func hasDotDot(ref string) bool {
	for _, part := range strings.Split(ref, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}
