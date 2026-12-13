package web

import (
	"abyss/internal/store"
	"errors"
	"net/http"
)

func (s *Server) handleNewForm(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, s.newNote, pageData{
		Title:  "new note",
		Editor: true,
		Author: string(store.Human),
		Tags:   s.tagNames(),
		Nav:    "notes",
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
		Tags:  parseTags(r.PostFormValue("tags")),
		Title: r.PostFormValue("title"),
		Body:  []byte(r.PostFormValue("body")),
		Actor: author,
		Now:   s.Now(),
	}
	note, err := s.Store.Create(opts)
	if errors.Is(err, store.ErrTagsRequired) {
		s.renderPageStatus(w, r, s.newNote, pageData{
			Title:     "new note",
			Editor:    true,
			Author:    string(author),
			TagsText:  r.PostFormValue("tags"),
			FormTitle: opts.Title,
			BodyText:  string(opts.Body),
			Tags:      s.tagNames(),
			Err:       "A note needs at least one tag. Add one, or use \"untagged\" if it has none.",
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
