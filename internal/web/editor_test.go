package web

import (
	"strings"
	"testing"
)

// TestEditorMarkupSplitContract pins the editor page structure the split view
// depends on: the two panes, the sticky save/cancel bar and the tags input.
func TestEditorMarkupSplitContract(t *testing.T) {
	tpl := readAsset(t, "templates/editor.html")

	for _, want := range []string{
		`id="editor-split"`,
		`id="source-pane"`,
		`id="preview-pane"`,
		`id="preview"`,
		`id="body"`,
		`class="editor-bar"`,
		`name="title"`,
		`value="{{.FormTitle}}"`,
		`{{template "tag-field" .}}`,
		`<div class="toolbar"`,
		`data-wrap="bold"`,
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("editor.html missing %q", want)
		}
	}

	// The tag field lives in layout.html so the editor and the new-note form
	// share one control; it must still carry a plain input for the no-JS path.
	layout := readAsset(t, "templates/layout.html")
	for _, want := range []string{
		`id="tag-editor"`,
		`name="tags"`,
		`list="known-tags"`,
		`value="{{.TagsText}}"`,
		`{{range .Tags}}`,
		`id="tag-known"`,
	} {
		if !strings.Contains(layout, want) {
			t.Errorf("layout tag-field missing %q", want)
		}
	}

	// Toolbar belongs to the source pane, before the textarea.
	source := strings.Index(tpl, `id="source-pane"`)
	toolbar := strings.Index(tpl, `<div class="toolbar"`)
	body := strings.Index(tpl, `id="body"`)
	preview := strings.Index(tpl, `id="preview-pane"`)
	if !(source >= 0 && source < toolbar && toolbar < body && body < preview) {
		t.Errorf("source pane ordering wrong: source=%d toolbar=%d body=%d preview=%d",
			source, toolbar, body, preview)
	}
}

// TestEditorStyleSplitContract pins the fluid page width and the split layout:
// 50/50 above 900px, stacked below, sticky action bar, local pane scrolling.
func TestEditorStyleSplitContract(t *testing.T) {
	css := stripCSSComments(readAsset(t, "assets/style.css"))

	for _, want := range []string{
		"max-width: none",
		"padding: 1.5rem 2rem 4rem",
		"#editor-split",
		"grid-template-columns: 1fr;",
		"grid-template-columns: 1fr 1fr;",
		"@media (min-width: 900px)",
		"position: sticky",
		"padding-right: 17rem",
		"backdrop-filter: blur(6px)",
		"#preview-pane",
		"#source-pane",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing split rule %q", want)
		}
	}

	if block := cssBlock(css, "body.editor-page #preview-pane"); !strings.Contains(block, "overflow: auto") {
		t.Errorf("#preview-pane must scroll locally, block:\n%s", block)
	}
	if !strings.Contains(css, "#source-pane .CodeMirror { height: auto; overflow: hidden; }") {
		t.Error("#source-pane .CodeMirror must not add a second scrollbar")
	}
	if !strings.Contains(css, "#source-pane #body") || !strings.Contains(css, "overflow-y: auto") {
		t.Error("#source-pane must scroll locally")
	}
}

// TestEditorScriptSplitContract covers the preview round-trip: 150 ms debounce,
// one timer, aborted stale requests, rel in the body, re-enhance after swap and
// a resize-aware CodeMirror height.
func TestEditorScriptSplitContract(t *testing.T) {
	js := readAsset(t, "assets/editor.js")

	for _, want := range []string{
		`setTimeout(renderPreview, 150)`,
		`params.set("rel", rel)`,
		"AbortController",
		"inflight.abort()",
		`preview.removeAttribute("data-abyss-enhanced")`,
		"window.abyssViewer.enhance(preview)",
		`cm.setSize("100%"`,
		`window.addEventListener("resize"`,
		"bindScrollSync()",
		"applyPreviewRatio()",
		"cursorActivity",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("editor.js missing %q", want)
		}
	}

	// One debounce timer for the preview, one to re-anchor the preview scroll
	// after diagrams and images settle.
	if got := strings.Count(js, "setTimeout("); got != 2 {
		t.Errorf("editor.js has %d timers, want 2", got)
	}
}

// cssBlock returns the declarations of the last exact selector block.
func cssBlock(css, selector string) string {
	idx := strings.LastIndex(css, selector+" {")
	if idx < 0 {
		return ""
	}
	end := strings.Index(css[idx:], "}")
	if end < 0 {
		return ""
	}
	return css[idx : idx+end]
}
