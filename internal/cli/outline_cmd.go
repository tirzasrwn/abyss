package cli

import (
	"fmt"
	"io"

	"abyss/internal/search"
	"abyss/internal/store"
)

func cmdOutline(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "outline needs exactly one ref")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	note, err := e.st.ReadActor(store.Agent, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	headings := search.Outline(note.Body)
	if p.bools["json"] {
		if err := writeJSON(stdout, headings); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, h := range headings {
		fmt.Fprintf(stdout, "%d\t%d\t%s\n", h.Line, h.Level, oneLine(h.Text))
	}
	return 0
}
