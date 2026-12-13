package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestTagCommandEditsOnlyTags(t *testing.T) {
	f := newFixture(t)
	note := f.create("demo", "note", "body stays\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "tag", note.Rel, "--add", "extra")
	if code != 0 {
		t.Fatalf("add: %d %s", code, errs)
	}
	if got := strings.TrimSpace(out); got != "demo,extra" {
		t.Fatalf("tags after add = %q", got)
	}

	code, out, _ = runCLI(t, nil, "tag", note.Rel, "--rm", "demo")
	if code != 0 || strings.TrimSpace(out) != "extra" {
		t.Fatalf("rm: %d %q", code, out)
	}

	code, out, _ = runCLI(t, nil, "tag", note.Rel, "--set", "a, b", "--json")
	if code != 0 {
		t.Fatalf("set: %d", code)
	}
	var res struct {
		Rel  string   `json:"rel"`
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(res.Tags) != 2 || res.Tags[0] != "a" || res.Tags[1] != "b" {
		t.Fatalf("json tags = %v", res.Tags)
	}

	body := f.read(note.Rel)
	if !strings.Contains(body, "body stays") {
		t.Fatalf("body changed: %q", body)
	}

	code, _, errs = runCLI(t, nil, "tag", note.Rel, "--rm", "a,b")
	if code != 1 || !strings.Contains(errs, "tag") {
		t.Fatalf("empty tags: %d %q", code, errs)
	}
}
