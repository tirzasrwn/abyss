package search

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"abyss/internal/store"
)

const (
	defaultQueryLimit   = 20
	defaultContextLimit = 50
	snippetLen          = 160
	matchSnippetLen     = 200
	defaultMatchesNote  = 10
	defaultMatchesTotal = 100
)

type Hit struct {
	Note    store.Note
	Score   int
	Snippet string
}

// Query is a fuzzy full-text scan over all notes. A note is a candidate only
// when every whitespace-separated, lowercased token appears in its path, title
// or body. Results are ranked by score, then by Rel ascending.
//
// The title/path bonus is granted once per note and only if any token (not
// every token) hits the path or title; this is intentional and matches the
// spec's "title/path hit +10". A query that matches nothing returns nil.
func Query(notes []store.Note, q string, limit int) []Hit {
	hits := rank(notes, q)
	if hits == nil {
		return nil
	}
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// rank scores and orders every candidate note. Query and Matches share it so
// candidacy and ordering cannot drift.
func rank(notes []store.Note, q string) []Hit {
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
			Snippet: snippet(string(n.Body), n.Title, n.Rel, tokens),
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Note.Rel < hits[j].Note.Rel
	})
	return hits
}

// Context returns notes carrying exactly one tag, newest first, capped by limit
// (limit <= 0 means 50).
func Context(notes []store.Note, tag string, limit int) []store.Note {
	var out []store.Note
	for _, n := range notes {
		if hasTag(n.Tags, tag) {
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

// snippet returns at most 160 bytes from the first body line that contains a
// token, always on a single line. It scans the original body line by line and
// never maps byte offsets between lowercased and original text, so multibyte
// runes whose lowercase length differs are safe. When the body has no match it
// falls back to the title (then the path).
func snippet(body, title, rel string, tokens []string) string {
	for _, line := range strings.Split(body, "\n") {
		if !containsAny(strings.ToLower(line), tokens) {
			continue
		}
		return clampLine(line, indexFold(line, tokens))
	}
	s := strings.TrimSpace(title)
	if s == "" {
		s = rel
	}
	return clampLine(s, 0)
}

// indexFold returns the byte offset in s of the earliest case-insensitive
// occurrence of any token, or -1. Offsets are always positions in s itself.
func indexFold(s string, tokens []string) int {
	best := -1
	for _, tok := range tokens {
		if i := indexFoldOne(s, tok); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

func indexFoldOne(s, tok string) int {
	want := len([]rune(tok))
	if want == 0 {
		return -1
	}
	for i := 0; i < len(s); {
		j, got := 0, 0
		for got < want && i+j < len(s) {
			_, size := utf8.DecodeRuneInString(s[i+j:])
			j += size
			got++
		}
		if got == want && strings.EqualFold(s[i:i+j], tok) {
			return i
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return -1
}

// clampLine trims a single line to snippetLen bytes, keeping the window around
// pos and never slicing through a UTF-8 rune.
func clampLine(line string, pos int) string {
	return clampLineTo(line, pos, snippetLen)
}

// clampLineTo is clampLine with an explicit byte ceiling.
func clampLineTo(line string, pos, limit int) string {
	line = strings.TrimSuffix(line, "\r")
	if len(line) <= limit {
		return strings.TrimSpace(line)
	}
	start := pos - limit/2
	if start < 0 {
		start = 0
	}
	if start > len(line)-limit {
		start = len(line) - limit
	}
	// Move start forward to a rune boundary (never past pos, itself a boundary).
	for start < len(line) && !utf8.RuneStart(line[start]) {
		start++
	}
	end := start + limit
	if end > len(line) {
		end = len(line)
	}
	// Move end back to a rune boundary so the window never splits a rune and
	// stays within limit bytes.
	for end > start && end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	return strings.TrimSpace(line[start:end])
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}

// Match is one source line that contains a query token.
type Match struct {
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// NoteHits is a note with every matching line, used by the JSON/live search.
type NoteHits struct {
	Note    store.Note
	Score   int
	Matches []Match
}

// Matches returns at most perNote source lines for each of at most maxNotes
// notes. Candidacy and ordering are Query's. A line is listed once even when
// several tokens hit it. A note that qualifies only through its path or title
// keeps an empty (non-nil) Matches so JSON renders [].
func Matches(notes []store.Note, q string, perNote, maxNotes int) []NoteHits {
	hits := rank(notes, q)
	if hits == nil {
		return nil
	}
	if perNote <= 0 {
		perNote = defaultMatchesNote
	}
	if maxNotes <= 0 {
		maxNotes = defaultMatchesTotal
	}
	if len(hits) > maxNotes {
		hits = hits[:maxNotes]
	}

	tokens := strings.Fields(strings.ToLower(q))
	out := make([]NoteHits, 0, len(hits))
	for _, h := range hits {
		out = append(out, NoteHits{
			Note:    h.Note,
			Score:   h.Score,
			Matches: lineMatches(h.Note.Body, tokens, perNote),
		})
	}
	return out
}

// lineMatches scans the body in source order and returns one match per line
// containing any token, capped at perNote.
func lineMatches(body []byte, tokens []string, perNote int) []Match {
	matches := []Match{}
	for i, line := range strings.Split(string(body), "\n") {
		if !containsAny(strings.ToLower(line), tokens) {
			continue
		}
		matches = append(matches, Match{
			Line:    i + 1,
			Snippet: clampLineTo(line, indexFold(line, tokens), matchSnippetLen),
		})
		if len(matches) == perNote {
			break
		}
	}
	return matches
}
