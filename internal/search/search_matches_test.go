package search

import (
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func TestMatchesOneRowPerLineDedupesTokens(t *testing.T) {
	now := time.Now()
	body := "first line\ncache and redis on one line\nthird cache line\nunrelated"
	notes := []store.Note{mkNote("agent/a.md", "t", "t", body, now)}

	got := Matches(notes, "cache redis", 100, 100)
	if len(got) != 1 {
		t.Fatalf("want 1 note, got %d", len(got))
	}
	matches := got[0].Matches
	if len(matches) != 2 {
		t.Fatalf("want 2 lines, got %d: %+v", len(matches), matches)
	}
	if matches[0].Line != 2 || matches[1].Line != 3 {
		t.Fatalf("line numbers = %d,%d, want 2,3", matches[0].Line, matches[1].Line)
	}
	if !strings.Contains(matches[0].Snippet, "cache") || !strings.Contains(matches[0].Snippet, "redis") {
		t.Fatalf("snippet missing raw line: %q", matches[0].Snippet)
	}
}

func TestMatchesPathOnlyNoteHasEmptySlice(t *testing.T) {
	now := time.Now()
	notes := []store.Note{mkNote("agent/cache-plan.md", "t", "title only", "body", now)}
	got := Matches(notes, "cache", 10, 10)
	if len(got) != 1 {
		t.Fatalf("want 1 note, got %d", len(got))
	}
	if got[0].Matches == nil {
		t.Fatal("path-only note: Matches must be non-nil empty slice")
	}
	if len(got[0].Matches) != 0 {
		t.Fatalf("path-only note: want 0 matches, got %+v", got[0].Matches)
	}
}

func TestMatchesCaps(t *testing.T) {
	now := time.Now()
	var notes []store.Note
	for i := 0; i < 3; i++ {
		body := strings.Repeat("needle line\n", 10)
		notes = append(notes, mkNote("agent/"+string(rune('a'+i))+".md", "t", "t", body, now))
	}
	if got := Matches(notes, "needle", 2, 0); len(got) != 3 {
		t.Fatalf("default maxNotes: want 3, got %d", len(got))
	} else {
		for _, h := range got {
			if len(h.Matches) != 2 {
				t.Fatalf("perNote cap: want 2, got %d", len(h.Matches))
			}
		}
	}
	if got := Matches(notes, "needle", 10, 2); len(got) != 2 {
		t.Fatalf("maxNotes cap: want 2, got %d", len(got))
	}
}

func TestMatchesOrderingMatchesQuery(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/z.md", "t", "t", "needle", now),
		mkNote("agent/cache-notes.md", "t", "t", "needle", now),
	}
	got := Matches(notes, "needle cache", 10, 10)
	if len(got) != 1 || got[0].Note.Rel != "agent/cache-notes.md" {
		t.Fatalf("want only path hit first, got %+v", got)
	}

	got = Matches(notes, "needle", 10, 10)
	if len(got) != 2 || got[0].Note.Rel != "agent/cache-notes.md" {
		t.Fatalf("want path hit first, got %q", got[0].Note.Rel)
	}
}

func TestMatchesEmptyQueryNil(t *testing.T) {
	now := time.Now()
	notes := []store.Note{mkNote("agent/a.md", "t", "t", "needle", now)}
	for _, q := range []string{"", "   ", "\t\n"} {
		if got := Matches(notes, q, 10, 10); got != nil {
			t.Fatalf("query %q: want nil, got %+v", q, got)
		}
	}
}

func TestMatchesSnippetCappedAndTrimmed(t *testing.T) {
	now := time.Now()
	line := "  " + strings.Repeat("padding ", 40) + "needle " + strings.Repeat("tail ", 40) + "  "
	notes := []store.Note{mkNote("agent/a.md", "t", "t", line, now)}
	got := Matches(notes, "needle", 10, 10)
	if len(got) != 1 || len(got[0].Matches) != 1 {
		t.Fatalf("want one match, got %+v", got)
	}
	s := got[0].Matches[0].Snippet
	if !strings.Contains(s, "needle") {
		t.Fatalf("snippet missing token: %q", s)
	}
	if len(s) > 200 {
		t.Fatalf("snippet too long (%d): %q", len(s), s)
	}
	if strings.TrimSpace(s) != s {
		t.Fatalf("snippet not trimmed: %q", s)
	}
}
