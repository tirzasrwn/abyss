package store

import (
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "human/2026/12/2026-12-12-a.md"),
		"---\nproject: web-ui\ntitle: A\n---\n# A\n")
	writeFile(t, filepath.Join(repo, "agent/2026/12/2026-12-12-b.md"),
		"---\nproject: web-ui\ntitle: B\n---\n# B\n")
	writeFile(t, filepath.Join(repo, "agent/2026/12/2026-12-12-c.md"),
		"---\nproject: other\ntitle: C\n---\n# C\n")
	s, err := Open(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoreReadActorBothActors(t *testing.T) {
	s := newStore(t)
	for _, a := range []Actor{Agent, Human} {
		n, err := s.ReadActor(a, "2026-12-12-a")
		if err != nil {
			t.Fatalf("%s read: %v", a, err)
		}
		if n.Rel != "human/2026/12/2026-12-12-a.md" || n.Title != "A" {
			t.Fatalf("%s got %+v", a, n)
		}
	}
}

func TestStoreListFilters(t *testing.T) {
	s := newStore(t)

	notes, err := s.List(Filter{Project: "web-ui"})
	if err != nil || len(notes) != 2 {
		t.Fatalf("project filter: %d notes, %v", len(notes), err)
	}
	notes, err = s.List(Filter{Author: Agent})
	if err != nil || len(notes) != 2 {
		t.Fatalf("author filter: %d notes, %v", len(notes), err)
	}
	notes, err = s.List(Filter{Project: "web-ui", Author: Human})
	if err != nil || len(notes) != 1 || notes[0].Title != "A" {
		t.Fatalf("combined filter: %+v, %v", notes, err)
	}
}

func TestStoreProjects(t *testing.T) {
	s := newStore(t)
	got, err := s.Projects()
	if err != nil {
		t.Fatal(err)
	}
	want := []ProjectCount{{"web-ui", 2}, {"other", 1}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}
