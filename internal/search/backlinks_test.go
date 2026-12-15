package search

import (
	"testing"

	"abyss/internal/store"
)

func TestBacklinksMatchesRelExcludingSelfSorted(t *testing.T) {
	target := store.Note{Rel: "go/cache.md", Body: []byte("self")}
	notes := []store.Note{
		{Rel: "z/late.md", Body: []byte("see go/cache.md for cache")},
		target,
		{Rel: "a/early.md", Body: []byte("refers to go/cache.md")},
		{Rel: "m/other.md", Body: []byte("mentions go/cache only")},
	}

	got := Backlinks(notes, target)
	if len(got) != 2 || got[0].Rel != "a/early.md" || got[1].Rel != "z/late.md" {
		t.Fatalf("backlinks %+v", got)
	}
}

func TestBacklinksEmptyNonNil(t *testing.T) {
	target := store.Note{Rel: "lone.md"}
	notes := []store.Note{
		target,
		{Rel: "other.md", Body: []byte("nothing here")},
	}

	got := Backlinks(notes, target)
	if got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil slice, got %#v", got)
	}
}
