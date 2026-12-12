package web

import (
	"html/template"
	"net/http"
	"strings"
	"testing"
)

func TestRenderGFMTableTaskAndFootnote(t *testing.T) {
	out := string(renderMarkdown("agent/2026/12/x.md", []byte(
		"|a|b|\n|-|-|\n|1|2|\n\n- [x] done\n\ntext[^1]\n\n[^1]: foot note\n",
	)))

	if !strings.Contains(out, "<table>") {
		t.Errorf("GFM table missing:\n%s", out)
	}
	if !strings.Contains(out, `type="checkbox"`) || !strings.Contains(out, "checked") {
		t.Errorf("task list checkbox missing:\n%s", out)
	}
	if !strings.Contains(out, `class="footnotes"`) {
		t.Errorf("footnote section missing:\n%s", out)
	}
}

func TestRenderMermaidFenceKeepsSource(t *testing.T) {
	out := string(renderMarkdown("x.md", []byte(
		"```mermaid\nflowchart TD\nA-->B\nB[\"<x>\"]-->C\n```\n\n```go\nfmt.Println(\"hi\")\n```\n",
	)))

	if !strings.Contains(out, `<pre class="mermaid">`) {
		t.Errorf("mermaid pre missing:\n%s", out)
	}
	if !strings.Contains(out, "A--&gt;B") {
		t.Errorf("mermaid source not escaped inside pre:\n%s", out)
	}
	if !strings.Contains(out, "&lt;x&gt;") || strings.Contains(out, `<x>`) {
		t.Errorf("mermaid < not escaped inside pre:\n%s", out)
	}
	if strings.Contains(out, `class="mermaid"><code`) || strings.Contains(out, `<code class="language-mermaid">`) {
		t.Errorf("mermaid fence must not emit a code child:\n%s", out)
	}
	if !strings.Contains(out, `<code class="language-go">`) {
		t.Errorf("non-mermaid fence lost default language class:\n%s", out)
	}
}

func TestRenderHeadingsGetIDs(t *testing.T) {
	out := string(renderMarkdown("x.md", []byte("## Sync flow\n")))
	if !strings.Contains(out, `id="sync-flow"`) {
		t.Errorf("heading id missing:\n%s", out)
	}
}

func TestRenderRewritesRelativeImages(t *testing.T) {
	out := string(renderMarkdown("agent/2026/12/x.md", []byte(strings.Join([]string{
		"![a](shot.png)",
		"![b](/abs.png)",
		"![c](https://example.com/c.png)",
		"![d](data:image/png;base64,AAA)",
		"![e](../secret.png)",
		"![f](#frag)",
		"![g](shot..png)",
		"![h](a/..b/x.png)",
	}, "\n\n"))))

	if !strings.Contains(out, `src="/files/agent/2026/12/shot.png"`) {
		t.Errorf("relative image not rewritten:\n%s", out)
	}
	// Only a real ".." segment escapes; dot-dot inside a filename does not.
	for _, want := range []string{
		`src="/files/agent/2026/12/shot..png"`,
		`src="/files/agent/2026/12/a/..b/x.png"`,
		`src="../secret.png"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("image rewrite wrong, want %s:\n%s", want, out)
		}
	}
	for _, want := range []string{
		`src="/abs.png"`,
		`src="https://example.com/c.png"`,
		`src="data:image/png;base64,AAA"`,
		`src="#frag"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("passthrough image changed, want %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/files/agent/2026/12/../") {
		t.Errorf("dot-dot image escaped the note directory:\n%s", out)
	}
}

func TestRenderKeepsRawHTMLEscaped(t *testing.T) {
	out := string(renderMarkdown("x.md", []byte("<script>alert(1)</script>")))
	if strings.Contains(out, "<script>") {
		t.Errorf("raw HTML rendered:\n%s", out)
	}
}

func TestViewPassesQueryAndHasH1(t *testing.T) {
	s := newTestServer(
		testNote("agent/2026/12/2026-12-12-cache.md", "infra", "Cache",
			"# Cache\n\ncache flow notes"),
		testNote("agent/2026/12/2026-12-12-noh1.md", "infra", "No H1",
			"just text"),
	)
	// The view template is another worker's deliverable; render the data it
	// receives so this test covers only the handler's passthrough.
	s.view = template.Must(template.New("layout").Parse(
		`{{define "layout"}}q=[{{.Query}}] rel=[{{.Rel}}] h1={{.HasH1}}{{end}}`,
	))
	h := s.Handler()

	rec := do(t, h, http.MethodGet, "/n/agent/2026/12/2026-12-12-cache.md?q=cache+flow", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "q=[cache flow]") {
		t.Errorf("query not passed to view: %s", body)
	}
	if !strings.Contains(body, "rel=[agent/2026/12/2026-12-12-cache.md]") {
		t.Errorf("rel not passed to view: %s", body)
	}
	if !strings.Contains(body, "h1=true") {
		t.Errorf("HasH1 not set for body with heading: %s", body)
	}

	rec = do(t, h, http.MethodGet, "/n/agent/2026/12/2026-12-12-noh1.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "h1=false") {
		t.Errorf("HasH1 set for body without heading: %s", rec.Body.String())
	}
}

func TestSearchMarksAllTokens(t *testing.T) {
	h := newTestServer(testNote(
		"agent/2026/12/2026-12-12-cache.md", "infra", "Redis cache",
		"the cache flow uses redis <b>raw</b>",
	)).Handler()

	rec := do(t, h, http.MethodGet, "/search?q=cache+flow", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<mark>cache</mark>") {
		t.Errorf("first token not marked:\n%s", body)
	}
	if !strings.Contains(body, "<mark>flow</mark>") {
		t.Errorf("second token not marked:\n%s", body)
	}
	if strings.Contains(body, "<b>raw</b>") {
		t.Errorf("snippet HTML not escaped:\n%s", body)
	}
	if !strings.Contains(body, "&lt;b&gt;raw&lt;/b&gt;") {
		t.Errorf("escaped snippet missing:\n%s", body)
	}
	if !strings.Contains(body, `/n/agent/2026/12/2026-12-12-cache.md?q=cache&#43;flow`) {
		t.Errorf("result link missing urlquery q:\n%s", body)
	}
}

func TestPreviewImageRel(t *testing.T) {
	h := newTestServer().Handler()

	rec := postForm(t, h, "/preview", map[string]string{
		"rel":  "agent/2026/12/x.md",
		"body": "![shot](shot.png)",
	})
	if got := rec.Body.String(); !strings.Contains(got, `src="/files/agent/2026/12/shot.png"`) {
		t.Errorf("preview ignored valid rel: %q", got)
	}

	for _, rel := range []string{"../secret.md", "/abs/x.md", "x.txt", ""} {
		rec := postForm(t, h, "/preview", map[string]string{
			"rel":  rel,
			"body": "![shot](shot.png)",
		})
		got := rec.Body.String()
		if !strings.Contains(got, `src="/files/shot.png"`) {
			t.Errorf("rel %q not ignored, got %q", rel, got)
		}
		if strings.Contains(got, "..") {
			t.Errorf("rel %q escaped /files/: %q", rel, got)
		}
	}
}

func TestHighlightBadToken(t *testing.T) {
	got := string(highlight("\xff", "some snippet"))
	if got != "some snippet" {
		t.Errorf("invalid token changed snippet: %q", got)
	}
	if strings.Contains(got, "<mark>") {
		t.Errorf("invalid token produced marks: %q", got)
	}
}

func TestHighlightPrefersLongestToken(t *testing.T) {
	got := string(highlight("ca cache", "cache"))
	if got != "<mark>cache</mark>" {
		t.Errorf("short token won over long one: %q", got)
	}
}
