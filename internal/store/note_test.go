package store

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSlug(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Sync: Conflict/Flow!", "sync-conflict-flow"},
		{"???", "note"},
		{"", "note"},
		{"  Hello   World  ", "hello-world"},
		{strings.Repeat("a", 80), strings.Repeat("a", 60)},
		{strings.Repeat("word ", 20), strings.Trim(strings.Repeat("word-", 20)[:60], "-")},
	}
	for _, c := range cases {
		if got := Slug(c.in); got != c.want {
			t.Errorf("Slug(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCanonicalTag(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Web UI", "web-ui"},
		{"web_ui", "web_ui"},
		{"  Web///UI  ", "web-ui"},
		{"foo.bar-baz", "foo.bar-baz"},
		{strings.Repeat("x", 80), strings.Repeat("x", 64)},
	}
	for _, c := range cases {
		got, err := CanonicalTag(c.in)
		if err != nil {
			t.Errorf("CanonicalTag(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("CanonicalTag(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, blank := range []string{"", "   ", "///"} {
		if _, err := CanonicalTag(blank); !errors.Is(err, ErrTagsRequired) {
			t.Errorf("CanonicalTag(%q) err = %v, want ErrTagsRequired", blank, err)
		}
	}
}

func TestRelPath(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	if got, want := RelPath(Agent, now, "x"), "agent/2026/12/2026-12-12-x.md"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got, want := RelPath(Human, now, ""), "human/2026/12/2026-12-12-note.md"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnicodeTitlePathStaysUnderActor(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	rel := RelPath(Agent, now, Slug("🚀 Launch: 日本語"))
	if want := "agent/2026/12/2026-12-12-launch.md"; rel != want {
		t.Fatalf("got %q, want %q", rel, want)
	}
	if strings.Contains(rel, "..") {
		t.Fatalf("path escapes: %q", rel)
	}
	if got := Slug("🚀🔥"); got != "note" {
		t.Fatalf("all-emoji slug %q, want note", got)
	}
}

func TestParseFormatRoundTrip(t *testing.T) {
	body := []byte("intro\n---\nnot frontmatter\n\ntail\n")
	want := Note{
		Rel:     "agent/2026/12/2026-12-12-sync-conflict.md",
		Tags:    []string{"web-ui"},
		Title:   "Sync conflict",
		Created: time.Date(2026, 12, 12, 9, 14, 0, 0, time.UTC),
		Updated: time.Date(2026, 12, 12, 10, 2, 0, 0, time.UTC),
		Body:    body,
		Author:  Agent,
	}
	data := want.Format()
	got, err := Parse(want.Rel, data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !bytes.Equal(got.Body, body) {
		t.Fatalf("body not byte-exact: %q", got.Body)
	}
	if strings.Join(got.Tags, ",") != strings.Join(want.Tags, ",") || got.Title != want.Title || got.Author != want.Author {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !got.Created.Equal(want.Created) || !got.Updated.Equal(want.Updated) {
		t.Fatalf("times: got %v/%v, want %v/%v", got.Created, got.Updated, want.Created, want.Updated)
	}
	if again := got.Format(); !bytes.Equal(again, data) {
		t.Fatalf("format not stable:\n%q\n%q", data, again)
	}
}

func TestParseMissingTagsReadable(t *testing.T) {
	n, err := Parse("human/2026/12/2026-12-12-legacy-note.md", []byte("# Hi there\n\nbody\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(n.Tags) != 0 {
		t.Fatalf("tags %v, want empty", n.Tags)
	}
	if n.Title != "Hi there" {
		t.Fatalf("title %q, want heading", n.Title)
	}
	if n.Author != Human {
		t.Fatalf("author %q, want human", n.Author)
	}
}

func TestParseTitleFallsBackToSlug(t *testing.T) {
	n, err := Parse("agent/2026/12/2026-12-12-fallback-title.md", []byte("no heading\n"))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "fallback-title" {
		t.Fatalf("title %q", n.Title)
	}
}

func TestParseRejectsBadCreated(t *testing.T) {
	_, err := Parse("agent/2026/12/2026-12-12-x.md", []byte("---\nproject: x\ncreated: nope\n---\nbody\n"))
	if err == nil || !strings.Contains(err.Error(), "created") {
		t.Fatalf("got %v, want error naming created", err)
	}
}

func TestParseCRLFFrontmatter(t *testing.T) {
	n, err := Parse("agent/2026/12/2026-12-12-x.md", []byte("---\r\ntags: [a]\r\n---\r\nbody\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "a" || string(n.Body) != "body\r\n" {
		t.Fatalf("note = %+v", n)
	}
}
