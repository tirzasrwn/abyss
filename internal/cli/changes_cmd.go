package cli

import (
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

func cmdChanges(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"since"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "changes takes no positional arguments")
	}
	raw, ok := p.values["since"]
	if !ok || strings.TrimSpace(raw) == "" {
		return usage(stderr, "changes requires --since")
	}
	since, err := parseSince(raw, nowFunc())
	if err != nil {
		return usage(stderr, err.Error())
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	changes, err := e.repo.Changes(since)
	if err != nil {
		return fail(stderr, err)
	}
	if p.bools["json"] {
		type changeOut struct {
			Status  string `json:"status"`
			Rel     string `json:"rel"`
			Commit  string `json:"commit"`
			Date    string `json:"date"`
			Subject string `json:"subject"`
		}
		out := make([]changeOut, 0, len(changes))
		for _, c := range changes {
			out = append(out, changeOut{
				Status:  c.Status,
				Rel:     c.Rel,
				Commit:  c.Commit,
				Date:    formatTime(c.Date),
				Subject: c.Subject,
			})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, c := range changes {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n",
			c.Status, c.Rel, c.Commit, formatTime(c.Date), oneLine(c.Subject))
	}
	return 0
}

// parseSince accepts RFC3339 timestamps, YYYY-MM-DD UTC dates, and positive
// durations including d (24h) and w (7d) suffixes relative to now.
func parseSince(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("changes: --since is required")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	if len(s) > 1 && (strings.HasSuffix(s, "d") || strings.HasSuffix(s, "w")) {
		mult := time.Duration(24)
		if strings.HasSuffix(s, "w") {
			mult = 24 * 7
		}
		hours, err := time.ParseDuration(s[:len(s)-1] + "h")
		if err != nil || hours <= 0 || hours > time.Duration(math.MaxInt64)/mult {
			return time.Time{}, fmt.Errorf("changes: invalid --since duration %q", s)
		}
		return now.Add(-hours * mult), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return time.Time{}, fmt.Errorf("changes: invalid --since %q: want RFC3339, YYYY-MM-DD, or a positive duration", s)
	}
	if d <= 0 {
		return time.Time{}, fmt.Errorf("changes: --since duration must be positive")
	}
	return now.Add(-d), nil
}
