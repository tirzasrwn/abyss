package cli

import (
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestEditSectionReplacesOnlyNamedSection(t *testing.T) {
	f := newFixture(t)
	body := "# Notes\n\n## Intro\nkeep\n\n## Update 16 Des\nID: old-ws\nmore old\n\n### Detail\nold detail\n\n## End\nstay\n"
	n := f.create("demo", "sections", body, store.Agent, noteTime(2026, 12, 12))
	repl := "ID: new-ws\nmore new\n\n### Detail\nnew detail\n"
	code, out, errs := runCLI(t, strings.NewReader(repl), "edit", n.Rel, "--section", "Update 16 Des", "--file", "-")
	if code != 0 {
		t.Fatalf("edit --section: code %d stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Notes\n\n## Intro\nkeep\n\n## Update 16 Des\n\nID: new-ws\nmore new\n\n### Detail\nnew detail\n\n## End\nstay\n"
	if string(parsed.Body) != want {
		t.Fatalf("body = %q, want %q", parsed.Body, want)
	}
	if !strings.HasPrefix(out, n.Rel+"\t") {
		t.Fatalf("summary = %q, want rel<TAB>start-end", out)
	}
	if !strings.Contains(out, "6-13") {
		t.Fatalf("summary range = %q, want 6-13", out)
	}
	if len(parsed.Tags) != 1 || parsed.Tags[0] != "demo" {
		t.Fatalf("tags = %v", parsed.Tags)
	}
}

func TestEditSectionAcceptsReplacementWithHeading(t *testing.T) {
	f := newFixture(t)
	body := "## A\none\n\n## B\ntwo\n"
	n := f.create("demo", "sections", body, store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runCLI(t, strings.NewReader("## A\nONE\n"), "edit", n.Rel, "--section", "A", "--file", "-")
	if code != 0 {
		t.Fatalf("edit --section: code %d stderr %q", code, errs)
	}
	parsed, _ := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if string(parsed.Body) != "## A\nONE\n\n## B\ntwo\n" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestEditSectionRejectsMissingOrDuplicate(t *testing.T) {
	f := newFixture(t)
	body := "## A\none\n\n## A\ntwo\n\n## B\nthree\n"
	n := f.create("demo", "sections", body, store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	for _, name := range []string{"A", "Missing"} {
		code, _, errs := runCLI(t, strings.NewReader("x\n"), "edit", n.Rel, "--section", name, "--file", "-")
		if code == 0 || errs == "" {
			t.Fatalf("section %q: code %d stderr %q", name, code, errs)
		}
		if f.read(n.Rel) != before {
			t.Fatalf("section %q changed note", name)
		}
	}
}

func TestAppendSectionPrintsSummaryAndRejectsDuplicate(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "sections", "old body\n", store.Agent, noteTime(2026, 12, 12))
	code, out, errs := runAppend(t, strings.NewReader("more detail\n"), n.Rel, "--file", "-", "--section", "Update")
	if code != 0 {
		t.Fatalf("append --section: code %d stderr %q", code, errs)
	}
	if !strings.HasPrefix(out, n.Rel+"\t") || !strings.Contains(out, "3-5") {
		t.Fatalf("summary = %q, want rel<TAB>3-4", out)
	}
	before := f.read(n.Rel)
	code, _, errs = runAppend(t, strings.NewReader("again\n"), n.Rel, "--file", "-", "--section", "Update")
	if code == 0 || !strings.Contains(errs, "already exists") {
		t.Fatalf("duplicate append: code %d stderr %q", code, errs)
	}
	if f.read(n.Rel) != before {
		t.Fatal("duplicate append changed note")
	}
}
