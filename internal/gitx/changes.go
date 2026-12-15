package gitx

import (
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
	out, err := r.run(
		"log",
		"--since="+since.UTC().Format(time.RFC3339),
		"--abbrev=7",
		"--no-renames",
		"--name-status",
		"--format=%x1e%h%x1f%cI%x1f%s",
		"HEAD",
	)
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		lines := strings.Split(rec, "\n")
		head := strings.SplitN(lines[0], "\x1f", 3)
		if len(head) != 3 {
			continue
		}
		date, _ := time.Parse(time.RFC3339, head[1])
		// git's --since date parser overflows far-future years, so recheck
		// the parsed committer date against the exact cutoff.
		if date.Before(since) {
			continue
		}
		for _, line := range lines[1:] {
			line = strings.TrimRight(line, "\r")
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) != 2 || parts[0] == "" {
				continue
			}
			rel := parts[1]
			if !isNotePath(rel) {
				continue
			}
			changes = append(changes, Change{
				Status:  parts[0][:1],
				Rel:     rel,
				Commit:  head[0],
				Date:    date,
				Subject: head[2],
			})
		}
	}
	return changes, nil
}

func isNotePath(rel string) bool {
	if !strings.HasSuffix(rel, ".md") {
		return false
	}
	return strings.HasPrefix(rel, "human/") || strings.HasPrefix(rel, "agent/")
}
