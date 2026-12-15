package cli

import (
	"fmt"
	"strconv"
	"strings"

	"abyss/internal/search"
)

type lineRange struct {
	start int
	end   int
}

func parseLineRange(s string) (lineRange, error) {
	rawA, rawB, ok := strings.Cut(s, "-")
	if !ok {
		return lineRange{}, fmt.Errorf("read: --lines must be A-B")
	}
	a, errA := strconv.Atoi(rawA)
	b, errB := strconv.Atoi(rawB)
	if errA != nil || errB != nil || a <= 0 || b <= 0 || b < a {
		return lineRange{}, fmt.Errorf("read: --lines must be A-B with positive A, B and B>=A")
	}
	return lineRange{start: a, end: b}, nil
}

// bodyLines splits a body into lines without inventing an extra blank line for
// a trailing newline. Existing CR bytes stay on their lines so CRLF survives.
func bodyLines(body []byte) []string {
	if len(body) == 0 {
		return nil
	}
	lines := strings.Split(string(body), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func joinLines(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func sliceBodyLines(body []byte, lr lineRange) []byte {
	lines := bodyLines(body)
	if lr.start > len(lines) {
		return nil
	}
	end := lr.end
	if end > len(lines) {
		end = len(lines)
	}
	if end < lr.start {
		return nil
	}
	return joinLines(lines[lr.start-1 : end])
}

func readSection(body []byte, name string) ([]byte, error) {
	name = strings.TrimSpace(name)
	headings := search.Outline(body)
	idx := -1
	for i, h := range headings {
		if strings.EqualFold(h.Text, name) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("read: section %q not found", name)
	}
	lines := bodyLines(body)
	target := headings[idx]
	end := len(lines)
	for _, h := range headings[idx+1:] {
		if h.Level <= target.Level {
			end = h.Line - 1
			break
		}
	}
	start := target.Line - 1
	if start < 0 {
		start = 0
	}
	if start > len(lines) {
		return nil, nil
	}
	if end > len(lines) {
		end = len(lines)
	}
	if end < start {
		end = start
	}
	return joinLines(lines[start:end]), nil
}
