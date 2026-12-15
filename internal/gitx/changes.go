package gitx

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Change is one note path change introduced by a commit.
type Change struct {
	Status  string
	Rel     string
	Commit  string
	Date    time.Time
	Subject string
}

// Changes lists note changes since the given time, newest commit first.
// An empty repo has no changes rather than an error.
func (r *Repo) Changes(since time.Time) ([]Change, error) {
	if _, err := r.run("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return nil, nil
	}
	// Walk every reachable commit and filter dates in Go: git log --since can
	// prune traversal at an out-of-order parent and skip qualifying commits.
	// NUL-delimited (-z) output keeps unusual paths and control characters
	// in commit subjects intact.
	out, err := r.run(
		"log",
		"--abbrev=7",
		"--no-renames",
		"--name-status",
		"-z",
		"--format=%h%x1f%cI%x1f%s",
		"HEAD",
	)
	if err != nil {
		return nil, err
	}
	return parseChanges(out, since)
}

type logCommit struct {
	hash    string
	date    time.Time
	subject string
	changes []Change
}

func parseChanges(out string, since time.Time) ([]Change, error) {
	tokens := strings.Split(out, "\x00")
	var commits []logCommit
	for i := 0; i < len(tokens); {
		if tokens[i] == "" {
			i++
			continue
		}
		head := strings.SplitN(tokens[i], "\x1f", 3)
		if len(head) != 3 {
			return nil, fmt.Errorf("gitx: malformed git log record %q", tokens[i])
		}
		date, err := time.Parse(time.RFC3339, head[1])
		if err != nil {
			return nil, fmt.Errorf("gitx: parse commit date %q: %w", head[1], err)
		}
		i++
		c := logCommit{hash: head[0], date: date, subject: head[2]}
		for i < len(tokens) {
			tok := tokens[i]
			if tok == "" {
				i++
				continue
			}
			// Commit headers contain field separators; status tokens never do.
			if strings.Contains(tok, "\x1f") {
				break
			}
			status := strings.TrimLeft(tok, "\r\n")
			i++
			if status == "" || i >= len(tokens) {
				return nil, fmt.Errorf("gitx: malformed git name-status record")
			}
			rel := tokens[i]
			i++
			if !isNotePath(rel) {
				continue
			}
			c.changes = append(c.changes, Change{
				Status:  status[:1],
				Rel:     rel,
				Commit:  c.hash,
				Date:    c.date,
				Subject: c.subject,
			})
		}
		if len(c.changes) > 0 && !c.date.Before(since) {
			commits = append(commits, c)
		}
	}
	sort.SliceStable(commits, func(a, b int) bool {
		return commits[a].date.After(commits[b].date)
	})
	var changes []Change
	for _, c := range commits {
		changes = append(changes, c.changes...)
	}
	return changes, nil
}

func isNotePath(rel string) bool {
	if !strings.HasSuffix(rel, ".md") {
		return false
	}
	return strings.HasPrefix(rel, "human/") || strings.HasPrefix(rel, "agent/")
}
