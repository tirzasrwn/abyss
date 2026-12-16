package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"abyss/internal/search"
	"abyss/internal/store"
)

const seeAlsoHeading = "Lihat juga"

func cmdAppend(args []string, in io.Reader, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"author", "file", "if-updated", "section", "link", "source"}, []string{"allow-human-write", "force"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "append needs exactly one ref")
	}
	var section string
	if len(p.lists["section"]) > 0 {
		raw := p.values["section"]
		if strings.ContainsAny(raw, "\r\n") {
			return usage(stderr, "append: --section must be a single line")
		}
		section = strings.TrimSpace(raw)
		if section == "" {
			return usage(stderr, "append: --section cannot be empty")
		}
	}
	links, err := appendLinkSources(args)
	if err != nil {
		return usage(stderr, err.Error())
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "append: --if-updated must be an RFC3339 timestamp")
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
	if p.values["file"] == "" && isTerminal(in) && len(links) == 0 {
		return fail(stderr, errors.New("append needs a body: pass --file PATH or pipe stdin"))
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	ref := p.pos[0]
	ifUpdated := loaded
	var existing []byte
	if ifUpdated.IsZero() || len(links) > 0 || section != "" {
		cur, err := e.st.ReadActor(actor, ref)
		if err != nil {
			return fail(stderr, err)
		}
		if ifUpdated.IsZero() {
			ifUpdated = cur.Updated
		}
		existing = cur.Body
	}
	if section != "" && countSectionHeadings(existing, section) > 0 {
		return fail(stderr, fmt.Errorf("append: section %q already exists; use abyss edit %s --section %q to update it", section, ref, section))
	}
	body, err := readBody(p.values["file"], in)
	if err != nil {
		return fail(stderr, err)
	}
	bodyEmpty := len(bytes.TrimSpace(body)) == 0
	if bodyEmpty {
		if len(links) == 0 || section != "" {
			return fail(stderr, errors.New("append: addition is empty"))
		}
		body = nil
	}
	addition := buildAppendAddition(body, section, links, existing)
	updated, err := e.st.Append(store.WriteOpts{
		Actor:      actor,
		AllowHuman: allow,
		IfUpdated:  ifUpdated,
		Force:      p.bools["force"],
	}, ref, addition)
	if err != nil {
		return fail(stderr, err)
	}
	if section != "" {
		span, err := findSectionSpan(updated.Body, section)
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "%s\t%d-%d\n", updated.Rel, span.Start+1, span.End)
	}
	return 0
}

// appendLinkSources collects --link and --source values in the order they
// appear on the command line, since parseArgs groups them into separate lists.
func appendLinkSources(args []string) ([]string, error) {
	var out []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		switch name {
		case "allow-human-write", "force":
			continue
		case "author", "file", "if-updated", "section", "link", "source":
			if !hasVal {
				i++
				if i >= len(args) {
					return nil, errors.New("--" + name + " needs a value")
				}
				val = args[i]
			}
		default:
			continue
		}
		if name != "link" && name != "source" {
			continue
		}
		if strings.ContainsAny(val, "\r\n") {
			return nil, errors.New("append: --" + name + " must be a single line")
		}
		val = strings.TrimSpace(val)
		if val == "" {
			return nil, errors.New("append: --" + name + " cannot be empty")
		}
		out = append(out, val)
	}
	return out, nil
}

// buildAppendAddition prepends a section heading and appends a "Lihat juga"
// section for links. Existing "Lihat juga" sections in the addition receive
// the bullets in place. A note's own "Lihat juga" section is reused only when
// it is the trailing section and there is no other addition, since the store
// append path can only add a suffix.
func buildAppendAddition(body []byte, section string, links []string, existing []byte) []byte {
	text := string(body)
	if section != "" {
		text = "## " + section + "\n\n" + text
	}
	if len(links) == 0 {
		return []byte(text)
	}
	if hasSeeAlso([]byte(text)) {
		return insertSeeAlso([]byte(text), links)
	}
	if text == "" && hasSeeAlso(existing) && seeAlsoTrailing(existing) {
		return []byte(bulletLines(links))
	}
	block := "## " + seeAlsoHeading + "\n\n" + bulletLines(links)
	return []byte(joinAppendBlock(text, block))
}

func bulletLines(links []string) string {
	lines := make([]string, len(links))
	for i, link := range links {
		lines[i] = "- " + link
	}
	return strings.Join(lines, "\n")
}

func joinAppendBlock(text, block string) string {
	switch {
	case text == "":
		return block
	case strings.HasSuffix(text, "\n\n"):
		return text + block
	case strings.HasSuffix(text, "\n"):
		return text + "\n" + block
	default:
		return text + "\n\n" + block
	}
}

func seeAlsoIndex(body []byte) (int, []search.Heading) {
	headings := search.Outline(body)
	for i, h := range headings {
		if h.Level == 2 && strings.EqualFold(strings.TrimSpace(h.Text), seeAlsoHeading) {
			return i, headings
		}
	}
	return -1, headings
}

func hasSeeAlso(body []byte) bool {
	i, _ := seeAlsoIndex(body)
	return i >= 0
}

func seeAlsoTrailing(body []byte) bool {
	i, headings := seeAlsoIndex(body)
	if i < 0 {
		return false
	}
	return i == len(headings)-1
}

func insertSeeAlso(text []byte, links []string) []byte {
	i, headings := seeAlsoIndex(text)
	if i < 0 {
		block := "## " + seeAlsoHeading + "\n\n" + bulletLines(links)
		return []byte(joinAppendBlock(string(text), block))
	}
	lines := strings.Split(string(text), "\n")
	start := headings[i].Line - 1
	end := len(lines)
	for _, h := range headings[i+1:] {
		if h.Level <= 2 {
			end = h.Line - 1
			break
		}
	}
	insertAt := end
	for insertAt > start+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
		insertAt--
	}
	bullets := strings.Split(bulletLines(links), "\n")
	var out []string
	if insertAt == start+1 {
		out = append(out, lines[:start+1]...)
		out = append(out, "")
		out = append(out, bullets...)
		if end < len(lines) {
			out = append(out, "")
			out = append(out, lines[end:]...)
		}
	} else {
		last := strings.TrimSpace(lines[insertAt-1])
		blank := !strings.HasPrefix(last, "- ") && !strings.HasPrefix(last, "* ") && !strings.HasPrefix(last, "+ ")
		out = append(out, lines[:insertAt]...)
		if blank {
			out = append(out, "")
		}
		out = append(out, bullets...)
		out = append(out, lines[insertAt:]...)
	}
	if strings.HasSuffix(string(text), "\n") && out[len(out)-1] != "" {
		out = append(out, "")
	}
	return []byte(strings.Join(out, "\n"))
}
