package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestNewAcceptsRepeatableTag(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("body"), "new",
		"--tag", "Alpha", "--tag", "beta", "--title", "multi", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	n, err := store.Parse(strings.TrimSuffix(out, "\n"), []byte(f.read(strings.TrimSuffix(out, "\n"))))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(n.Tags, ",") != "alpha,beta" {
		t.Fatalf("tags = %v", n.Tags)
	}

	code, out, errs = runCLI(t, strings.NewReader("body"), "new",
		"--tags", "one, Two", "--title", "comma", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	n, err = store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(n.Tags, ",") != "one,two" {
		t.Fatalf("tags = %v", n.Tags)
	}
}

func TestNewWithoutTagsIsUsageError(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("body"), "new", "--title", "no tags", "--file", "-")
	if code != 2 {
		t.Fatalf("code %d, want 2 (stderr %q)", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "--tag") {
		t.Fatalf("stderr %q", errs)
	}
	entries, _ := os.ReadDir(filepath.Join(f.repoDir, "agent"))
	if len(entries) != 0 {
		t.Fatalf("note written without tags")
	}
}

func TestProjectFlagDeprecated(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("body"), "new",
		"--project", "Demo", "--title", "legacy flag", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(errs, "--project is deprecated, use --tag") {
		t.Fatalf("no deprecation warning: %q", errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "demo" {
		t.Fatalf("tags = %v", n.Tags)
	}
}

func TestEditReplacesAndKeepsTags(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "edit tags", "old body", store.Agent, noteTime(2026, 12, 12))

	code, _, errs := runCLI(t, strings.NewReader("new body"), "edit", n.Rel,
		"--tag", "alpha", "--tag", "Beta", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "alpha,beta" {
		t.Fatalf("tags = %v", got.Tags)
	}

	code, _, errs = runCLI(t, strings.NewReader("third body"), "edit", n.Rel, "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	got, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "alpha,beta" {
		t.Fatalf("edit without --tag dropped tags: %v", got.Tags)
	}

	code, _, errs = runCLI(t, strings.NewReader("x"), "edit", n.Rel,
		"--tags", "solo", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	got, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "solo" {
		t.Fatalf("tags = %v", got.Tags)
	}
}

func TestProjectsAliasWarns(t *testing.T) {
	f := newFixture(t)
	f.create("demo", "one", "body", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, strings.NewReader(""), "projects")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, "demo\t1") {
		t.Fatalf("out %q", out)
	}
	if !strings.Contains(errs, "projects is deprecated, use tags") {
		t.Fatalf("stderr %q", errs)
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "tags")
	if code != 0 || errs != "" {
		t.Fatalf("tags code %d stderr %q", code, errs)
	}
	var counts []struct {
		Tag   string `json:"tag"`
		Count int    `json:"count"`
	}
	code, out, errs = runCLI(t, strings.NewReader(""), "tags", "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	if err := json.Unmarshal([]byte(out), &counts); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(counts) != 1 || counts[0].Tag != "demo" || counts[0].Count != 1 {
		t.Fatalf("counts %+v", counts)
	}
}

func TestSearchJSONEnvelope(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "cache notes", "redis cache invalidation\nplain line\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, strings.NewReader(""), "search", "redis", "--json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	var env struct {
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
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if env.Query != "redis" {
		t.Fatalf("query %q", env.Query)
	}
	if len(env.Notes) != 1 || env.Notes[0].Rel != n.Rel {
		t.Fatalf("notes %+v", env.Notes)
	}
	if len(env.Notes[0].Tags) != 1 || env.Notes[0].Tags[0] != "demo" {
		t.Fatalf("tags %+v", env.Notes[0].Tags)
	}

	var raw struct {
		Notes []map[string]json.RawMessage `json:"notes"`
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("json raw: %v", err)
	}
	if string(raw.Notes[0]["matches"]) == "null" {
		t.Fatalf("matches encoded as null")
	}
	if !strings.HasPrefix(string(raw.Notes[0]["matches"]), "[") {
		t.Fatalf("matches not an array: %s", raw.Notes[0]["matches"])
	}
}

func TestMigrateTagsCLI(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2020/01/2020-01-02-legacy.md"
	doc := "---\nproject: Legacy\nproject_extra: kept\ntitle: Legacy\ncreated: 2020-01-02T03:04:05Z\nupdated: 2020-01-02T03:04:05Z\n---\n\nbody line\n---\nstill body\n"
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Commit([]string{rel}, "seed legacy"); err != nil {
		t.Fatalf("seed commit: %v", err)
	}
	before := f.read(rel)
	beforeCommits := countCommits(t, f.repoDir)

	code, out, errs := runCLI(t, strings.NewReader(""), "migrate-tags", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, rel+": project=legacy → tags=[legacy]") {
		t.Fatalf("dry run missing mapping: %q", out)
	}
	if !strings.Contains(out, "changed 1, untagged 0") {
		t.Fatalf("dry run output %q", out)
	}
	if after := f.read(rel); after != before {
		t.Fatalf("dry run wrote the note")
	}
	if after := countCommits(t, f.repoDir); after != beforeCommits {
		t.Fatalf("dry run committed")
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "migrate-tags")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, rel+": project=legacy → tags=[legacy]") {
		t.Fatalf("real run missing mapping: %q", out)
	}
	if !strings.Contains(out, "changed 1, untagged 0") {
		t.Fatalf("output %q", out)
	}
	if after := countCommits(t, f.repoDir); after != beforeCommits+1 {
		t.Fatalf("commits %d -> %d", beforeCommits, after)
	}
	note, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "legacy" {
		t.Fatalf("tags %v", note.Tags)
	}
	if got, _ := note.Extra["project_extra"].(string); got != "kept" {
		t.Fatalf("extra key lost: %#v", note.Extra)
	}

	code, out, _ = runCLI(t, strings.NewReader(""), "migrate-tags")
	if code != 0 || out != "changed 0, untagged 0\n" {
		t.Fatalf("second run code %d out %q", code, out)
	}
	if after := countCommits(t, f.repoDir); after != beforeCommits+1 {
		t.Fatalf("second run committed")
	}
}

func TestMigrateTagsCLIBodyOnlyUntagged(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2018/03/2018-03-04-body-only.md"
	const body = "plain body\nsecond line\n"
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Commit([]string{rel}, "seed body-only"); err != nil {
		t.Fatalf("seed commit: %v", err)
	}

	code, out, errs := runCLI(t, strings.NewReader(""), "migrate-tags")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, rel+": (none) → untagged") || !strings.Contains(out, "changed 1, untagged 1") {
		t.Fatalf("output %q", out)
	}
	got := f.read(rel)
	if !strings.HasPrefix(got, "---\n") {
		t.Fatalf("frontmatter not added: %q", got)
	}
	note, err := store.Parse(rel, []byte(got))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "untagged" || string(note.Body) != body {
		t.Fatalf("note tags=%v body=%q", note.Tags, note.Body)
	}
}

func TestMigrateTagsRefusesDirtyWorktree(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2020/01/2020-01-02-legacy.md"
	doc := "---\nproject: Legacy\ntitle: Legacy\n---\n\nbody\n"
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Commit([]string{rel}, "seed legacy"); err != nil {
		t.Fatalf("seed commit: %v", err)
	}
	before := f.read(rel)
	beforeCommits := countCommits(t, f.repoDir)
	dirty := filepath.Join(f.repoDir, "notes.txt")
	if err := os.WriteFile(dirty, []byte("uncommitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errs := runCLI(t, strings.NewReader(""), "migrate-tags")
	if code != 1 {
		t.Fatalf("code %d, want 1 (stderr %q)", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "uncommitted changes") || !strings.Contains(errs, "notes.txt") {
		t.Fatalf("stderr %q", errs)
	}
	if after := f.read(rel); after != before {
		t.Fatalf("migration rewrote a note despite dirty worktree")
	}
	if after := countCommits(t, f.repoDir); after != beforeCommits {
		t.Fatalf("migration committed despite dirty worktree")
	}
}

func countCommits(t *testing.T, dir string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSpace(gitOutLocal(t, dir, "rev-list", "--count", "HEAD")))
	if err != nil {
		t.Fatalf("rev-list count: %v", err)
	}
	return n
}
