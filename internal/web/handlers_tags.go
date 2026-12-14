package web

import (
	"net/http"
	"net/url"
	"slices"

	"abyss/internal/store"
)

// handleTags lists every tag with its note count.
func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	author, raw := parseAuthor(r)
	notes, err := s.Store.List(store.Filter{Author: author})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.renderPage(w, r, s.tags, pageData{
		Title: "tags", TagCounts: store.CountTags(notes),
		PinnedTags: s.readPins(), PinLimit: MaxHomeTags,
		AuthorFilter: raw, Nav: "tags", NewNote: true,
	})
}

// handleTag lists the notes carrying exactly one canonical tag, newest first.
// A non-canonical URL segment redirects to its canonical form; a tag no note
// carries is a 404.
func (s *Server) handleTag(w http.ResponseWriter, r *http.Request) {
	author, raw := parseAuthor(r)
	rawTag := r.PathValue("tag")
	tag, err := store.CanonicalTag(rawTag)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if tag != rawTag {
		http.Redirect(w, r, authorURL("/tags/"+url.PathEscape(tag), raw), http.StatusMovedPermanently)
		return
	}

	notes, err := s.Store.List(store.Filter{Author: author})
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
	if len(tagged) == 0 && raw == "" {
		http.NotFound(w, r)
		return
	}

	sortRecent(tagged)
	s.renderPage(w, r, s.tag, pageData{Title: "#" + tag, Tag: tag, Notes: tagged, AuthorFilter: raw, Nav: "tags", NewNote: true})
}
