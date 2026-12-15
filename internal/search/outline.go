package search

import "strings"

// Heading is one ATX heading in a note body. Line is 1-based and counts body
// lines only, with frontmatter excluded.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Line  int    `json:"line"`
}

// Outline returns every ATX heading outside fenced code blocks in document
// order.
func Outline(body []byte) []Heading {
	out := []Heading{}
	var fence fenceState
	for i, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if fence.consume(trimmed) || !isATXHeading(trimmed) {
			continue
		}
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		out = append(out, Heading{
			Level: level,
			Text:  strings.TrimSpace(trimmed[level:]),
			Line:  i + 1,
		})
	}
	return out
}
