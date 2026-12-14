package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"abyss/internal/store"
)

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	author, raw := parseAuthor(r)
	notes, err := s.Store.List(store.Filter{Author: author})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts := store.CountTags(notes)

	sortRecent(notes)

	per := 20
	if v := r.URL.Query().Get("per"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			per = n
		}
	}
	if per < 1 {
		per = 20
	}
	if per > 200 {
		per = 200
	}

	page := 1
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			page = n
		}
	}
	total := len(notes)
	pageCount := (total + per - 1) / per
	if pageCount == 0 {
		pageCount = 1
	}
	if page < 1 {
		page = 1
	}
	if page > pageCount {
		page = pageCount
	}
	start := (page - 1) * per
	end := start + per
	if end > total {
		end = total
	}
	visible := notes[start:end]

	pins := s.readPins()
	top := homeTags(counts, pins, MaxHomeTags)
	data := pageData{
		Title: "notes", Notes: visible, TagCounts: top,
		PinnedTags: pins,
		PinLimit:   MaxHomeTags,
		Page:       page, Per: per, Total: total, PageCount: pageCount,
		Pages:        pageItems(page, pageCount),
		AuthorFilter: raw, Nav: "notes", NewNote: true,
	}
	if page > 1 {
		data.PrevPage = page - 1
	}
	if page < pageCount {
		data.NextPage = page + 1
	}
	s.renderPage(w, r, s.index, data)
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
