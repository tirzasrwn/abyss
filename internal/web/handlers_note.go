package web

import (
	"abyss/internal/search"
	"abyss/internal/store"
	"errors"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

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
	if trimmed, ok := strings.CutSuffix(rel, "/history"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleHistoryList(w, r, trimmed)
		return
	}
	if idx := strings.LastIndex(rel, "/history/"); idx > 0 {
		noteRel, rev := rel[:idx], rel[idx+len("/history/"):]
		if rev != "" && !strings.Contains(rev, "/") && safeRef(noteRel) {
			s.handleHistoryDiff(w, r, noteRel, rev)
			return
		}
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
	body := renderMarkdown(note.Rel, note.Body)
	_, raw := parseAuthor(r)
	notes, err := s.Store.List(store.Filter{})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	var backlinks []store.Note
	for _, n := range notes {
		if n.Rel != note.Rel && strings.Contains(string(n.Body), note.Rel) {
			backlinks = append(backlinks, n)
		}
	}
	sort.Slice(backlinks, func(i, j int) bool { return backlinks[i].Rel < backlinks[j].Rel })
	s.renderPage(w, r, s.view, pageData{
		Title:        note.Title,
		Note:         &note,
		NotePage:     true,
		Body:         body,
		HasH1:        strings.Contains(string(body), "<h1"),
		Query:        r.URL.Query().Get("q"),
		Rel:          note.Rel,
		AuthorFilter: raw,
		Nav:          "notes",
		Backlinks:    backlinks,
		Related:      search.Related(notes, note, 5),
	})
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
	_, raw := parseAuthor(r)
	s.renderPage(w, r, s.editor, pageData{
		Title:        "edit " + note.Title,
		Editor:       true,
		Note:         &note,
		Rel:          note.Rel,
		BodyText:     string(note.Body),
		Updated:      note.Updated.Format(time.RFC3339),
		TagsText:     strings.Join(note.Tags, ", "),
		FormTitle:    note.Title,
		Tags:         s.tagNames(),
		AuthorFilter: raw,
		Nav:          "notes",
	})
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
	if trimmed, ok := strings.CutSuffix(rel, "/restore"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleRestore(w, r, trimmed)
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
	tagsText := r.PostFormValue("tags")
	var tags []string
	if r.PostForm.Has("tags") {
		tags = parseTags(tagsText)
	}

	opts := store.WriteOpts{Actor: store.Human, IfUpdated: updated, Force: force, Tags: tags}
	titleText := r.PostFormValue("title")
	if r.PostForm.Has("title") {
		opts.Title = &titleText
	}
	note, err := s.Store.Update(opts, rel, body)
	if errors.Is(err, store.ErrTagsRequired) || errors.Is(err, store.ErrTitleRequired) {
		current, readErr := s.Store.ReadActor(store.Human, rel)
		if readErr != nil {
			http.NotFound(w, r)
			return
		}
		msg := "at least one tag is required; use untagged if unsure"
		if errors.Is(err, store.ErrTitleRequired) {
			msg = "title is required"
		}
		s.renderPageStatus(w, r, s.editor, pageData{
			Title:     "edit " + current.Title,
			Editor:    true,
			Note:      &current,
			Rel:       rel,
			BodyText:  string(body),
			Updated:   r.PostFormValue("updated"),
			TagsText:  tagsText,
			FormTitle: titleText,
			Tags:      s.tagNames(),
			Err:       msg,
		}, http.StatusBadRequest)
		return
	}
	if errors.Is(err, store.ErrStale) {
		s.renderConflict(w, r, rel, r.PostFormValue("updated"), string(body))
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
	_, filter := parseAuthor(r)
	http.Redirect(w, r, authorURL("/n/"+note.Rel, filter), http.StatusSeeOther)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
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
		s.renderDeleteConflict(w, r, rel, r.PostFormValue("updated"))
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
	_, filter := parseAuthor(r)
	http.Redirect(w, r, authorURL("/", filter), http.StatusSeeOther)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	rel := r.PostFormValue("rel")
	if !safeRef(rel) {
		rel = ""
	}
	_, _ = w.Write([]byte(renderMarkdown(rel, []byte(r.PostFormValue("body")))))
}
