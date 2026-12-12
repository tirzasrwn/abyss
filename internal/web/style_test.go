package web

import (
	"os"
	"strings"
	"testing"
)

// TestStyleHasViewerTokens pins the CSS contract the templates and viewer.js
// rely on: the Catppuccin role variables, the vendored FiraCode faces, and the
// reader classes for TOC, progress, overlays, mermaid and search marks.
func TestStyleHasViewerTokens(t *testing.T) {
	css := readAsset(t, "assets/style.css")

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

	rules := []string{
		"@font-face",
		"font-family: \"Fira Code\"",
		"fira-code-400.woff2",
		"fira-code-700.woff2",
		"font: 16px/1.6",
		"text-align: justify",
		"min(78ch, 100%)",
		"max-height: 80vh",
		"prefers-color-scheme: light",
		"prefers-color-scheme: dark",
		"#progress",
		"nav.toc",
		".toc a.active",
		".mermaid",
		".mermaid-error",
		".overlay",
		"mark",
		"pre code.language-",
		".hljs-",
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
