package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

// authorNotes is one agent note and one human note sharing the tag "shared"
// and the word "needle", so every filtered list can show one and hide the
// other.
func authorNotes() []store.Note {
	ts := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	return []store.Note{
		{
			Rel: "agent/2026/12/2026-12-13-agent-only.md", Tags: []string{"agenttag", "shared"},
			Title: "Agent Only", Body: []byte("# Agent\n\nneedle"), Author: store.Agent,
			Created: ts, Updated: ts,
		},
		{
			Rel: "human/2026/12/2026-12-13-human-only.md", Tags: []string{"humantag", "shared"},
			Title: "Human Only", Body: []byte("# Human\n\nneedle"), Author: store.Human,
			Created: ts, Updated: ts,
		},
	}
}

func getBody(t *testing.T, target string) string {
	t.Helper()
	h := newTestServer(authorNotes()...).Handler()
	rec := do(t, h, http.MethodGet, target, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", target, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestIndexFiltersByAuthor(t *testing.T) {
	body := getBody(t, "/?author=agent")
	if !strings.Contains(body, "Agent Only") {
		t.Fatalf("agent filter hid the agent note")
	}
	if strings.Contains(body, "Human Only") {
		t.Fatalf("agent filter kept the human note")
	}
	if !strings.Contains(body, "agenttag") || strings.Contains(body, "humantag") {
		t.Fatalf("agent filter did not filter the tag cloud")
	}
}

func TestIndexUnknownAuthorMeansAll(t *testing.T) {
	body := getBody(t, "/?author=nobody")
	for _, want := range []string{"Agent Only", "Human Only"} {
		if !strings.Contains(body, want) {
			t.Fatalf("unknown author hid %q", want)
		}
	}
}

func TestTagsPageFollowsAuthorFilter(t *testing.T) {
	body := getBody(t, "/tags?author=human")
	if !strings.Contains(body, "humantag") || strings.Contains(body, "agenttag") {
		t.Fatalf("tags page did not filter counts by author")
	}
}

func TestTagPageFiltersByAuthor(t *testing.T) {
	body := getBody(t, "/tags/shared?author=agent")
	if !strings.Contains(body, "Agent Only") || strings.Contains(body, "Human Only") {
		t.Fatalf("tag page did not filter by author")
	}
}

func TestSearchFiltersByAuthor(t *testing.T) {
	body := getBody(t, "/search?q=needle&author=agent")
	if !strings.Contains(body, "Agent Only") || strings.Contains(body, "Human Only") {
		t.Fatalf("search did not filter by author")
	}
}

func TestSearchJSONFiltersByAuthor(t *testing.T) {
	h := newTestServer(authorNotes()...).Handler()
	rec := do(t, h, http.MethodGet, "/search.json?q=needle&author=human", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Notes []struct {
			Rel string `json:"rel"`
		} `json:"notes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("json: %v (%q)", err, rec.Body.String())
	}
	if len(got.Notes) != 1 || got.Notes[0].Rel != "human/2026/12/2026-12-13-human-only.md" {
		t.Fatalf("filtered notes = %+v", got.Notes)
	}
}

func TestHeaderRendersAuthorFilter(t *testing.T) {
	body := getBody(t, "/?author=agent")
	if !strings.Contains(body, `data-author="agent"`) {
		t.Fatalf("body is missing data-author")
	}
	if !strings.Contains(body, `<a class="current" href="/?author=agent" title="agent notes"`) {
		t.Fatalf("agent link is not marked current")
	}
	if !strings.Contains(body, `<a href="/?author=human" title="human notes"`) {
		t.Fatalf("human link is missing")
	}
	if !strings.Contains(body, `<input type="hidden" name="author" value="agent">`) {
		t.Fatalf("search form dropped the author filter")
	}
	if !strings.Contains(body, `aria-current="page" href="/?author=agent&amp;page=1&amp;per=20"`) {
		t.Fatalf("pager link dropped the author filter")
	}
}

func TestEmptyFilteredListSaysByAuthor(t *testing.T) {
	h := newTestServer(store.Note{
		Rel: "human/2026/12/2026-12-13-h.md", Tags: []string{"humantag"}, Title: "Human Only",
		Body: []byte("# h"), Author: store.Human, Updated: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC),
	}).Handler()
	rec := do(t, h, http.MethodGet, "/?author=agent", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No notes by this author.") {
		t.Fatalf("filtered empty home does not name the filter")
	}
}

func TestTagPageWithoutNotesForAuthorStillRenders(t *testing.T) {
	h := newTestServer(authorNotes()...).Handler()
	rec := do(t, h, http.MethodGet, "/tags/humantag?author=agent", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "No notes by this author.") {
		t.Fatalf("empty filtered tag page does not name the filter")
	}
}

func TestGraphJSONFiltersByAuthor(t *testing.T) {
	h := newTestServer(authorNotes()...).Handler()
	rec := do(t, h, http.MethodGet, "/graph.json?author=agent", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Nodes []struct {
			Kind string `json:"kind"`
			Rel  string `json:"rel"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("json: %v (%q)", err, rec.Body.String())
	}
	var notes []string
	for _, n := range got.Nodes {
		if n.Kind == "note" {
			notes = append(notes, n.Rel)
		}
	}
	if len(notes) != 1 || notes[0] != "agent/2026/12/2026-12-13-agent-only.md" {
		t.Fatalf("graph note nodes = %v", notes)
	}
}

func TestNoteLinksKeepTheAuthorFilter(t *testing.T) {
	body := getBody(t, "/?author=human")
	if !strings.Contains(body, `href="/n/human/2026/12/2026-12-13-human-only.md?author=human"`) {
		t.Fatalf("list note link dropped the author filter")
	}
	editor := getBody(t, "/n/human/2026/12/2026-12-13-human-only.md?author=human")
	if !strings.Contains(editor, `href="/n/human/2026/12/2026-12-13-human-only.md/edit?author=human"`) {
		t.Fatalf("edit link dropped the author filter")
	}
}
