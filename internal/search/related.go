package search

import (
	"sort"
	"strings"
	"unicode"

	"abyss/internal/store"
)

const (
	relatedTagWeight = 10
	relatedMinTerms  = 2
	relatedMaxTerms  = 5
)

// RelatedHit is a note related to a target note by shared tags or terms.
type RelatedHit struct {
	Note        store.Note
	Score       int
	SharedTags  []string
	SharedTerms []string
}

// Related ranks other notes by shared tags and title/body terms. A note needs
// at least one shared tag or relatedMinTerms shared terms to qualify. Shared
// tags weigh more than terms, and terms are capped so tags stay dominant.
// Results are ordered by score then rel; limit <= 0 returns all matches.
func Related(notes []store.Note, target store.Note, limit int) []RelatedHit {
	targetTags := make(map[string]struct{}, len(target.Tags))
	for _, t := range target.Tags {
		targetTags[t] = struct{}{}
	}
	targetTerms := relatedTerms(target.Title + "\n" + string(target.Body))

	var hits []RelatedHit
	for _, n := range notes {
		if n.Rel == target.Rel {
			continue
		}
		sharedTags := sharedRelatedTags(targetTags, n.Tags)
		sharedTerms := sharedRelatedTerms(targetTerms, n)
		if len(sharedTags) == 0 && len(sharedTerms) < relatedMinTerms {
			continue
		}
		hits = append(hits, RelatedHit{
			Note:        n,
			Score:       len(sharedTags)*relatedTagWeight + len(sharedTerms),
			SharedTags:  sharedTags,
			SharedTerms: sharedTerms,
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Note.Rel < hits[j].Note.Rel
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func sharedRelatedTags(target map[string]struct{}, tags []string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, t := range tags {
		if _, ok := target[t]; !ok {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func sharedRelatedTerms(target map[string]struct{}, n store.Note) []string {
	candidate := relatedTerms(n.Title + "\n" + string(n.Body))
	out := make([]string, 0, len(candidate))
	for term := range candidate {
		if _, ok := target[term]; ok {
			out = append(out, term)
		}
	}
	sort.Strings(out)
	if len(out) > relatedMaxTerms {
		out = out[:relatedMaxTerms]
	}
	return out
}

func relatedTerms(text string) map[string]struct{} {
	terms := make(map[string]struct{})
	var tok []rune
	flush := func() {
		if len(tok) >= 3 {
			s := strings.ToLower(string(tok))
			if _, stop := relatedStopwords[s]; !stop {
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

var relatedStopwords = map[string]struct{}{
	"about": {}, "after": {}, "again": {}, "agar": {}, "akan": {}, "all": {}, "also": {},
	"and": {}, "any": {}, "are": {}, "as": {}, "at": {}, "atau": {}, "be": {}, "because": {},
	"been": {}, "before": {}, "being": {}, "between": {}, "bisa": {}, "both": {}, "but": {},
	"by": {}, "can": {}, "could": {}, "dalam": {}, "dan": {}, "dari": {}, "did": {}, "do": {},
	"does": {}, "doing": {}, "dengan": {}, "dont": {}, "down": {}, "during": {}, "each": {},
	"few": {}, "for": {}, "from": {}, "further": {}, "had": {}, "has": {}, "have": {}, "having": {},
	"her": {}, "here": {}, "hers": {}, "herself": {}, "him": {}, "himself": {}, "his": {}, "how": {},
	"if": {}, "in": {}, "ini": {}, "into": {}, "is": {}, "it": {}, "its": {}, "itself": {},
	"jadi": {}, "juga": {}, "just": {}, "karena": {}, "ke": {}, "lebih": {}, "me": {}, "more": {},
	"most": {}, "my": {}, "myself": {}, "no": {}, "nor": {}, "not": {}, "now": {}, "of": {},
	"off": {}, "on": {}, "once": {}, "only": {}, "or": {}, "other": {}, "our": {}, "ours": {},
	"ourselves": {}, "out": {}, "over": {}, "own": {}, "pada": {}, "para": {}, "per": {},
	"same": {}, "sebagai": {}, "she": {}, "should": {}, "so": {}, "some": {}, "such": {},
	"sudah": {}, "than": {}, "that": {}, "the": {}, "their": {}, "theirs": {}, "them": {},
	"themselves": {}, "then": {}, "there": {}, "these": {}, "they": {}, "this": {}, "those": {},
	"through": {}, "tidak": {}, "to": {}, "too": {}, "under": {}, "until": {}, "up": {},
	"untuk": {}, "very": {}, "via": {}, "was": {}, "we": {}, "were": {}, "what": {}, "when": {},
	"where": {}, "which": {}, "while": {}, "who": {}, "whom": {}, "why": {}, "will": {},
	"with": {}, "yang": {}, "you": {}, "your": {}, "yours": {}, "yourself": {}, "yourselves": {},
}
