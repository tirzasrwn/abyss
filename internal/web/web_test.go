package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/search"
	"abyss/internal/store"
)

type fakeNotes struct {
	notes []store.Note
	err   error
}

func (f *fakeNotes) List(store.Filter) ([]store.Note, error) { return f.notes, f.err }

func (f *fakeNotes) ReadActor(_ store.Actor, rel string) (store.Note, error) {
	for _, n := range f.notes {
		if n.Rel == rel {
			return n, nil
		}
	}
	return store.Note{}, os.ErrNotExist
}

func (f *fakeNotes) Projects() ([]store.ProjectCount, error) {
	counts := map[string]int{}
	for _, n := range f.notes {
		counts[n.Project]++
	}
	out := make([]store.ProjectCount, 0, len(counts))
	for p, c := range counts {
		out = append(out, store.ProjectCount{Project: p, Count: c})
	}
	return out, f.err
}

// simpleSearch keeps the web tests independent of internal/search, which is
// implemented by a separate task. It matches every token in path+title+body.
func simpleSearch(notes []store.Note, q string, limit int) []search.Hit {
	tokens := strings.Fields(strings.ToLower(q))
	if len(tokens) == 0 {
		return nil
	}
	var hits []search.Hit
	for _, n := range notes {
		haystack := strings.ToLower(n.Rel + " " + n.Title + " " + n.Project + " " + string(n.Body))
		ok := true
		for _, tok := range tokens {
			if !strings.Contains(haystack, tok) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		hits = append(hits, search.Hit{Note: n, Score: 10, Snippet: snippet(string(n.Body), tokens[0])})
	}
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func snippet(body, token string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(strings.ToLower(line), token) {
			if len(line) > 160 {
				line = line[:160]
			}
			return line
		}
	}
	return ""
}

func testNote(rel, project, title, body string) store.Note {
	ts := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	return store.Note{
		Rel: rel, Project: project, Title: title,
		Created: ts, Updated: ts, Body: []byte(body), Author: store.Human,
	}
}

func newTestServer(notes ...store.Note) *Server {
	s := New(config.Config{Addr: "127.0.0.1:7777"}, &fakeNotes{notes: notes}, nil, nil)
	s.searchFn = simpleSearch
	return s
}

func do(t *testing.T, h http.Handler, method, target, host string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	if host == "" {
		host = "127.0.0.1:7777"
	}
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestIndexListsNotes(t *testing.T) {
	h := newTestServer(
		testNote("human/2026/12/2026-12-12-deploy.md", "web-ui", "Deploy Notes", "# Deploy\n\nsteps"),
		testNote("agent/2026/12/2026-12-12-cache.md", "infra", "Cache Plan", "# Cache\n\nredis"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Deploy Notes", "Cache Plan", "web-ui", "infra"} {
		if !strings.Contains(body, want) {
			t.Errorf("index missing %q", want)
		}
	}
}

func TestViewRendersMarkdown(t *testing.T) {
	h := newTestServer(testNote(
		"human/2026/12/2026-12-12-hi.md", "web-ui", "Hi Note",
		"# Hi\n\n<script>alert(1)</script>\n\n**bold**",
	)).Handler()

	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-hi.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<h1>Hi</h1>") {
		t.Errorf("markdown heading not rendered:\n%s", body)
	}
	if !strings.Contains(body, "<strong>bold</strong>") {
		t.Errorf("markdown strong not rendered")
	}
	if strings.Contains(body, "<script>") {
		t.Errorf("raw HTML must not be rendered:\n%s", body)
	}
	for _, want := range []string{"Hi Note", "web-ui", `href="/"`} {
		if !strings.Contains(body, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

func TestViewUnknownNoteIs404(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/nope.md", "", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
}

func TestSearchPage(t *testing.T) {
	h := newTestServer(
		testNote("agent/2026/12/2026-12-12-cache.md", "infra", "Redis cache", "We use redis for the cache layer."),
		testNote("agent/2026/12/2026-12-12-other.md", "infra", "Other", "nothing here"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/search?q=redis", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Redis cache") {
		t.Errorf("search results missing matching note:\n%s", body)
	}
	if !strings.Contains(body, "redis for the cache") {
		t.Errorf("search results missing snippet:\n%s", body)
	}
	if strings.Contains(body, "Other") {
		t.Errorf("search results include non-matching note")
	}
}

func TestGuardRejectsForeignHost(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/", "evil.test", nil, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
}

func TestGuardRejectsCrossOriginPost(t *testing.T) {
	h := newTestServer().Handler()

	rec := do(t, h, http.MethodPost, "/", "", nil, map[string]string{"Origin": "https://evil.test"})
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin POST status %d, want 403", rec.Code)
	}

	rec = do(t, h, http.MethodPost, "/", "", nil, nil)
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST without Origin status %d, want 403", rec.Code)
	}

	rec = do(t, h, http.MethodPost, "/", "", nil, map[string]string{
		"Origin": "http://127.0.0.1:7777",
	})
	if rec.Code == http.StatusForbidden {
		t.Errorf("same-origin POST was rejected")
	}

	rec = do(t, h, http.MethodPost, "/", "", nil, map[string]string{
		"Sec-Fetch-Site": "same-origin",
	})
	if rec.Code == http.StatusForbidden {
		t.Errorf("Sec-Fetch-Site same-origin POST was rejected")
	}
}

func TestRunRejectsNonLoopbackAddr(t *testing.T) {
	s := New(config.Config{Addr: "0.0.0.0:0"}, &fakeNotes{}, nil, nil)
	err := s.Run(context.Background())
	if err == nil {
		t.Fatal("Run accepted 0.0.0.0:0")
	}
	if !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("error %q does not mention loopback", err)
	}
}

func TestThemeUsesCatppuccin(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/static/style.css", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	css := rec.Body.String()
	for _, want := range []string{
		"catppuccin",
		"prefers-color-scheme",
		"#eff1f5", // Latte base
		"#24273a", // Macchiato base
	} {
		if !strings.Contains(strings.ToLower(css), want) {
			t.Errorf("stylesheet missing %q", want)
		}
	}
}
