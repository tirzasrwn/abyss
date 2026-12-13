package cli

import (
	"encoding/json"
	"io"
	"strings"
	"time"

	"abyss/internal/search"
	"abyss/internal/store"
)

type noteOut struct {
	Rel     string   `json:"rel"`
	Tags    []string `json:"tags"`
	Title   string   `json:"title"`
	Author  string   `json:"author"`
	Created string   `json:"created,omitempty"`
	Updated string   `json:"updated,omitempty"`
}

type tagOut struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type searchOut struct {
	Query string          `json:"query"`
	Notes []searchNoteOut `json:"notes"`
}

type searchNoteOut struct {
	Rel     string     `json:"rel"`
	Title   string     `json:"title"`
	Tags    []string   `json:"tags"`
	Matches []matchOut `json:"matches"`
}

type matchOut struct {
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

type contextOut struct {
	Rel     string   `json:"rel"`
	Tags    []string `json:"tags"`
	Title   string   `json:"title"`
	Author  string   `json:"author"`
	Updated string   `json:"updated"`
	Body    string   `json:"body"`
}

func noteToOut(n store.Note) noteOut {
	tags := n.Tags
	if tags == nil {
		tags = []string{}
	}
	return noteOut{
		Rel:     n.Rel,
		Tags:    tags,
		Title:   n.Title,
		Author:  string(n.Author),
		Created: formatTime(n.Created),
		Updated: formatTime(n.Updated),
	}
}

func searchToOut(query string, hits []search.Hit, perLine map[string][]search.Match) searchOut {
	out := searchOut{Query: query, Notes: make([]searchNoteOut, 0, len(hits))}
	for _, h := range hits {
		tags := h.Note.Tags
		if tags == nil {
			tags = []string{}
		}
		matches := make([]matchOut, 0, len(perLine[h.Note.Rel]))
		for _, m := range perLine[h.Note.Rel] {
			matches = append(matches, matchOut{Line: m.Line, Snippet: m.Snippet})
		}
		out.Notes = append(out.Notes, searchNoteOut{
			Rel:     h.Note.Rel,
			Title:   h.Note.Title,
			Tags:    tags,
			Matches: matches,
		})
	}
	return out
}

func contextToOut(n store.Note) contextOut {
	tags := n.Tags
	if tags == nil {
		tags = []string{}
	}
	return contextOut{
		Rel:     n.Rel,
		Tags:    tags,
		Title:   n.Title,
		Author:  string(n.Author),
		Updated: formatTime(n.Updated),
		Body:    string(n.Body),
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// oneLine keeps tab-separated records parseable when a title or snippet holds
// tabs or newlines.
func oneLine(s string) string {
	return strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
}
