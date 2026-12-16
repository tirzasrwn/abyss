package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func TestReadBodyStripsFrontmatterAndRoundTripsThroughEdit(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "# Hello\n\nbody line\n\n---\n\nrule later\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "read", n.Rel, "--body")
	if code != 0 {
		t.Fatalf("read --body: code %d stderr %q", code, errs)
	}
	if out != string(n.Body) {
		t.Fatalf("read --body = %q, want %q", out, n.Body)
	}
	if strings.HasPrefix(out, "---") {
		t.Fatalf("read --body kept frontmatter: %q", out)
	}
	code, aliasOut, errs := runCLI(t, nil, "read", n.Rel, "--no-frontmatter")
	if code != 0 || aliasOut != out {
		t.Fatalf("read --no-frontmatter: code %d out %q stderr %q", code, aliasOut, errs)
	}

	bodyPath := filepath.Join(f.root, "body.md")
	if err := os.WriteFile(bodyPath, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errs = runCLI(t, nil, "edit", n.Rel, "--file", bodyPath)
	if code != 0 {
		t.Fatalf("edit round trip: code %d stderr %q", code, errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != string(n.Body) {
		t.Fatalf("body after round trip = %q, want %q", got.Body, n.Body)
	}
	if strings.Join(got.Tags, ",") != "demo" {
		t.Fatalf("tags after round trip = %v", got.Tags)
	}
}

func TestReadBodyAllowsSlicesHarmlessly(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "slices", "# T\n\n## A\none\n## B\ntwo\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "read", n.Rel, "--body", "--lines", "1-1")
	if code != 0 || out != "# T\n" {
		t.Fatalf("read --body --lines: code %d out %q stderr %q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "read", n.Rel, "--body", "--section", "A")
	if code != 0 || out != "## A\none\n" {
		t.Fatalf("read --body --section: code %d out %q stderr %q", code, out, errs)
	}
}

func TestEditRejectsBodyWithFrontmatter(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body\n", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)

	for _, tc := range []struct {
		name string
		body string
		args []string
	}{
		{"block", "---\ntags: [demo]\n---\nnew body\n", nil},
		{"leading blanks", "\n\n---\ntags: [demo]\n---\nnew body\n", nil},
		{"bom", "\xef\xbb\xbf---\ntags: [demo]\n---\nnew body\n", nil},
		{"blanks then bom", "\n\n\xef\xbb\xbf---\ntags: [demo]\n---\nnew body\n", nil},
		{"crlf", "---\r\ntags: [demo]\r\n---\r\nnew body\r\n", nil},
		{"indented", "  ---\ntags: [demo]\n---\nnew body\n", nil},
		{"duplicate block", "---\ntags: [a]\n---\n---\ntags: [b]\n---\nbody\n", nil},
		{"force still refuses", "---\ntags: [demo]\n---\nnew body\n", []string{"--force"}},
	} {
		args := append([]string{"edit", n.Rel, "--file", "-"}, tc.args...)
		code, out, errs := runCLI(t, strings.NewReader(tc.body), args...)
		if code == 0 || out != "" || !strings.Contains(errs, "frontmatter") {
			t.Fatalf("%s: code %d out %q stderr %q", tc.name, code, out, errs)
		}
		if after := f.read(n.Rel); after != before {
			t.Fatalf("%s changed note: %q", tc.name, after)
		}
	}

	code, _, errs := runCLI(t, strings.NewReader("intro\n\n---\n\nmore\n"), "edit", n.Rel, "--file", "-")
	if code != 0 {
		t.Fatalf("horizontal rule later: code %d stderr %q", code, errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "intro\n\n---\n\nmore\n" {
		t.Fatalf("body = %q", got.Body)
	}
}

func TestEditAddsAndRemovesTagsAdditively(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "tags", "old\n", store.Agent, noteTime(2026, 12, 12))

	code, _, errs := runCLI(t, strings.NewReader("body one\n"), "edit", n.Rel,
		"--add-tag", "extra", "--add-tag=second", "--file", "-")
	if code != 0 {
		t.Fatalf("add tags: code %d stderr %q", code, errs)
	}
	if errs != "" {
		t.Fatalf("unexpected stderr for additive tags: %q", errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "demo,extra,second" {
		t.Fatalf("tags after add = %v", got.Tags)
	}
	if string(got.Body) != "body one\n" {
		t.Fatalf("body after add = %q", got.Body)
	}

	code, _, errs = runCLI(t, strings.NewReader("body two\n"), "edit", n.Rel,
		"--rm-tag", "demo", "--rm-tag=extra", "--file", "-")
	if code != 0 {
		t.Fatalf("rm tags: code %d stderr %q", code, errs)
	}
	got, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "second" {
		t.Fatalf("tags after rm = %v", got.Tags)
	}
	if string(got.Body) != "body two\n" {
		t.Fatalf("body after rm = %q", got.Body)
	}
}

func TestEditRejectsTagCombinationsAndEmptyTagResult(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "tags", "old\n", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)

	for _, args := range [][]string{
		{"edit", n.Rel, "--tag", "keep", "--add-tag", "x", "--file", "-"},
		{"edit", n.Rel, "--tag", "keep", "--rm-tag", "demo", "--file", "-"},
		{"edit", n.Rel, "--tags", "keep", "--add-tag", "x", "--file", "-"},
	} {
		code, out, errs := runCLI(t, strings.NewReader("body\n"), args...)
		if code == 0 || out != "" || !strings.Contains(errs, "cannot be combined") {
			t.Fatalf("%v: code %d out %q stderr %q", args, code, out, errs)
		}
		if after := f.read(n.Rel); after != before {
			t.Fatalf("%v changed note", args)
		}
	}

	code, out, errs := runCLI(t, strings.NewReader("body\n"), "edit", n.Rel, "--rm-tag", "demo", "--file", "-")
	if code == 0 || out != "" || !strings.Contains(errs, "tag") {
		t.Fatalf("empty tag result: code %d out %q stderr %q", code, out, errs)
	}
	if after := f.read(n.Rel); after != before {
		t.Fatalf("empty tag result changed note")
	}
}

func TestEditReplaceTagWarnsOnlyWhenTagsChange(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "tags", "old\n", store.Agent, noteTime(2026, 12, 12))

	code, _, errs := runCLI(t, strings.NewReader("same\n"), "edit", n.Rel, "--tag", "demo", "--file", "-")
	if code != 0 {
		t.Fatalf("same tags: code %d stderr %q", code, errs)
	}
	if strings.Contains(errs, "warning") {
		t.Fatalf("unexpected warning for same tags: %q", errs)
	}

	code, _, errs = runCLI(t, strings.NewReader("changed\n"), "edit", n.Rel, "--tag", "other", "--file", "-")
	if code != 0 {
		t.Fatalf("replace tags: code %d stderr %q", code, errs)
	}
	if !strings.Contains(errs, "warning") || !strings.Contains(errs, "demo") || !strings.Contains(errs, "other") {
		t.Fatalf("replacement warning = %q", errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.Join(got.Tags, ",") != "other" {
		t.Fatalf("tags = %v", got.Tags)
	}
}

func TestNewLinkAndSourceAppendsSeeAlso(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("hello body"), "new",
		"--tag", "demo", "--title", "links", "--file", "-",
		"--link", "https://a", "--link=agent/x.md", "--source", "runbook", "--source=other.md")
	if code != 0 {
		t.Fatalf("new stdin: code %d stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "hello body\n\n## Lihat juga\n\n- https://a\n- agent/x.md\n- runbook\n- other.md\n"
	if string(n.Body) != want {
		t.Fatalf("stdin body = %q, want %q", n.Body, want)
	}

	bodyPath := filepath.Join(f.root, "source.md")
	if err := os.WriteFile(bodyPath, []byte("file body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs = runCLI(t, nil, "new", "--tag", "demo", "--title", "links-file",
		"--file", bodyPath, "--link", "https://file")
	if code != 0 {
		t.Fatalf("new --file: code %d stderr %q", code, errs)
	}
	rel = strings.TrimSuffix(out, "\n")
	n, err = store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want = "file body\n\n## Lihat juga\n\n- https://file\n"
	if string(n.Body) != want {
		t.Fatalf("file body = %q, want %q", n.Body, want)
	}

	withNow(t, time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	code, out, errs = runCLI(t, nil, "new", "--template", "laporan", "--tag", "laporan",
		"--title", "Laporan L", "--source", "x.md")
	if code != 0 {
		t.Fatalf("new --template: code %d stderr %q", code, errs)
	}
	rel = strings.TrimSuffix(out, "\n")
	n, err = store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.HasSuffix(string(n.Body), "\n\n## Lihat juga\n\n- x.md\n") {
		t.Fatalf("template body = %q", n.Body)
	}

	code, out, errs = runCLI(t, nil, "new", "--tag", "demo", "--title", "links-empty", "--link", "solo")
	if code != 0 {
		t.Fatalf("new empty body: code %d stderr %q", code, errs)
	}
	rel = strings.TrimSuffix(out, "\n")
	n, err = store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(n.Body) != "## Lihat juga\n\n- solo\n" {
		t.Fatalf("empty body = %q", n.Body)
	}
}

func TestNewRejectsEmptyLinkAndSource(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"new", "--tag", "demo", "--title", "x", "--link", ""}, "--link"},
		{[]string{"new", "--tag", "demo", "--title", "x", "--link", "   "}, "--link"},
		{[]string{"new", "--tag", "demo", "--title", "x", "--link="}, "--link"},
		{[]string{"new", "--tag", "demo", "--title", "x", "--source", ""}, "--source"},
		{[]string{"new", "--tag", "demo", "--title", "x", "--source", " \t"}, "--source"},
		{[]string{"new", "--tag", "demo", "--title", "x", "--source="}, "--source"},
	} {
		code, out, errs := runCLI(t, nil, tc.args...)
		if code == 0 || out != "" || !strings.Contains(errs, tc.want) {
			t.Fatalf("%v: code %d out %q stderr %q", tc.args, code, out, errs)
		}
	}
	if got := noteCount(t, f.repoDir); got != 0 {
		t.Fatalf("notes created = %d", got)
	}
}

func TestHelpDocumentsReadEditNewSafety(t *testing.T) {
	code, out, _ := runCLI(t, nil, "help", "read")
	if code != 0 || !strings.Contains(out, "--body") || !strings.Contains(out, "--no-frontmatter") || !strings.Contains(out, "--lines") {
		t.Fatalf("read help: code %d out %q", code, out)
	}
	code, out, _ = runCLI(t, nil, "help", "edit")
	if code != 0 {
		t.Fatalf("edit help: code %d", code)
	}
	for _, want := range []string{"--add-tag", "--rm-tag", "frontmatter", "warning", "--tag"} {
		if !strings.Contains(out, want) {
			t.Fatalf("edit help missing %q: %q", want, out)
		}
	}
	code, out, _ = runCLI(t, nil, "help", "new")
	if code != 0 {
		t.Fatalf("new help: code %d", code)
	}
	for _, want := range []string{"--link", "--source", "Lihat juga"} {
		if !strings.Contains(out, want) {
			t.Fatalf("new help missing %q: %q", want, out)
		}
	}
}
