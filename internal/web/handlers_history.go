package web

import (
	"errors"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"

	"abyss/internal/store"
)

type historyCommitView struct {
	Hash    string
	Short   string
	Author  string
	Date    string
	Subject string
}

type diffLine struct {
	Class string
	Sign  string
	Text  string
}

var hexRev = regexp.MustCompile(`^[0-9a-fA-F]{4,40}$`)

func validRev(rev string) bool { return hexRev.MatchString(rev) }

func (s *Server) noteForHistory(w http.ResponseWriter, r *http.Request, rel string) (store.Note, bool) {
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return note, false
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return note, false
	}
	if note.Title == "" {
		note.Title = strings.TrimSuffix(path.Base(rel), ".md")
	}
	return note, true
}

func (s *Server) handleHistoryList(w http.ResponseWriter, r *http.Request, rel string) {
	note, ok := s.noteForHistory(w, r, rel)
	if !ok {
		return
	}
	var views []historyCommitView
	if s.Repo != nil {
		commits, err := s.Repo.History(rel)
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		for _, c := range commits {
			date := ""
			if !c.Date.IsZero() {
				date = c.Date.Format("2006-01-02 15:04")
			}
			views = append(views, historyCommitView{
				Hash: c.Hash, Short: c.Short, Author: c.Author, Date: date, Subject: c.Subject,
			})
		}
	}
	_, filter := parseAuthor(r)
	s.renderPage(w, r, s.history, pageData{
		Title:        "history " + note.Title,
		Note:         &note,
		Rel:          rel,
		Commits:      views,
		AuthorFilter: filter,
		Nav:          "notes",
	})
}

func (s *Server) handleHistoryDiff(w http.ResponseWriter, r *http.Request, rel, rev string) {
	if !validRev(rev) {
		http.NotFound(w, r)
		return
	}
	note, ok := s.noteForHistory(w, r, rel)
	if !ok {
		return
	}
	if s.Repo == nil {
		http.NotFound(w, r)
		return
	}
	diff, err := s.Repo.Show(rev, rel)
	if err != nil || strings.TrimSpace(diff) == "" {
		http.NotFound(w, r)
		return
	}
	_, filter := parseAuthor(r)
	s.renderPage(w, r, s.diff, pageData{
		Title:        "diff " + note.Title,
		Note:         &note,
		Rel:          rel,
		Rev:          rev,
		Diff:         parseDiff(diff),
		AuthorFilter: filter,
		Nav:          "notes",
	})
}

func parseDiff(diff string) []diffLine {
	diff = strings.TrimSuffix(diff, "\n")
	lines := strings.Split(diff, "\n")
	out := make([]diffLine, 0, len(lines))
	inHunk := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"):
			inHunk = true
			out = append(out, diffLine{Class: "diff-hunk", Text: line})
		case strings.HasPrefix(line, "diff --git"):
			inHunk = false
			out = append(out, diffLine{Class: "diff-meta", Text: line})
		case !inHunk && (strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---")):
			out = append(out, diffLine{Class: "diff-meta", Text: line})
		case strings.HasPrefix(line, "+"):
			out = append(out, diffLine{Class: "diff-add", Sign: "+", Text: line[1:]})
		case strings.HasPrefix(line, "-"):
			out = append(out, diffLine{Class: "diff-del", Sign: "-", Text: line[1:]})
		default:
			out = append(out, diffLine{Class: "diff-ctx", Sign: " ", Text: line})
		}
	}
	return out
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	rev := r.PostFormValue("rev")
	if !validRev(rev) {
		http.Error(w, "bad request: invalid rev", http.StatusBadRequest)
		return
	}
	updated, ok := parseUpdated(r.PostFormValue("updated"))
	if !ok {
		http.Error(w, "bad request: updated is missing or not RFC3339", http.StatusBadRequest)
		return
	}
	if _, ok := s.noteForHistory(w, r, rel); !ok {
		return
	}
	if s.Repo == nil {
		http.NotFound(w, r)
		return
	}
	data, err := s.Repo.FileAt(rev, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	prev, err := store.Parse(rel, data)
	if err != nil {
		http.Error(w, "bad request: revision frontmatter is not parseable", http.StatusBadRequest)
		return
	}
	if len(prev.Tags) == 0 {
		http.Error(w, "bad request: revision has no tags to restore", http.StatusBadRequest)
		return
	}
	opts := store.WriteOpts{Actor: store.Human, IfUpdated: updated, Tags: prev.Tags}
	if strings.TrimSpace(prev.Title) != "" {
		title := prev.Title
		opts.Title = &title
	}
	note, err := s.Store.Update(opts, rel, prev.Body)
	switch {
	case errors.Is(err, store.ErrStale):
		http.Error(w, "note changed on disk since this page was loaded", http.StatusConflict)
		return
	case errors.Is(err, store.ErrTagsRequired), errors.Is(err, store.ErrTitleRequired):
		http.Error(w, "bad request: restored revision is missing required title or tags", http.StatusBadRequest)
		return
	case errors.Is(err, os.ErrNotExist):
		http.NotFound(w, r)
		return
	case err != nil:
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	_, filter := parseAuthor(r)
	http.Redirect(w, r, authorURL("/n/"+note.Rel, filter), http.StatusSeeOther)
}
