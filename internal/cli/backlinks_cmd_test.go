package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestBacklinksTextAndJSON(t *testing.T) {
	f := newFixture(t)
	target := f.create("go", "cache guide", "redis cache invalidation", store.Agent, noteTime(2026, 12, 12))
	f.create("web", "warmup", "see "+target.Rel+" for details", store.Agent, noteTime(2026, 12, 13))
	f.create("go", "other", "refers to "+target.Rel+" too", store.Agent, noteTime(2026, 12, 14))
	f.create("web", "unrelated", "nothing here", store.Agent, noteTime(2026, 12, 15))

	var out, errb bytes.Buffer
	code := cmdBacklinks([]string{target.Rel}, &out, &errb)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines %q", lines)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 3 {
			t.Fatalf("line %q", line)
		}
		if cols[0] == target.Rel {
			t.Fatalf("self in output: %q", line)
		}
		seen[cols[0]] = true
		if cols[0] == "agent/2026/12/2026-12-13-warmup.md" {
			if cols[1] != "web" || cols[2] != "warmup" {
				t.Fatalf("warmup cols %q", cols)
			}
		}
	}
	if len(seen) != 2 {
		t.Fatalf("seen %v", seen)
	}

	out.Reset()
	errb.Reset()
	code = cmdBacklinks([]string{target.Rel, "--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errb.String())
	}
	var rows []struct {
		Rel   string   `json:"rel"`
		Title string   `json:"title"`
		Tags  []string `json:"tags"`
	}
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("json: %v (%q)", err, out.String())
	}
	if len(rows) != 2 {
		t.Fatalf("rows %+v", rows)
	}
	for _, r := range rows {
		if r.Rel == target.Rel {
			t.Fatalf("self in json: %+v", r)
		}
		if r.Tags == nil || len(r.Tags) != 1 {
			t.Fatalf("tags %+v", r)
		}
	}
}

func TestBacklinksJSONEmptyAndNonNilTags(t *testing.T) {
	f := newFixture(t)
	target := f.create("lone", "target", "alpha beta", store.Agent, noteTime(2026, 12, 12))

	var out, errb bytes.Buffer
	if code := cmdBacklinks([]string{target.Rel}, &out, &errb); code != 0 {
		t.Fatalf("empty text code %d, stderr %q", code, errb.String())
	}
	if out.String() != "" {
		t.Fatalf("want empty output, got %q", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := cmdBacklinks([]string{target.Rel, "--json"}, &out, &errb); code != 0 {
		t.Fatalf("empty json code %d, stderr %q", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("want [], got %q", out.String())
	}

	legacy := filepath.Join(f.repoDir, "agent", "legacy-note.md")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("---\ntitle: untagged note\ntags: []\n---\nlink "+target.Rel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := cmdBacklinks([]string{target.Rel, "--json"}, &out, &errb); code != 0 {
		t.Fatalf("tags json code %d, stderr %q", code, errb.String())
	}
	if !strings.Contains(out.String(), `"tags":[]`) {
		t.Fatalf("want non-nil tags, got %q", out.String())
	}
}

func TestBacklinksErrors(t *testing.T) {
	f := newFixture(t)
	target := f.create("go", "target", "alpha", store.Agent, noteTime(2026, 12, 12))

	var out, errb bytes.Buffer
	if code := cmdBacklinks([]string{"missing-ref"}, &out, &errb); code != 1 {
		t.Fatalf("missing ref code %d, want 1", code)
	}
	for _, args := range [][]string{
		{},
		{target.Rel, "extra"},
		{target.Rel, "--bogus"},
	} {
		out.Reset()
		errb.Reset()
		if code := cmdBacklinks(args, &out, &errb); code != 2 {
			t.Fatalf("%v: code %d, want 2", args, code)
		}
	}
}
