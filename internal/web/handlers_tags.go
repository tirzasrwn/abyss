package web

import (
	"net/http"
	"net/url"
	"slices"

	"abyss/internal/store"
)

// handleTags lists every tag with its note count.
func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	counts, err := s.Store.Tags()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.renderPage(w, s.tags, pageData{Title: "tags", TagCounts: counts})
}

// handleTag lists the notes carrying exactly one canonical tag, newest first.
// A non-canonical URL segment redirects to its canonical form; a tag no note
// carries is a 404.
func (s *Server) handleTag(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("tag")
	tag, err := store.CanonicalTag(raw)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if tag != raw {
		http.Redirect(w, r, "/tags/"+url.PathEscape(tag), http.StatusMovedPermanently)
		return
	}

	notes, err := s.Store.List(store.Filter{})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	tagged := make([]store.Note, 0, len(notes))
	for _, n := range notes {
		if slices.Contains(n.Tags, tag) {
			tagged = append(tagged, n)
		}
	}
	if len(tagged) == 0 {
		http.NotFound(w, r)
		return
	}

	sortRecent(tagged)
	s.renderPage(w, s.tag, pageData{Title: "#" + tag, Tag: tag, Notes: tagged})
}
