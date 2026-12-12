package web

import (
	"abyss/internal/search"
	"abyss/internal/store"
	"net/http"
	"strings"
)

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var hits []search.Hit
	if q != "" {
		notes, err := s.Store.List(store.Filter{})
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		hits = s.searchFn(notes, q, 20)
	}
	s.renderPage(w, s.search, pageData{Title: "search", Query: q, Hits: hits})
}
