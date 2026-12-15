package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestTasksCLITextDefaultOpenDone(t *testing.T) {
	f := newFixture(t)
	n := f.create("work", "Checklist", "- [ ] open one\n* [x] done one\n  + [X] Done Two\n", store.Agent, noteTime(2026, 12, 10))

	var out, errb bytes.Buffer
	code := cmdTasks(nil, &out, &errb)
	if code != 0 {
		t.Fatalf("default code %d, stderr %q", code, errb.String())
	}
	wantAll := strings.Join([]string{
		"open\t" + n.Rel + "\t1\topen one",
		"done\t" + n.Rel + "\t2\tdone one",
		"done\t" + n.Rel + "\t3\tDone Two",
	}, "\n") + "\n"
	if out.String() != wantAll {
		t.Fatalf("default output %q, want %q", out.String(), wantAll)
	}

	out.Reset()
	errb.Reset()
	code = cmdTasks([]string{"--open"}, &out, &errb)
	if code != 0 {
		t.Fatalf("--open code %d, stderr %q", code, errb.String())
	}
	wantOpen := "open\t" + n.Rel + "\t1\topen one\n"
	if out.String() != wantOpen {
		t.Fatalf("--open output %q, want %q", out.String(), wantOpen)
	}

	out.Reset()
	errb.Reset()
	code = cmdTasks([]string{"--done"}, &out, &errb)
	if code != 0 {
		t.Fatalf("--done code %d, stderr %q", code, errb.String())
	}
	wantDone := "done\t" + n.Rel + "\t2\tdone one\ndone\t" + n.Rel + "\t3\tDone Two\n"
	if out.String() != wantDone {
		t.Fatalf("--done output %q, want %q", out.String(), wantDone)
	}
}

func TestTasksCLIEmptyOutputAndJSONEmpty(t *testing.T) {
	newFixture(t)

	var out, errb bytes.Buffer
	code := cmdTasks(nil, &out, &errb)
	if code != 0 || out.Len() != 0 {
		t.Fatalf("empty text code %d out %q stderr %q", code, out.String(), errb.String())
	}

	out.Reset()
	errb.Reset()
	code = cmdTasks([]string{"--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("empty json code %d, stderr %q", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("empty json %q, want []", out.String())
	}
}

func TestTasksCLIJSONShapeOrderAndOneLine(t *testing.T) {
	f := newFixture(t)
	b := f.create("work", "Beta", "- [x] beta task\n", store.Agent, noteTime(2026, 12, 10))
	a := f.create("work", "Alpha", "- [ ] alpha\tone\n", store.Agent, noteTime(2026, 12, 10))

	var out, errb bytes.Buffer
	code := cmdTasks([]string{"--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errb.String())
	}
	raw := out.String()
	var rows []struct {
		State string `json:"state"`
		Rel   string `json:"rel"`
		Line  int    `json:"line"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("json decode: %v (%q)", err, raw)
	}
	if len(rows) != 2 {
		t.Fatalf("json rows %d, want 2: %q", len(rows), raw)
	}
	if rows[0].State != "open" || rows[0].Rel != a.Rel || rows[0].Line != 1 || rows[0].Text != "alpha\tone" {
		t.Fatalf("rows[0] = %+v", rows[0])
	}
	if rows[1].State != "done" || rows[1].Rel != b.Rel || rows[1].Line != 1 || rows[1].Text != "beta task" {
		t.Fatalf("rows[1] = %+v", rows[1])
	}

	out.Reset()
	errb.Reset()
	code = cmdTasks(nil, &out, &errb)
	if code != 0 {
		t.Fatalf("text code %d, stderr %q", code, errb.String())
	}
	want := "open\t" + a.Rel + "\t1\talpha one\ndone\t" + b.Rel + "\t1\tbeta task\n"
	if out.String() != want {
		t.Fatalf("text output %q, want %q", out.String(), want)
	}

	out.Reset()
	errb.Reset()
	code = cmdTasks([]string{"--json", "--open"}, &out, &errb)
	if code != 0 {
		t.Fatalf("json --open code %d, stderr %q", code, errb.String())
	}
	if strings.Contains(out.String(), `"beta task"`) || !strings.Contains(out.String(), `"alpha\tone"`) {
		t.Fatalf("json --open output %q", out.String())
	}
}

func TestTasksCLITagFilter(t *testing.T) {
	f := newFixture(t)
	work := f.create("Work", "Work tasks", "- [ ] work task\n", store.Agent, noteTime(2026, 12, 10))
	f.create("Personal", "Personal tasks", "- [ ] personal task\n", store.Agent, noteTime(2026, 12, 10))

	var out, errb bytes.Buffer
	code := cmdTasks([]string{"--tag", "WORK"}, &out, &errb)
	if code != 0 {
		t.Fatalf("tag filter code %d, stderr %q", code, errb.String())
	}
	want := "open\t" + work.Rel + "\t1\twork task\n"
	if out.String() != want {
		t.Fatalf("tag output %q, want %q", out.String(), want)
	}
	if strings.Contains(out.String(), "personal") {
		t.Fatalf("personal note leaked: %q", out.String())
	}
}

func TestTasksCLIUsageErrors(t *testing.T) {
	newFixture(t)
	cases := [][]string{
		{"--open", "--done"},
		{"--tag", "!!!"},
		{"--tag="},
		{"--tag", ""},
		{"extra"},
		{"--unknown"},
	}
	for _, args := range cases {
		var out, errb bytes.Buffer
		code := cmdTasks(args, &out, &errb)
		if code != 2 {
			t.Fatalf("args %v code %d, want 2 (out %q stderr %q)", args, code, out.String(), errb.String())
		}
		if out.Len() != 0 {
			t.Fatalf("args %v wrote stdout %q", args, out.String())
		}
	}
}
