package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"abyss/internal/search"
	"abyss/internal/store"
)

type briefOut struct {
	Rel      string   `json:"rel"`
	Title    string   `json:"title"`
	Tags     []string `json:"tags"`
	Updated  string   `json:"updated"`
	Summary  string   `json:"summary"`
	Headings []string `json:"headings"`
}

func cmdBrief(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag", "limit"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	tag := ""
	if raw, ok := p.values["tag"]; ok {
		tag, err = store.CanonicalTag(raw)
		if err != nil {
			return usage(stderr, err.Error())
		}
	}
	limit := 20
	if raw, ok := p.values["limit"]; ok {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return usage(stderr, "brief: --limit must be a non-negative integer")
		}
		limit = n
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{Tag: tag})
	if err != nil {
		return fail(stderr, err)
	}
	briefs := search.BriefNotes(notes, strings.Join(p.pos, " "), limit)
	if p.bools["json"] {
		out := make([]briefOut, 0, len(briefs))
		for _, b := range briefs {
			tags := b.Note.Tags
			if tags == nil {
				tags = []string{}
			}
			headings := b.Headings
			if headings == nil {
				headings = []string{}
			}
			out = append(out, briefOut{
				Rel:      b.Note.Rel,
				Title:    b.Note.Title,
				Tags:     tags,
				Updated:  formatTime(b.Note.Updated),
				Summary:  b.Summary,
				Headings: headings,
			})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, b := range briefs {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\t%s\n",
			oneLine(b.Note.Rel),
			oneLine(b.Note.Title),
			oneLine(strings.Join(b.Note.Tags, ",")),
			oneLine(formatTime(b.Note.Updated)),
			oneLine(b.Summary),
			oneLine(strings.Join(b.Headings, " | ")),
		)
	}
	return 0
}
