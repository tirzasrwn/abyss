package web

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestStyleHasViewerTokens pins the CSS contract the templates and viewer.js
// rely on: the Catppuccin role variables, the legacy aliases CodeMirror reads,
// the vendored FiraCode faces, and the reader selectors for TOC, progress,
// overlays, mermaid and search marks. Comments are stripped first so a comment
// can never satisfy a selector assertion.
func TestStyleHasViewerTokens(t *testing.T) {
	css := stripCSSComments(readAsset(t, "assets/style.css"))

	vars := []string{
		"--base", "--mantle", "--crust", "--surface0", "--surface1",
		"--surface2", "--overlay0", "--overlay1", "--overlay2", "--text",
		"--subtext0", "--subtext1", "--blue", "--lavender", "--red",
		"--green", "--yellow", "--peach", "--mauve", "--teal",
	}
	for _, v := range vars {
		if !strings.Contains(css, v+":") {
			t.Errorf("style.css missing variable %s", v)
		}
	}

	// codemirror/catppuccin.css still reads the old names.
	aliases := []string{
		"--surface: var(--surface0)",
		"--subtext: var(--subtext1)",
		"--accent: var(--lavender)",
		"--code: var(--blue)",
	}
	for _, want := range aliases {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing alias %q", want)
		}
	}

	rules := []string{
		"@font-face",
		"font-family: \"Fira Code\"",
		"fira-code-400.woff2",
		"fira-code-700.woff2",
		"font: 16px/1.6",
		"text-align: justify",
		"max-width: none",
		"max-height: 80vh",
		"prefers-color-scheme: light",
		"prefers-color-scheme: dark",
		".progress-bar",
		".tag-strip .tag.pinned",
		".pin-btn",
		".note-tools",
		"nav.toc",
		".toc a.active",
		".toc-h3",
		".mermaid",
		".mermaid-error",
		"max-height: 75vh",
		"padding-top: 50vh",
		"calc(50vh + 1rem)",
		".overlay",
		"mark",
		`pre code[class*="language-"]`,
		`li:has(> input[type="checkbox"])`,
	}
	for _, want := range rules {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing %q", want)
		}
	}

	if strings.Contains(css, "hyphens: auto") {
		t.Error("style.css must not hyphenate: notes mix Indonesian and English")
	}
}

// TestVaultListFooterAnchorsToViewportBottom guards the flex chain that lets
// the vault list/tag pagination footer sit at the bottom of short pages.
func TestVaultListFooterAnchorsToViewportBottom(t *testing.T) {
	css := stripCSSComments(readAsset(t, "assets/style.css"))
	for _, want := range []string{
		"body:has(#vault-list-view:not([hidden])) .main > main",
		"body:has(#vault-tag-view:not([hidden])) .main > main",
		"body:has(#vault-list-view:not([hidden])) #page-browse",
		"body:has(#vault-tag-view:not([hidden])) #page-browse",
		"body:has(#vault-list-view:not([hidden])) #vault-list-foot { margin-top: auto; }",
		"body:has(#vault-tag-view:not([hidden])) #vault-tag-foot { margin-top: auto; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing vault footer layout rule %q", want)
		}
	}
}

// TestStyleTagAndSearchSurfaces pins the chip, row and live-search styling
// added for the tags/search review round, including the TOC padding that must
// only apply when the rail is visible.
func TestStyleTagAndSearchSurfaces(t *testing.T) {
	css := stripCSSComments(readAsset(t, "assets/style.css"))

	if !strings.Contains(css, "body:has(nav.toc:not([hidden])) main") {
		t.Error("style.css must reserve TOC padding only when nav.toc is not hidden")
	}
	if strings.Contains(css, "body:has(nav.toc) main") {
		t.Error("style.css still uses the always-matching body:has(nav.toc) selector")
	}

	for _, want := range []string{
		".tag {",
		".tag-cloud",
		".tags-index",
		".tag-cloud .count",
		"ul.notes li:hover",
		"ul.notes li > .meta",
		".search-results",
		".search-note {",
		".search-note-head",
		".search-note-title",
		".search-tags",
		".search-matches",
		".search-match {",
		".search-match:hover",
		".search-line",
		".search-snippet",
		".search-status",
		".search-snippet mark",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing surface rule %q", want)
		}
	}
}

// TestFontAssetsVendored guards the two vendored FiraCode faces: present,
// non-empty, and real WOFF2 (magic "wOF2").
func TestFontAssetsVendored(t *testing.T) {
	for _, weight := range []string{"400", "700"} {
		b := readAssetBytes(t, "assets/fonts/fira-code-"+weight+".woff2")
		if len(b) < 1024 {
			t.Errorf("fira-code-%s.woff2 is %d bytes, want a real font", weight, len(b))
		}
		if string(b[:4]) != "wOF2" {
			t.Errorf("fira-code-%s.woff2 is not WOFF2", weight)
		}
	}
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

func stripCSSComments(css string) string {
	return cssComment.ReplaceAllString(css, "")
}

func readAsset(t *testing.T, path string) string {
	t.Helper()
	return string(readAssetBytes(t, path))
}

func readAssetBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}
