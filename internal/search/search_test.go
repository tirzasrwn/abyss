package search

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"abyss/internal/store"
)

func mkNote(rel, project, title, body string, updated time.Time) store.Note {
	return store.Note{
		Rel:     rel,
		Tags:    []string{project},
		Title:   title,
		Updated: updated,
		Body:    []byte(body),
	}
}

func TestQueryRequiresAllTokens(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/a.md", "p", "a", "cache and redis together", now),
		mkNote("agent/b.md", "p", "b", "cache only", now),
		mkNote("agent/c.md", "p", "c", "redis only", now),
	}
	hits := Query(notes, "cache redis", 0)
	if len(hits) != 1 || hits[0].Note.Rel != "agent/a.md" {
		t.Fatalf("want only agent/a.md, got %+v", hits)
	}
}

func TestQueryRanksPathAboveBody(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		// body-only hit
		mkNote("agent/2026/12/misc.md", "p", "misc", "cache", now),
		// path + title hit
		mkNote("agent/2026/12/cache-notes.md", "p", "Cache notes", "unrelated", now),
	}
	hits := Query(notes, "cache", 0)
	if len(hits) != 2 {
		t.Fatalf("want 2 hits, got %d", len(hits))
	}
	if hits[0].Note.Rel != "agent/2026/12/cache-notes.md" {
		t.Fatalf("path hit should rank first, got %q", hits[0].Note.Rel)
	}
	if hits[0].Score <= hits[1].Score {
		t.Fatalf("path score %d not above body score %d", hits[0].Score, hits[1].Score)
	}
}

func TestQueryCaseInsensitive(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/Redis.md", "p", "Redis", "CACHE strategy", now),
	}
	if got := Query(notes, "CACHE redis", 0); len(got) != 1 {
		t.Fatalf("want 1 hit, got %d", len(got))
	}
}

func TestQueryEmptyReturnsNil(t *testing.T) {
	now := time.Now()
	notes := []store.Note{mkNote("agent/a.md", "p", "a", "body", now)}
	for _, q := range []string{"", "   ", "\t\n "} {
		if got := Query(notes, q, 0); got != nil {
			t.Fatalf("query %q: want nil, got %+v", q, got)
		}
	}
}

func TestQueryDefaultLimit(t *testing.T) {
	now := time.Now()
	notes := make([]store.Note, 25)
	for i := range notes {
		notes[i] = mkNote("agent/"+string(rune('a'+i))+".md", "p", "x", "needle", now)
	}
	if got := Query(notes, "needle", 0); len(got) != 20 {
		t.Fatalf("default limit: want 20, got %d", len(got))
	}
	if got := Query(notes, "needle", 5); len(got) != 5 {
		t.Fatalf("limit 5: want 5, got %d", len(got))
	}
}

func TestQueryTieBreakByRel(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/z.md", "p", "same", "needle", now),
		mkNote("agent/a.md", "p", "same", "needle", now),
	}
	hits := Query(notes, "needle", 0)
	if hits[0].Note.Rel != "agent/a.md" || hits[1].Note.Rel != "agent/z.md" {
		t.Fatalf("want Rel asc tie-break, got %q then %q", hits[0].Note.Rel, hits[1].Note.Rel)
	}
}

func TestSnippetIsMatchLine(t *testing.T) {
	now := time.Now()
	body := strings.Repeat("padding ", 40) + "\nsecond line has the needle in it\nthird line"
	notes := []store.Note{mkNote("agent/a.md", "p", "title", body, now)}
	hits := Query(notes, "needle", 0)
	if len(hits) != 1 {
		t.Fatalf("want 1 hit, got %d", len(hits))
	}
	s := hits[0].Snippet
	if !strings.Contains(s, "needle") {
		t.Fatalf("snippet missing term: %q", s)
	}
	if len(s) > 160 {
		t.Fatalf("snippet too long (%d): %q", len(s), s)
	}
	if strings.Contains(s, "\n") {
		t.Fatalf("snippet not single line: %q", s)
	}
}

func TestSnippetLongLineCapped(t *testing.T) {
	now := time.Now()
	body := strings.Repeat("a", 500) + " needle " + strings.Repeat("b", 500)
	notes := []store.Note{mkNote("agent/a.md", "p", "title", body, now)}
	hits := Query(notes, "needle", 0)
	s := hits[0].Snippet
	if !strings.Contains(s, "needle") || len(s) > 160 || strings.Contains(s, "\n") {
		t.Fatalf("bad snippet len=%d: %q", len(s), s)
	}
}

func TestSnippetUnicodeMultibyte(t *testing.T) {
	now := time.Now()
	for _, body := range []string{
		"ȺȺȺ needle",
		"İstanbul notes about needle here",
	} {
		notes := []store.Note{mkNote("agent/a.md", "p", "title", body, now)}
		hits := Query(notes, "needle", 0)
		if len(hits) != 1 {
			t.Fatalf("body %q: want 1 hit, got %d", body, len(hits))
		}
		s := hits[0].Snippet
		if !utf8.ValidString(s) {
			t.Fatalf("body %q: snippet not valid UTF-8: %q", body, s)
		}
		if !strings.Contains(s, "needle") {
			t.Fatalf("body %q: snippet missing term: %q", body, s)
		}
		if len(s) > 160 {
			t.Fatalf("body %q: snippet too long (%d): %q", body, len(s), s)
		}
	}
}

func TestQueryBodyOccurrenceCap(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/a.md", "p", "t", strings.Repeat("needle ", 30), now),
	}
	hits := Query(notes, "needle", 0)
	if len(hits) != 1 {
		t.Fatalf("want 1 hit, got %d", len(hits))
	}
	// body cap 20 + phrase 5 + recency 3
	if hits[0].Score != 28 {
		t.Fatalf("want capped score 28, got %d", hits[0].Score)
	}
}

func TestQueryPhraseBonusRanks(t *testing.T) {
	now := time.Now()
	notes := []store.Note{
		mkNote("agent/b.md", "p", "t", "cache and redis", now),
		mkNote("agent/a.md", "p", "t", "cache redis", now),
	}
	hits := Query(notes, "cache redis", 0)
	if len(hits) != 2 {
		t.Fatalf("want 2 hits, got %d", len(hits))
	}
	scores := map[string]int{}
	for _, h := range hits {
		scores[h.Note.Rel] = h.Score
	}
	// phrase note: occurrences 4 + phrase 5 + recency 3 = 12
	// plain note:   occurrences 4 + recency 3 = 7
	if scores["agent/a.md"] != 12 || scores["agent/b.md"] != 7 {
		t.Fatalf("want phrase 12 / plain 7, got %+v", scores)
	}
	if hits[0].Note.Rel != "agent/a.md" {
		t.Fatalf("phrase hit should rank first, got %q", hits[0].Note.Rel)
	}
}

func TestQueryRecencyTiers(t *testing.T) {
	now := time.Now()
	cases := []struct {
		age  time.Duration
		want int
	}{
		{1 * time.Hour, 10},  // +3
		{30 * time.Hour, 9},  // +2
		{50 * time.Hour, 8},  // +1
		{100 * time.Hour, 7}, // +0
	}
	for _, c := range cases {
		notes := []store.Note{
			mkNote("agent/x.md", "p", "t", "needle", now.Add(-c.age)),
		}
		hits := Query(notes, "needle", 0)
		if len(hits) != 1 {
			t.Fatalf("age %v: want 1 hit, got %d", c.age, len(hits))
		}
		// body 2 + phrase 5 + recency tier
		if hits[0].Score != c.want {
			t.Fatalf("age %v: want score %d, got %d", c.age, c.want, hits[0].Score)
		}
	}
}

func TestContextExactTagNewestFirst(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := old.Add(48 * time.Hour)
	notes := []store.Note{
		mkNote("agent/old.md", "web-ui", "old", "body", old),
		mkNote("agent/new.md", "web-ui", "new", "body", newer),
		mkNote("agent/extra.md", "web-ui-extra", "extra", "body", newer),
	}
	got := Context(notes, "web-ui", 0)
	if len(got) != 2 {
		t.Fatalf("want 2 notes for exact project, got %d", len(got))
	}
	if got[0].Rel != "agent/new.md" || got[1].Rel != "agent/old.md" {
		t.Fatalf("want newest first, got %q then %q", got[0].Rel, got[1].Rel)
	}
}

func TestContextLimit(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var notes []store.Note
	for i := 0; i < 3; i++ {
		notes = append(notes, mkNote("agent/"+string(rune('a'+i))+".md", "p", "t", "b", base.Add(time.Duration(i)*time.Hour)))
	}
	if got := Context(notes, "p", 2); len(got) != 2 {
		t.Fatalf("limit 2: want 2, got %d", len(got))
	}
	if got := Context(notes, "p", 0); len(got) != 3 {
		t.Fatalf("default limit: want 3, got %d", len(got))
	}
	if got := Context(notes, "missing", 0); got != nil {
		t.Fatalf("want nil for unknown project, got %+v", got)
	}
}
