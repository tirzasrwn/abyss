package web

import (
	"net/http"
	"slices"
	"strings"

	"abyss/internal/store"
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

	sortRecent(notes)
	top := counts
	more := false
	if len(top) > 12 {
		top = top[:12]
		more = true
	}
	s.renderPage(w, s.index, pageData{Title: "notes", Notes: notes, TagCounts: top, TagMore: more})
}

// sortRecent orders notes newest first, path breaking ties so the list is
// stable across calls.
func sortRecent(notes []store.Note) {
	slices.SortFunc(notes, func(a, b store.Note) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return strings.Compare(a.Rel, b.Rel)
	})
}

// tagNames lists existing tag slugs for the form datalist, alphabetically.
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
