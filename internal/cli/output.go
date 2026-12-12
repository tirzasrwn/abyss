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
	Rel     string `json:"rel"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Author  string `json:"author"`
	Created string `json:"created,omitempty"`
	Updated string `json:"updated,omitempty"`
}

type projectOut struct {
	Project string `json:"project"`
	Count   int    `json:"count"`
}

type hitOut struct {
	Rel     string `json:"rel"`
	Score   int    `json:"score"`
	Snippet string `json:"snippet"`
	Project string `json:"project"`
	Title   string `json:"title"`
}

type contextOut struct {
	Rel     string `json:"rel"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Author  string `json:"author"`
	Updated string `json:"updated"`
	Body    string `json:"body"`
}

func noteToOut(n store.Note) noteOut {
	return noteOut{
		Rel:     n.Rel,
		Project: n.Project,
		Title:   n.Title,
		Author:  string(n.Author),
		Created: formatTime(n.Created),
		Updated: formatTime(n.Updated),
	}
}

func hitToOut(h search.Hit) hitOut {
	return hitOut{
		Rel:     h.Note.Rel,
		Score:   h.Score,
		Snippet: h.Snippet,
		Project: h.Note.Project,
		Title:   h.Note.Title,
	}
}

func contextToOut(n store.Note) contextOut {
	return contextOut{
		Rel:     n.Rel,
		Project: n.Project,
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
