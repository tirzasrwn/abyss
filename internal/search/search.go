package search

import (
	"sort"
	"strings"
	"time"

	"abyss/internal/store"
)

const (
	defaultQueryLimit   = 20
	defaultContextLimit = 50
	snippetLen          = 160
)

type Hit struct {
	Note    store.Note
	Score   int
	Snippet string
}

// Query is a fuzzy full-text scan over all notes. A note is a candidate only
// when every whitespace-separated, lowercased token appears in its path, title
// or body. Results are ranked by score, then by Rel ascending.
func Query(notes []store.Note, q string, limit int) []Hit {
	tokens := strings.Fields(strings.ToLower(q))
	if len(tokens) == 0 {
		return nil
	}
	phrase := strings.Join(tokens, " ")
	now := time.Now()

	var hits []Hit
	for _, n := range notes {
		pathTitle := strings.ToLower(n.Rel + " " + n.Title)
		body := strings.ToLower(string(n.Body))
		haystack := pathTitle + " " + body

		if !containsAll(haystack, tokens) {
			continue
		}

		score := 0
		if containsAny(pathTitle, tokens) {
			score += 10
		}
		if strings.Contains(haystack, phrase) {
			score += 5
		}
		occurrences := 0
		for _, tok := range tokens {
			occurrences += strings.Count(body, tok)
		}
		score += min(occurrences*2, 20)
		score += recencyBonus(now, n.Updated)

		hits = append(hits, Hit{
			Note:    n,
			Score:   score,
			Snippet: snippet(string(n.Body), body, n.Title, n.Rel, tokens),
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Note.Rel < hits[j].Note.Rel
	})

	if limit <= 0 {
		limit = defaultQueryLimit
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// Context returns notes of exactly one project, newest first, capped by limit
// (limit <= 0 means 50).
func Context(notes []store.Note, project string, limit int) []store.Note {
	var out []store.Note
	for _, n := range notes {
		if n.Project == project {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Updated.Equal(out[j].Updated) {
			return out[i].Updated.After(out[j].Updated)
		}
		return out[i].Rel < out[j].Rel
	})
	if limit <= 0 {
		limit = defaultContextLimit
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func containsAll(haystack string, tokens []string) bool {
	for _, tok := range tokens {
		if !strings.Contains(haystack, tok) {
			return false
		}
	}
	return true
}

func containsAny(haystack string, tokens []string) bool {
	for _, tok := range tokens {
		if strings.Contains(haystack, tok) {
			return true
		}
	}
	return false
}

// recencyBonus gives +3 for notes updated within a day, tapering to 0 after
// three days.
func recencyBonus(now, updated time.Time) int {
	age := now.Sub(updated)
	switch {
	case age < 0:
		return 3
	case age <= 24*time.Hour:
		return 3
	case age <= 48*time.Hour:
		return 2
	case age <= 72*time.Hour:
		return 1
	default:
		return 0
	}
}

// snippet returns at most 160 bytes from the line containing the earliest
// match, always on a single line. When the body has no match it falls back to
// the title (then the path).
func snippet(body, lowerBody, title, rel string, tokens []string) string {
	idx := -1
	for _, tok := range tokens {
		if i := strings.Index(lowerBody, tok); i >= 0 && (idx < 0 || i < idx) {
			idx = i
		}
	}
	if idx < 0 {
		s := strings.TrimSpace(title)
		if s == "" {
			s = rel
		}
		return clampLine(s, 0)
	}

	start := strings.LastIndex(lowerBody[:idx], "\n") + 1
	end := strings.Index(lowerBody[idx:], "\n")
	if end < 0 {
		end = len(lowerBody)
	} else {
		end += idx
	}
	return clampLine(body[start:end], idx-start)
}

// clampLine trims a single line to snippetLen bytes and ensures it contains the
// match window around pos, without crossing a newline.
func clampLine(line string, pos int) string {
	line = strings.ReplaceAll(line, "\r", "")
	if len(line) <= snippetLen {
		return strings.TrimSpace(line)
	}
	start := pos - snippetLen/2
	if start < 0 {
		start = 0
	}
	if start+snippetLen > len(line) {
		start = len(line) - snippetLen
	}
	return strings.TrimSpace(line[start : start+snippetLen])
}
