package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestBriefTextTSV(t *testing.T) {
	f := newFixture(t)
	n := f.createWithTags([]string{"Work", "Go"}, "Brief Title", "> first line\n> second line\n\n# Heading\n## Detail\n", store.Agent, noteTime(2026, 12, 12))

	var out, errb bytes.Buffer
	code := cmdBrief(nil, &out, &errb)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	want := strings.Join([]string{
		n.Rel,
		"Brief Title",
		"go,work",
		"2026-12-12T12:00:00Z",
		"first line second line",
		"# Heading | ## Detail",
	}, "\t") + "\n"
	if out.String() != want {
		t.Fatalf("output %q, want %q", out.String(), want)
	}
}

func TestBriefJSONShapeAndEmpty(t *testing.T) {
	f := newFixture(t)

	var out, errb bytes.Buffer
	code := cmdBrief([]string{"--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("empty json code %d, stderr %q", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("empty json %q, want []", out.String())
	}

	out.Reset()
	errb.Reset()
	code = cmdBrief(nil, &out, &errb)
	if code != 0 || out.Len() != 0 {
		t.Fatalf("empty text code %d out %q stderr %q", code, out.String(), errb.String())
	}

	n := f.create("work", "JSON Note", "> summary text\n", store.Agent, noteTime(2026, 12, 12))
	out.Reset()
	errb.Reset()
	code = cmdBrief([]string{"--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errb.String())
	}
	raw := out.String()
	if !strings.Contains(raw, `"headings":[]`) {
		t.Fatalf("headings should serialize as []: %q", raw)
	}

	var rows []struct {
		Rel      string   `json:"rel"`
		Title    string   `json:"title"`
		Tags     []string `json:"tags"`
		Updated  string   `json:"updated"`
		Summary  string   `json:"summary"`
		Headings []string `json:"headings"`
	}
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("json decode: %v (%q)", err, raw)
	}
	if len(rows) != 1 {
		t.Fatalf("json rows %d, want 1", len(rows))
	}
	r := rows[0]
	if r.Rel != n.Rel || r.Title != "JSON Note" || r.Updated != "2026-12-12T12:00:00Z" || r.Summary != "summary text" {
		t.Fatalf("json row %+v", r)
	}
	if len(r.Tags) != 1 || r.Tags[0] != "work" {
		t.Fatalf("json tags %#v", r.Tags)
	}
	if r.Headings == nil || len(r.Headings) != 0 {
		t.Fatalf("json headings %#v, want non-nil empty", r.Headings)
	}
}

func TestBriefTagFilterAndQuery(t *testing.T) {
	f := newFixture(t)
	work := f.createWithTags([]string{"work"}, "Alpha guide", "> work alpha\n", store.Agent, noteTime(2026, 12, 12))
	personal := f.createWithTags([]string{"personal"}, "Alpha personal", "> personal alpha\n", store.Agent, noteTime(2026, 12, 13))

	var out, errb bytes.Buffer
	code := cmdBrief([]string{"--tag", "WORK", "alpha"}, &out, &errb)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], work.Rel+"\t") {
		t.Fatalf("tag+query output %q, want only %s", out.String(), work.Rel)
	}
	if strings.Contains(out.String(), personal.Rel) {
		t.Fatalf("personal note leaked into filtered output: %q", out.String())
	}

	out.Reset()
	errb.Reset()
	code = cmdBrief([]string{"alpha"}, &out, &errb)
	if code != 0 {
		t.Fatalf("unfiltered query code %d, stderr %q", code, errb.String())
	}
	lines = strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("unfiltered query rows %d, want 2: %q", len(lines), out.String())
	}
}

func TestBriefLimitDefaultZeroAndInvalid(t *testing.T) {
	f := newFixture(t)
	created := make([]store.Note, 0, 21)
	for i := 1; i <= 21; i++ {
		n := f.create("work", fmt.Sprintf("note %02d", i), "> body\n", store.Agent, noteTime(2026, 12, i))
		created = append(created, n)
	}

	var out, errb bytes.Buffer
	code := cmdBrief(nil, &out, &errb)
	if code != 0 {
		t.Fatalf("default limit code %d, stderr %q", code, errb.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 20 {
		t.Fatalf("default limit rows %d, want 20", len(lines))
	}
	if !strings.HasPrefix(lines[0], created[20].Rel+"\t") {
		t.Fatalf("newest row first got %q, want %s", lines[0], created[20].Rel)
	}

	out.Reset()
	errb.Reset()
	code = cmdBrief([]string{"--limit", "0"}, &out, &errb)
	if code != 0 {
		t.Fatalf("limit 0 code %d, stderr %q", code, errb.String())
	}
	lines = strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 21 {
		t.Fatalf("limit 0 rows %d, want 21", len(lines))
	}

	out.Reset()
	errb.Reset()
	code = cmdBrief([]string{"--limit", "2"}, &out, &errb)
	if code != 0 {
		t.Fatalf("limit 2 code %d, stderr %q", code, errb.String())
	}
	lines = strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("limit 2 rows %d, want 2", len(lines))
	}

	for _, args := range [][]string{{"--limit", "-1"}, {"--limit", "abc"}} {
		out.Reset()
		errb.Reset()
		code = cmdBrief(args, &out, &errb)
		if code != 2 {
			t.Fatalf("args %v code %d, want 2 (stderr %q)", args, code, errb.String())
		}
	}
}

func TestBriefInvalidTag(t *testing.T) {
	newFixture(t)
	var out, errb bytes.Buffer
	code := cmdBrief([]string{"--tag", "!!!"}, &out, &errb)
	if code != 2 {
		t.Fatalf("invalid tag code %d, want 2 (out %q stderr %q)", code, out.String(), errb.String())
	}
}
