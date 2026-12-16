package web

import (
	"net/http"

	"abyss/internal/store"
)

// handlePins lists notes pinned from the home list, in pin order. Pinned paths
// that no longer exist (deleted or renamed) are skipped.
func (s *Server) handlePins(w http.ResponseWriter, r *http.Request) {
	author, raw := parseAuthor(r)
	notes, err := s.Store.List(store.Filter{Author: author})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	byRel := make(map[string]store.Note, len(notes))
	for _, n := range notes {
		byRel[n.Rel] = n
	}
	pins := s.readNotePins()
	pinned := make([]store.Note, 0, len(pins))
	for _, rel := range pins {
		if n, ok := byRel[rel]; ok {
			pinned = append(pinned, n)
		}
	}
	s.renderPage(w, r, s.pins, pageData{
		Title: "pinned notes", Notes: pinned, AuthorFilter: raw, Nav: "pins", NewNote: true,
	})
}
