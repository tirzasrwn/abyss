package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"abyss/internal/gitx"
)

const legacyDoc = `---
project: Legacy Project
title: Old Note
created: 2020-01-02T03:04:05Z
updated: 2020-01-02T03:04:05Z
kept: extra value
---

first line
---
after a horizontal rule
`

const untaggedDoc = `---
title: Untagged
created: 2019-05-06T07:08:09Z
updated: 2019-05-06T07:08:09Z
---

no tags here
`

func migrateRepo(t *testing.T) (*gitx.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	id := gitx.Ident{Name: "T", Email: "t@example.com"}
	if err := gitx.Init(dir, "", id, nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	gr, err := gitx.Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	gr.Ident = id
	return gr, dir
}

func seedLegacy(t *testing.T, gr *gitx.Repo, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := gr.Commit([]string{rel}, "seed "+rel); err != nil {
		t.Fatalf("seed commit: %v", err)
	}
}

func commits(t *testing.T, dir string) int {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-list", "--count", "HEAD").CombinedOutput()
	if err != nil {
		t.Fatalf("rev-list: %v\n%s", err, out)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("rev-list count %q: %v", out, err)
	}
	return n
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMigrateTagsDryRunWritesNothing(t *testing.T) {
	gr, dir := migrateRepo(t)
	legacyRel := "agent/2020/01/2020-01-02-old.md"
	untaggedRel := "agent/2019/05/2019-05-06-untagged.md"
	seedLegacy(t, gr, dir, legacyRel, legacyDoc)
	seedLegacy(t, gr, dir, untaggedRel, untaggedDoc)
	beforeLegacy, beforeUntagged := readFile(t, dir, legacyRel), readFile(t, dir, untaggedRel)
	beforeCommits := commits(t, dir)

	rep, err := MigrateTags(dir, gr, true)
	if err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	if !rep.DryRun {
		t.Fatalf("report not marked dry run")
	}
	if len(rep.Changed) != 2 {
		t.Fatalf("changed = %v", rep.Changed)
	}
	if len(rep.Untagged) != 1 || rep.Untagged[0] != untaggedRel {
		t.Fatalf("untagged = %v", rep.Untagged)
	}
	legacyChange := changeFor(t, rep, legacyRel)
	if legacyChange.Project != "legacy-project" || strings.Join(legacyChange.Tags, ",") != "legacy-project" || legacyChange.Untagged {
		t.Fatalf("legacy change = %+v", legacyChange)
	}
	untaggedChange := changeFor(t, rep, untaggedRel)
	if untaggedChange.Project != "" || !untaggedChange.Untagged {
		t.Fatalf("untagged change = %+v", untaggedChange)
	}
	if got := readFile(t, dir, legacyRel); got != beforeLegacy {
		t.Fatalf("dry run rewrote legacy note")
	}
	if got := readFile(t, dir, untaggedRel); got != beforeUntagged {
		t.Fatalf("dry run rewrote untagged note")
	}
	if after := commits(t, dir); after != beforeCommits {
		t.Fatalf("dry run committed: %d -> %d", beforeCommits, after)
	}
}

func TestMigrateTagsRewritesLegacyNotes(t *testing.T) {
	gr, dir := migrateRepo(t)
	legacyRel := "agent/2020/01/2020-01-02-old.md"
	untaggedRel := "agent/2019/05/2019-05-06-untagged.md"
	seedLegacy(t, gr, dir, legacyRel, legacyDoc)
	seedLegacy(t, gr, dir, untaggedRel, untaggedDoc)
	beforeCommits := commits(t, dir)
	before, err := Parse(legacyRel, []byte(legacyDoc))
	if err != nil {
		t.Fatalf("Parse seed: %v", err)
	}

	rep, err := MigrateTags(dir, gr, false)
	if err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	if len(rep.Changed) != 2 {
		t.Fatalf("changed = %v", rep.Changed)
	}
	if len(rep.Untagged) != 1 || rep.Untagged[0] != untaggedRel {
		t.Fatalf("untagged = %v", rep.Untagged)
	}
	if after := commits(t, dir); after != beforeCommits+1 {
		t.Fatalf("commits %d -> %d, want exactly one", beforeCommits, after)
	}
	subject := strings.TrimSpace(gitOut(t, dir, "log", "-1", "--pretty=%s"))
	if subject != "migrate: project → tags (2 notes)" {
		t.Fatalf("commit subject %q", subject)
	}

	note, err := Parse(legacyRel, []byte(readFile(t, dir, legacyRel)))
	if err != nil {
		t.Fatalf("Parse migrated: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "legacy-project" {
		t.Fatalf("tags = %v", note.Tags)
	}
	if !note.Created.Equal(before.Created) || !note.Updated.Equal(before.Updated) {
		t.Fatalf("timestamps changed: %v/%v -> %v/%v", before.Created, before.Updated, note.Created, note.Updated)
	}
	if string(note.Body) != string(before.Body) {
		t.Fatalf("body changed:\n%q\n%q", before.Body, note.Body)
	}
	if got, _ := note.Extra["kept"].(string); got != "extra value" {
		t.Fatalf("extra key lost: %#v", note.Extra)
	}
	if strings.Contains(readFile(t, dir, legacyRel), "project:") {
		t.Fatalf("project key still written")
	}

	untagged, err := Parse(untaggedRel, []byte(readFile(t, dir, untaggedRel)))
	if err != nil {
		t.Fatalf("Parse untagged: %v", err)
	}
	if len(untagged.Tags) != 1 || untagged.Tags[0] != "untagged" {
		t.Fatalf("untagged tags = %v", untagged.Tags)
	}

	again, err := MigrateTags(dir, gr, false)
	if err != nil {
		t.Fatalf("second MigrateTags: %v", err)
	}
	if len(again.Changed) != 0 {
		t.Fatalf("second run changed %v", again.Changed)
	}
	if after := commits(t, dir); after != beforeCommits+1 {
		t.Fatalf("second run committed: %d", after)
	}
}

func TestMigrateTagsKeepsExistingTagsAndDropsProject(t *testing.T) {
	gr, dir := migrateRepo(t)
	rel := "human/2020/01/hybrid.md"
	doc := "---\ntags: [kept]\nproject: stale\ntitle: Hybrid\n---\n\nbody\n"
	seedLegacy(t, gr, dir, rel, doc)

	if _, err := MigrateTags(dir, gr, false); err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	note, err := Parse(rel, []byte(readFile(t, dir, rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "kept" {
		t.Fatalf("tags = %v", note.Tags)
	}
	if strings.Contains(readFile(t, dir, rel), "project:") {
		t.Fatalf("project key survived")
	}
}

func changeFor(t *testing.T, rep MigrationReport, rel string) MigrationChange {
	t.Helper()
	for _, ch := range rep.Notes {
		if ch.Rel == rel {
			return ch
		}
	}
	t.Fatalf("no change report for %s: %+v", rel, rep.Notes)
	return MigrationChange{}
}

func TestMigrateTagsAddsFrontmatterToBodyOnlyNote(t *testing.T) {
	gr, dir := migrateRepo(t)
	rel := "agent/2018/03/body-only.md"
	const content = "plain body\nsecond line\n"
	seedLegacy(t, gr, dir, rel, content)

	rep, err := MigrateTags(dir, gr, false)
	if err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	if len(rep.Untagged) != 1 || rep.Untagged[0] != rel {
		t.Fatalf("untagged = %v", rep.Untagged)
	}
	ch := changeFor(t, rep, rel)
	if !ch.Untagged || ch.Project != "" {
		t.Fatalf("change = %+v", ch)
	}
	got := readFile(t, dir, rel)
	if !strings.HasPrefix(got, "---\n") {
		t.Fatalf("frontmatter not added: %q", got)
	}
	note, err := Parse(rel, []byte(got))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "untagged" {
		t.Fatalf("tags = %v", note.Tags)
	}
	if string(note.Body) != content {
		t.Fatalf("body changed: %q", note.Body)
	}
}

func TestMigrateTagsParsesCRLFFrontmatter(t *testing.T) {
	gr, dir := migrateRepo(t)
	rel := "agent/2018/04/crlf.md"
	doc := "---\r\nproject: CRLF Project\r\ntitle: CRLF\r\ncreated: 2018-04-05T06:07:08Z\r\nupdated: 2018-04-05T06:07:08Z\r\n---\r\n\r\nbody on crlf\r\n"
	before, err := Parse(rel, []byte(doc))
	if err != nil {
		t.Fatalf("Parse seed: %v", err)
	}
	if len(before.Tags) != 1 || before.Tags[0] != "crlf-project" {
		t.Fatalf("CRLF frontmatter not parsed: %v", before.Tags)
	}
	seedLegacy(t, gr, dir, rel, doc)

	rep, err := MigrateTags(dir, gr, false)
	if err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	ch := changeFor(t, rep, rel)
	if ch.Project != "crlf-project" || strings.Join(ch.Tags, ",") != "crlf-project" {
		t.Fatalf("change = %+v", ch)
	}
	note, err := Parse(rel, []byte(readFile(t, dir, rel)))
	if err != nil {
		t.Fatalf("Parse migrated: %v", err)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "crlf-project" {
		t.Fatalf("tags = %v", note.Tags)
	}
	if string(note.Body) != string(before.Body) {
		t.Fatalf("body changed: %q -> %q", before.Body, note.Body)
	}
}

func TestMigrateTagsDropsEmptyOrInvalidProjectWithTags(t *testing.T) {
	gr, dir := migrateRepo(t)
	notes := map[string]string{
		"agent/2018/05/empty-project.md":   "---\ntags: [kept]\nproject:\ntitle: Empty\n---\n\nbody\n",
		"agent/2018/05/invalid-project.md": "---\ntags: [kept]\nproject: \"!!!\"\ntitle: Invalid\n---\n\nbody\n",
	}
	rels := make([]string, 0, len(notes))
	for rel, doc := range notes {
		seedLegacy(t, gr, dir, rel, doc)
		rels = append(rels, rel)
	}

	rep, err := MigrateTags(dir, gr, false)
	if err != nil {
		t.Fatalf("MigrateTags: %v", err)
	}
	for _, rel := range rels {
		ch := changeFor(t, rep, rel)
		if ch.Untagged || strings.Join(ch.Tags, ",") != "kept" {
			t.Fatalf("%s change = %+v", rel, ch)
		}
		if strings.Contains(readFile(t, dir, rel), "project:") {
			t.Fatalf("%s kept project key", rel)
		}
	}
	if ch := changeFor(t, rep, "agent/2018/05/invalid-project.md"); ch.Project != "!!!" {
		t.Fatalf("invalid project report = %+v", ch)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}
