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
	"time"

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

	// Editor and form state.
	Editor    bool
	Rel       string
	BodyText  string
	Updated   string
	Projects  []string
	Author    string
	Project   string
	FormTitle string
	Err       string

	// Header sync status.
	SyncAt    string
	SyncState string
	SyncErr   string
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

	s.renderPage(w, s.index, pageData{Title: "notes", Groups: groupByProject(notes, counts)})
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
	s.renderPage(w, s.search, pageData{Title: "search", Query: q, Hits: hits})
}

func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	if trimmed, ok := strings.CutSuffix(rel, "/edit"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleEdit(w, r, trimmed)
		return
	}
	if !safeRef(rel) {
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
	s.renderPage(w, s.view, pageData{Title: note.Title, Note: &note, Body: renderMarkdown(note.Body)})
}

func (s *Server) handleEdit(w http.ResponseWriter, r *http.Request, rel string) {
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.renderPage(w, s.editor, pageData{
		Title:    "edit " + note.Title,
		Editor:   true,
		Note:     &note,
		Rel:      note.Rel,
		BodyText: string(note.Body),
		Updated:  note.Updated.Format(time.RFC3339),
		Projects: s.projectNames(),
	})
}

func (s *Server) handleNewForm(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, s.newNote, pageData{
		Title:    "new note",
		Editor:   true,
		Author:   string(store.Human),
		Projects: s.projectNames(),
	})
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	author := store.Human
	if r.PostFormValue("author") == string(store.Agent) {
		author = store.Agent
	}
	opts := store.CreateOpts{
		Project: r.PostFormValue("project"),
		Title:   r.PostFormValue("title"),
		Body:    []byte(r.PostFormValue("body")),
		Actor:   author,
		Now:     s.Now(),
	}
	note, err := s.Store.Create(opts)
	if errors.Is(err, store.ErrProjectRequired) {
		s.renderPageStatus(w, s.newNote, pageData{
			Title:     "new note",
			Editor:    true,
			Author:    string(author),
			Project:   opts.Project,
			FormTitle: opts.Title,
			BodyText:  string(opts.Body),
			Projects:  s.projectNames(),
			Err:       err.Error(),
		}, http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/n/"+note.Rel+"/edit", http.StatusSeeOther)
}

func (s *Server) handleNotePost(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	if trimmed, ok := strings.CutSuffix(rel, "/delete"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleDelete(w, r, trimmed)
		return
	}
	if !safeRef(rel) {
		http.NotFound(w, r)
		return
	}
	s.handleSave(w, r, rel)
}

// safeRef rejects anything that is not a repo-relative markdown note path, so
// URL-encoded traversal never reaches the store.
func safeRef(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) {
		return false
	}
	if !strings.HasSuffix(rel, ".md") {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	body := []byte(r.PostFormValue("body"))
	updated, ok := parseUpdated(r.PostFormValue("updated"))
	if !ok {
		http.Error(w, "bad request: updated is missing or not RFC3339", http.StatusBadRequest)
		return
	}
	force := r.PostFormValue("force") != ""

	note, err := s.Store.Update(store.WriteOpts{
		Actor: store.Human, IfUpdated: updated, Force: force,
	}, rel, body)
	if errors.Is(err, store.ErrStale) {
		s.renderConflict(w, rel, r.PostFormValue("updated"), string(body))
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/n/"+note.Rel, http.StatusSeeOther)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.PostFormValue("confirm") == "" {
		http.Error(w, "delete needs confirmation", http.StatusBadRequest)
		return
	}
	updated, ok := parseUpdated(r.PostFormValue("updated"))
	if !ok {
		http.Error(w, "bad request: updated is missing or not RFC3339", http.StatusBadRequest)
		return
	}
	force := r.PostFormValue("force") != ""

	err := s.Store.Delete(store.WriteOpts{
		Actor: store.Human, IfUpdated: updated, Force: force,
	}, rel)
	if errors.Is(err, store.ErrStale) {
		s.renderDeleteConflict(w, rel, r.PostFormValue("updated"))
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderMarkdown([]byte(r.PostFormValue("body")))))
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	_ = s.runSync(r.Context())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderConflict(w http.ResponseWriter, rel, rawUpdated, body string) {
	data := pageData{
		Title:    "note changed",
		Rel:      rel,
		BodyText: body,
		Updated:  rawUpdated,
		Err:      "This note changed on disk since you opened it. Copy your text or tick force to overwrite.",
	}
	s.renderPageStatus(w, s.conflict, data, http.StatusConflict)
}

// renderDeleteConflict is the stale-delete page. Its form targets the delete
// route (not save) and requires force, so "delete anyway" never writes a body.
func (s *Server) renderDeleteConflict(w http.ResponseWriter, rel, rawUpdated string) {
	data := pageData{
		Title:   "note changed",
		Rel:     rel,
		Updated: rawUpdated,
		Err:     "This note changed on disk since you opened it. Deleting anyway discards the version on disk.",
	}
	s.renderPageStatus(w, s.deleteConflict, data, http.StatusConflict)
}

func parseUpdated(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (s *Server) projectNames() []string {
	counts, err := s.Store.Projects()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(counts))
	for _, pc := range counts {
		names = append(names, pc.Project)
	}
	slices.Sort(names)
	return names
}

func (s *Server) renderPage(w http.ResponseWriter, tmpl *template.Template, data pageData) {
	s.renderPageStatus(w, tmpl, data, 0)
}

func (s *Server) renderPageStatus(w http.ResponseWriter, tmpl *template.Template, data pageData, status int) {
	at, state, errText := s.syncStatus()
	if !at.IsZero() {
		data.SyncAt = at.Format("2006-01-02 15:04")
	}
	data.SyncState = state
	data.SyncErr = errText

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status != 0 {
		w.WriteHeader(status)
	}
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
