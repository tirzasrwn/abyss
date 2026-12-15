package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func (f *fixture) createWithTags(tags []string, title, body string, actor store.Actor, now time.Time) store.Note {
	f.t.Helper()
	n, err := f.st.Create(store.CreateOpts{
		Tags: tags, Title: title, Body: []byte(body), Actor: actor, Now: now,
	})
	if err != nil {
		f.t.Fatalf("Create %q: %v", title, err)
	}
	return n
}

func TestTagCommandEditsOnlyTags(t *testing.T) {
	f := newFixture(t)
	note := f.create("demo", "note", "body stays\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "tag", note.Rel, "--add", "extra")
	if code != 0 {
		t.Fatalf("add: %d %s", code, errs)
	}
	if got := strings.TrimSpace(out); got != "demo,extra" {
		t.Fatalf("tags after add = %q", got)
	}

	code, out, _ = runCLI(t, nil, "tag", note.Rel, "--rm", "demo")
	if code != 0 || strings.TrimSpace(out) != "extra" {
		t.Fatalf("rm: %d %q", code, out)
	}

	code, out, _ = runCLI(t, nil, "tag", note.Rel, "--set", "a, b", "--json")
	if code != 0 {
		t.Fatalf("set: %d", code)
	}
	var res struct {
		Rel  string   `json:"rel"`
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(res.Tags) != 2 || res.Tags[0] != "a" || res.Tags[1] != "b" {
		t.Fatalf("json tags = %v", res.Tags)
	}

	body := f.read(note.Rel)
	if !strings.Contains(body, "body stays") {
		t.Fatalf("body changed: %q", body)
	}

	code, _, errs = runCLI(t, nil, "tag", note.Rel, "--rm", "a,b")
	if code != 1 || !strings.Contains(errs, "tag") {
		t.Fatalf("empty tags: %d %q", code, errs)
	}
}

func TestTagMergeDryRunAndApplyAcrossHumanAndAgent(t *testing.T) {
	f := newFixture(t)
	agent := f.create("Old Tag", "agent note", "agent body\n", store.Agent, noteTime(2026, 12, 12))
	human := f.create("old-tag", "human note", "human body\n", store.Human, noteTime(2026, 12, 13))
	f.create("other", "other note", "other body\n", store.Agent, noteTime(2026, 12, 14))
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	beforeAgent := f.read(agent.Rel)
	beforeHuman := f.read(human.Rel)
	wantNotes := agent.Rel + "\n" + human.Rel

	code, out, errs := runCLI(t, nil, "tag", "merge", "Old Tag", "New Tag", "--dry-run", "--allow-human-write")
	if code != 0 {
		t.Fatalf("dry-run: code %d stderr %q", code, errs)
	}
	if want := wantNotes + "\nwould change 2 note(s)\n"; out != want {
		t.Fatalf("dry-run out = %q, want %q", out, want)
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("dry-run moved HEAD: %s -> %s", beforeHead, got)
	}
	if f.read(agent.Rel) != beforeAgent || f.read(human.Rel) != beforeHuman {
		t.Fatal("dry-run changed note files")
	}

	code, out, errs = runCLI(t, nil, "tag", "merge", "Old Tag", "New Tag", "--allow-human-write")
	if code != 0 {
		t.Fatalf("apply: code %d stderr %q", code, errs)
	}
	if want := wantNotes + "\nmerged old-tag -> new-tag: 2 note(s)\n"; out != want {
		t.Fatalf("apply out = %q, want %q", out, want)
	}
	if got := gitOutLocal(t, f.repoDir, "log", "-1", "--format=%s"); got != "tag: merge old-tag into new-tag\n" {
		t.Fatalf("commit subject = %q", got)
	}
	for _, old := range []store.Note{agent, human} {
		parsed, err := store.Parse(old.Rel, []byte(f.read(old.Rel)))
		if err != nil {
			t.Fatalf("Parse %s: %v", old.Rel, err)
		}
		if strings.Join(parsed.Tags, ",") != "new-tag" {
			t.Fatalf("%s tags = %v", old.Rel, parsed.Tags)
		}
		if string(parsed.Body) != string(old.Body) {
			t.Fatalf("%s body = %q, want %q", old.Rel, parsed.Body, old.Body)
		}
	}
}

func TestTagMergePermissionRefusalLeavesFilesUntouched(t *testing.T) {
	f := newFixture(t)
	agent := f.create("old", "agent note", "agent body\n", store.Agent, noteTime(2026, 12, 12))
	human := f.create("old", "human note", "human body\n", store.Human, noteTime(2026, 12, 13))
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	beforeAgent := f.read(agent.Rel)
	beforeHuman := f.read(human.Rel)

	for _, args := range [][]string{
		{"tag", "merge", "old", "new"},
		{"tag", "merge", "old", "new", "--dry-run"},
		{"tag", "merge", "old", "new", "--author", "human"},
	} {
		code, out, errs := runCLI(t, nil, args...)
		if code != 1 || out != "" || !strings.Contains(errs, "--allow-human-write") {
			t.Fatalf("%v: code %d out %q stderr %q", args, code, out, errs)
		}
		if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
			t.Fatalf("%v moved HEAD: %s -> %s", args, beforeHead, got)
		}
		if f.read(agent.Rel) != beforeAgent || f.read(human.Rel) != beforeHuman {
			t.Fatalf("%v changed note files", args)
		}
	}
}

func TestTagMergeDedupesCanonicalizesAndJSON(t *testing.T) {
	f := newFixture(t)
	both := f.createWithTags([]string{"old", "new", "zeta"}, "both", "both body\n", store.Agent, noteTime(2026, 12, 12))
	human := f.create("old", "human note", "human body\n", store.Human, noteTime(2026, 12, 13))
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	wantNotes := both.Rel + "," + human.Rel

	code, out, errs := runCLI(t, nil, "tag", "merge", "OLD", "New", "--dry-run", "--json", "--allow-human-write")
	if code != 0 {
		t.Fatalf("dry-run json: code %d stderr %q", code, errs)
	}
	var dry struct {
		From    string   `json:"from"`
		To      string   `json:"to"`
		DryRun  bool     `json:"dry_run"`
		Notes   []string `json:"notes"`
		Changed int      `json:"changed"`
	}
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if dry.From != "old" || dry.To != "new" || !dry.DryRun || strings.Join(dry.Notes, ",") != wantNotes || dry.Changed != 2 {
		t.Fatalf("dry-run json = %+v", dry)
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("dry-run moved HEAD: %s -> %s", beforeHead, got)
	}

	code, out, errs = runCLI(t, nil, "tag", "merge", "OLD", "New", "--json", "--allow-human-write")
	if code != 0 {
		t.Fatalf("apply json: code %d stderr %q", code, errs)
	}
	var applied struct {
		From    string   `json:"from"`
		To      string   `json:"to"`
		DryRun  bool     `json:"dry_run"`
		Notes   []string `json:"notes"`
		Changed int      `json:"changed"`
	}
	if err := json.Unmarshal([]byte(out), &applied); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if applied.From != "old" || applied.To != "new" || applied.DryRun || strings.Join(applied.Notes, ",") != wantNotes || applied.Changed != 2 {
		t.Fatalf("applied json = %+v", applied)
	}
	gotBoth, err := store.Parse(both.Rel, []byte(f.read(both.Rel)))
	if err != nil {
		t.Fatalf("Parse both: %v", err)
	}
	if strings.Join(gotBoth.Tags, ",") != "new,zeta" {
		t.Fatalf("both tags = %v", gotBoth.Tags)
	}
	if gotHuman, err := store.Parse(human.Rel, []byte(f.read(human.Rel))); err != nil || strings.Join(gotHuman.Tags, ",") != "new" {
		t.Fatalf("human tags = %v err %v", gotHuman.Tags, err)
	}
}

func TestTagMergeRejectsSameInvalidAndNoMatches(t *testing.T) {
	f := newFixture(t)
	note := f.create("old", "note", "body\n", store.Agent, noteTime(2026, 12, 12))
	beforeHead := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD")
	before := f.read(note.Rel)

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"same canonical", []string{"tag", "merge", "Web UI", "web-ui"}, "same"},
		{"invalid old", []string{"tag", "merge", "!!!", "new"}, "invalid"},
		{"invalid new", []string{"tag", "merge", "old", "!!!"}, "invalid"},
	} {
		code, out, errs := runCLI(t, nil, tc.args...)
		if code == 0 || out != "" || !strings.Contains(errs, tc.want) {
			t.Fatalf("%s: code %d out %q stderr %q", tc.name, code, out, errs)
		}
		if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
			t.Fatalf("%s moved HEAD: %s -> %s", tc.name, beforeHead, got)
		}
		if f.read(note.Rel) != before {
			t.Fatalf("%s changed note", tc.name)
		}
	}

	code, out, errs := runCLI(t, nil, "tag", "merge", "missing", "new")
	if code != 0 || out != "merged missing -> new: 0 note(s)\n" {
		t.Fatalf("no matches: code %d out %q stderr %q", code, out, errs)
	}
	if got := gitOutLocal(t, f.repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("no matches moved HEAD: %s -> %s", beforeHead, got)
	}
	code, out, errs = runCLI(t, nil, "tag", "merge", "missing", "new", "--json")
	if code != 0 {
		t.Fatalf("no matches json: code %d stderr %q", code, errs)
	}
	if out != "{\"from\":\"missing\",\"to\":\"new\",\"dry_run\":false,\"notes\":[],\"changed\":0}\n" {
		t.Fatalf("no matches json = %q", out)
	}
}
