package search

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"abyss/internal/store"
)

func briefNote(rel, title, body string, updated time.Time) store.Note {
	return store.Note{
		Rel:     rel,
		Tags:    []string{"work"},
		Title:   title,
		Body:    []byte(body),
		Updated: updated,
	}
}

func TestBriefExtractsSummaryAndHeadings(t *testing.T) {
	body := strings.Join([]string{
		"# Top",
		"",
		"```",
		"> fenced quote",
		"# fenced heading",
		"```",
		"~~~",
		"> tilde quote",
		"## tilde heading",
		"~~~",
		"> first line",
		">second line",
		"> third line",
		"",
		"> second quote ignored",
		"",
		"> # quoted heading ignored",
		"## Details",
		"### Deep ###",
		"####### not heading",
		"#nospace",
	}, "\n")
	n := briefNote("agent/a.md", "A", body, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))
	got := BriefNotes([]store.Note{n}, "", 0)
	if len(got) != 1 {
		t.Fatalf("len %d, want 1", len(got))
	}
	if want := "first line second line third line"; got[0].Summary != want {
		t.Fatalf("summary %q, want %q", got[0].Summary, want)
	}
	wantHeadings := []string{"# Top", "## Details", "### Deep ###"}
	if !reflect.DeepEqual(got[0].Headings, wantHeadings) {
		t.Fatalf("headings %#v, want %#v", got[0].Headings, wantHeadings)
	}
}

func TestBriefBlockquoteTrimsLinesAndSkipsEmpty(t *testing.T) {
	body := "> foo  \n>\n>   bar\n> \n> baz\n"
	n := briefNote("agent/a.md", "A", body, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))
	got := BriefNotes([]store.Note{n}, "", 0)
	if len(got) != 1 {
		t.Fatalf("len %d, want 1", len(got))
	}
	if want := "foo bar baz"; got[0].Summary != want {
		t.Fatalf("summary %q, want %q", got[0].Summary, want)
	}
}

func TestBriefFenceParsing(t *testing.T) {
	updated := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		body     string
		summary  string
		headings []string
	}{
		{
			name: "cross-character nesting",
			body: strings.Join([]string{
				"~~~",
				"```",
				"> hidden quote",
				"# Hidden heading",
				"```",
				"~~~",
				"",
				"> visible summary",
				"## Visible heading",
			}, "\n"),
			summary:  "visible summary",
			headings: []string{"## Visible heading"},
		},
		{
			name: "longer outer fence",
			body: strings.Join([]string{
				"````",
				"```go",
				"> hidden quote one",
				"# Hidden heading one",
				"````go",
				"> hidden quote two",
				"## Hidden heading two",
				"```",
				"````",
				"",
				"> visible summary",
				"## Visible heading",
			}, "\n"),
			summary:  "visible summary",
			headings: []string{"## Visible heading"},
		},
		{
			name: "info string line inside fence",
			body: strings.Join([]string{
				"```",
				"```go",
				"> hidden by info string",
				"# Hidden by info string",
				"```",
				"",
				"> visible summary",
				"### Visible heading",
			}, "\n"),
			summary:  "visible summary",
			headings: []string{"### Visible heading"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := briefNote("agent/fence.md", "Fence", tc.body, updated)
			got := BriefNotes([]store.Note{n}, "", 0)
			if len(got) != 1 {
				t.Fatalf("len %d, want 1", len(got))
			}
			if got[0].Summary != tc.summary {
				t.Fatalf("summary %q, want %q", got[0].Summary, tc.summary)
			}
			if !reflect.DeepEqual(got[0].Headings, tc.headings) {
				t.Fatalf("headings %#v, want %#v", got[0].Headings, tc.headings)
			}
		})
	}
}

func TestBriefWhitespaceQueryUsesDefaultOrder(t *testing.T) {
	t1 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	notes := []store.Note{
		briefNote("agent/a.md", "A", "a\n", t1),
		briefNote("agent/b.md", "B", "b\n", t2),
	}
	got := BriefNotes(notes, " \t ", 0)
	if len(got) != 2 || got[0].Note.Rel != "agent/b.md" || got[1].Note.Rel != "agent/a.md" {
		t.Fatalf("whitespace query got %+v, want newest-first all notes", got)
	}
}

func TestBriefTruncatesSummaryTo240Runes(t *testing.T) {
	long := strings.Repeat("é", 250)
	n := briefNote("agent/a.md", "A", "> "+long+"\n", time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))
	got := BriefNotes([]store.Note{n}, "", 0)
	if len(got) != 1 {
		t.Fatalf("len %d, want 1", len(got))
	}
	if !utf8.ValidString(got[0].Summary) {
		t.Fatalf("summary is not valid UTF-8")
	}
	if utf8.RuneCountInString(got[0].Summary) != 240 {
		t.Fatalf("summary rune count %d, want 240", utf8.RuneCountInString(got[0].Summary))
	}
	if want := strings.Repeat("é", 240); got[0].Summary != want {
		t.Fatalf("summary mismatch after multibyte truncation")
	}
}

func TestBriefNotesOrderAndLimit(t *testing.T) {
	t1 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	notes := []store.Note{
		briefNote("agent/b.md", "B", "b\n", t1),
		briefNote("agent/a.md", "A", "a\n", t1),
		briefNote("agent/c.md", "C", "c\n", t2),
	}

	all := BriefNotes(notes, "", 0)
	gotRels := make([]string, 0, len(all))
	for _, b := range all {
		gotRels = append(gotRels, b.Note.Rel)
	}
	wantRels := []string{"agent/c.md", "agent/a.md", "agent/b.md"}
	if !reflect.DeepEqual(gotRels, wantRels) {
		t.Fatalf("rels %v, want %v", gotRels, wantRels)
	}

	limited := BriefNotes(notes, "", 1)
	if len(limited) != 1 || limited[0].Note.Rel != "agent/c.md" {
		t.Fatalf("limit 1 got %+v", limited)
	}

	// Selection must not reorder the caller's slice.
	if notes[0].Rel != "agent/b.md" {
		t.Fatalf("input slice mutated: %+v", notes)
	}
}

func TestBriefNotesQueryRanking(t *testing.T) {
	updated := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	bodyOnly := briefNote("agent/a-body.md", "Other", "alpha body only\n", updated)
	titleHit := briefNote("agent/z-title.md", "Alpha", "unrelated\n", updated)
	notes := []store.Note{bodyOnly, titleHit}

	got := BriefNotes(notes, "alpha", 0)
	if len(got) != 2 {
		t.Fatalf("len %d, want 2", len(got))
	}
	if got[0].Note.Rel != "agent/z-title.md" || got[1].Note.Rel != "agent/a-body.md" {
		t.Fatalf("query order got %q, %q", got[0].Note.Rel, got[1].Note.Rel)
	}

	limited := BriefNotes(notes, "alpha", 1)
	if len(limited) != 1 || limited[0].Note.Rel != "agent/z-title.md" {
		t.Fatalf("query with limit got %+v", limited)
	}

	if none := BriefNotes(notes, "missingterm", 0); len(none) != 0 {
		t.Fatalf("no-match query got %+v", none)
	}
}
