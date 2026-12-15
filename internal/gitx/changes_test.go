package gitx

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func commitAt(t *testing.T, r *Repo, at time.Time, msg string, paths ...string) {
	t.Helper()
	stamp := at.UTC().Format(time.RFC3339)
	t.Setenv("GIT_AUTHOR_DATE", stamp)
	t.Setenv("GIT_COMMITTER_DATE", stamp)
	if err := r.Commit(paths, msg); err != nil {
		t.Fatalf("Commit %q: %v", msg, err)
	}
}

func TestChangesEmptyRepo(t *testing.T) {
	r, _ := newTempRepo(t)
	got, err := r.Changes(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("changes = %+v, want empty", got)
	}
}

func TestChangesListsNoteChangesNewestFirst(t *testing.T) {
	r, dir := newTempRepo(t)
	t1 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)

	writeFile(t, dir, "agent/2026/12/one.md", "# one\n")
	writeFile(t, dir, "human/2026/12/two.md", "# two\n")
	writeFile(t, dir, "docs/ignored.md", "# ignored\n")
	writeFile(t, dir, "agent/2026/12/image.png", "png")
	commitAt(t, r, t1, "add notes",
		"agent/2026/12/one.md", "human/2026/12/two.md", "docs/ignored.md", "agent/2026/12/image.png")

	writeFile(t, dir, "agent/2026/12/one.md", "# one\n\nchanged\n")
	if err := os.Remove(filepath.Join(dir, "human/2026/12/two.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "agent/2026/12/three.md", "# three\n")
	commitAt(t, r, t2, "edit notes",
		"agent/2026/12/one.md", "human/2026/12/two.md", "agent/2026/12/three.md")

	writeFile(t, dir, "docs/only.md", "later non-note\n")
	commitAt(t, r, t2.Add(time.Hour), "docs only", "docs/only.md")

	got, err := r.Changes(t1)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("len(changes) = %d, want 5: %+v", len(got), got)
	}

	head := gitOut(t, dir, "rev-parse", "--short=7", "HEAD~1")
	older := gitOut(t, dir, "rev-parse", "--short=7", "HEAD~2")
	want := []Change{
		{Status: "M", Rel: "agent/2026/12/one.md"},
		{Status: "A", Rel: "agent/2026/12/three.md"},
		{Status: "D", Rel: "human/2026/12/two.md"},
		{Status: "A", Rel: "agent/2026/12/one.md"},
		{Status: "A", Rel: "human/2026/12/two.md"},
	}
	for i, w := range want {
		if got[i].Status != w.Status || got[i].Rel != w.Rel {
			t.Fatalf("change[%d] = %s %s, want %s %s", i, got[i].Status, got[i].Rel, w.Status, w.Rel)
		}
		wantCommit := head
		if i >= 3 {
			wantCommit = older
		}
		if got[i].Commit != wantCommit {
			t.Fatalf("change[%d] commit = %q, want %q", i, got[i].Commit, wantCommit)
		}
		if i < 3 {
			if !got[i].Date.Equal(t2) {
				t.Fatalf("change[%d] date = %v, want %v", i, got[i].Date, t2)
			}
			if got[i].Subject != "edit notes" {
				t.Fatalf("change[%d] subject = %q", i, got[i].Subject)
			}
		}
	}
	if got[3].Subject != "add notes" || !got[3].Date.Equal(t1) {
		t.Fatalf("older change = %+v", got[3])
	}

	recent, err := r.Changes(t2)
	if err != nil {
		t.Fatalf("Changes(t2): %v", err)
	}
	if len(recent) != 3 {
		t.Fatalf("len(changes since t2) = %d, want 3: %+v", len(recent), recent)
	}
	none, err := r.Changes(t2.Add(2 * time.Hour))
	if err != nil {
		t.Fatalf("Changes future: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("changes since future = %+v, want empty", none)
	}
	far, err := r.Changes(time.Date(2999, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Changes far future: %v", err)
	}
	if len(far) != 0 {
		t.Fatalf("changes since far future = %+v, want empty", far)
	}
}

func TestChangesHandlesRawPaths(t *testing.T) {
	r, dir := newTempRepo(t)
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	paths := []string{
		"agent/café.md",
		"agent/new\nline.md",
		"human/tab\tname \"quote\".md",
	}
	for _, rel := range paths {
		writeFile(t, dir, rel, "# note\n")
	}
	commitAt(t, r, at, "raw paths", paths...)

	got, err := r.Changes(at.Add(-time.Hour))
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if len(got) != len(paths) {
		t.Fatalf("changes = %+v, want %d", got, len(paths))
	}
	seen := make(map[string]bool)
	for _, c := range got {
		if c.Status != "A" || c.Subject != "raw paths" || !c.Date.Equal(at) {
			t.Fatalf("change = %+v", c)
		}
		seen[c.Rel] = true
	}
	for _, rel := range paths {
		if !seen[rel] {
			t.Fatalf("missing path %q in %+v", rel, got)
		}
	}
}

func TestChangesSubjectWithControlChars(t *testing.T) {
	r, dir := newTempRepo(t)
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	writeFile(t, dir, "agent/control.md", "# note\n")
	subject := "sub\x1eject\x1fmore"
	commitAt(t, r, at, subject, "agent/control.md")

	got, err := r.Changes(at.Add(-time.Hour))
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("changes = %+v, want 1", got)
	}
	if got[0].Rel != "agent/control.md" || got[0].Subject != subject {
		t.Fatalf("change = %+v, want subject %q", got[0], subject)
	}
}

func TestParseChangesRejectsBadDate(t *testing.T) {
	out := "abc1234\x1fnot-a-date\x1fsubject\x00\nA\x00agent/x.md\x00"
	if _, err := parseChanges(out, time.Time{}); err == nil {
		t.Fatal("parseChanges accepted malformed commit date")
	}
}

func TestChangesWalksNonMonotonicDates(t *testing.T) {
	r, dir := newTempRepo(t)
	dec20 := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	dec15 := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	dec21 := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

	writeFile(t, dir, "agent/a.md", "a\n")
	commitAt(t, r, dec20, "c1", "agent/a.md")
	writeFile(t, dir, "agent/b.md", "b\n")
	commitAt(t, r, dec15, "c2", "agent/b.md")
	writeFile(t, dir, "agent/c.md", "c\n")
	commitAt(t, r, dec21, "c3", "agent/c.md")

	got, err := r.Changes(dec21.Add(-48 * time.Hour))
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("changes = %+v, want 2", got)
	}
	if got[0].Rel != "agent/c.md" || !got[0].Date.Equal(dec21) || got[0].Subject != "c3" {
		t.Fatalf("change[0] = %+v", got[0])
	}
	if got[1].Rel != "agent/a.md" || !got[1].Date.Equal(dec20) || got[1].Subject != "c1" {
		t.Fatalf("change[1] = %+v", got[1])
	}
}
