package search

import (
	"sort"
	"strings"
	"unicode/utf8"

	"abyss/internal/store"
)

const briefSummaryRunes = 240

// Brief is the compact agent-facing view of one note: metadata plus its first
// blockquote summary and ATX headings.
type Brief struct {
	Note     store.Note
	Summary  string
	Headings []string
}

// BriefNotes selects notes by query ranking (when query is non-empty) or by
// Updated desc then Rel asc, and extracts a summary and headings from each.
// A limit <= 0 means no cap.
func BriefNotes(notes []store.Note, query string, limit int) []Brief {
	if query != "" {
		if len(notes) == 0 {
			return []Brief{}
		}
		hits := Query(notes, query, len(notes))
		out := make([]Brief, 0, len(hits))
		for _, h := range hits {
			out = append(out, makeBrief(h.Note))
		}
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return out
	}

	ordered := append([]store.Note(nil), notes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if !ordered[i].Updated.Equal(ordered[j].Updated) {
			return ordered[i].Updated.After(ordered[j].Updated)
		}
		return ordered[i].Rel < ordered[j].Rel
	})
	if limit > 0 && len(ordered) > limit {
		ordered = ordered[:limit]
	}
	out := make([]Brief, 0, len(ordered))
	for _, n := range ordered {
		out = append(out, makeBrief(n))
	}
	return out
}

func makeBrief(n store.Note) Brief {
	return Brief{
		Note:     n,
		Summary:  extractSummary(n.Body),
		Headings: extractHeadings(n.Body),
	}
}

// extractSummary joins the first contiguous blockquote block outside fenced
// code blocks into one line, capped at briefSummaryRunes runes.
func extractSummary(body []byte) string {
	var parts []string
	inFence := false
	sawQuote := false
	inQuote := false
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			if !sawQuote {
				sawQuote = true
				inQuote = true
			}
			if inQuote {
				content := strings.TrimPrefix(trimmed, ">")
				content = strings.TrimPrefix(content, " ")
				parts = append(parts, content)
			}
			continue
		}
		if inQuote {
			inQuote = false
		}
	}
	summary := strings.TrimSpace(strings.Join(parts, " "))
	return truncateRunes(summary, briefSummaryRunes)
}

// extractHeadings returns every ATX heading outside fenced code blocks in
// document order, keeping the trimmed line including its # prefix.
func extractHeadings(body []byte) []string {
	var out []string
	inFence := false
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !isATXHeading(trimmed) {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func isATXHeading(line string) bool {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	return n >= 1 && n <= 6 && n < len(line) && line[n] == ' '
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}
