package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"abyss/internal/config"
	"abyss/internal/store"
)

func newServerWith(f *fakeNotes) *Server {
	s := New(config.Config{Addr: "127.0.0.1:7777"}, f, nil, nil)
	s.searchFn = simpleSearch
	return s
}

func TestSaveReplacesTags(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-t.md", "alpha", "T", "body")
	fake := &fakeNotes{notes: []store.Note{note}}
	h := newServerWith(fake).Handler()
	form := url.Values{"body": {"body"}, "tags": {"Beta, alpha"}, "updated": {note.Updated.Format("2006-01-02T15:04:05Z07:00")}}
	rec := do(t, h, http.MethodPost, "/n/"+note.Rel, "", strings.NewReader(form.Encode()), map[string]string{
		"Origin": "http://127.0.0.1:7777", "Content-Type": "application/x-www-form-urlencoded",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := fake.notes[0].Tags; len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("tags = %v, want [alpha beta]", got)
	}
}

func TestSaveBlankTagsKeepsNote(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-t.md", "alpha", "T", "body")
	fake := &fakeNotes{notes: []store.Note{note}}
	h := newServerWith(fake).Handler()
	form := url.Values{"body": {"changed"}, "tags": {""}, "updated": {note.Updated.Format("2006-01-02T15:04:05Z07:00")}}
	rec := do(t, h, http.MethodPost, "/n/"+note.Rel, "", strings.NewReader(form.Encode()), map[string]string{
		"Origin": "http://127.0.0.1:7777", "Content-Type": "application/x-www-form-urlencoded",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "untagged") {
		t.Fatalf("no untagged hint: %s", rec.Body.String())
	}
	if string(fake.notes[0].Body) != "body" {
		t.Fatalf("body changed despite refusal: %q", fake.notes[0].Body)
	}
}

func TestSaveTitle(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-t.md", "alpha", "Old", "body")
	fake := &fakeNotes{notes: []store.Note{note}}
	h := newServerWith(fake).Handler()
	form := url.Values{"body": {"body"}, "title": {"New title"}, "updated": {note.Updated.Format("2006-01-02T15:04:05Z07:00")}}
	rec := do(t, h, http.MethodPost, "/n/"+note.Rel, "", strings.NewReader(form.Encode()), map[string]string{
		"Origin": "http://127.0.0.1:7777", "Content-Type": "application/x-www-form-urlencoded",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if fake.notes[0].Title != "New title" {
		t.Fatalf("title = %q", fake.notes[0].Title)
	}
}

func TestSaveBlankTitleRefused(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-t.md", "alpha", "Old", "body")
	fake := &fakeNotes{notes: []store.Note{note}}
	h := newServerWith(fake).Handler()
	form := url.Values{"body": {"body"}, "title": {"  "}, "updated": {note.Updated.Format("2006-01-02T15:04:05Z07:00")}}
	rec := do(t, h, http.MethodPost, "/n/"+note.Rel, "", strings.NewReader(form.Encode()), map[string]string{
		"Origin": "http://127.0.0.1:7777", "Content-Type": "application/x-www-form-urlencoded",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "title is required") {
		t.Fatalf("missing title error: %s", rec.Body.String())
	}
}
