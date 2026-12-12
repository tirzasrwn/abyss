package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestViewerAssetsServed(t *testing.T) {
	h := newTestServer().Handler()

	for _, path := range []string{
		"/static/mermaid.min.js",
		"/static/highlight.min.js",
		"/static/highlight-catppuccin.css",
	} {
		rec := do(t, h, http.MethodGet, path, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
			continue
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s: empty body", path)
		}
	}

	rec := do(t, h, http.MethodGet, "/static/mermaid.min.js", "", nil, nil)
	body := rec.Body.String()
	if !strings.Contains(body, ".mermaid=") {
		t.Errorf("mermaid.min.js is not the UMD build (no global mermaid assignment)")
	}
	if strings.HasPrefix(strings.TrimSpace(body), "export") {
		t.Errorf("mermaid.min.js looks like an ES module, want UMD")
	}
}

func TestHighlightCSSUsesTokens(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/static/highlight-catppuccin.css", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	css := rec.Body.String()

	for _, sel := range []string{
		".hljs-keyword",
		".hljs-string",
		".hljs-number",
		".hljs-comment",
		".hljs-title",
		".hljs-function",
		".hljs-attr",
		".hljs-built_in",
		".hljs-literal",
		".hljs-deletion",
		".hljs-addition",
	} {
		if !strings.Contains(css, sel) {
			t.Errorf("stylesheet missing selector %q", sel)
		}
	}

	for _, want := range []string{
		"var(--mauve)",
		"var(--green)",
		"var(--peach)",
		"var(--overlay0)",
		"var(--blue)",
		"var(--yellow)",
		"var(--teal)",
		"var(--red)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("stylesheet missing token %q", want)
		}
	}

	if !strings.Contains(css, "background: transparent") {
		t.Errorf("stylesheet must set background: transparent")
	}
}
