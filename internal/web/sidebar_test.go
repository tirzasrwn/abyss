package web

import (
	"strconv"
	"strings"
	"testing"
)

func TestLayoutHasSidebar(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{
		`id="sidebar"`,
		`id="sidebar-toggle"`,
		`aria-controls="sidebar"`,
		`class="active" href="/"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("layout is missing %q", want)
		}
	}
}

func TestSidebarDefaultsToIconRail(t *testing.T) {
	body := getBody(t, "/")
	if !strings.Contains(body, `s !== "shown"`) {
		t.Fatalf("sidebar boot should default to the icon rail unless the user chose shown")
	}
}

func TestLayoutShipsSidebarScript(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{
		`src="/static/sidebar.js?v=`,
		`abyss-sidebar`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("layout is missing %q", want)
		}
	}
}

func TestThemeBootsBeforePaint(t *testing.T) {
	body := getBody(t, "/")
	boot := strings.Index(body, "colorScheme")
	css := strings.Index(body, `href="/static/style.css?v=`)
	if boot < 0 || css < 0 {
		t.Fatalf("missing theme boot script or stylesheet link")
	}
	if boot > css {
		t.Fatalf("theme boot script runs after the stylesheet; the first paint can flash")
	}
}

func TestThemeToggleIsIconOnly(t *testing.T) {
	body := getBody(t, "/")
	if strings.Contains(body, ">◐ theme<") {
		t.Fatalf("theme toggle still renders a text label")
	}
	if !strings.Contains(body, `id="theme-toggle"`) {
		t.Fatalf("theme toggle is missing")
	}
}

func TestContentsToggleOnlyOnNoteView(t *testing.T) {
	view := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md")
	if !strings.Contains(view, `id="toc-toggle"`) {
		t.Fatalf("note view is missing the contents toggle")
	}
	editor := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md/edit")
	if strings.Contains(editor, `id="toc-toggle"`) {
		t.Fatalf("editor still renders the contents toggle")
	}
}

func TestEditorOffersKnownAndNewTags(t *testing.T) {
	for _, target := range []string{
		"/n/agent/2026/12/2026-12-13-agent-only.md/edit",
		"/new",
	} {
		body := getBody(t, target)
		for _, want := range []string{
			`id="tag-editor"`,
			`id="tag-chips"`,
			`id="known-tags"`,
			`<option value="agenttag">`,
			`name="tags"`,
			`src="/static/tags.js?v=`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s is missing %q", target, want)
			}
		}
	}
}

func TestPagerAndPerPageShareStickyFooter(t *testing.T) {
	body := getBody(t, "/?per=1")
	if !strings.Contains(body, `class="list-foot"`) {
		t.Fatalf("index has no list footer for pager and per-page")
	}
	foot := body[strings.Index(body, `class="list-foot"`):]
	if !strings.Contains(foot, `class="pager"`) || !strings.Contains(foot, `class="per-page"`) {
		t.Fatalf("list footer does not carry the pager and per-page controls")
	}
}

func TestSearchPageHasNoTitleHeading(t *testing.T) {
	body := getBody(t, "/search?q=needle")
	if strings.Contains(body, ">Search</h1>") {
		t.Fatalf("search page still renders its title heading")
	}
}

func TestPageItemsWindow(t *testing.T) {
	cases := []struct {
		page, count int
		want        string
	}{
		{1, 1, "1"},
		{1, 7, "1,2,3,4,5,6,7"},
		{1, 9, "1,2,3,4,5,…,9"},
		{5, 9, "1,…,4,5,6,…,9"},
		{9, 9, "1,…,5,6,7,8,9"},
	}
	for _, c := range cases {
		var parts []string
		for _, it := range pageItems(c.page, c.count) {
			if it.Gap {
				parts = append(parts, "…")
			} else {
				parts = append(parts, strconv.Itoa(it.N))
			}
		}
		if got := strings.Join(parts, ","); got != c.want {
			t.Errorf("pageItems(%d,%d) = %s, want %s", c.page, c.count, got, c.want)
		}
	}
}

func TestPagerShowsNumberedPages(t *testing.T) {
	body := getBody(t, "/?per=1")
	for _, want := range []string{
		`class="pg current"`,
		`aria-current="page"`,
		`id="per-page"`,
		"20 / page",
	} {
		if !strings.Contains(body, want) {
			i := strings.Index(body, "pager")
			if i < 0 {
				i = 0
			}
			end := i + 1200
			if end > len(body) {
				end = len(body)
			}
			t.Fatalf("pager is missing %q; near: %s", want, body[i:end])
		}
	}
}

func TestNoteActionsAndSyncAreIcons(t *testing.T) {
	view := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md")
	for _, want := range []string{
		`class="icon-btn icon-edit"`,
		`class="icon-btn icon-delete"`,
		`class="icon-btn icon-toc"`,
		`class="icon-btn icon-sync"`,
		`aria-label="sync notes with remote"`,
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("note view is missing %q", want)
		}
	}
	if strings.Contains(view, ">sync now<") {
		t.Fatalf("sync button still renders its label")
	}
}

func TestEditorActionsAreIcons(t *testing.T) {
	editor := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md/edit")
	for _, want := range []string{
		"icon-save",
		"icon-cancel",
		`aria-label="save note"`,
		`aria-label="cancel editing"`,
	} {
		if !strings.Contains(editor, want) {
			t.Fatalf("editor is missing %q", want)
		}
	}
	if strings.Contains(editor, ">cancel<") {
		t.Fatalf("editor still renders a text cancel link")
	}
}

func TestStaticAssetsCarryValidators(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, "GET", "/static/style.css", "", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("cache-control %q", got)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("static asset has no ETag")
	}
	again := do(t, h, "GET", "/static/style.css", "", nil, map[string]string{"If-None-Match": etag})
	if again.Code != 304 {
		t.Fatalf("revalidation status %d, want 304", again.Code)
	}
}

func TestVersionedAssetsAreImmutable(t *testing.T) {
	body := getBody(t, "/")
	if !strings.Contains(body, `href="/static/style.css?v=`) {
		t.Fatalf("stylesheet link carries no asset version")
	}
	h := newTestServer().Handler()
	rec := do(t, h, "GET", "/static/style.css", "", nil, nil)
	tag := rec.Header().Get("ETag")
	if tag == "" {
		t.Fatalf("asset has no ETag")
	}
	version := strings.Trim(tag, `"`)
	rec = do(t, h, "GET", "/static/style.css?v="+version, "", nil, nil)
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("versioned asset cache-control %q", got)
	}
}

func TestNotePageHasFindBarOnlyInViewer(t *testing.T) {
	view := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md")
	for _, want := range []string{`id="find-bar"`, `id="find-input"`, `id="find-count"`, `id="find-all"`} {
		if !strings.Contains(view, want) {
			t.Fatalf("view is missing %q", want)
		}
	}
	editor := getBody(t, "/n/agent/2026/12/2026-12-13-agent-only.md/edit")
	if strings.Contains(editor, `id="find-bar"`) {
		t.Fatalf("editor should not render the find bar")
	}
}

func TestGraphInfoSitsInsideTheCanvasBox(t *testing.T) {
	body := getBody(t, "/graph")
	if !strings.Contains(body, `class="graph-wrap"`) || !strings.Contains(body, `<div class="graph-overlay graph-info">`) {
		t.Fatalf("graph status is not inside the canvas box")
	}
}

func TestNewNoteButtonIsTopBarOnlyOnListPages(t *testing.T) {
	for _, target := range []string{"/", "/tags", "/graph"} {
		if !strings.Contains(getBody(t, target), `id="new-note"`) {
			t.Fatalf("%s is missing the new-note button", target)
		}
	}
	for _, target := range []string{
		"/n/agent/2026/12/2026-12-13-agent-only.md",
		"/n/agent/2026/12/2026-12-13-agent-only.md/edit",
		"/search?q=needle",
		"/new",
	} {
		if strings.Contains(getBody(t, target), `id="new-note"`) {
			t.Fatalf("%s should not show the new-note button", target)
		}
	}
}

func TestRailKeepsAuthorFilterAsIcons(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{
		`class="author-filter"`,
		`aria-label="all authors"`,
		`aria-label="agent notes"`,
		`aria-label="human notes"`,
		`class="author-icon"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("author filter missing %q", want)
		}
	}
	for _, banned := range []string{
		`class="author-label"`,
		`<div class="side-label">author</div>`,
	} {
		if strings.Contains(body, banned) {
			t.Fatalf("author filter still renders text %q", banned)
		}
	}
	css := stripCSSComments(readAsset(t, "assets/style.css"))
	if strings.Contains(css, `html[data-sidebar="rail"] .side-group { display: none; }`) {
		t.Fatal("rail still hides the author filter group")
	}
	for _, want := range []string{
		`html[data-sidebar="rail"] .side .author-filter`,
		`html[data-sidebar="rail"] .author-icon`,
		`.side .author-filter .author-icon`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("CSS missing %q", want)
		}
	}
}
