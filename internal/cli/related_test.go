package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestRelatedTextAndJSON(t *testing.T) {
	f := newFixture(t)
	target := f.create("go", "cache guide", "redis cache invalidation", store.Agent, noteTime(2026, 12, 12))
	related := f.create("go", "warmup", "redis cache warming", store.Agent, noteTime(2026, 12, 13))
	f.create("web", "unrelated", "nothing here", store.Agent, noteTime(2026, 12, 14))

	code, out, errs := runCLI(t, strings.NewReader(""), "related", target.Rel)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	line := strings.TrimSpace(out)
	cols := strings.Split(line, "\t")
	if len(cols) != 3 || cols[0] != related.Rel || cols[1] != "12" || cols[2] != "tags:go terms:cache,redis" {
		t.Fatalf("line %q", line)
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "related", target.Rel, "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var rows []struct {
		Rel         string   `json:"rel"`
		Title       string   `json:"title"`
		Tags        []string `json:"tags"`
		Score       int      `json:"score"`
		SharedTags  []string `json:"shared_tags"`
		SharedTerms []string `json:"shared_terms"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(rows) != 1 || rows[0].Rel != related.Rel || rows[0].Title != "warmup" ||
		rows[0].Score != 12 || len(rows[0].Tags) != 1 || rows[0].Tags[0] != "go" ||
		len(rows[0].SharedTags) != 1 || rows[0].SharedTags[0] != "go" ||
		len(rows[0].SharedTerms) != 2 || rows[0].SharedTerms[0] != "cache" || rows[0].SharedTerms[1] != "redis" {
		t.Fatalf("rows %+v", rows)
	}
}

func TestRelatedJSONEmptyIsArray(t *testing.T) {
	f := newFixture(t)
	target := f.create("lone", "target", "alpha beta", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, strings.NewReader(""), "related", target.Rel, "--json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("want [], got %q", out)
	}
}

func TestRelatedLimitAndErrors(t *testing.T) {
	f := newFixture(t)
	target := f.create("bulk", "target", "alpha", store.Agent, noteTime(2026, 12, 1))
	for i, title := range []string{"one", "two", "three", "four", "five", "six", "seven"} {
		f.create("bulk", title, "beta", store.Agent, noteTime(2026, 12, i+2))
	}

	code, out, errs := runCLI(t, strings.NewReader(""), "related", target.Rel)
	if code != 0 {
		t.Fatalf("default code %d, stderr %q", code, errs)
	}
	if n := strings.Count(strings.TrimSpace(out), "\n") + 1; n != 5 {
		t.Fatalf("default limit rows %d: %q", n, out)
	}
	if strings.Contains(out, target.Rel) {
		t.Fatalf("self in output: %q", out)
	}

	code, out, _ = runCLI(t, strings.NewReader(""), "related", target.Rel, "--limit", "0")
	if code != 0 {
		t.Fatalf("limit 0 code %d", code)
	}
	if n := strings.Count(strings.TrimSpace(out), "\n") + 1; n != 7 {
		t.Fatalf("limit 0 rows %d: %q", n, out)
	}

	if code, _, _ := runCLI(t, strings.NewReader(""), "related", "missing-ref"); code != 1 {
		t.Fatalf("missing ref code %d, want 1", code)
	}
	for _, args := range [][]string{
		{"related", target.Rel, "--limit", "-1"},
		{"related", target.Rel, "--limit", "nope"},
		{"related"},
	} {
		if code, _, _ := runCLI(t, strings.NewReader(""), args...); code != 2 {
			t.Fatalf("%v: code %d, want 2", args, code)
		}
	}
}
