package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveRejectsEscape(t *testing.T) {
	repo := t.TempDir()
	for _, ref := range []string{"../../etc/passwd", "/etc/passwd", "human/../../x.md"} {
		if _, err := Resolve(repo, ref); err == nil {
			t.Errorf("Resolve(%q) succeeded", ref)
		}
	}
}

func TestResolveExactAndSuffix(t *testing.T) {
	repo := t.TempDir()
	rel := "human/2026/12/2026-12-12-sync.md"
	writeFile(t, filepath.Join(repo, rel), "# Sync\n")

	got, err := Resolve(repo, rel)
	if err != nil || got != rel {
		t.Fatalf("exact: got %q, %v", got, err)
	}
	got, err = Resolve(repo, "2026-12-12-sync")
	if err != nil || got != rel {
		t.Fatalf("suffix: got %q, %v", got, err)
	}
	got, err = Resolve(repo, "2026-12-12-sync.md")
	if err != nil || got != rel {
		t.Fatalf("suffix with ext: got %q, %v", got, err)
	}
}

func TestResolveSuffixAndAmbiguity(t *testing.T) {
	repo := t.TempDir()
	a := "agent/2026/12/2026-12-12-sync.md"
	b := "human/2026/12/2026-12-12-sync.md"
	writeFile(t, filepath.Join(repo, a), "# A\n")
	writeFile(t, filepath.Join(repo, b), "# B\n")

	_, err := Resolve(repo, "2026-12-12-sync")
	if !errors.Is(err, ErrAmbiguousRef) {
		t.Fatalf("got %v, want ErrAmbiguousRef", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, a) || !strings.Contains(msg, b) {
		t.Fatalf("error %q does not list both candidates", msg)
	}
}

func TestResolveMissing(t *testing.T) {
	repo := t.TempDir()
	_, err := Resolve(repo, "nope")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want os.ErrNotExist", err)
	}
}

func TestListNotesSkipsDotDirsAndNonMarkdown(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "human/2026/12/2026-12-12-a.md"), "---\nproject: web-ui\n---\n# A\n")
	writeFile(t, filepath.Join(repo, "agent/2026/12/2026-12-12-b.md"), "---\nproject: web-ui\n---\n# B\n")
	writeFile(t, filepath.Join(repo, "human/.git/2026/12/2026-12-12-c.md"), "# C\n")
	writeFile(t, filepath.Join(repo, "human/2026/12/2026-12-12-d.txt"), "not a note\n")
	writeFile(t, filepath.Join(repo, "other/2026/12/2026-12-12-e.md"), "# E\n")

	notes, err := ListNotes(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("got %d notes: %+v", len(notes), notes)
	}
	if notes[0].Rel != "agent/2026/12/2026-12-12-b.md" || notes[1].Rel != "human/2026/12/2026-12-12-a.md" {
		t.Fatalf("unexpected notes: %+v", notes)
	}
	if strings.Join(notes[0].Tags, ",") != "web-ui" || strings.Join(notes[1].Tags, ",") != "web-ui" {
		t.Fatalf("tags not parsed: %+v", notes)
	}
}

func TestListNotesParseErrorNamesFile(t *testing.T) {
	repo := t.TempDir()
	bad := "agent/2026/12/2026-12-12-bad.md"
	writeFile(t, filepath.Join(repo, bad), "---\nproject: x\ncreated: nope\n---\n# Bad\n")

	_, err := ListNotes(repo)
	if err == nil {
		t.Fatal("no error for malformed note")
	}
	if !strings.Contains(err.Error(), bad) {
		t.Fatalf("error %q does not name %s", err, bad)
	}
}

func TestTagsCounts(t *testing.T) {
	notes := []Note{
		{Tags: []string{"alpha"}},
		{Tags: []string{"beta", "alpha"}},
		{Tags: []string{"alpha"}},
		{Tags: nil},
		{Tags: []string{"beta", "alpha"}},
		{Tags: []string{"alpha"}},
	}
	got := CountTags(notes)
	want := []TagCount{{"alpha", 5}, {"beta", 2}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}
