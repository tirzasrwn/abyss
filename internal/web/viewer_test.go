package web

import (
	"bytes"
	"html/template"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// viewerAssets is the order layout.html must load them in: mermaid and
// highlight.js define the globals viewer.js consumes.
var viewerAssets = []string{
	`<script defer src="/static/mermaid.min.js?v=`,
	`<script defer src="/static/highlight.min.js?v=`,
	`<script defer src="/static/viewer.js?v=`,
}

func assertAssetOrder(t *testing.T, body string) {
	t.Helper()
	last := -1
	for _, tag := range viewerAssets {
		at := strings.Index(body, tag)
		if at < 0 {
			t.Errorf("page missing %s", tag)
			continue
		}
		if at < last {
			t.Errorf("%s loaded out of order", tag)
		}
		last = at
	}
}

func TestLayoutLoadsViewer(t *testing.T) {
	h := newTestServer(testNote(
		"human/2026/12/2026-12-12-hi.md", "web-ui", "Hi Note", "# Hi\n\ntext",
	)).Handler()

	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-hi.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	assertAssetOrder(t, body)
	for _, want := range []string{`data-q="`, `data-rel="`, `data-root="`, `id="viewer-status"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestViewHasViewerHooks(t *testing.T) {
	h := newTestServer(testNote(
		"human/2026/12/2026-12-12-hi.md", "web-ui", "Hi Note", "# Hi\n\ntext",
	)).Handler()

	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-hi.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="progress-bar"`,
		`<nav id="viewer-toc" class="toc"`,
		`id="viewer-help"`,
		`class="overlay help"`,
		`id="viewer-diagram-zoom"`,
		`class="overlay diagram"`,
		`class="note-body"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("view missing %q", want)
		}
	}

	// A server-rendered mermaid fence must pass through the template as-is.
	type viewNote struct {
		Title   string
		Tags    []string
		Author  string
		Rel     string
		Updated time.Time
	}
	tpl := template.Must(template.New("view").Funcs(template.FuncMap{
		"authorURL": authorURL,
		"highlight": highlight,
	}).ParseFS(tmplFS, "templates/view.html"))
	var buf bytes.Buffer
	err := tpl.ExecuteTemplate(&buf, "content", struct {
		Note      viewNote
		Body      template.HTML
		HasH1     bool
		Backlinks []any
		Related   []any
	}{
		Note:  viewNote{Title: "Hi Note", Rel: "human/2026/12/x.md", Updated: time.Now()},
		Body:  template.HTML(`<pre class="mermaid">graph TD;A-->B</pre>`),
		HasH1: false,
	})
	if err != nil {
		t.Fatalf("render content: %v", err)
	}
	if !strings.Contains(buf.String(), `<pre class="mermaid">graph TD;A-->B</pre>`) {
		t.Errorf("mermaid block did not pass through:\n%s", buf.String())
	}
}

func TestEditorPreviewUsesViewer(t *testing.T) {
	js, err := os.ReadFile("assets/editor.js")
	if err != nil {
		t.Fatalf("read editor.js: %v", err)
	}
	if !strings.Contains(string(js), "window.abyssViewer.enhance") {
		t.Errorf("editor.js does not call window.abyssViewer.enhance")
	}

	h := newTestServer(testNote(
		"human/2026/12/2026-12-12-hi.md", "web-ui", "Hi Note", "# Hi",
	)).Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-hi.md/edit", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	assertAssetOrder(t, body)
	if !strings.Contains(body, `href="/static/highlight-catppuccin.css?v=`) {
		t.Error("layout must link the highlight.js Catppuccin theme")
	}
	viewerAt := strings.Index(body, `src="/static/viewer.js?v=`)
	editorAt := strings.Index(body, `src="/static/editor.js?v=`)
	if viewerAt < 0 || editorAt < 0 || editorAt < viewerAt {
		t.Errorf("viewer.js must load before editor.js")
	}
}

func TestViewPassesQuery(t *testing.T) {
	note := testNote(
		"human/2026/12/2026-12-12-cache.md", "web-ui", "Cache Note",
		"# Cache\n\ncache flow details",
	)
	h := newTestServer(note).Handler()

	rec := do(t, h, http.MethodGet, "/n/"+note.Rel+"?q=cache+flow", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-q="cache flow"`) {
		t.Errorf("query not passed to body data-q:\n%s", body)
	}
	if !strings.Contains(body, `data-rel="`+note.Rel+`"`) {
		t.Errorf("note path not passed to body data-rel:\n%s", body)
	}
}

// TestViewPassesRepoRoot lets viewer.js build the absolute path behind yy.
func TestViewPassesRepoRoot(t *testing.T) {
	note := testNote(
		"human/2026/12/2026-12-12-cache.md", "web-ui", "Cache Note",
		"# Cache\n\ncache flow details",
	)
	s := newTestServer(note)
	s.Cfg.Clone = "/home/me/notes"
	h := s.Handler()

	rec := do(t, h, http.MethodGet, "/n/"+note.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, `data-root="/home/me/notes"`) {
		t.Errorf("repo root not passed to body data-root:\n%s", body)
	}
}

func TestViewHasSingleH1(t *testing.T) {
	withH1 := testNote("human/2026/12/2026-12-12-hi.md", "web-ui", "Hi Note", "# Hi\n\ntext")
	withoutH1 := testNote("human/2026/12/2026-12-12-plain.md", "web-ui", "Plain Note", "just text")
	quoted := testNote("human/2026/12/2026-12-12-quoted.md", "web-ui", "Quoted Note", "> summary line\n\n# Heading\n\nbody")

	h := newTestServer(withH1, withoutH1, quoted).Handler()
	cases := []struct {
		rel    string
		want   string
		forbid string
	}{
		{withH1.Rel, "Hi</h1>", "<h1>Hi Note</h1>"},
		{withoutH1.Rel, "Plain Note</h1>", ""},
		{quoted.Rel, "Heading</h1>", "<h1>Quoted Note</h1>"},
	}
	for _, tc := range cases {
		rec := do(t, h, http.MethodGet, "/n/"+tc.rel, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.rel, rec.Code)
		}
		body := rec.Body.String()
		if got := strings.Count(body, "<h1"); got != 1 {
			t.Errorf("%s: %d <h1> tags, want 1", tc.rel, got)
		}
		if !strings.Contains(body, tc.want) {
			t.Errorf("%s: missing %q", tc.rel, tc.want)
		}
		if tc.forbid != "" && strings.Contains(body, tc.forbid) {
			t.Errorf("%s: template title rendered as %q", tc.rel, tc.forbid)
		}
	}
}

// TestViewerJSPinsContract guards the behaviours browser checks cannot run in
// CI: the mermaid init options, the theme read from CSS variables, lazy
// rendering, the idempotency flag and the search-mark plumbing.
func TestViewerJSPinsContract(t *testing.T) {
	js, err := os.ReadFile("assets/viewer.js")
	if err != nil {
		t.Fatalf("read viewer.js: %v", err)
	}
	src := string(js)
	for _, want := range []string{
		"startOnLoad: false",
		"securityLevel: \"strict\"",
		"suppressErrorRendering: true",
		"dropMermaidArtifacts",
		"rerenderMermaid",
		"mermaidSources",
		"theme: \"base\"",
		"getComputedStyle",
		"prefers-color-scheme",
		"IntersectionObserver",
		"data-abyss-enhanced",
		"mermaid-error",
		"ZOOM_STEP",
		"zoomKey",
		"pointermove",
		"widenMermaidViewBox",
		"halfPage",
		"notePath",
		"copyPath",
		`scrollIntoView({ block: "center", behavior: "smooth" })`,
		"history.replaceState",
		"updateActiveToc",
		"startPastTopGap",
		"data-zoom-bound",
		"contentStart",
		"window.abyssViewer",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("viewer.js missing %q", want)
		}
	}
}
