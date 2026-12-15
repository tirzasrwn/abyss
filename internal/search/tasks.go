package search

import (
	"strings"

	"abyss/internal/store"
)

// Task is one Markdown checkbox line outside fenced code blocks.
type Task struct {
	Note store.Note
	Line int // 1-based body line (frontmatter excluded)
	Done bool
	Text string
}

// Tasks extracts checkbox lines from notes in slice order, then line order.
func Tasks(notes []store.Note) []Task {
	out := []Task{}
	for _, n := range notes {
		var fence fenceState
		for i, raw := range strings.Split(string(n.Body), "\n") {
			trimmed := strings.TrimSpace(raw)
			if fence.consume(trimmed) {
				continue
			}
			done, text, ok := parseTaskLine(trimmed)
			if !ok {
				continue
			}
			out = append(out, Task{
				Note: n,
				Line: i + 1,
				Done: done,
				Text: text,
			})
		}
	}
	return out
}

func parseTaskLine(line string) (done bool, text string, ok bool) {
	if len(line) < 4 || (line[0] != '-' && line[0] != '*' && line[0] != '+') || line[1] != ' ' {
		return false, "", false
	}
	rest := line[2:]
	switch {
	case strings.HasPrefix(rest, "[ ]"):
		done = false
	case strings.HasPrefix(rest, "[x]"), strings.HasPrefix(rest, "[X]"):
		done = true
	default:
		return false, "", false
	}
	return done, strings.TrimSpace(rest[3:]), true
}
