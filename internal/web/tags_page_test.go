package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestTagsPageListsEveryTag(t *testing.T) {
	n1 := testNote("human/2026/12/a.md", "alpha", "A", "x")
	n1.Tags = []string{"alpha", "beta"}
	n2 := testNote("human/2026/12/b.md", "gamma", "B", "x")
	h := newTestServer(n1, n2).Handler()

	rec := do(t, h, http.MethodGet, "/tags", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, tag := range []string{"alpha", "beta", "gamma"} {
		if !strings.Contains(body, "/tags/"+tag) {
			t.Errorf("tags page missing %s", tag)
		}
	}
	for _, want := range []string{`id="tag-filter"`, `class="notes tag-list"`} {
		if !strings.Contains(body, want) {
			t.Errorf("tags page missing %s", want)
		}
	}
}

// TestIndexShowsFifteenTags pins the home strip: at most 15 tags, each with a
// pin toggle, and no "all tags" link (that lives in the sidebar now).
func TestIndexShowsFifteenTags(t *testing.T) {
	all := make([]store.Note, 0, 20)
	for i := 0; i < 20; i++ {
		all = append(all, testNote(
			fmt.Sprintf("human/2026/12/n%02d.md", i),
			fmt.Sprintf("tag%02d", i), "N", "x",
		))
	}
	h := newTestServer(all...).Handler()
	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `class="tag-more"`) || strings.Contains(body, `>all tags`) {
		t.Error("index still shows the all-tags link")
	}
	stripStart := strings.Index(body, `class="tag-strip"`)
	stripEnd := strings.Index(body[stripStart:], "</nav>")
	if stripStart < 0 || stripEnd < 0 {
		t.Fatal("tag strip missing")
	}
	strip := body[stripStart : stripStart+stripEnd]
	if strings.Contains(strip, `class="pin-btn"`) {
		t.Error("home strip must not carry tag pin buttons; tag pins live on the tags page")
	}
	shown := 0
	for i := 0; i < 20; i++ {
		if strings.Contains(strip, fmt.Sprintf("/tags/tag%02d", i)) {
			shown++
		}
	}
	if shown != 15 {
		t.Errorf("index shows %d tags, want 15", shown)
	}
}
