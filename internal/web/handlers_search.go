package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"abyss/internal/search"
	"abyss/internal/store"
)

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	author, raw := parseAuthor(r)
	var hits []search.Hit
	if q != "" {
		notes, err := s.Store.List(store.Filter{Author: author})
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		hits = s.searchFn(notes, q, 20)
	}
	s.renderPage(w, r, s.search, pageData{Title: "search", Query: q, Hits: hits, AuthorFilter: raw, Nav: "search"})
}

type searchJSON struct {
	Query string           `json:"query"`
	Notes []searchNoteJSON `json:"notes"`
}

type searchNoteJSON struct {
	Rel     string         `json:"rel"`
	Title   string         `json:"title"`
	Tags    []string       `json:"tags"`
	Matches []search.Match `json:"matches"`
}

// handleSearchJSON is the live-search endpoint. It uses the same note set and
// access rules as /search, but returns every matching source line per note.
func (s *Server) handleSearchJSON(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	resp := searchJSON{Query: q, Notes: []searchNoteJSON{}}
	if q != "" {
		author, _ := parseAuthor(r)
		notes, err := s.Store.List(store.Filter{Author: author})
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		for _, h := range search.Matches(notes, q, 10, 100) {
			tags := h.Note.Tags
			if tags == nil {
				tags = []string{}
			}
			matches := h.Matches
			if matches == nil {
				matches = []search.Match{}
			}
			resp.Notes = append(resp.Notes, searchNoteJSON{
				Rel:     h.Note.Rel,
				Title:   h.Note.Title,
				Tags:    tags,
				Matches: matches,
			})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
