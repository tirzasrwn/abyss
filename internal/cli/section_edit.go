package cli

import (
	"errors"
	"fmt"
	"strings"

	"abyss/internal/search"
)

// sectionSpan is a heading's body range in 0-based line offsets, end
// exclusive, ending before the next heading of the same or higher level.
type sectionSpan struct {
	Level int
	Text  string
	Start int
	End   int
}

func findSectionSpan(body []byte, name string) (sectionSpan, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return sectionSpan{}, errors.New("section name cannot be empty")
	}
	headings := search.Outline(body)
	matches := make([]int, 0, 1)
	for i, h := range headings {
		if strings.EqualFold(strings.TrimSpace(h.Text), name) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return sectionSpan{}, fmt.Errorf("section %q not found", name)
	}
	if len(matches) > 1 {
		return sectionSpan{}, fmt.Errorf("section %q is ambiguous (%d headings match)", name, len(matches))
	}
	idx := matches[0]
	target := headings[idx]
	lines := bodyLines(body)
	start := target.Line - 1
	if start < 0 {
		start = 0
	}
	if start > len(lines) {
		start = len(lines)
	}
	end := len(lines)
	for _, h := range headings[idx+1:] {
		if h.Level <= target.Level {
			end = h.Line - 1
			break
		}
	}
	if end < start {
		end = start
	}
	if end > len(lines) {
		end = len(lines)
	}
	return sectionSpan{Level: target.Level, Text: strings.TrimSpace(target.Text), Start: start, End: end}, nil
}

func countSectionHeadings(body []byte, name string) int {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	n := 0
	for _, h := range search.Outline(body) {
		if strings.EqualFold(strings.TrimSpace(h.Text), name) {
			n++
		}
	}
	return n
}

// headingLineText parses a leading ATX heading line, returning its level and
// text. Lines without a leading heading return ok=false.
func headingLineText(line string) (level int, text string, ok bool) {
	trimmed := strings.TrimSpace(line)
	n := 0
	for n < len(trimmed) && trimmed[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(trimmed) || trimmed[n] != ' ' {
		return 0, "", false
	}
	return n, strings.TrimSpace(trimmed[n:]), true
}

// replaceSection swaps the named section's lines with repl. If repl does not
// start with a heading of the same level, the original heading line is kept
// and prepended, so callers may send only the section content.
func replaceSection(body []byte, name string, repl []byte) ([]byte, sectionSpan, error) {
	span, err := findSectionSpan(body, name)
	if err != nil {
		return nil, sectionSpan{}, err
	}
	lines := bodyLines(body)
	replLines := bodyLines(repl)

	replText := span.Text
	if len(replLines) > 0 {
		if level, text, ok := headingLineText(replLines[0]); ok && level == span.Level {
			replText = text
		} else {
			heading := strings.Repeat("#", span.Level) + " " + span.Text
			prefixed := []string{heading}
			if len(replLines) > 0 {
				prefixed = append(prefixed, "")
				prefixed = append(prefixed, replLines...)
			}
			replLines = prefixed
		}
	} else {
		replLines = []string{strings.Repeat("#", span.Level) + " " + span.Text}
	}

	out := make([]string, 0, len(lines)-(span.End-span.Start)+len(replLines)+1)
	out = append(out, lines[:span.Start]...)
	out = append(out, replLines...)
	if span.End < len(lines) {
		if len(replLines) > 0 && replLines[len(replLines)-1] != "" {
			out = append(out, "")
		}
		out = append(out, lines[span.End:]...)
	}
	newBody := joinLines(out)
	newSpan, err := findSectionSpan(newBody, replText)
	if err != nil {
		return nil, sectionSpan{}, err
	}
	return newBody, newSpan, nil
}
