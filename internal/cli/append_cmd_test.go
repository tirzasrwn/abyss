package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func runAppend(t *testing.T, in io.Reader, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cmdAppend(args, in, &out, &errb)
	return code, out.String(), errb.String()
}

func TestAppendAppendsWithBlankLine(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	code, out, errs := runAppend(t, strings.NewReader("new section\n"), n.Rel, "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old body\n\nnew section\n" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestAppendRequiresBody(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	code, out, errs := runAppend(t, nil, n.Rel)
	if code != 1 || out != "" {
		t.Fatalf("code %d out %q errs %q", code, out, errs)
	}
	if !strings.Contains(errs, "body") || !strings.Contains(errs, "--file") {
		t.Fatalf("stderr = %q", errs)
	}
	if f.read(n.Rel) != before {
		t.Fatalf("note changed")
	}
}

func TestAppendRefusesEmptyAddition(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	for _, args := range [][]string{
		{n.Rel, "--file", "-"},
		{n.Rel, "--file", "-", "--force"},
	} {
		code, _, errs := runAppend(t, strings.NewReader(" \n\t"), args...)
		if code != 1 || !strings.Contains(errs, "empty") {
			t.Fatalf("args %v: code %d stderr %q", args, code, errs)
		}
		if f.read(n.Rel) != before {
			t.Fatalf("args %v changed note", args)
		}
	}
}

func TestAppendUsageErrors(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	for _, args := range [][]string{
		{},
		{n.Rel, "other", "--file", "-"},
		{n.Rel, "--if-updated", "not-a-time", "--file", "-"},
		{n.Rel, "--author", "robot", "--file", "-"},
	} {
		code, _, _ := runAppend(t, strings.NewReader("x"), args...)
		if code != 2 {
			t.Fatalf("args %v: code %d, want 2", args, code)
		}
	}
}

func TestAppendStaleAndForce(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2020, 1, 2))
	before := f.read(n.Rel)
	old := n.Updated.Add(-time.Hour).Format(time.RFC3339)
	code, _, errs := runAppend(t, strings.NewReader("new"), n.Rel, "--file", "-", "--if-updated", old)
	if code != 1 {
		t.Fatalf("stale code %d, stderr %q", code, errs)
	}
	if !strings.Contains(errs, "changed") {
		t.Fatalf("stderr = %q", errs)
	}
	if f.read(n.Rel) != before {
		t.Fatalf("stale append changed note")
	}
	code, _, errs = runAppend(t, strings.NewReader("new"), n.Rel, "--file", "-", "--if-updated", old, "--force")
	if code != 0 {
		t.Fatalf("force code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old body\n\nnew" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestAppendStaleRaceDetectedWithoutFlag(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2020, 1, 2))
	in := &hookReader{data: "new body", hook: func() {
		cur, err := f.st.ReadActor(store.Agent, n.Rel)
		if err != nil {
			t.Fatalf("ReadActor: %v", err)
		}
		cur.Updated = noteTime(2031, 1, 1)
		if err := os.WriteFile(filepath.Join(f.repoDir, filepath.FromSlash(n.Rel)), cur.Format(), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}}
	code, _, errs := runAppend(t, in, n.Rel, "--file", "-")
	if code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if !strings.Contains(errs, "2031") || !strings.Contains(errs, "2020") {
		t.Fatalf("stderr does not carry both timestamps: %q", errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old body" {
		t.Fatalf("body changed: %q", parsed.Body)
	}
}

func TestAppendHumanRefusedAndAllowed(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "old", store.Human, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	code, _, errs := runAppend(t, strings.NewReader("x"), n.Rel, "--file", "-")
	if code != 1 || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if f.read(n.Rel) != before {
		t.Fatalf("refused append changed note")
	}
	code, _, errs = runAppend(t, strings.NewReader("x"), n.Rel, "--file", "-", "--allow-human-write")
	if code != 0 {
		t.Fatalf("allowed code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old\n\nx" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestAppendSectionAddsHeadingBeforeAddition(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, strings.NewReader("more detail\n"), n.Rel, "--file", "-", "--section", "Update")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old body\n\n## Update\n\nmore detail\n" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestAppendSectionRejectsEmptyAndMultilineTitle(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	for _, title := range []string{"", "   ", "One\nTwo"} {
		code, _, errs := runAppend(t, strings.NewReader("x"), n.Rel, "--file", "-", "--section", title)
		if code != 2 || !strings.Contains(errs, "append: --section") {
			t.Fatalf("section %q: code %d stderr %q, want 2 with --section error", title, code, errs)
		}
		if f.read(n.Rel) != before {
			t.Fatalf("section %q changed note", title)
		}
	}
}

func TestAppendLinksAddsSeeAlsoSectionInOrder(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, nil, n.Rel,
		"--link", "agent/2026/12/a.md",
		"--source", "https://example.com/report",
		"--link", "b.md")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "old body\n\n## Lihat juga\n\n- agent/2026/12/a.md\n- https://example.com/report\n- b.md"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendRejectsEmptyLinkAndSource(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	for _, args := range [][]string{
		{n.Rel, "--link", "  "},
		{n.Rel, "--source", ""},
	} {
		code, _, errs := runAppend(t, nil, args...)
		if code != 2 || !strings.Contains(errs, "append:") {
			t.Fatalf("args %v: code %d stderr %q, want 2 with append error", args, code, errs)
		}
		if f.read(n.Rel) != before {
			t.Fatalf("args %v changed note", args)
		}
	}
}

func TestAppendLinksMergeIntoTrailingSeeAlsoSection(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old\n\n## Lihat juga\n\n- a", store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, nil, n.Rel, "--link", "b")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := strings.Count(string(parsed.Body), "## Lihat juga"); got != 1 {
		t.Fatalf("Lihat juga headings = %d, body %q", got, parsed.Body)
	}
	if want := "old\n\n## Lihat juga\n\n- a\n\n- b"; string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendLinksMergeIntoSeeAlsoSectionInAddition(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	addition := "## Lihat juga\n\n- a\n\n## Next\n\nmore\n"
	code, _, errs := runAppend(t, strings.NewReader(addition), n.Rel, "--file", "-", "--link", "b")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "old body\n\n## Lihat juga\n\n- a\n- b\n\n## Next\n\nmore\n"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendLinksFallbackWhenSeeAlsoSectionNotTrailing(t *testing.T) {
	f := newFixture(t)
	body := "## Lihat juga\n\n- a\n\n## Other\n\ntext"
	n := f.create("demo", "hello", body, store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, nil, n.Rel, "--link", "b")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := body + "\n\n## Lihat juga\n\n- b"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendLinksFallbackWhenHeadingFollowsSeeAlso(t *testing.T) {
	f := newFixture(t)
	body := "## Lihat juga\n\n- a\n\n### Sub\n\nsub text"
	n := f.create("demo", "hello", body, store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, nil, n.Rel, "--link", "b")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := body + "\n\n## Lihat juga\n\n- b"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendLinksBlankLineAfterParagraph(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	addition := "## Lihat juga\n\nSee these\n"
	code, _, errs := runAppend(t, strings.NewReader(addition), n.Rel, "--file", "-", "--link", "b")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "old body\n\n## Lihat juga\n\nSee these\n\n- b\n"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendSectionAndLinksOrdering(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runAppend(t, strings.NewReader("extra\n"), n.Rel, "--file", "-", "--section", "Update", "--link", "ref")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "old body\n\n## Update\n\nextra\n\n## Lihat juga\n\n- ref"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
}

func TestAppendHumanAuthorRequiresFlag(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "old", store.Human, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	code, _, errs := runAppend(t, strings.NewReader("x"), n.Rel, "--file", "-", "--author", "human")
	if code != 1 || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if f.read(n.Rel) != before {
		t.Fatalf("refused human-authored append changed note")
	}
	code, _, errs = runAppend(t, strings.NewReader("x"), n.Rel, "--file", "-", "--author", "human", "--allow-human-write")
	if code != 0 {
		t.Fatalf("allowed code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(parsed.Body) != "old\n\nx" {
		t.Fatalf("body = %q", parsed.Body)
	}
}
