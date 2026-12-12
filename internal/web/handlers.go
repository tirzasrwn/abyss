package web

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/yuin/goldmark"

	"abyss/internal/search"
	"abyss/internal/store"
)

// renderMarkdown converts note bodies with goldmark. Raw HTML is left
// disabled (no html.WithUnsafe), so hostile markup is dropped, never executed.
func renderMarkdown(body []byte) template.HTML {
	var buf bytes.Buffer
	if err := goldmark.New().Convert(body, &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(string(body)))
	}
	return template.HTML(buf.String())
}

type pageData struct {
	Title  string
	Query  string
	Groups []projectGroup
	Note   *store.Note
	Body   template.HTML
	Hits   []search.Hit
}

type projectGroup struct {
	Name  string
	Count int
	Notes []store.Note
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	notes, err := s.Store.List(store.Filter{})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, err := s.Store.Projects()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	renderPage(w, s.index, pageData{Title: "notes", Groups: groupByProject(notes, counts)})
}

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
	renderPage(w, s.search, pageData{Title: "search", Query: q, Hits: hits})
}

func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if note.Title == "" {
		note.Title = strings.TrimSuffix(path.Base(rel), ".md")
	}
	renderPage(w, s.view, pageData{Title: note.Title, Note: &note, Body: renderMarkdown(note.Body)})
}

func renderPage(w http.ResponseWriter, tmpl *template.Template, data pageData) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

// groupByProject orders notes into project groups, newest first inside each
// group, with counts taken from Projects and ordered by size then name.
func groupByProject(notes []store.Note, counts []store.ProjectCount) []projectGroup {
	byName := make(map[string][]store.Note)
	for _, n := range notes {
		name := n.Project
		if name == "" {
			name = "(none)"
		}
		byName[name] = append(byName[name], n)
	}

	known := make(map[string]int, len(counts))
	for _, pc := range counts {
		known[pc.Project] = pc.Count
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
