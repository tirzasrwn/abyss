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
