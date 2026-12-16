package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"abyss/internal/store"
)

const maxLintTags = 6

type lintFinding struct {
	Rel     string `json:"rel"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type lintOut struct {
	Findings []lintFinding `json:"findings"`
	Count    int           `json:"count"`
}

var (
	lintSchemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	lintClockRe    = regexp.MustCompile(`\b\d{1,2}:\d{2}\b`)
	lintFMKeyRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*:`)
	lintFileExts   = []string{".md", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".pdf", ".webp"}
	lintFenceChars = "`~"
)

type mdLine struct {
	text      string
	num       int
	fence     bool
	marker    bool
	fenceOpen bool
	lang      string
}

func cmdLint(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json", "fix", "allow-human-write"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "lint takes no positional arguments")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	if p.bools["fix"] {
		edits, human, err := lintFixEdits(e.repo.Dir)
		if err != nil {
			return fail(stderr, err)
		}
		if len(human) > 0 && !p.bools["allow-human-write"] {
			return fail(stderr, errors.New("lint --fix: refusing to edit human/ notes without --allow-human-write"))
		}
		if len(edits) > 0 {
			msg := fmt.Sprintf("lint: fix %d note(s)", len(edits))
			if _, err := e.st.UpdateMany(store.Agent, p.bools["allow-human-write"], edits, msg); err != nil {
				return fail(stderr, err)
			}
			fmt.Fprintf(stderr, "lint: fixed %d note(s)\n", len(edits))
		}
	}
	notes, fmFindings, err := lintLoadNotes(e.repo.Dir)
	if err != nil {
		return fail(stderr, err)
	}
	findings := append(fmFindings, lintNotes(e.repo.Dir, notes)...)
	sortLintFindings(findings)
	if p.bools["json"] {
		if err := writeJSON(stdout, lintOut{Findings: findings, Count: len(findings)}); err != nil {
			return fail(stderr, err)
		}
	} else if len(findings) == 0 {
		fmt.Fprintln(stdout, "ok")
	} else {
		for _, f := range findings {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", f.Rel, f.Rule, oneLine(f.Message))
		}
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

func lintNotes(root string, notes []store.Note) []lintFinding {
	findings := make([]lintFinding, 0)
	tagCounts := make(map[string]int)
	titles := make(map[string][]string)
	for _, n := range notes {
		for _, tag := range n.Tags {
			tagCounts[tag]++
		}
		if title := normalizeLintTitle(n.Title); title != "" {
			titles[title] = append(titles[title], n.Rel)
		}
	}

	for _, n := range notes {
		lines := scanMarkdownLines(n.Body)

		if len(n.Tags) == 0 {
			findings = append(findings, lintFinding{Rel: n.Rel, Rule: "no-tags", Message: "note has no tags"})
		}
		for _, tag := range n.Tags {
			if tagCounts[tag] == 1 {
				findings = append(findings, lintFinding{
					Rel: n.Rel, Rule: "single-use-tag",
					Message: fmt.Sprintf("tag %q is used by only this note", tag),
				})
			}
		}
		if len(n.Tags) > maxLintTags {
			findings = append(findings, lintFinding{
				Rel: n.Rel, Rule: "too-many-tags",
				Message: fmt.Sprintf("note has %d tags (max %d)", len(n.Tags), maxLintTags),
			})
		}
		if !hasH1(lines) {
			findings = append(findings, lintFinding{Rel: n.Rel, Rule: "missing-h1", Message: "body has no H1 heading"})
		}
		if title := normalizeLintTitle(n.Title); title != "" {
			if group := titles[title]; len(group) > 1 {
				others := make([]string, 0, len(group)-1)
				for _, rel := range group {
					if rel != n.Rel {
						others = append(others, rel)
					}
				}
				findings = append(findings, lintFinding{
					Rel: n.Rel, Rule: "duplicate-title",
					Message: fmt.Sprintf("title %q also used by: %s", n.Title, strings.Join(others, ", ")),
				})
			}
		}
		for _, target := range brokenLinkTargets(root, n.Rel, lines) {
			findings = append(findings, lintFinding{
				Rel: n.Rel, Rule: "broken-relative-link",
				Message: fmt.Sprintf("broken relative link: %s", target),
			})
		}
		for _, hazard := range mermaidHazards(lines) {
			findings = append(findings, lintFinding{Rel: n.Rel, Rule: "mermaid-hazard", Message: hazard})
		}
	}

	sortLintFindings(findings)
	return findings
}

func sortLintFindings(findings []lintFinding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Rel != findings[j].Rel {
			return findings[i].Rel < findings[j].Rel
		}
		if findings[i].Rule != findings[j].Rule {
			return findings[i].Rule < findings[j].Rule
		}
		return findings[i].Message < findings[j].Message
	})
}

func lintLoadNotes(root string) ([]store.Note, []lintFinding, error) {
	rels, err := lintListRels(root)
	if err != nil {
		return nil, nil, err
	}
	notes := make([]store.Note, 0, len(rels))
	findings := make([]lintFinding, 0)
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, nil, err
		}
		if fm := lintFrontmatterFindings(rel, data); len(fm) > 0 {
			findings = append(findings, fm...)
			continue
		}
		n, err := store.Parse(rel, data)
		if err != nil {
			findings = append(findings, lintFinding{Rel: rel, Rule: "malformed-frontmatter", Message: err.Error()})
			continue
		}
		notes = append(notes, n)
	}
	return notes, findings, nil
}

func lintListRels(root string) ([]string, error) {
	var rels []string
	for _, top := range []string{"human", "agent"} {
		dir := filepath.Join(root, top)
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() {
				if p != dir && strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".md") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rels = append(rels, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(rels)
	return rels, nil
}

// lintFixEdits computes mechanical fixes on disk: missing-h1 (from frontmatter
// title) and duplicate-frontmatter (drop the second block). It returns the
// edits and any human/ rels among them so the caller can enforce permission.
func lintFixEdits(root string) ([]store.BatchEdit, []string, error) {
	rels, err := lintListRels(root)
	if err != nil {
		return nil, nil, err
	}
	var edits []store.BatchEdit
	var human []string
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, nil, err
		}
		original, err := store.Parse(rel, data)
		if err != nil {
			continue
		}
		raw := data
		changed := false
		if fixed, ok := fixDuplicateFrontmatter(raw); ok {
			raw = fixed
			changed = true
		}
		n, err := store.Parse(rel, raw)
		if err != nil {
			continue
		}
		if !hasH1(scanMarkdownLines(n.Body)) {
			if title := lintFrontmatterTitle(raw); title != "" {
				heading := "# " + title
				if len(n.Body) == 0 {
					n.Body = []byte(heading + "\n")
				} else {
					n.Body = append([]byte(heading+"\n\n"), n.Body...)
				}
				changed = true
			}
		}
		if !changed {
			continue
		}
		edits = append(edits, store.BatchEdit{Rel: rel, Body: n.Body, IfUpdated: original.Updated})
		if strings.HasPrefix(rel, "human/") {
			human = append(human, rel)
		}
	}
	return edits, human, nil
}

func lintFrontmatterTitle(data []byte) string {
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return ""
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return ""
	}
	var meta struct {
		Title string `yaml:"title"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:closeIdx], "\n")), &meta); err != nil {
		return ""
	}
	return strings.TrimSpace(meta.Title)
}

// fixDuplicateFrontmatter removes the second leading frontmatter block from a
// note body, keeping the first (active) block and the remaining body.
func fixDuplicateFrontmatter(data []byte) ([]byte, bool) {
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return data, false
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return data, false
	}
	i := closeIdx + 1
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || lines[i] != "---" {
		return data, false
	}
	end := -1
	for k := i + 1; k < len(lines); k++ {
		if lines[k] == "---" {
			end = k
			break
		}
	}
	if end <= i+1 || !looksLikeFrontmatterBlock(lines[i+1:end]) {
		return data, false
	}
	out := append(append([]string{}, lines[:i]...), lines[end+1:]...)
	return []byte(strings.Join(out, "\n")), true
}

func lintFrontmatterFindings(rel string, data []byte) []lintFinding {
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return nil
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return []lintFinding{{Rel: rel, Rule: "unclosed-frontmatter", Message: "frontmatter opening delimiter has no closing ---"}}
	}
	i := closeIdx + 1
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) && lines[i] == "---" {
		end := -1
		for k := i + 1; k < len(lines); k++ {
			if lines[k] == "---" {
				end = k
				break
			}
		}
		if end > i+1 && looksLikeFrontmatterBlock(lines[i+1:end]) {
			return []lintFinding{{
				Rel: rel, Rule: "duplicate-frontmatter",
				Message: fmt.Sprintf("second frontmatter block starts at line %d", i+1),
			}}
		}
	}
	return nil
}

func looksLikeFrontmatterBlock(lines []string) bool {
	matched := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trimmed, "-") {
			continue
		}
		if !lintFMKeyRe.MatchString(trimmed) {
			return false
		}
		matched = true
	}
	return matched
}

func normalizeLintTitle(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

func scanMarkdownLines(body []byte) []mdLine {
	raw := strings.ReplaceAll(string(body), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	parts := strings.Split(raw, "\n")
	lines := make([]mdLine, 0, len(parts))
	inFence := false
	var fenceChar byte
	fenceLen := 0
	lang := ""
	for i, line := range parts {
		trimmed, indent := trimIndent(line)
		if !inFence {
			if indent <= 3 {
				if ch, n, info, ok := openFence(trimmed); ok {
					inFence = true
					fenceChar, fenceLen, lang = ch, n, info
					lines = append(lines, mdLine{text: line, num: i + 1, marker: true, fenceOpen: true, lang: lang})
					continue
				}
			}
			lines = append(lines, mdLine{text: line, num: i + 1})
			continue
		}
		if indent <= 3 && closeFence(trimmed, fenceChar, fenceLen) {
			inFence = false
			fenceChar, fenceLen, lang = 0, 0, ""
			lines = append(lines, mdLine{text: line, num: i + 1, marker: true})
			continue
		}
		lines = append(lines, mdLine{text: line, num: i + 1, fence: true, lang: lang})
	}
	return lines
}

func trimIndent(line string) (string, int) {
	trimmed := strings.TrimLeft(line, " \t")
	return trimmed, len(line) - len(trimmed)
}

func openFence(trimmed string) (byte, int, string, bool) {
	if trimmed == "" || !strings.ContainsAny(trimmed[:1], lintFenceChars) {
		return 0, 0, "", false
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info := strings.TrimSpace(trimmed[n:])
	if fields := strings.Fields(info); len(fields) > 0 {
		info = strings.ToLower(fields[0])
	}
	return ch, n, info, true
}

func closeFence(trimmed string, ch byte, min int) bool {
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= min && strings.TrimSpace(trimmed[n:]) == ""
}

func hasH1(lines []mdLine) bool {
	for _, line := range lines {
		if line.fence || line.marker {
			continue
		}
		trimmed, indent := trimIndent(line.text)
		if indent <= 3 && strings.HasPrefix(trimmed, "# ") {
			return true
		}
	}
	return false
}

func stripInlineCode(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		run := line[i:j]
		if k := strings.Index(line[j:], run); k >= 0 {
			end := j + k + len(run)
			b.WriteString(strings.Repeat(" ", end-i))
			i = end
			continue
		}
		b.WriteString(run)
		i = j
	}
	return b.String()
}

func brokenLinkTargets(root, rel string, lines []mdLine) []string {
	var out []string
	noteDir := path.Dir(rel)
	seen := make(map[string]bool)
	for _, line := range lines {
		if line.fence || line.marker {
			continue
		}
		text := stripInlineCode(line.text)
		for _, raw := range extractLinkTargets(text) {
			if isLinkTemplate(raw) {
				continue
			}
			target := parseLinkTarget(raw)
			if target == "" || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "#") || lintSchemeRe.MatchString(target) {
				continue
			}
			if i := strings.IndexByte(target, '#'); i >= 0 {
				target = target[:i]
			}
			if target == "" || !looksLikeFilePath(target) {
				continue
			}
			decoded := target
			if unescaped, err := url.PathUnescape(target); err == nil {
				decoded = unescaped
			}
			resolved := path.Clean(path.Join(noteDir, decoded))
			if resolved == ".." || strings.HasPrefix(resolved, "../") || path.IsAbs(resolved) {
				if !seen[target] {
					seen[target] = true
					out = append(out, fmt.Sprintf("%s (escapes repo)", target))
				}
				continue
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(resolved))); err == nil {
				continue
			}
			if !seen[target] {
				seen[target] = true
				out = append(out, target)
			}
		}
	}
	return out
}

func extractLinkTargets(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		if s[i] == '\\' {
			i += 2
			continue
		}
		if s[i] != '[' {
			i++
			continue
		}
		if i > 0 && s[i-1] == '!' && isEscaped(s, i-1) {
			i++
			continue
		}
		end, ok := matchBracket(s, i)
		if !ok {
			i++
			continue
		}
		if end+1 >= len(s) || s[end+1] != '(' {
			i++
			continue
		}
		destEnd, ok := matchParen(s, end+1)
		if !ok {
			i++
			continue
		}
		out = append(out, extractLinkTargets(s[i+1:end])...)
		out = append(out, s[end+2:destEnd])
		i = destEnd + 1
	}
	return out
}

func isEscaped(s string, i int) bool {
	slashes := 0
	for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
		slashes++
	}
	return slashes%2 == 1
}

func matchBracket(s string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func matchParen(s string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func isLinkTemplate(raw string) bool {
	for _, marker := range []string{"{{", "}}", "${", "<%", "%>"} {
		if strings.Contains(raw, marker) {
			return true
		}
	}
	return false
}

func parseLinkTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "<") {
		if end := strings.IndexByte(s[1:], '>'); end >= 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == ' ' || s[i] == '\t' {
			s = s[:i]
			break
		}
	}
	return strings.TrimSpace(s)
}

func looksLikeFilePath(target string) bool {
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
		return true
	}
	lower := strings.ToLower(target)
	for _, ext := range lintFileExts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func mermaidHazards(lines []mdLine) []string {
	var out []string
	inMermaid := false
	diagram := ""
	for _, line := range lines {
		if line.marker {
			if line.fenceOpen {
				inMermaid = line.lang == "mermaid"
				diagram = ""
			} else {
				inMermaid = false
				diagram = ""
			}
			continue
		}
		if !inMermaid {
			continue
		}
		trimmed := strings.TrimSpace(line.text)
		if trimmed == "" || strings.HasPrefix(trimmed, "%%") {
			continue
		}
		if diagram == "" {
			diagram = strings.ToLower(strings.Fields(trimmed)[0])
			continue
		}
		switch diagram {
		case "sequencediagram":
			lower := strings.ToLower(trimmed)
			if (strings.HasPrefix(lower, "note over ") || strings.HasPrefix(lower, "note over\t")) && strings.Contains(trimmed, ";") {
				out = append(out, fmt.Sprintf("mermaid body line %d: Note over contains ';'", line.num))
			}
		case "timeline":
			if lintClockRe.MatchString(trimmed) {
				out = append(out, fmt.Sprintf("mermaid body line %d: timeline event contains clock-like timestamp", line.num))
			}
		}
	}
	return out
}
