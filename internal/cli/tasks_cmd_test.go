package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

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

func taskBody(t *testing.T, f *fixture, rel string) string {
	t.Helper()
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse %s: %v", rel, err)
	}
	return string(n.Body)
}

func TestTaskCLITogglesLinePreservingFormat(t *testing.T) {
	f := newFixture(t)
	body := "# List\n- [ ] first  two  spaces\n  * [ ] second\n\t+ [ ] third\n- [X] upper\n- [x] lower\nplain text\n```\n- [ ] fenced\n```\n"
	n := f.create("demo", "list", body, store.Agent, noteTime(2026, 12, 10))
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")

	for _, tc := range []struct {
		line, state string
	}{
		{"2", "--done"},
		{"3", "--done"},
		{"4", "--done"},
		{"5", "--open"},
		{"6", "--open"},
	} {
		code, out, errs := runCLI(t, nil, "task", n.Rel, "--line", tc.line, tc.state)
		if code != 0 || out != "" {
			t.Fatalf("line %s %s: code=%d out=%q stderr=%q", tc.line, tc.state, code, out, errs)
		}
	}

	want := "# List\n- [x] first  two  spaces\n  * [x] second\n\t+ [x] third\n- [ ] upper\n- [ ] lower\nplain text\n```\n- [ ] fenced\n```\n"
	if got := taskBody(t, f, n.Rel); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got == beforeHead {
		t.Fatal("toggle did not commit")
	}
	if got := gitOutLocal(t, f.repoDir, "log", "-1", "--format=%s"); got != "note: update "+n.Rel+"\n" {
		t.Fatalf("commit subject = %q", got)
	}
}

func TestTaskCLINoOpWhenAlreadyInState(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "list", "- [x] done\n- [ ] open\n", store.Agent, noteTime(2026, 12, 10))
	before := f.read(n.Rel)
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")

	for _, args := range [][]string{
		{"task", n.Rel, "--line", "1", "--done"},
		{"task", n.Rel, "--line", "2", "--open"},
	} {
		code, out, errs := runCLI(t, nil, args...)
		if code != 0 || out != "" || errs != "" {
			t.Fatalf("args %v: code=%d out=%q stderr=%q", args, code, out, errs)
		}
	}
	if f.read(n.Rel) != before {
		t.Fatal("no-op changed note")
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("no-op moved HEAD: %s -> %s", beforeHead, got)
	}
}

func TestTaskCLIRejectsBadFlagsLineAndNonCheckbox(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "list", "text\n- [ ] open\n```\n- [ ] fenced\n```\n", store.Agent, noteTime(2026, 12, 10))
	before := f.read(n.Rel)
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")

	usageCases := [][]string{
		{"task"},
		{"task", n.Rel, "other", "--line", "2", "--done"},
		{"task", n.Rel, "--line", "2"},
		{"task", n.Rel, "--line", "2", "--done", "--open"},
		{"task", n.Rel, "--done"},
		{"task", n.Rel, "--line", "0", "--done"},
		{"task", n.Rel, "--line", "-1", "--done"},
		{"task", n.Rel, "--line", "abc", "--done"},
		{"task", n.Rel, "--line", "2", "--done", "--if-updated", "nope"},
		{"task", n.Rel, "--line", "2", "--done", "--author", "robot"},
		{"task", n.Rel, "--line", "2", "--done", "--unknown"},
	}
	for _, args := range usageCases {
		code, out, errs := runCLI(t, nil, args...)
		if code != 2 || out != "" || errs == "" {
			t.Fatalf("args %v: code=%d out=%q stderr=%q, want usage error 2", args, code, out, errs)
		}
	}

	for _, line := range []string{"1", "99", "4"} {
		code, out, errs := runCLI(t, nil, "task", n.Rel, "--line", line, "--done")
		if code != 1 || out != "" || !strings.Contains(errs, "line") {
			t.Fatalf("line %s: code=%d out=%q stderr=%q, want line error", line, code, out, errs)
		}
	}

	if f.read(n.Rel) != before {
		t.Fatal("rejected task changed note")
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("rejected task moved HEAD: %s -> %s", beforeHead, got)
	}
}

func TestTaskCLIStaleGuardAndForce(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "list", "- [ ] open\n", store.Agent, noteTime(2020, 1, 2))
	before := f.read(n.Rel)
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	old := n.Updated.Add(-time.Hour).Format(time.RFC3339)

	code, out, errs := runCLI(t, nil, "task", n.Rel, "--line", "1", "--done", "--if-updated", old)
	if code != 1 || out != "" || !strings.Contains(errs, "changed") {
		t.Fatalf("stale: code=%d out=%q stderr=%q", code, out, errs)
	}
	if f.read(n.Rel) != before {
		t.Fatal("stale task changed note")
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("stale task moved HEAD: %s -> %s", beforeHead, got)
	}

	code, out, errs = runCLI(t, nil, "task", n.Rel, "--line", "1", "--done", "--if-updated", old, "--force")
	if code != 0 || out != "" {
		t.Fatalf("force: code=%d out=%q stderr=%q", code, out, errs)
	}
	if got := taskBody(t, f, n.Rel); got != "- [x] open\n" {
		t.Fatalf("body after force = %q", got)
	}
}

func TestTaskCLIHumanProtection(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "- [ ] human task\n", store.Human, noteTime(2026, 12, 10))
	before := f.read(n.Rel)
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")

	for _, args := range [][]string{
		{"task", n.Rel, "--line", "1", "--done"},
		{"task", n.Rel, "--line", "1", "--done", "--author", "human"},
	} {
		code, out, errs := runCLI(t, nil, args...)
		if code != 1 || out != "" || !strings.Contains(errs, "--allow-human-write") {
			t.Fatalf("args %v: code=%d out=%q stderr=%q", args, code, out, errs)
		}
		if f.read(n.Rel) != before {
			t.Fatalf("args %v changed note", args)
		}
		if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
			t.Fatalf("args %v moved HEAD: %s -> %s", args, beforeHead, got)
		}
	}

	code, out, errs := runCLI(t, nil, "task", n.Rel, "--line", "1", "--done", "--allow-human-write")
	if code != 0 || out != "" {
		t.Fatalf("allowed: code=%d out=%q stderr=%q", code, out, errs)
	}
	if got := taskBody(t, f, n.Rel); got != "- [x] human task\n" {
		t.Fatalf("body after allowed = %q", got)
	}
	code, out, errs = runCLI(t, nil, "task", n.Rel, "--line", "1", "--open", "--author", "human", "--allow-human-write")
	if code != 0 || out != "" {
		t.Fatalf("human author allowed: code=%d out=%q stderr=%q", code, out, errs)
	}
	if got := taskBody(t, f, n.Rel); got != "- [ ] human task\n" {
		t.Fatalf("body after human author = %q", got)
	}
}

func TestTaskCLIHelp(t *testing.T) {
	code, out, _ := runCLI(t, nil, "help", "task")
	if code != 0 {
		t.Fatalf("help task code %d", code)
	}
	for _, want := range []string{"abyss task", "--line", "--done", "--open", "--if-updated", "--force", "--allow-human-write"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task help missing %q: %q", want, out)
		}
	}
	code, out, _ = runCLI(t, nil, "-h")
	if code != 0 || !strings.Contains(out, "\n  task ") {
		t.Fatalf("global help missing task entry: code=%d out=%q", code, out)
	}
	code, _, errs := runCLI(t, nil, "task")
	if code != 2 || !strings.Contains(errs, "|task|") {
		t.Fatalf("usage line missing task: code=%d stderr=%q", code, errs)
	}
}
