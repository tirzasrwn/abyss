package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type searchJSONDecoded struct {
	Query string `json:"query"`
	Notes []struct {
		Rel     string   `json:"rel"`
		Title   string   `json:"title"`
		Tags    []string `json:"tags"`
		Matches []struct {
			Line    int    `json:"line"`
			Snippet string `json:"snippet"`
		} `json:"matches"`
	} `json:"notes"`
}

func TestSearchJSONShapeAndAllLines(t *testing.T) {
	h := newTestServer(
		testNote(
			"agent/2026/12/2026-12-12-cache.md", "infra", "Cache Plan",
			"first needle line\ncache only\nthird needle and cache line",
		),
		testNote("agent/2026/12/2026-12-12-other.md", "infra", "Other", "nothing here"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/search.json?q=needle+cache", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type %q, want application/json", ct)
	}
	if strings.Contains(rec.Body.String(), "score") {
		t.Fatalf("JSON leaks score: %s", rec.Body.String())
	}

	var got searchJSONDecoded
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, rec.Body.String())
	}
	if got.Query != "needle cache" {
		t.Fatalf("query = %q", got.Query)
	}
	if len(got.Notes) != 1 {
		t.Fatalf("want 1 note, got %d: %s", len(got.Notes), rec.Body.String())
	}
	n := got.Notes[0]
	if n.Rel != "agent/2026/12/2026-12-12-cache.md" || n.Title != "Cache Plan" {
		t.Fatalf("note = %+v", n)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "infra" {
		t.Fatalf("tags = %+v", n.Tags)
	}
	if len(n.Matches) != 3 {
		t.Fatalf("want 3 line matches, got %d: %+v", len(n.Matches), n.Matches)
	}
	for i, want := range []int{1, 2, 3} {
		if n.Matches[i].Line != want {
			t.Errorf("match %d line = %d, want %d", i, n.Matches[i].Line, want)
		}
	}
	if !strings.Contains(n.Matches[0].Snippet, "needle") {
		t.Errorf("snippet missing raw text: %q", n.Matches[0].Snippet)
	}
}

func TestSearchJSONPathOnlyNoteEmptyMatches(t *testing.T) {
	h := newTestServer(
		testNote("agent/2026/12/2026-12-12-needle.md", "infra", "Plan", "body has no term"),
	).Handler()

	rec := do(t, h, http.MethodGet, "/search.json?q=needle", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"matches":[]`) {
		t.Fatalf("path-only note must render matches as []: %s", rec.Body.String())
	}
}

func TestSearchJSONEmptyQuery(t *testing.T) {
	h := newTestServer(testNote("agent/2026/12/2026-12-12-a.md", "infra", "A", "needle")).Handler()

	for _, target := range []string{"/search.json", "/search.json?q=", "/search.json?q=+++"} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != `{"query":"","notes":[]}` {
			t.Fatalf("%s: body %s", target, got)
		}
	}
}
