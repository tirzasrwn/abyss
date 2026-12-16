package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestTagSuggestRanksRelevantExcludesCurrentAndMarksSingleUse(t *testing.T) {
	f := newFixture(t)
	target := f.createWithTags([]string{"current"}, "Postgres vacuum tuning", "postgres index bloat and vacuum plan\n", store.Agent, noteTime(2026, 12, 12))
	f.createWithTags([]string{"postgres"}, "Postgres index bloat", "vacuum tuning for postgres tables\n", store.Agent, noteTime(2026, 12, 11))
	f.createWithTags([]string{"postgres"}, "Postgres migrations", "postgres schema changes\n", store.Agent, noteTime(2026, 12, 10))
	f.createWithTags([]string{"current"}, "Vacuum again", "postgres vacuum current tag note\n", store.Agent, noteTime(2026, 12, 9))
	f.createWithTags([]string{"once"}, "Vacuum cleaner", "vacuum the floor\n", store.Agent, noteTime(2026, 12, 8))
	f.createWithTags([]string{"go"}, "Go concurrency", "goroutines and channels\n", store.Agent, noteTime(2026, 12, 7))

	code, out, errs := runCLI(t, nil, "tag", "suggest", target.Rel)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d: %q", len(lines), out)
	}
	first := strings.Split(lines[0], "\t")
	second := strings.Split(lines[1], "\t")
	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("bad tsv rows: %q", out)
	}
	if first[0] != "postgres" || first[2] != "2" || first[3] != "-" {
		t.Fatalf("first row = %v", first)
	}
	if second[0] != "once" || second[2] != "1" || second[3] != "single-use" {
		t.Fatalf("second row = %v", second)
	}
	if strings.Contains(out, "current") || strings.Contains(out, "go") {
		t.Fatalf("unexpected suggestions: %q", out)
	}
	if strings.Count(first[1], ".") != 1 || len(strings.Split(first[1], ".")[1]) != 2 {
		t.Fatalf("score not 2 decimals: %q", first[1])
	}
}

func TestTagSuggestIgnoresStopwordOnlyOverlap(t *testing.T) {
	f := newFixture(t)
	f.createWithTags([]string{"popular"}, "In the notes", "in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 12))
	f.createWithTags([]string{"popular"}, "Another in note", "in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 11))
	f.createWithTags([]string{"popular"}, "Third in note", "in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 10))
	f.createWithTags([]string{"popular"}, "Fourth in note", "in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 9))
	f.createWithTags([]string{"literally"}, "Unrelated title", "in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 8))

	code, out, errs := runCLI(t, nil, "tag", "suggest", "--title", "in as at if no an my he us", "--text", "in the as at if no an my he us")
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if out != "" {
		t.Fatalf("stopword-only overlap suggested tags: %q", out)
	}

	f.createWithTags([]string{"postgres"}, "Postgres vacuum", "vacuum in the as at if no an my he us\n", store.Agent, noteTime(2026, 12, 7))
	code, out, errs = runCLI(t, nil, "tag", "suggest", "--title", "Postgres in as at if no an my he us", "--text", "vacuum in the as at if no an my he us")
	if code != 0 {
		t.Fatalf("with real term: code %d stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "postgres\t") {
		t.Fatalf("stopword-only tags leaked or outranked: %q", out)
	}
}

func TestTagSuggestTieBreakByTagName(t *testing.T) {
	f := newFixture(t)
	f.createWithTags([]string{"beta"}, "Vacuum beta", "vacuum body\n", store.Agent, noteTime(2026, 12, 12))
	f.createWithTags([]string{"alpha"}, "Vacuum alpha", "vacuum body\n", store.Agent, noteTime(2026, 12, 11))

	code, out, errs := runCLI(t, nil, "tag", "suggest", "--title", "Vacuum", "--text", "vacuum body")
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d: %q", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "alpha\t") || !strings.HasPrefix(lines[1], "beta\t") {
		t.Fatalf("tie order = %q", out)
	}
}

func TestTagSuggestLimitAndFlagsWithoutNote(t *testing.T) {
	f := newFixture(t)
	for _, tag := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		f.createWithTags([]string{tag}, "Postgres "+tag, "postgres vacuum body\n", store.Agent, noteTime(2026, 12, 12))
	}

	code, out, errs := runCLI(t, nil, "tag", "suggest", "--title", "Postgres vacuum", "--text", "postgres body")
	if code != 0 {
		t.Fatalf("default: code %d stderr %q", code, errs)
	}
	if got := len(strings.Split(strings.TrimSpace(out), "\n")); got != 5 {
		t.Fatalf("default limit rows = %d: %q", got, out)
	}

	code, out, errs = runCLI(t, nil, "tag", "suggest", "--body", "postgres vacuum body", "--limit", "2")
	if code != 0 {
		t.Fatalf("limit 2: code %d stderr %q", code, errs)
	}
	if got := len(strings.Split(strings.TrimSpace(out), "\n")); got != 2 {
		t.Fatalf("limit 2 rows = %d: %q", got, out)
	}

	code, out, errs = runCLI(t, nil, "tag", "suggest", "--title", "postgres vacuum", "--limit", "0")
	if code != 0 {
		t.Fatalf("limit 0: code %d stderr %q", code, errs)
	}
	if got := len(strings.Split(strings.TrimSpace(out), "\n")); got != 6 {
		t.Fatalf("limit 0 rows = %d: %q", got, out)
	}
}

func TestTagSuggestJSONShapeAndEmptyResult(t *testing.T) {
	f := newFixture(t)
	f.createWithTags([]string{"postgres"}, "Postgres vacuum", "vacuum body\n", store.Agent, noteTime(2026, 12, 12))
	f.createWithTags([]string{"postgres"}, "Postgres index", "bloat body\n", store.Agent, noteTime(2026, 12, 11))
	f.createWithTags([]string{"once"}, "Once note", "vacuum body\n", store.Agent, noteTime(2026, 12, 11))

	code, out, errs := runCLI(t, nil, "tag", "suggest", "--title", "Postgres vacuum", "--text", "vacuum", "--json")
	if code != 0 {
		t.Fatalf("json: code %d stderr %q", code, errs)
	}
	var got []struct {
		Tag       string  `json:"tag"`
		Score     float64 `json:"score"`
		Count     int     `json:"count"`
		SingleUse bool    `json:"single_use"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(got) != 2 || got[0].Tag != "postgres" || got[0].Count != 2 || got[0].SingleUse || !got[1].SingleUse {
		t.Fatalf("json rows = %+v", got)
	}
	if got[0].Score <= 0 || got[0].Score <= got[1].Score {
		t.Fatalf("scores = %+v", got)
	}

	code, out, errs = runCLI(t, nil, "tag", "suggest", "--title", "zzzz", "--json")
	if code != 0 || out != "[]\n" {
		t.Fatalf("empty json: code %d out %q stderr %q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "tag", "suggest", "--title", "zzzz")
	if code != 0 || out != "" {
		t.Fatalf("empty text: code %d out %q stderr %q", code, out, errs)
	}
}

func TestTagSuggestRejectsInvalidInput(t *testing.T) {
	f := newFixture(t)
	note := f.create("demo", "title", "body\n", store.Agent, noteTime(2026, 12, 12))

	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no input", []string{"tag", "suggest"}, 2, "ref or --title/--text"},
		{"too many refs", []string{"tag", "suggest", "a", "b"}, 2, "one ref"},
		{"ref and text", []string{"tag", "suggest", note.Rel, "--text", "x"}, 2, "not both"},
		{"text and body", []string{"tag", "suggest", "--title", "x", "--text", "a", "--body", "b"}, 2, "--text and --body"},
		{"whitespace title", []string{"tag", "suggest", "--title", "   "}, 2, "ref or --title/--text"},
		{"whitespace text", []string{"tag", "suggest", "--text", " \t "}, 2, "ref or --title/--text"},
		{"whitespace body", []string{"tag", "suggest", "--body", "   "}, 2, "ref or --title/--text"},
		{"bad limit", []string{"tag", "suggest", "--title", "x", "--limit", "-1"}, 2, "--limit"},
		{"unknown flag", []string{"tag", "suggest", "--title", "x", "--nope"}, 2, "unknown flag"},
		{"missing ref", []string{"tag", "suggest", "missing-note"}, 1, "missing-note"},
	} {
		code, out, errs := runCLI(t, nil, tc.args...)
		if code != tc.code || out != "" || !strings.Contains(errs, tc.want) {
			t.Fatalf("%s: code %d out %q stderr %q (want %d, %q)", tc.name, code, out, errs, tc.code, tc.want)
		}
	}
}

func TestTagSuggestHelp(t *testing.T) {
	code, out, _ := runCLI(t, nil, "help", "tag")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"tag suggest", "--title", "--text", "--body", "--limit", "--json"} {
		if !strings.Contains(out, want) {
			t.Errorf("tag help missing %q: %q", want, out)
		}
	}
	var synopsis string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "tag suggest --title") {
			synopsis = line
			break
		}
	}
	if !strings.Contains(synopsis, "--body") {
		t.Errorf("tag suggest synopsis missing --body: %q", synopsis)
	}
}
