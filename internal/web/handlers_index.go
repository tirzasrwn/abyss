package web

import (
	"abyss/internal/store"
	"net/http"
	"slices"
	"strings"
)

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	notes, err := s.Store.List(store.Filter{})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, err := s.Store.Tags()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	s.renderPage(w, s.index, pageData{Title: "notes", Groups: groupByTag(notes, counts)})
}

func (s *Server) tagNames() []string {
	counts, err := s.Store.Tags()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(counts))
	for _, pc := range counts {
		names = append(names, pc.Tag)
	}
	slices.Sort(names)
	return names
}

func groupByTag(notes []store.Note, counts []store.TagCount) []projectGroup {
	byName := make(map[string][]store.Note)
	for _, n := range notes {
		name := "(untagged)"
		if len(n.Tags) > 0 {
			name = n.Tags[0]
		}
		byName[name] = append(byName[name], n)
	}

	known := make(map[string]int, len(counts))
	for _, pc := range counts {
		known[pc.Tag] = pc.Count
	}

	groups := make([]projectGroup, 0, len(byName))
	for name, ns := range byName {
		slices.SortFunc(ns, func(a, b store.Note) int {
			if c := b.Updated.Compare(a.Updated); c != 0 {
				return c
			}
			return strings.Compare(a.Rel, b.Rel)
		})
		count, ok := known[name]
		if !ok {
			count = len(ns)
		}
		groups = append(groups, projectGroup{Name: name, Count: count, Notes: ns})
	}

	slices.SortFunc(groups, func(a, b projectGroup) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Name, b.Name)
	})
	return groups
}

// parseTags splits a comma-separated form value; canonicalization happens in
// the store.
