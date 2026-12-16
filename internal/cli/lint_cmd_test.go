package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type lintFindingTest struct {
	Rel     string `json:"rel"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type lintEnvelopeTest struct {
	Findings []lintFindingTest `json:"findings"`
	Count    int               `json:"count"`
}

func (f *fixture) rawNote(rel, content string) {
	f.t.Helper()
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	if err := f.repo.Commit([]string{rel}, "test: "+rel); err != nil {
		f.t.Fatalf("commit %s: %v", rel, err)
	}
}

func parseLintLines(t *testing.T, out string) []lintFindingTest {
	t.Helper()
	trimmed := strings.TrimSuffix(out, "\n")
	if trimmed == "" {
		t.Fatalf("empty lint output")
	}
	lines := strings.Split(trimmed, "\n")
	findings := make([]lintFindingTest, 0, len(lines))
	for _, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 3 {
			t.Fatalf("bad lint line %q", line)
		}
		findings = append(findings, lintFindingTest{Rel: cols[0], Rule: cols[1], Message: cols[2]})
	}
	return findings
}

func rulesOf(findings []lintFindingTest) map[string]int {
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Rule]++
	}
	return counts
}

func TestLintCleanRepoTextAndJSON(t *testing.T) {
	f := newFixture(t)
	tags := "[a, b, c, d, e, f]"
	f.rawNote("agent/2026/12/clean-a.md", `---
tags: `+tags+`
title: Alpha
---
# Alpha

See [Beta](clean-b.md#section), [web](https://example.com/x.png),
[mail](mailto:a@b.c), [anchor](#local), [abs](/img/x.png),
[template]({{ .Path }}/missing.md), and `+"`[inline](inline-missing.md)`"+`.

`+"```text"+`
# not an h1
[bad](missing.md)
Note over A: x;
`+"```"+`

`+"```mermaid"+`
sequenceDiagram
  Note over A,B: clean message
  A->B: hello
`+"```"+`

`+"```mermaid"+`
timeline
  title History
  2024 : Event
`+"```"+`
`)
	f.rawNote("agent/2026/12/clean-b.md", `---
tags: `+tags+`
title: Beta
---
# Beta
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 0 || out != "ok\n" || errs != "" {
		t.Fatalf("clean lint: code=%d out=%q err=%q", code, out, errs)
	}

	code, out, errs = runCLI(t, nil, "lint", "--json")
	if code != 0 || errs != "" {
		t.Fatalf("clean lint json: code=%d err=%q", code, errs)
	}
	if got := strings.TrimSpace(out); got != `{"findings":[],"count":0}` {
		t.Fatalf("clean lint json = %q", out)
	}
}

func TestLintNoTagsAndMissingH1(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/bare.md"
	f.rawNote(rel, `---
tags: []
title: Bare
---
## Subheading only

`+"```text"+`
# fenced heading
`+"```"+`
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 2 {
		t.Fatalf("findings = %+v", findings)
	}
	if findings[0].Rel != rel || findings[0].Rule != "missing-h1" ||
		findings[1].Rel != rel || findings[1].Rule != "no-tags" {
		t.Fatalf("findings not sorted/expected: %+v", findings)
	}
}

func TestLintDuplicateTitle(t *testing.T) {
	f := newFixture(t)
	a := "agent/2026/12/a.md"
	b := "agent/2026/12/b.md"
	f.rawNote(a, `---
tags: [demo]
title: "  Alpha  "
---
# Alpha one
`)
	f.rawNote(b, `---
tags: [demo]
title: alpha
---
# Alpha two
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 2 {
		t.Fatalf("findings = %+v", findings)
	}
	for _, finding := range findings {
		if finding.Rule != "duplicate-title" {
			t.Fatalf("unexpected finding %+v", finding)
		}
		other := b
		if finding.Rel == b {
			other = a
		} else if finding.Rel != a {
			t.Fatalf("unexpected rel %+v", finding)
		}
		if !strings.Contains(finding.Message, other) {
			t.Fatalf("message %q missing other rel %q", finding.Message, other)
		}
	}
}

func TestLintSingleUseTag(t *testing.T) {
	f := newFixture(t)
	solo := "agent/2026/12/solo.md"
	f.rawNote(solo, `---
tags: [shared, solo]
title: Solo
---
# Solo
`)
	f.rawNote("agent/2026/12/shared.md", `---
tags: [shared]
title: Shared
---
# Shared
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 1 || findings[0].Rel != solo || findings[0].Rule != "single-use-tag" {
		t.Fatalf("findings = %+v", findings)
	}
	if !strings.Contains(findings[0].Message, "solo") || strings.Contains(findings[0].Message, "shared") {
		t.Fatalf("message = %q", findings[0].Message)
	}
}

func TestLintTooManyTagsBoundary(t *testing.T) {
	f := newFixture(t)
	tags := "[t1, t2, t3, t4, t5, t6, t7]"
	a := "agent/2026/12/a.md"
	b := "agent/2026/12/b.md"
	f.rawNote(a, `---
tags: `+tags+`
title: A
---
# A
`)
	f.rawNote(b, `---
tags: `+tags+`
title: B
---
# B
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 2 || rulesOf(findings)["too-many-tags"] != 2 {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestLintBrokenRelativeLinks(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/link.md"
	f.rawNote("agent/2026/12/other.md", `---
tags: [demo]
title: Other
---
# Other
`)
	f.rawNote(rel, `---
tags: [demo]
title: Link
---
# Link

[missing](missing.md)
![img](images/missing.png "A title")
[frag](gone.md#section)
[exists](other.md#part)
[dot](./missing-no-ext)
[escape](../../../../outside.md)
[web](https://example.com/x.png)
[mail](mailto:a@b.c)
[anchor](#local)
[abs](/abs/x.md)
[plain](just-text)
[tmpl]({{ .Path }}/missing.md)

`+"`[inline](inline-missing.md)`"+`

`+"```md"+`
[fenced](fenced-missing.md)
`+"```"+`
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 5 {
		t.Fatalf("findings = %+v", findings)
	}
	wantTargets := []string{"missing.md", "images/missing.png", "gone.md", "./missing-no-ext", "../../../../outside.md"}
	joined := ""
	for _, finding := range findings {
		if finding.Rel != rel || finding.Rule != "broken-relative-link" {
			t.Fatalf("unexpected finding %+v", finding)
		}
		joined += finding.Message + "\n"
	}
	for _, want := range wantTargets {
		if !strings.Contains(joined, want) {
			t.Errorf("missing broken target %q in:\n%s", want, joined)
		}
	}
	for _, ignored := range []string{"https://", "mailto:", "#local", "/abs/x.md", "just-text", "{{", "inline-missing", "fenced-missing", "other.md"} {
		if strings.Contains(joined, ignored) {
			t.Errorf("ignored target %q reported:\n%s", ignored, joined)
		}
	}
}

func TestLintMermaidHazards(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/hazard.md"
	f.rawNote("agent/2026/12/safe.md", `---
tags: [demo]
title: Safe
---
# Safe
`)
	f.rawNote(rel, `---
tags: [demo]
title: Hazard
---
# Hazards

`+"```mermaid"+`
sequenceDiagram
  Note over A,B: hello; world
  A->B: ok
`+"```"+`

`+"```mermaid"+`
timeline
  title History
  2024 : Event
  2024-01-01 : 02:23 started
  2025 : 21:00 ended
`+"```"+`

`+"```mermaid"+`
sequenceDiagram
  Note over A: clean
`+"```"+`

`+"```text"+`
Note over A: ignored;
`+"```"+`
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 3 {
		t.Fatalf("findings = %+v", findings)
	}
	joined := ""
	for _, finding := range findings {
		if finding.Rel != rel || finding.Rule != "mermaid-hazard" {
			t.Fatalf("unexpected finding %+v", finding)
		}
		joined += finding.Message + "\n"
	}
	for _, want := range []string{"body line 5", "body line 13", "body line 14"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in messages:\n%s", want, joined)
		}
	}
	for _, notWant := range []string{"body line 12", "body line 19", "body line 23"} {
		if strings.Contains(joined, notWant) {
			t.Errorf("reported safe body line %q:\n%s", notWant, joined)
		}
	}
}

func TestLintLinkParserRegressions(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/links.md"
	f.rawNote("assets/ok.png", "not really a png\n")
	f.rawNote("assets/my note.md", "asset\n")
	f.rawNote("assets/file(1).md", "asset\n")
	f.rawNote("agent/2026/12/other.md", `---
tags: [demo]
title: Other
---
# Other
`)
	f.rawNote(rel, `---
tags: [demo]
title: Links
---
# Links

\[not a link](escaped-missing.md)
\![alt](escaped-image-missing.md)
[![img](../../../assets/ok.png)](missing-outer.md)
[doc](../../../assets/my%20note.md)
[doc paren](../../../assets/file(1).md)
[broken paren](../../../assets/gone(1).md)
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 2 {
		t.Fatalf("findings = %+v", findings)
	}
	joined := ""
	for _, finding := range findings {
		if finding.Rel != rel || finding.Rule != "broken-relative-link" {
			t.Fatalf("unexpected finding %+v", finding)
		}
		joined += finding.Message + "\n"
	}
	for _, want := range []string{"missing-outer.md", "../../../assets/gone(1).md"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing broken target %q in:\n%s", want, joined)
		}
	}
	for _, ignored := range []string{"escaped-missing.md", "escaped-image-missing.md", "ok.png", "my%20note.md", "file(1).md"} {
		if strings.Contains(joined, ignored) {
			t.Errorf("ignored target %q reported:\n%s", ignored, joined)
		}
	}
}

func TestLintFrontmatterUnclosed(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/unclosed.md"
	f.rawNote(rel, `---
tags: [demo]
title: Unclosed
# Heading without closing delimiter
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 1 || findings[0].Rel != rel || findings[0].Rule != "unclosed-frontmatter" {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestLintFrontmatterMalformed(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/malformed.md"
	f.rawNote(rel, `---
tags: [demo
title: Malformed
---
# Malformed
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 1 || findings[0].Rel != rel || findings[0].Rule != "malformed-frontmatter" {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestLintFrontmatterDuplicate(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/duplicate.md"
	f.rawNote(rel, `---
tags: [demo]
title: Duplicate
---

---
tags: [other]
title: Duplicate again
---
# Duplicate
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
	findings := parseLintLines(t, out)
	if len(findings) != 1 || findings[0].Rel != rel || findings[0].Rule != "duplicate-frontmatter" {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestLintFrontmatterLegalHorizontalRule(t *testing.T) {
	f := newFixture(t)
	f.rawNote("agent/2026/12/a-rule.md", `---
tags: [demo]
title: Rule A
---
# Rule A

Before rule.

---

After rule.
`)
	f.rawNote("agent/2026/12/b-rule.md", `---
tags: [demo]
title: Rule B
---
# Rule B

---

Body after rule.
`)

	code, out, errs := runCLI(t, nil, "lint")
	if code != 0 || out != "ok\n" || errs != "" {
		t.Fatalf("lint: code=%d out=%q err=%q", code, out, errs)
	}
}

func TestLintJSONShapeAndCount(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/bare.md"
	f.rawNote(rel, `---
tags: []
title: Bare
---
## No H1
`)

	code, out, errs := runCLI(t, nil, "lint", "--json")
	if code != 1 || errs != "" {
		t.Fatalf("lint json: code=%d out=%q err=%q", code, out, errs)
	}
	if !strings.Contains(out, `"findings":[`) {
		t.Fatalf("findings is not an array: %q", out)
	}
	var env lintEnvelopeTest
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if env.Count != 2 || len(env.Findings) != 2 {
		t.Fatalf("envelope = %+v", env)
	}
	for _, finding := range env.Findings {
		if finding.Rel != rel || finding.Rule == "" || finding.Message == "" {
			t.Fatalf("finding = %+v", finding)
		}
	}
}

func TestLintInvalidArgs(t *testing.T) {
	newFixture(t)
	cases := [][]string{
		{"lint", "extra"},
		{"lint", "--json", "extra"},
		{"lint", "--bogus"},
	}
	for _, args := range cases {
		code, out, errs := runCLI(t, nil, args...)
		if code != 2 || out != "" || !strings.Contains(errs, "usage: abyss") {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
}

func TestLintMakesNoGitChanges(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/bare.md"
	f.rawNote(rel, `---
tags: []
title: Bare
---
## No H1
`)
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	beforeStatus := gitOutLocal(t, f.repoDir, "status", "--porcelain")
	beforeNote := f.read(rel)

	code, _, errs := runCLI(t, nil, "lint")
	if code != 1 || errs != "" {
		t.Fatalf("lint: code=%d err=%q", code, errs)
	}
	code, _, errs = runCLI(t, nil, "lint", "--json")
	if code != 1 || errs != "" {
		t.Fatalf("lint json: code=%d err=%q", code, errs)
	}

	if afterHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); afterHead != beforeHead {
		t.Fatalf("HEAD changed: %q -> %q", beforeHead, afterHead)
	}
	if afterStatus := gitOutLocal(t, f.repoDir, "status", "--porcelain"); afterStatus != beforeStatus || afterStatus != "" {
		t.Fatalf("worktree status changed: %q -> %q", beforeStatus, afterStatus)
	}
	if afterNote := f.read(rel); afterNote != beforeNote {
		t.Fatalf("note changed")
	}
}

func TestLintHelp(t *testing.T) {
	newFixture(t)
	code, out, _ := runCLI(t, nil, "help", "lint")
	if code != 0 || !strings.Contains(out, "abyss lint") || !strings.Contains(out, "--json") || !strings.Contains(out, "frontmatter") {
		t.Fatalf("help lint: code=%d out=%q", code, out)
	}
	code, out, _ = runCLI(t, nil, "-h")
	if code != 0 || !strings.Contains(out, "lint") {
		t.Fatalf("global help: code=%d out=%q", code, out)
	}
}
