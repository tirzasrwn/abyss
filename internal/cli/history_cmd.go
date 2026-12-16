package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"

	"abyss/internal/store"
)

var hexRev = regexp.MustCompile(`^[0-9a-fA-F]{4,40}$`)

func validRev(rev string) bool { return hexRev.MatchString(rev) }

type commitOut struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

func cmdHistory(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"limit"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "history needs exactly one ref")
	}
	limit := 0
	if v, ok := p.values["limit"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usage(stderr, "history: --limit must be a non-negative integer")
		}
		limit = n
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	rel, err := store.Resolve(e.repo.Dir, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	commits, err := e.repo.History(rel)
	if err != nil {
		return fail(stderr, err)
	}
	if limit > 0 && len(commits) > limit {
		commits = commits[:limit]
	}
	if p.bools["json"] {
		out := make([]commitOut, 0, len(commits))
		for _, c := range commits {
			out = append(out, commitOut{
				Hash:    c.Hash,
				Short:   c.Short,
				Author:  c.Author,
				Date:    formatTime(c.Date),
				Subject: c.Subject,
			})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, c := range commits {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n",
			c.Short, formatTime(c.Date), oneLine(c.Author), oneLine(c.Subject))
	}
	return 0
}

func cmdShow(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 2 {
		return usage(stderr, "show needs <ref> <rev>")
	}
	ref, rev := p.pos[0], p.pos[1]
	if !validRev(rev) {
		return usage(stderr, fmt.Sprintf("show: invalid revision %q", rev))
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	rel, err := store.Resolve(e.repo.Dir, ref)
	if err != nil {
		return fail(stderr, err)
	}
	diff, err := e.repo.Show(rev, rel)
	if err != nil {
		return fail(stderr, err)
	}
	if p.bools["json"] {
		if err := writeJSON(stdout, struct {
			Rel  string `json:"rel"`
			Rev  string `json:"rev"`
			Diff string `json:"diff"`
		}{Rel: rel, Rev: rev, Diff: diff}); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	fmt.Fprint(stdout, diff)
	return 0
}

func cmdRestore(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"if-updated", "author"}, []string{"force", "allow-human-write"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 2 {
		return usage(stderr, "restore needs <ref> <rev>")
	}
	ref, rev := p.pos[0], p.pos[1]
	if !validRev(rev) {
		return usage(stderr, fmt.Sprintf("restore: invalid revision %q", rev))
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "restore: --if-updated must be an RFC3339 timestamp")
		}
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	rel, err := store.Resolve(e.repo.Dir, ref)
	if err != nil {
		return fail(stderr, err)
	}
	ifUpdated := loaded
	if ifUpdated.IsZero() {
		cur, err := e.st.ReadActor(actor, rel)
		if err != nil {
			return fail(stderr, err)
		}
		ifUpdated = cur.Updated
	}
	data, err := e.repo.FileAt(rev, rel)
	if err != nil {
		return fail(stderr, err)
	}
	prev, err := store.Parse(rel, data)
	if err != nil {
		return fail(stderr, fmt.Errorf("restore: revision frontmatter is not parseable: %w", err))
	}
	if len(prev.Tags) == 0 {
		return fail(stderr, errors.New("restore: revision has no tags to restore"))
	}
	title := prev.Title
	note, err := e.st.Update(store.WriteOpts{
		Actor:      actor,
		AllowHuman: allow,
		IfUpdated:  ifUpdated,
		Force:      p.bools["force"],
		Tags:       prev.Tags,
		Title:      &title,
	}, rel, prev.Body)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, note.Rel)
	return 0
}
