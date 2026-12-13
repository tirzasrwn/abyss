package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/search"
	"abyss/internal/store"
)

type fakeNotes struct {
	notes   []store.Note
	err     error
	updates int
}

func (f *fakeNotes) List(filter store.Filter) ([]store.Note, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make([]store.Note, 0, len(f.notes))
	for _, n := range f.notes {
		if filter.Author != "" && n.Author != filter.Author {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

func (f *fakeNotes) ReadActor(_ store.Actor, rel string) (store.Note, error) {
	for _, n := range f.notes {
		if n.Rel == rel {
			return n, nil
		}
	}
	return store.Note{}, os.ErrNotExist
}

func (f *fakeNotes) Tags() ([]store.TagCount, error) {
	counts := map[string]int{}
	for _, n := range f.notes {
		for _, t := range n.Tags {
			counts[t]++
		}
	}
	out := make([]store.TagCount, 0, len(counts))
	for p, c := range counts {
		out = append(out, store.TagCount{Tag: p, Count: c})
	}
	return out, f.err
}

// Create mirrors store.Store.Create closely enough for the web handlers:
// canonical project, actor folder, and slug collision handling.
func (f *fakeNotes) Create(o store.CreateOpts) (store.Note, error) {
	if f.err != nil {
		return store.Note{}, f.err
	}
	tags, err := store.CanonicalTags(o.Tags)
	if err != nil {
		return store.Note{}, err
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	rel := store.RelPath(o.Actor, now, o.Title)
	for i := 2; f.has(rel); i++ {
		rel = store.RelPath(o.Actor, now, fmt.Sprintf("%s-%d", store.Slug(o.Title), i))
	}
	n := store.Note{
		Rel: rel, Tags: tags, Title: strings.TrimSpace(o.Title),
		Created: now, Updated: now, Body: o.Body, Author: o.Actor,
	}
	f.notes = append(f.notes, n)
	return n, nil
}

func (f *fakeNotes) Update(w store.WriteOpts, ref string, body []byte) (store.Note, error) {
	if f.err != nil {
		return store.Note{}, f.err
	}
	for i := range f.notes {
		if f.notes[i].Rel != ref {
			continue
		}
		if !w.Force && !w.IfUpdated.IsZero() && !f.notes[i].Updated.Equal(w.IfUpdated) {
			return store.Note{}, store.ErrStale
		}
		if w.Title != nil {
			title := strings.TrimSpace(*w.Title)
			if title == "" {
				return store.Note{}, store.ErrTitleRequired
			}
			f.notes[i].Title = title
		}
		if w.Tags != nil {
			tags, err := store.CanonicalTags(w.Tags)
			if err != nil {
				return store.Note{}, err
			}
			f.notes[i].Tags = tags
		}
		f.updates++
		f.notes[i].Body = body
		f.notes[i].Updated = f.notes[i].Updated.Add(time.Minute)
		return f.notes[i], nil
	}
	return store.Note{}, os.ErrNotExist
}

func (f *fakeNotes) Delete(w store.WriteOpts, ref string) error {
	if f.err != nil {
		return f.err
	}
	for i := range f.notes {
		if f.notes[i].Rel != ref {
			continue
		}
		if !w.Force && !w.IfUpdated.IsZero() && !f.notes[i].Updated.Equal(w.IfUpdated) {
			return store.ErrStale
		}
		f.notes = append(f.notes[:i], f.notes[i+1:]...)
		return nil
	}
	return os.ErrNotExist
}

func (f *fakeNotes) has(rel string) bool {
	for _, n := range f.notes {
		if n.Rel == rel {
			return true
		}
	}
	return false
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
		haystack := strings.ToLower(n.Rel + " " + n.Title + " " + strings.Join(n.Tags, " ") + " " + string(n.Body))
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
		Rel: rel, Tags: []string{project}, Title: title,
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
	if !strings.Contains(body, `<h1 id="hi">Hi</h1>`) {
		t.Errorf("markdown heading not rendered:\n%s", body)
	}
	if !strings.Contains(body, "<strong>bold</strong>") {
		t.Errorf("markdown strong not rendered")
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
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

func TestEncodedTraversalIs404(t *testing.T) {
	h := newTestServer().Handler()
	for _, target := range []string{
		"/n/%2e%2e/%2e%2e/etc/passwd",
		"/n/%2e%2e/%2e%2e/etc/passwd.md",
		"/n/agent/%2e%2e/secret.md",
		"/n/agent/2026/12/x.md/edit",
	} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
	rec := do(t, h, http.MethodPost, "/n/%2e%2e/escape.md", "", strings.NewReader("body=x"), map[string]string{
		"Origin": "http://127.0.0.1:7777",
	})
	if rec.Code != http.StatusNotFound {
		t.Errorf("post traversal: status %d", rec.Code)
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
	if !strings.Contains(body, "<mark>redis</mark> for the cache") {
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

func form(fields map[string]string) io.Reader {
	v := url.Values{}
	for k, val := range fields {
		v.Set(k, val)
	}
	return strings.NewReader(v.Encode())
}

func postForm(t *testing.T, h http.Handler, target string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, h, http.MethodPost, target, "", form(fields), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Origin":       "http://127.0.0.1:7777",
	})
}

func fakeStore(s *Server) *fakeNotes { return s.Store.(*fakeNotes) }

func TestNewNoteCommits(t *testing.T) {
	s := newTestServer()
	h := s.Handler()

	rec := postForm(t, h, "/new", map[string]string{
		"tags":  "Web UI",
		"title": "Hello World",
		"body":  "# Hello\n\nfirst note",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/n/human/") || !strings.HasSuffix(loc, "/edit") {
		t.Errorf("redirect %q, want /n/human/.../edit", loc)
	}
	f := fakeStore(s)
	if len(f.notes) != 1 {
		t.Fatalf("created %d notes, want 1", len(f.notes))
	}
	got := f.notes[0]
	if len(got.Tags) != 1 || got.Tags[0] != "web-ui" {
		t.Errorf("tags %v, want canonical web-ui", got.Tags)
	}
	if got.Author != store.Human {
		t.Errorf("author %q, want human", got.Author)
	}
	if !strings.Contains(string(got.Body), "first note") {
		t.Errorf("body not stored: %q", got.Body)
	}
}

func TestAgentAuthoredNoteFromWeb(t *testing.T) {
	s := newTestServer()
	h := s.Handler()

	rec := postForm(t, h, "/new", map[string]string{
		"tags":   "infra",
		"title":  "Agent Note",
		"body":   "from the agent",
		"author": "agent",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/n/agent/") {
		t.Errorf("redirect %q, want /n/agent/...", loc)
	}
	if got := fakeStore(s).notes[0].Author; got != store.Agent {
		t.Errorf("author %q, want agent", got)
	}
}

func TestSaveStaleShowsConflict(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "old body")
	s := newTestServer(note)
	h := s.Handler()

	old := note.Updated.Add(-time.Hour).Format(time.RFC3339)
	rec := postForm(t, h, "/n/"+note.Rel, map[string]string{
		"body":    "my precious text",
		"updated": old,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"changed", "my precious text", `name="force"`} {
		if !strings.Contains(body, want) {
			t.Errorf("conflict page missing %q", want)
		}
	}
	if got := string(fakeStore(s).notes[0].Body); got != "old body" {
		t.Errorf("stale save wrote %q, want old body untouched", got)
	}
}

func TestSaveForceOverwrites(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "old body")
	s := newTestServer(note)
	h := s.Handler()

	old := note.Updated.Add(-time.Hour).Format(time.RFC3339)
	rec := postForm(t, h, "/n/"+note.Rel, map[string]string{
		"body":    "forced text",
		"updated": old,
		"force":   "on",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if got := string(fakeStore(s).notes[0].Body); got != "forced text" {
		t.Errorf("body %q, want forced text", got)
	}
}

func TestSaveUpdatesBody(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "old body")
	s := newTestServer(note)
	h := s.Handler()

	rec := postForm(t, h, "/n/"+note.Rel, map[string]string{
		"body":    "fresh body",
		"updated": note.Updated.Format(time.RFC3339),
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/n/"+note.Rel {
		t.Errorf("redirect %q, want /n/%s", loc, note.Rel)
	}
	if got := string(fakeStore(s).notes[0].Body); got != "fresh body" {
		t.Errorf("body %q, want fresh body", got)
	}
}

func TestDeleteNeedsNoConfirmPage(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "body")
	s := newTestServer(note)
	h := s.Handler()

	rec := postForm(t, h, "/n/"+note.Rel+"/delete", map[string]string{
		"updated": note.Updated.Format(time.RFC3339),
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if len(fakeStore(s).notes) != 0 {
		t.Fatalf("delete left %d notes", len(fakeStore(s).notes))
	}
}

func TestPreviewRendersFragment(t *testing.T) {
	h := newTestServer().Handler()
	rec := postForm(t, h, "/preview", map[string]string{"body": "**x** and <script>alert(1)</script>"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<strong>x</strong>") {
		t.Errorf("preview missing rendered strong: %q", body)
	}
	if strings.Contains(body, "<script>") {
		t.Errorf("preview rendered raw HTML: %q", body)
	}
	if strings.Contains(strings.ToLower(body), "<html") {
		t.Errorf("preview returned a full page, want fragment")
	}
}

func TestEditorServesCodeMirror(t *testing.T) {
	h := newTestServer(testNote("human/2026/12/2026-12-12-x.md", "p", "X", "body")).Handler()

	rec := do(t, h, http.MethodGet, "/static/codemirror/codemirror.min.js", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("codemirror js status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "CodeMirror") {
		t.Errorf("vendored codemirror.min.js does not contain CodeMirror")
	}

	rec = do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-x.md/edit", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("editor status %d: %s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"codemirror.min.js", "/static/editor.js?v=", `name="body"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("editor page missing %q", want)
		}
	}
}

func TestStaleDeleteOffersForceDelete(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "body")
	s := newTestServer(note)
	h := s.Handler()
	old := note.Updated.Add(-time.Hour).Format(time.RFC3339)

	rec := postForm(t, h, "/n/"+note.Rel+"/delete", map[string]string{
		"updated": old,
		"confirm": "on",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale delete status %d, want 409: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`action="/n/` + note.Rel + `/delete"`,
		`name="force"`,
		`name="confirm"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("delete conflict page missing %q:\n%s", want, body)
		}
	}
	if len(fakeStore(s).notes) != 1 {
		t.Fatalf("stale delete removed the note")
	}

	rec = postForm(t, h, "/n/"+note.Rel+"/delete", map[string]string{
		"updated": old,
		"confirm": "on",
		"force":   "on",
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("forced delete status %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if len(fakeStore(s).notes) != 0 {
		t.Fatalf("forced delete left %d notes", len(fakeStore(s).notes))
	}
	if got := fakeStore(s).updates; got != 0 {
		t.Errorf("delete flow called Update %d times, want 0", got)
	}
}

func TestSaveRequiresValidUpdated(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "body")
	s := newTestServer(note)
	h := s.Handler()

	for _, updated := range []string{"", "not-a-time"} {
		rec := postForm(t, h, "/n/"+note.Rel, map[string]string{
			"body":    "overwrite",
			"updated": updated,
		})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("updated=%q status %d, want 400", updated, rec.Code)
		}
	}
	if got := string(fakeStore(s).notes[0].Body); got != "body" {
		t.Errorf("missing updated wrote %q, want body untouched", got)
	}
}

func TestDeleteRequiresValidUpdated(t *testing.T) {
	note := testNote("human/2026/12/2026-12-12-x.md", "p", "X", "body")
	s := newTestServer(note)
	h := s.Handler()

	for _, updated := range []string{"", "not-a-time"} {
		rec := postForm(t, h, "/n/"+note.Rel+"/delete", map[string]string{
			"updated": updated,
			"confirm": "on",
		})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("updated=%q status %d, want 400", updated, rec.Code)
		}
	}
	if len(fakeStore(s).notes) != 1 {
		t.Errorf("delete without valid updated removed the note")
	}
}

func TestFormsEscapeHostileInput(t *testing.T) {
	const hostile = `<script>alert(1)</script>`
	note := testNote("human/2026/12/2026-12-12-x.md", "proj", hostile, hostile)
	other := testNote("human/2026/12/2026-12-12-y.md", hostile, "other", "body")
	s := newTestServer(note, other)
	h := s.Handler()

	rec := do(t, h, http.MethodGet, "/n/"+note.Rel+"/edit", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("editor status %d", rec.Code)
	}
	assertEscaped(t, rec.Body.String())

	rec = do(t, h, http.MethodGet, "/new", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("new status %d", rec.Code)
	}
	assertEscaped(t, rec.Body.String())

	rec = postForm(t, h, "/new", map[string]string{
		"title": hostile,
		"body":  hostile,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank tags status %d, want 400", rec.Code)
	}
	assertEscaped(t, rec.Body.String())
}

func assertEscaped(t *testing.T, body string) {
	t.Helper()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Errorf("hostile markup rendered unescaped:\n%s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("escaped hostile markup missing:\n%s", body)
	}
}
