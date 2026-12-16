package cli

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"abyss/internal/store"
)

const defaultTagSuggestLimit = 5

type tagSuggestOut struct {
	Tag       string  `json:"tag"`
	Score     float64 `json:"score"`
	Count     int     `json:"count"`
	SingleUse bool    `json:"single_use"`
}

func cmdTagSuggest(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"limit", "title", "text", "body"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) > 1 {
		return usage(stderr, "tag suggest needs at most one ref")
	}
	if _, hasTextFlag := p.values["text"]; hasTextFlag {
		if _, hasBodyFlag := p.values["body"]; hasBodyFlag {
			return usage(stderr, "tag suggest: --text and --body cannot be used together")
		}
	}
	title := strings.TrimSpace(p.values["title"])
	text := strings.TrimSpace(firstNonEmpty(p.values["text"], p.values["body"]))
	hasText := title != "" || text != ""
	if len(p.pos) == 1 && hasText {
		return usage(stderr, "tag suggest: use <ref> or --title/--text/--body, not both")
	}
	if len(p.pos) == 0 && !hasText {
		return usage(stderr, "tag suggest needs a ref or --title/--text/--body")
	}
	limit := defaultTagSuggestLimit
	if v := p.values["limit"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usage(stderr, "tag suggest: --limit must be a non-negative integer")
		}
		limit = n
	}

	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	var noteTitle string
	var noteBody []byte
	var currentTags []string
	if len(p.pos) == 1 {
		n, err := e.st.ReadActor(store.Human, p.pos[0])
		if err != nil {
			return fail(stderr, err)
		}
		noteTitle, noteBody, currentTags = n.Title, n.Body, n.Tags
	} else {
		noteTitle, noteBody = title, []byte(text)
	}

	tagCounts, err := e.st.Tags()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{})
	if err != nil {
		return fail(stderr, err)
	}
	noteTerms := tagTerms(noteTitle + "\n" + string(noteBody) + "\n" + strings.Join(currentTags, " "))
	tagNoteTerms := make(map[string]map[string]struct{})
	for _, n := range notes {
		terms := tagTerms(n.Title + "\n" + string(n.Body))
		for _, tag := range n.Tags {
			set := tagNoteTerms[tag]
			if set == nil {
				set = make(map[string]struct{})
				tagNoteTerms[tag] = set
			}
			for term := range terms {
				set[term] = struct{}{}
			}
		}
	}
	onNote := make(map[string]bool, len(currentTags))
	for _, tag := range currentTags {
		onNote[tag] = true
	}

	out := make([]tagSuggestOut, 0)
	for _, tc := range tagCounts {
		if onNote[tc.Tag] {
			continue
		}
		sharedName := sharedTermCount(noteTerms, tagTerms(tc.Tag))
		sharedNotes := sharedTermCount(noteTerms, tagNoteTerms[tc.Tag])
		raw := float64(sharedName*3 + sharedNotes)
		if raw == 0 {
			continue
		}
		score := math.Round(raw*float64(tc.Count)*100) / 100
		out = append(out, tagSuggestOut{
			Tag:       tc.Tag,
			Score:     score,
			Count:     tc.Count,
			SingleUse: tc.Count == 1,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Tag < out[j].Tag
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}

	if p.bools["json"] {
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, s := range out {
		marker := "-"
		if s.SingleUse {
			marker = "single-use"
		}
		fmt.Fprintf(stdout, "%s\t%.2f\t%d\t%s\n", s.Tag, s.Score, s.Count, marker)
	}
	return 0
}

func sharedTermCount(a, b map[string]struct{}) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	n := 0
	for term := range a {
		if _, ok := b[term]; ok {
			n++
		}
	}
	return n
}

func tagTerms(text string) map[string]struct{} {
	terms := make(map[string]struct{})
	var tok []rune
	flush := func() {
		if len(tok) >= 2 {
			s := strings.ToLower(string(tok))
			if _, stop := tagSuggestStopwords[s]; !stop {
				terms[s] = struct{}{}
			}
		}
		tok = tok[:0]
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			tok = append(tok, r)
			continue
		}
		flush()
	}
	flush()
	return terms
}

var tagSuggestStopwords = map[string]struct{}{
	"about": {}, "after": {}, "again": {}, "agar": {}, "akan": {}, "all": {},
	"also": {}, "am": {}, "an": {}, "and": {}, "any": {}, "are": {}, "as": {},
	"at": {}, "atau": {}, "be": {}, "because": {}, "been": {}, "before": {},
	"being": {}, "between": {}, "bisa": {}, "both": {}, "but": {}, "by": {},
	"can": {}, "could": {}, "dalam": {}, "dan": {}, "dari": {}, "dengan": {},
	"di": {}, "did": {}, "do": {}, "does": {}, "doing": {}, "dont": {},
	"down": {}, "during": {}, "each": {}, "few": {}, "for": {}, "from": {},
	"further": {}, "had": {}, "has": {}, "have": {}, "having": {}, "he": {},
	"her": {}, "here": {}, "hers": {}, "herself": {}, "him": {}, "himself": {},
	"his": {}, "how": {}, "ia": {}, "if": {}, "in": {}, "ini": {}, "into": {},
	"is": {}, "it": {}, "its": {}, "itself": {}, "jadi": {}, "juga": {},
	"just": {}, "karena": {}, "ke": {}, "ku": {}, "lebih": {}, "me": {},
	"more": {}, "most": {}, "mu": {}, "my": {}, "myself": {}, "no": {},
	"nor": {}, "not": {}, "now": {}, "of": {}, "off": {}, "on": {}, "once": {},
	"only": {}, "or": {}, "other": {}, "our": {}, "ours": {}, "ourselves": {},
	"out": {}, "over": {}, "own": {}, "pada": {}, "para": {}, "per": {},
	"same": {}, "sebagai": {}, "she": {}, "should": {}, "so": {}, "some": {},
	"such": {}, "sudah": {}, "than": {}, "that": {}, "the": {}, "their": {},
	"theirs": {}, "them": {}, "themselves": {}, "then": {}, "there": {},
	"these": {}, "they": {}, "this": {}, "those": {}, "through": {},
	"tidak": {}, "to": {}, "too": {}, "under": {}, "until": {}, "untuk": {},
	"up": {}, "us": {}, "very": {}, "via": {}, "was": {}, "we": {}, "were": {},
	"what": {}, "when": {}, "where": {}, "which": {}, "while": {}, "who": {},
	"whom": {}, "why": {}, "will": {}, "with": {}, "ya": {}, "yang": {},
	"you": {}, "your": {}, "yours": {}, "yourself": {}, "yourselves": {},
}
