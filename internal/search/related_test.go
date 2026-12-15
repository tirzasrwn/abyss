package search

import (
	"reflect"
	"testing"
	"time"

	"abyss/internal/store"
)

func note(rel string, tags []string, title, body string) store.Note {
	return store.Note{
		Rel:     rel,
		Tags:    tags,
		Title:   title,
		Body:    []byte(body),
		Updated: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
	}
}

func TestRelatedSharedTags(t *testing.T) {
	target := note("agent/target.md", []string{"go", "tarantula"}, "Target", "unique alpha words")
	notes := []store.Note{
		target,
		note("agent/by-tag.md", []string{"go"}, "Other", "nothing common"),
		note("agent/unrelated.md", []string{"web"}, "Else", "other text entirely"),
	}

	hits := Related(notes, target, 5)
	if len(hits) != 1 || hits[0].Note.Rel != "agent/by-tag.md" {
		t.Fatalf("want by-tag only, got %+v", hits)
	}
	if !reflect.DeepEqual(hits[0].SharedTags, []string{"go"}) {
		t.Fatalf("shared tags %+v", hits[0].SharedTags)
	}
	if len(hits[0].SharedTerms) != 0 {
		t.Fatalf("shared terms %+v", hits[0].SharedTerms)
	}
	if hits[0].Score != 10 {
		t.Fatalf("score %d, want 10", hits[0].Score)
	}
}

func TestRelatedSharedTermsAndStopwords(t *testing.T) {
	target := note("agent/target.md", []string{"one"}, "Target", "the cache is redis backed")
	notes := []store.Note{
		target,
		// two meaningful terms: cache, redis
		note("agent/two-terms.md", []string{"two"}, "Other", "redis cache warming"),
		// only one meaningful term; "the" and "is" are stopwords, "on" too short
		note("agent/one-term.md", []string{"three"}, "Third", "the cache is on disk"),
		note("agent/short.md", []string{"four"}, "Fourth", "the is on"),
	}

	hits := Related(notes, target, 5)
	if len(hits) != 1 || hits[0].Note.Rel != "agent/two-terms.md" {
		t.Fatalf("want two-terms only, got %+v", hits)
	}
	if !reflect.DeepEqual(hits[0].SharedTerms, []string{"cache", "redis"}) {
		t.Fatalf("shared terms %+v", hits[0].SharedTerms)
	}
	if hits[0].Score != 2 {
		t.Fatalf("score %d, want 2", hits[0].Score)
	}
}

func TestRelatedTagBeatsTerms(t *testing.T) {
	target := note("agent/target.md", []string{"go"}, "Target", "redis cache queue worker broker")
	notes := []store.Note{
		target,
		note("agent/terms.md", []string{"other"}, "One", "redis cache queue worker broker"),
		note("agent/tag.md", []string{"go"}, "Two", "unrelated content"),
	}

	hits := Related(notes, target, 5)
	if len(hits) != 2 {
		t.Fatalf("want 2 hits, got %+v", hits)
	}
	if hits[0].Note.Rel != "agent/tag.md" || hits[1].Note.Rel != "agent/terms.md" {
		t.Fatalf("tag hit should rank above term hit: %+v", hits)
	}
	if hits[0].Score <= hits[1].Score {
		t.Fatalf("tag score %d not above terms score %d", hits[0].Score, hits[1].Score)
	}
}

func TestRelatedExcludesSelf(t *testing.T) {
	target := note("agent/target.md", []string{"go"}, "Cache", "redis cache")
	// Same rel, even with matching tags and terms, must never be returned.
	notes := []store.Note{
		target,
		note("agent/target.md", []string{"go"}, "Cache", "redis cache"),
	}
	if hits := Related(notes, target, 5); len(hits) != 0 {
		t.Fatalf("self returned: %+v", hits)
	}
}

func TestRelatedDeterministicOrderingAndLimit(t *testing.T) {
	target := note("agent/target.md", []string{"go"}, "Target", "redis cache")
	notes := []store.Note{
		target,
		note("agent/c.md", []string{"go"}, "C", "redis cache"),
		note("agent/a.md", []string{"go"}, "A", "redis cache"),
		note("agent/b.md", []string{"go"}, "B", "redis cache"),
	}

	hits := Related(notes, target, 5)
	got := []string{hits[0].Note.Rel, hits[1].Note.Rel, hits[2].Note.Rel}
	want := []string{"agent/a.md", "agent/b.md", "agent/c.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	if hits[0].Score != hits[1].Score || hits[1].Score != hits[2].Score {
		t.Fatalf("expected tied scores, got %+v", hits)
	}

	limited := Related(notes, target, 2)
	if len(limited) != 2 || limited[0].Note.Rel != "agent/a.md" || limited[1].Note.Rel != "agent/b.md" {
		t.Fatalf("limit 2 got %+v", limited)
	}
	if all := Related(notes, target, 0); len(all) != 3 {
		t.Fatalf("limit 0 should return all, got %d", len(all))
	}
}
