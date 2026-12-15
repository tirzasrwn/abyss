package search

import (
	"sort"
	"strings"

	"abyss/internal/store"
)

// Backlinks returns other notes whose body contains target.Rel verbatim,
// ordered by rel. It mirrors the web note backlinks panel.
func Backlinks(notes []store.Note, target store.Note) []store.Note {
	out := make([]store.Note, 0)
	for _, n := range notes {
		if n.Rel != target.Rel && strings.Contains(string(n.Body), target.Rel) {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}
