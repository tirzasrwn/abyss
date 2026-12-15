package gitx

import (
	"fmt"
	"strings"
	"time"
)

// Commit is one history entry for a path.
type Commit struct {
	Hash    string
	Short   string
	Author  string
	Date    time.Time
	Subject string
}

// History lists commits touching rel, newest first. An empty repo has no
// history rather than an error.
func (r *Repo) History(rel string) ([]Commit, error) {
	if _, err := r.run("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return nil, nil
	}
	out, err := r.run("log", "--abbrev=7", "--format=%H%x1f%h%x1f%an%x1f%cI%x1f%s%x1e", "--", rel)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\x1f", 5)
		if len(parts) != 5 {
			continue
		}
		date, _ := time.Parse(time.RFC3339, parts[3])
		commits = append(commits, Commit{
			Hash: parts[0], Short: parts[1], Author: parts[2], Date: date, Subject: parts[4],
		})
	}
	return commits, nil
}

// Show returns the unified diff for one commit restricted to rel.
func (r *Repo) Show(rev, rel string) (string, error) {
	if err := checkRev(rev); err != nil {
		return "", err
	}
	return r.run("show", "--format=", "--no-color", "--unified=3", rev, "--", rel)
}

// FileAt returns rel's bytes at rev.
func (r *Repo) FileAt(rev, rel string) ([]byte, error) {
	if err := checkRev(rev); err != nil {
		return nil, err
	}
	out, err := r.run("show", rev+":"+rel)
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

func checkRev(rev string) error {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return fmt.Errorf("gitx: invalid revision %q", rev)
	}
	return nil
}
