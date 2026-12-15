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
	if q := strings.TrimSpace(query); q != "" {
		if len(notes) == 0 {
			return []Brief{}
		}
		hits := Query(notes, q, len(notes))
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

// fenceState tracks an open fenced code block by its fence character and
// opening run length so mismatched or shorter fences cannot close it early.
type fenceState struct {
	char byte
	run  int
}

// consume reports whether a trimmed line belongs to a fenced code block,
// including the opening and closing fence lines themselves.
func (f *fenceState) consume(trimmed string) bool {
	if f.char == 0 {
		char, run, ok := openingFence(trimmed)
		if !ok {
			return false
		}
		f.char, f.run = char, run
		return true
	}
	if isClosingFence(trimmed, f.char, f.run) {
		f.char, f.run = 0, 0
	}
	return true
}

func openingFence(line string) (byte, int, bool) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0, false
	}
	char := line[0]
	run := 0
	for run < len(line) && line[run] == char {
		run++
	}
	if run < 3 {
		return 0, 0, false
	}
	return char, run, true
}

func isClosingFence(line string, char byte, minRun int) bool {
	run := 0
	for run < len(line) && line[run] == char {
		run++
	}
	if run < minRun {
		return false
	}
	return strings.TrimSpace(line[run:]) == ""
}

// extractSummary joins the first contiguous blockquote block outside fenced
// code blocks into one line, capped at briefSummaryRunes runes.
func extractSummary(body []byte) string {
	var parts []string
	var fence fenceState
	sawQuote := false
	inQuote := false
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if fence.consume(trimmed) {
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
				if content = strings.TrimSpace(content); content != "" {
					parts = append(parts, content)
				}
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
	var fence fenceState
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if fence.consume(trimmed) || !isATXHeading(trimmed) {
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
