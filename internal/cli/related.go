package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"abyss/internal/search"
	"abyss/internal/store"
)

const defaultRelatedLimit = 5

type relatedOut struct {
	Rel         string   `json:"rel"`
	Title       string   `json:"title"`
	Tags        []string `json:"tags"`
	Score       int      `json:"score"`
	SharedTags  []string `json:"shared_tags"`
	SharedTerms []string `json:"shared_terms"`
}

func cmdRelated(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"limit"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "related needs exactly one ref")
	}
	limit := defaultRelatedLimit
	if v := p.values["limit"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usage(stderr, "related: --limit must be a non-negative integer")
		}
		limit = n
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
	hits := search.Related(notes, target, limit)
	if p.bools["json"] {
		out := make([]relatedOut, 0, len(hits))
		for _, h := range hits {
			out = append(out, relatedToOut(h))
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, h := range hits {
		fmt.Fprintf(stdout, "%s\t%d\t%s\n", h.Note.Rel, h.Score, oneLine(relatedReason(h)))
	}
	return 0
}

func relatedToOut(h search.RelatedHit) relatedOut {
	return relatedOut{
		Rel:         h.Note.Rel,
		Title:       h.Note.Title,
		Tags:        nonNilStrings(h.Note.Tags),
		Score:       h.Score,
		SharedTags:  nonNilStrings(h.SharedTags),
		SharedTerms: nonNilStrings(h.SharedTerms),
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func relatedReason(h search.RelatedHit) string {
	var parts []string
	if len(h.SharedTags) > 0 {
		parts = append(parts, "tags:"+strings.Join(h.SharedTags, ","))
	}
	if len(h.SharedTerms) > 0 {
		parts = append(parts, "terms:"+strings.Join(h.SharedTerms, ","))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}
