package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"abyss/internal/store"
)

func manyNotes(n int) []store.Note {
	out := make([]store.Note, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, testNote(
			fmt.Sprintf("human/2026/12/n%02d.md", i),
			"p", fmt.Sprintf("Note %02d", i), "body",
		))
	}
	return out
}

func countHits(body, prefix string) int {
	return strings.Count(body, prefix)
}

func TestIndexDefaultsToTwentyPerPage(t *testing.T) {
	h := newTestServer(manyNotes(45)...).Handler()
	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if got := countHits(body, "/n/human/2026/12/n"); got != 20 {
		t.Fatalf("listed %d notes, want 20", got)
	}
	if !strings.Contains(body, "aria-current=\"page\" href=\"/?page=1&amp;per=20\"") {
		t.Error("missing current page marker for 1 of 3")
	}
	if !strings.Contains(body, `id="per-page"`) {
		t.Error("missing per-page picker")
	}
}

func TestIndexPageTwoAndPerParam(t *testing.T) {
	h := newTestServer(manyNotes(45)...).Handler()

	rec := do(t, h, http.MethodGet, "/?page=2", "", nil, nil)
	body := rec.Body.String()
	if countHits(body, "/n/human/2026/12/n") != 20 {
		t.Fatalf("page 2 should list 20 notes: %d", countHits(body, "/n/human/2026/12/n"))
	}
	if !strings.Contains(body, "aria-current=\"page\" href=\"/?page=2&amp;per=20\"") {
		t.Error("missing current page marker for 2 of 3")
	}

	rec = do(t, h, http.MethodGet, "/?per=50", "", nil, nil)
	body = rec.Body.String()
	if countHits(body, "/n/human/2026/12/n") != 45 {
		t.Fatalf("per=50 listed %d, want 45", countHits(body, "/n/human/2026/12/n"))
	}
}

func TestIndexClampsBadPagination(t *testing.T) {
	h := newTestServer(manyNotes(45)...).Handler()
	for _, target := range []string{"/?page=99", "/?page=-2", "/?per=0", "/?per=9999", "/?page=abc&per=xyz"} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
}
