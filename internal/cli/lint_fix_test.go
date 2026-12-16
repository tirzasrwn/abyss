package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintFixMissingH1AndDuplicateFrontmatterInOneCommit(t *testing.T) {
	f := newFixture(t)
	noH1 := "agent/2026/12/no-h1.md"
	dup := "agent/2026/12/dup.md"
	f.rawNote(noH1, `---
tags: [demo]
title: Alpha
---
## Sub

body
`)
	f.rawNote(dup, `---
tags: [demo]
title: Beta
---

---
tags: [old]
title: Old
---
# Beta

body
extra body
`)
	before := strings.TrimSpace(gitOutLocal(t, f.repoDir, "rev-list", "--count", "HEAD"))

	code, out, errs := runCLI(t, nil, "lint", "--fix")
	if code != 0 || out != "ok\n" {
		t.Fatalf("lint --fix: code=%d out=%q errs=%q", code, out, errs)
	}
	if !strings.Contains(errs, "fixed 2") {
		t.Fatalf("stderr = %q, want fixed 2 summary", errs)
	}
	after := strings.TrimSpace(gitOutLocal(t, f.repoDir, "rev-list", "--count", "HEAD"))
	if after != "3" || before != "2" {
		t.Fatalf("commits before=%s after=%s, want one fix commit", before, after)
	}
	if subject := strings.TrimSpace(gitOutLocal(t, f.repoDir, "log", "-1", "--format=%s")); subject != "lint: fix 2 note(s)" {
		t.Fatalf("commit subject = %q", subject)
	}
	h1 := f.read(noH1)
	if !strings.Contains(h1, "---\n# Alpha\n\n## Sub") && !strings.Contains(h1, "# Alpha\n\n## Sub") {
		t.Fatalf("missing-h1 not prepended: %q", h1)
	}
	fixedDup := f.read(dup)
	if strings.Contains(fixedDup, "title: Old") || !strings.Contains(fixedDup, "extra body") || !strings.Contains(fixedDup, "title: Beta") {
		t.Fatalf("duplicate frontmatter not cleanly removed: %q", fixedDup)
	}
	code, out, _ = runCLI(t, nil, "lint")
	if code != 0 || out != "ok\n" {
		t.Fatalf("lint after fix: code=%d out=%q", code, out)
	}
}

func TestLintFixJSONReportsRemainingManualFindings(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/manual.md"
	f.rawNote(rel, `---
tags: [solo]
title: Manual
---
## no h1 here
`)
	code, out, errs := runCLI(t, nil, "lint", "--fix", "--json")
	if code != 1 {
		t.Fatalf("code=%d out=%q stderr=%q, want 1 with single-use-tag remaining", code, out, errs)
	}
	var env lintEnvelopeTest
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if env.Count != 1 || len(env.Findings) != 1 || env.Findings[0].Rule != "single-use-tag" {
		t.Fatalf("remaining json = %+v", env)
	}
	if body := f.read(rel); !strings.Contains(body, "# Manual\n\n## no h1 here") {
		t.Fatalf("missing-h1 not fixed: %q", body)
	}
}

func TestLintFixRequiresAllowHumanWrite(t *testing.T) {
	f := newFixture(t)
	rel := "human/2026/12/h.md"
	f.rawNote(rel, `---
tags: [demo]
title: Human Note
---
## sub
`)
	f.rawNote("human/2026/12/other.md", `---
tags: [demo]
title: Other
---
# Other
`)
	before := f.read(rel)
	code, _, errs := runCLI(t, nil, "lint", "--fix")
	if code == 0 || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("code=%d stderr=%q, want refusal mentioning --allow-human-write", code, errs)
	}
	if f.read(rel) != before {
		t.Fatal("refused lint --fix still changed human note")
	}
	code, _, errs = runCLI(t, nil, "lint", "--fix", "--allow-human-write")
	if code != 0 {
		t.Fatalf("allowed fix: code=%d stderr=%q", code, errs)
	}
	if got := f.read(rel); !strings.Contains(got, "# Human Note\n\n## sub") {
		t.Fatalf("human note not fixed: %q", got)
	}
}

func TestLintFixSkipsMissingFrontmatterTitle(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/untitled.md"
	f.rawNote(rel, `---
tags: [demo, two]
---
## sub
`)
	before := f.read(rel)
	code, out, _ := runCLI(t, nil, "lint", "--fix")
	if code != 1 || !strings.Contains(out, "\tmissing-h1\t") {
		t.Fatalf("code=%d out=%q, want missing-h1 remaining", code, out)
	}
	if f.read(rel) != before {
		t.Fatal("note without frontmatter title changed")
	}
}

func TestReadRejectsDuplicateFrontmatter(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2026/12/dup-read.md"
	f.rawNote(rel, `---
tags: [demo]
title: Dup
---

---
tags: [old]
title: Old
---
# Dup
tail
`)
	for _, args := range [][]string{
		{"read", rel},
		{"read", rel, "--body"},
	} {
		code, _, errs := runCLI(t, nil, args...)
		if code == 0 || !strings.Contains(errs, "duplicate frontmatter") {
			t.Fatalf("args %v: code=%d stderr=%q, want duplicate frontmatter refusal", args, code, errs)
		}
	}
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	raw, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(raw), "title: Old") {
		t.Fatalf("read refusal changed file: %v", err)
	}
}
