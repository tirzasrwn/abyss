package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func taggedNote(rel, title string, updated time.Time, tags ...string) store.Note {
	return store.Note{
		Rel: rel, Tags: tags, Title: title, Created: updated, Updated: updated,
		Body: []byte("# " + title), Author: store.Human,
	}
}

func day(d int) time.Time {
	return time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC)
}

func TestTagPageListsOnlyMatchingNotesNewestFirst(t *testing.T) {
	h := newTestServer(
		taggedNote("human/2026/12/a.md", "Alpha", day(11), "web-ui", "go"),
		taggedNote("human/2026/12/b.md", "Beta", day(12), "infra"),
		taggedNote("human/2026/12/c.md", "Gamma", day(10), "web-ui"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/tags/web-ui", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Alpha") || !strings.Contains(body, "Gamma") {
		t.Errorf("tag page missing tagged notes:\n%s", body)
	}
	if strings.Contains(body, "Beta") {
		t.Errorf("tag page listed a note without the tag:\n%s", body)
	}
	// Same-day ties are broken by path, so the both-web-ui notes sort by date.
	if strings.Index(body, "Alpha") > strings.Index(body, "Gamma") {
		t.Errorf("tag page not newest first:\n%s", body)
	}
	for _, want := range []string{"2026-12-11", "human"} {
		if !strings.Contains(body, want) {
			t.Errorf("tag page missing %q:\n%s", want, body)
		}
	}
}

func TestTagPageUnknownIs404(t *testing.T) {
	h := newTestServer(
		taggedNote("human/2026/12/a.md", "Alpha", day(11), "web-ui"),
	).Handler()

	for _, target := range []string{"/tags/nope", "/tags/%21%21%21"} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", target, rec.Code)
		}
	}
}

func TestTagPageRedirectsToCanonicalURL(t *testing.T) {
	h := newTestServer(
		taggedNote("human/2026/12/a.md", "Alpha", day(11), "web-ui"),
	).Handler()

	for _, tc := range []struct{ from, to string }{
		{"/tags/Web%20UI", "/tags/web-ui"},
		{"/tags/Web-UI", "/tags/web-ui"},
	} {
		rec := do(t, h, http.MethodGet, tc.from, "", nil, nil)
		if rec.Code != http.StatusMovedPermanently {
			t.Errorf("%s: status %d, want 301", tc.from, rec.Code)
			continue
		}
		if loc := rec.Header().Get("Location"); loc != tc.to {
			t.Errorf("%s: Location %q, want %q", tc.from, loc, tc.to)
		}
	}

	rec := do(t, h, http.MethodGet, "/tags/web-ui", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Errorf("canonical tag status %d, want 200", rec.Code)
	}
}

func TestIndexIsFlatRecentListWithTagCounts(t *testing.T) {
	h := newTestServer(
		taggedNote("human/2026/12/a.md", "Alpha", day(11), "web-ui", "go"),
		taggedNote("human/2026/12/b.md", "Beta", day(9), "infra"),
		taggedNote("human/2026/12/c.md", "Gamma", day(12), "web-ui"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		if n := strings.Count(body, title); n != 1 {
			t.Errorf("index lists %q %d times, want 1 (flat list):\n%s", title, n, body)
		}
	}
	g, a, b := strings.Index(body, "Gamma"), strings.Index(body, "Alpha"), strings.Index(body, "Beta")
	if !(g < a && a < b) {
		t.Errorf("index not newest first (Gamma, Alpha, Beta):\n%s", body)
	}
	if !strings.Contains(body, `<a class="tag" href="/tags/web-ui">web-ui</a> <span class="count">2</span>`) {
		t.Errorf("index missing web-ui count 2:\n%s", body)
	}
	if !strings.Contains(body, `<a class="tag" href="/tags/infra">infra</a> <span class="count">1</span>`) {
		t.Errorf("index missing infra count 1:\n%s", body)
	}
}

func TestViewChipsLinkToTagPages(t *testing.T) {
	note := taggedNote("human/2026/12/a.md", "Alpha", day(11), "web-ui", "go")
	h := newTestServer(note).Handler()

	rec := do(t, h, http.MethodGet, "/n/"+note.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`href="/tags/web-ui"`, `href="/tags/go"`} {
		if !strings.Contains(body, want) {
			t.Errorf("view missing chip link %q:\n%s", want, body)
		}
	}
}

func TestNewNoteWithNoTagsShows400Hint(t *testing.T) {
	s := newTestServer()
	h := s.Handler()

	rec := postForm(t, h, "/new", map[string]string{
		"tags":  "",
		"title": "Untagged Idea",
		"body":  "hello",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"untagged", "Untagged Idea"} {
		if !strings.Contains(body, want) {
			t.Errorf("400 page missing %q:\n%s", want, body)
		}
	}
	if len(fakeStore(s).notes) != 0 {
		t.Errorf("zero-tag create wrote a note")
	}
}

func TestNewNoteEchoesSubmittedTagsText(t *testing.T) {
	h := newTestServer().Handler()

	rec := postForm(t, h, "/new", map[string]string{
		"tags":  "!!!",
		"title": "Bad Tags",
		"body":  "x",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `value="!!!"`) {
		t.Errorf("form did not echo submitted tags text:\n%s", rec.Body.String())
	}
}
