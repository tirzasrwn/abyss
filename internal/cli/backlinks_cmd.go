package cli

import (
	"fmt"
	"io"
	"strings"

	"abyss/internal/search"
	"abyss/internal/store"
)

type backlinkOut struct {
	Rel   string   `json:"rel"`
	Title string   `json:"title"`
	Tags  []string `json:"tags"`
}

func cmdBacklinks(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "backlinks needs exactly one ref")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	target, err := e.st.ReadActor(store.Human, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{})
	if err != nil {
		return fail(stderr, err)
	}
	links := search.Backlinks(notes, target)
	if p.bools["json"] {
		out := make([]backlinkOut, 0, len(links))
		for _, n := range links {
			out = append(out, backlinkOut{
				Rel:   n.Rel,
				Title: n.Title,
				Tags:  nonNilStrings(n.Tags),
			})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, n := range links {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", oneLine(n.Rel), oneLine(strings.Join(n.Tags, ",")), oneLine(n.Title))
	}
	return 0
}
