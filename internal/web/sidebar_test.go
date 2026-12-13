package web

import (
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

func TestLayoutShipsSidebarScript(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{
		`src="/static/sidebar.js"`,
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
	css := strings.Index(body, `href="/static/style.css"`)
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
			`src="/static/tags.js"`,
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
