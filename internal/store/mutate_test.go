package store

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"abyss/internal/gitx"
)

var testNow = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	id := gitx.Ident{Name: "T", Email: "t@example.com"}
	if err := gitx.Init(dir, "", id, nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	gr, err := gitx.Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	gr.Ident = id
	st, err := Open(dir, gr)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return st, dir
}

func create(t *testing.T, st *Store, a Actor, project, title string) Note {
	t.Helper()
	n, err := st.Create(CreateOpts{Tags: []string{project}, Title: title, Body: []byte("body\n"), Actor: a, Now: testNow})
	if err != nil {
		t.Fatalf("create %s/%s: %v", a, project, err)
	}
	return n
}

func TestCreateWritesFrontmatterAndCommits(t *testing.T) {
	st, dir := newTestStore(t)
	n := create(t, st, Agent, "Web UI", "Sync conflict flow")
	if n.Rel != "agent/2026/12/2026-12-12-sync-conflict-flow.md" {
		t.Fatalf("rel = %q", n.Rel)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "web-ui" {
		t.Fatalf("tags = %v", n.Tags)
	}
	data, err := os.ReadFile(filepath.Join(dir, n.Rel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "- web-ui") || !strings.Contains(string(data), "body\n") {
		t.Fatalf("file = %q", data)
	}
	if subj := git(t, dir, "log", "-1", "--format=%s"); subj != "note: add "+n.Rel {
		t.Fatalf("subject = %q", subj)
	}
}

func TestCreateRequiresTags(t *testing.T) {
	st, _ := newTestStore(t)
	_, err := st.Create(CreateOpts{Tags: []string{"   "}, Title: "x", Actor: Agent, Now: testNow})
	if !errors.Is(err, ErrTagsRequired) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateRejectsUnknownActor(t *testing.T) {
	st, _ := newTestStore(t)
	_, err := st.Create(CreateOpts{Tags: []string{"p"}, Actor: "robot", Now: testNow})
	if !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateSlugCollision(t *testing.T) {
	st, _ := newTestStore(t)
	first := create(t, st, Agent, "p", "same")
	second := create(t, st, Agent, "p", "same")
	if first.Rel == second.Rel || !strings.HasSuffix(second.Rel, "-same-2.md") {
		t.Fatalf("paths %q / %q", first.Rel, second.Rel)
	}
}

func TestCreatePathStaysInRepo(t *testing.T) {
	st, dir := newTestStore(t)
	n := create(t, st, Agent, "p", "../../etc/passwd")
	if !strings.HasPrefix(n.Rel, "agent/") || strings.Contains(n.Rel, "..") {
		t.Fatalf("rel escaped: %q", n.Rel)
	}
	if _, err := os.Stat(filepath.Join(dir, n.Rel)); err != nil {
		t.Fatalf("file not in repo: %v", err)
	}
}

func TestUpdateStaleRefused(t *testing.T) {
	st, dir := newTestStore(t)
	n := create(t, st, Agent, "p", "n")
	time.Sleep(2 * time.Millisecond)
	first, err := st.Update(WriteOpts{Actor: Agent, IfUpdated: n.Updated}, n.Rel, []byte("one\n"))
	if err != nil {
		t.Fatalf("first update: %v", err)
	}
	_, err = st.Update(WriteOpts{Actor: Agent, IfUpdated: n.Updated}, n.Rel, []byte("two\n"))
	if !errors.Is(err, ErrStale) {
		t.Fatalf("err = %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, n.Rel))
	if !strings.Contains(string(data), "one\n") {
		t.Fatalf("body was overwritten: %q", data)
	}
	if _, err := st.Update(WriteOpts{Actor: Agent, IfUpdated: n.Updated, Force: true}, n.Rel, []byte("two\n")); err != nil {
		t.Fatalf("force: %v", err)
	}
	got, err := st.ReadActor(Agent, n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != "two\n" || got.Updated.Before(first.Updated.Truncate(time.Second)) {
		t.Fatalf("body %q updated %v", got.Body, got.Updated)
	}
}

func TestPermissionMatrix(t *testing.T) {
	for _, tc := range []struct {
		actor      Actor
		folder     Actor
		allowHuman bool
		wantErr    bool
	}{
		{Agent, Agent, false, false},
		{Agent, Human, false, true},
		{Agent, Human, true, false},
		{Human, Agent, false, false},
		{Human, Human, false, false},
	} {
		t.Run(string(tc.actor)+"-"+string(tc.folder), func(t *testing.T) {
			st, dir := newTestStore(t)
			n := create(t, st, tc.folder, "p", "n")
			_, err := st.Update(WriteOpts{Actor: tc.actor, AllowHuman: tc.allowHuman}, n.Rel, []byte("new\n"))
			if (err != nil) != tc.wantErr {
				t.Fatalf("update err = %v wantErr %v", err, tc.wantErr)
			}
			data, _ := os.ReadFile(filepath.Join(dir, n.Rel))
			if tc.wantErr && !strings.Contains(string(data), "body\n") {
				t.Fatalf("refused write still changed file: %q", data)
			}
			err = st.Delete(WriteOpts{Actor: tc.actor, AllowHuman: tc.allowHuman}, n.Rel)
			if (err != nil) != tc.wantErr {
				t.Fatalf("delete err = %v wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestDeleteUntrackedRefused(t *testing.T) {
	st, dir := newTestStore(t)
	rel := "agent/2026/12/2026-12-12-loose.md"
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nproject: p\n---\nloose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := st.Delete(WriteOpts{Actor: Agent}, rel)
	if !errors.Is(err, ErrUntracked) {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("untracked note was removed: %v", statErr)
	}
}

func TestDeleteTrackedCommits(t *testing.T) {
	st, dir := newTestStore(t)
	n := create(t, st, Agent, "p", "gone")
	if err := st.Delete(WriteOpts{Actor: Agent}, n.Rel); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, n.Rel)); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	if subj := git(t, dir, "log", "-1", "--format=%s"); subj != "note: delete "+n.Rel {
		t.Fatalf("subject = %q", subj)
	}
}

func TestReadActorReadsHumanAsAgent(t *testing.T) {
	st, _ := newTestStore(t)
	n := create(t, st, Human, "p", "human note")
	got, err := st.ReadActor(Agent, n.Rel)
	if err != nil {
		t.Fatalf("agent read human: %v", err)
	}
	if string(got.Body) != "body\n" || got.Author != Human {
		t.Fatalf("note = %+v", got)
	}
}

func TestMergeTagReplacesAcrossHumanAndAgentInOneCommit(t *testing.T) {
	st, dir := newTestStore(t)
	agent := create(t, st, Agent, "Old Tag", "agent note")
	human := create(t, st, Human, "old-tag", "human note")
	other := create(t, st, Agent, "other", "other note")

	beforeCount := commitCount(t, dir)
	wantRels := []string{agent.Rel, human.Rel}
	sort.Strings(wantRels)

	rels, err := st.MergeTag("Old Tag", "New Tag", WriteOpts{Actor: Agent, AllowHuman: true})
	if err != nil {
		t.Fatalf("MergeTag: %v", err)
	}
	if !reflect.DeepEqual(rels, wantRels) {
		t.Fatalf("rels = %v, want %v", rels, wantRels)
	}
	if got := commitCount(t, dir); got != beforeCount+1 {
		t.Fatalf("commit count = %d, want %d", got, beforeCount+1)
	}
	if subj := git(t, dir, "log", "-1", "--format=%s"); subj != "tag: merge old-tag into new-tag" {
		t.Fatalf("subject = %q", subj)
	}
	changed := strings.Split(git(t, dir, "show", "--pretty=format:", "--name-only", "HEAD"), "\n")
	sort.Strings(changed)
	if !reflect.DeepEqual(changed, wantRels) {
		t.Fatalf("commit files = %v, want %v", changed, wantRels)
	}

	for _, old := range []Note{agent, human} {
		got, err := st.ReadActor(Agent, old.Rel)
		if err != nil {
			t.Fatalf("ReadActor %s: %v", old.Rel, err)
		}
		if !reflect.DeepEqual(got.Tags, []string{"new-tag"}) {
			t.Fatalf("%s tags = %v", old.Rel, got.Tags)
		}
		if string(got.Body) != "body\n" {
			t.Fatalf("%s body = %q", old.Rel, got.Body)
		}
		if !got.Updated.After(old.Updated) {
			t.Fatalf("%s updated = %v, want after %v", old.Rel, got.Updated, old.Updated)
		}
	}
	gotOther, err := st.ReadActor(Agent, other.Rel)
	if err != nil {
		t.Fatalf("ReadActor other: %v", err)
	}
	if !reflect.DeepEqual(gotOther.Tags, []string{"other"}) {
		t.Fatalf("unaffected tags = %v", gotOther.Tags)
	}
}

func TestMergeTagDedupesAndSorts(t *testing.T) {
	st, _ := newTestStore(t)
	both, err := st.Create(CreateOpts{
		Tags: []string{"old", "new", "zeta"}, Title: "both", Body: []byte("body\n"), Actor: Agent, Now: testNow,
	})
	if err != nil {
		t.Fatalf("Create both: %v", err)
	}
	already, err := st.Create(CreateOpts{
		Tags: []string{"new", "old"}, Title: "already", Body: []byte("body\n"), Actor: Agent, Now: testNow,
	})
	if err != nil {
		t.Fatalf("Create already: %v", err)
	}

	if _, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent}); err != nil {
		t.Fatalf("MergeTag: %v", err)
	}
	want := map[string][]string{
		both.Rel:    {"new", "zeta"},
		already.Rel: {"new"},
	}
	for rel, wantTags := range want {
		got, err := st.ReadActor(Agent, rel)
		if err != nil {
			t.Fatalf("ReadActor %s: %v", rel, err)
		}
		if !reflect.DeepEqual(got.Tags, wantTags) {
			t.Fatalf("%s tags = %v, want %v", rel, got.Tags, wantTags)
		}
	}
}

func TestMergeTagDryRunMakesNoChanges(t *testing.T) {
	st, dir := newTestStore(t)
	agent := create(t, st, Agent, "old", "agent note")
	human := create(t, st, Human, "old", "human note")
	beforeHead := git(t, dir, "rev-parse", "HEAD")
	beforeAgent := readFile(t, dir, agent.Rel)
	beforeHuman := readFile(t, dir, human.Rel)
	wantRels := []string{agent.Rel, human.Rel}
	sort.Strings(wantRels)

	rels, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent, AllowHuman: true, DryRun: true})
	if err != nil {
		t.Fatalf("MergeTag dry-run: %v", err)
	}
	if !reflect.DeepEqual(rels, wantRels) {
		t.Fatalf("rels = %v, want %v", rels, wantRels)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
	}
	if got := readFile(t, dir, agent.Rel); !reflect.DeepEqual(got, beforeAgent) {
		t.Fatalf("agent note changed: %q", got)
	}
	if got := readFile(t, dir, human.Rel); !reflect.DeepEqual(got, beforeHuman) {
		t.Fatalf("human note changed: %q", got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree dirty: %q", status)
	}
}

func TestMergeTagPermissionRefusalLeavesAllNotesUntouched(t *testing.T) {
	st, dir := newTestStore(t)
	agent := create(t, st, Agent, "old", "agent note")
	human := create(t, st, Human, "old", "human note")
	beforeHead := git(t, dir, "rev-parse", "HEAD")
	beforeAgent := readFile(t, dir, agent.Rel)
	beforeHuman := readFile(t, dir, human.Rel)

	for _, dry := range []bool{false, true} {
		_, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent, DryRun: dry})
		if !errors.Is(err, ErrNotAllowed) {
			t.Fatalf("dry=%v: err = %v, want ErrNotAllowed", dry, err)
		}
		if !strings.Contains(err.Error(), "--allow-human-write") {
			t.Fatalf("dry=%v: err = %q", dry, err)
		}
		if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
			t.Fatalf("dry=%v: HEAD moved: %s -> %s", dry, beforeHead, got)
		}
		if got := readFile(t, dir, agent.Rel); !reflect.DeepEqual(got, beforeAgent) {
			t.Fatalf("dry=%v: agent note changed: %q", dry, got)
		}
		if got := readFile(t, dir, human.Rel); !reflect.DeepEqual(got, beforeHuman) {
			t.Fatalf("dry=%v: human note changed: %q", dry, got)
		}
		if status := git(t, dir, "status", "--porcelain"); status != "" {
			t.Fatalf("dry=%v: worktree dirty: %q", dry, status)
		}
	}
}

func TestMergeTagRejectsSameAndInvalidTags(t *testing.T) {
	for _, tc := range []struct {
		name     string
		old, new string
	}{
		{"same canonical", "Web UI", "web-ui"},
		{"invalid old", "!!!", "new"},
		{"invalid new", "old", "!!!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, dir := newTestStore(t)
			n := create(t, st, Agent, "old", "note")
			beforeHead := git(t, dir, "rev-parse", "HEAD")
			before := readFile(t, dir, n.Rel)

			_, err := st.MergeTag(tc.old, tc.new, WriteOpts{Actor: Agent})
			if err == nil {
				t.Fatal("MergeTag succeeded, want error")
			}
			if tc.name == "same canonical" && !strings.Contains(err.Error(), "same") {
				t.Fatalf("err = %q, want same-tag error", err)
			}
			if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
				t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
			}
			if got := readFile(t, dir, n.Rel); !reflect.DeepEqual(got, before) {
				t.Fatalf("note changed: %q", got)
			}
		})
	}
}

func TestMergeTagNoMatchesNoCommit(t *testing.T) {
	st, dir := newTestStore(t)
	create(t, st, Agent, "other", "note")
	beforeHead := git(t, dir, "rev-parse", "HEAD")

	rels, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent})
	if err != nil {
		t.Fatalf("MergeTag: %v", err)
	}
	if len(rels) != 0 {
		t.Fatalf("rels = %v, want empty", rels)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree dirty: %q", status)
	}
}

func TestMergeTagRollsBackWhenCommitFails(t *testing.T) {
	st, dir := newTestStore(t)
	agent := create(t, st, Agent, "old", "agent note")
	human := create(t, st, Human, "old", "human note")
	beforeHead := git(t, dir, "rev-parse", "HEAD")
	beforeAgent := readFile(t, dir, agent.Rel)
	beforeHuman := readFile(t, dir, human.Rel)
	lock := filepath.Join(dir, ".git", "index.lock")
	if err := os.WriteFile(lock, []byte("locked\n"), 0o644); err != nil {
		t.Fatalf("write index.lock: %v", err)
	}

	_, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent, AllowHuman: true})
	if err == nil {
		t.Fatal("MergeTag succeeded with index.lock, want error")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatalf("remove index.lock: %v", err)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
	}
	if got := readFile(t, dir, agent.Rel); !reflect.DeepEqual(got, beforeAgent) {
		t.Fatalf("agent note not restored: %q", got)
	}
	if got := readFile(t, dir, human.Rel); !reflect.DeepEqual(got, beforeHuman) {
		t.Fatalf("human note not restored: %q", got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree dirty after rollback: %q", status)
	}
}

func TestMergeTagRollsBackWhenPreCommitHookFails(t *testing.T) {
	st, dir := newTestStore(t)
	agent := create(t, st, Agent, "old", "agent note")
	human := create(t, st, Human, "old", "human note")
	beforeHead := git(t, dir, "rev-parse", "HEAD")
	beforeAgent := readFile(t, dir, agent.Rel)
	beforeHuman := readFile(t, dir, human.Rel)
	enablePreCommitFailure(t, dir)

	_, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent, AllowHuman: true})
	if err == nil {
		t.Fatal("MergeTag succeeded with failing pre-commit hook, want error")
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
	}
	if got := readFile(t, dir, agent.Rel); !reflect.DeepEqual(got, beforeAgent) {
		t.Fatalf("agent note not restored: %q", got)
	}
	if got := readFile(t, dir, human.Rel); !reflect.DeepEqual(got, beforeHuman) {
		t.Fatalf("human note not restored: %q", got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree dirty after rollback: %q", status)
	}
}

func TestMergeTagRollbackPreservesFileMode(t *testing.T) {
	st, dir := newTestStore(t)
	n := create(t, st, Agent, "old", "agent note")
	path := filepath.Join(dir, filepath.FromSlash(n.Rel))
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	lock := filepath.Join(dir, ".git", "index.lock")
	if err := os.WriteFile(lock, []byte("locked\n"), 0o644); err != nil {
		t.Fatalf("write index.lock: %v", err)
	}

	if _, err := st.MergeTag("old", "new", WriteOpts{Actor: Agent}); err == nil {
		t.Fatal("MergeTag succeeded with index.lock, want error")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatalf("remove index.lock: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat note: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("restored mode = %o, want 600", fi.Mode().Perm())
	}
}

// enablePreCommitFailure installs a failing hook and a thin git wrapper that
// restores hooks only for this test; gitx normally disables them with
// core.hooksPath=/dev/null. The hook fails after git add has already staged.
func enablePreCommitFailure(t *testing.T, dir string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	hooks := filepath.Join(dir, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatalf("mkdir hooks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write hook: %v", err)
	}
	binDir := t.TempDir()
	wrapper := filepath.Join(binDir, "git")
	script := fmt.Sprintf(`#!/usr/bin/env bash
args=("$@")
for ((i=0; i<${#args[@]}; i++)); do
  if [[ "${args[$i]}" == "-c" && "${args[$((i+1))]}" == "core.hooksPath=/dev/null" ]]; then
    args[$((i+1))]=%s
  fi
done
exec %s "${args[@]}"
`, shellQuote("core.hooksPath="+hooks), shellQuote(realGit))
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func commitCount(t *testing.T, dir string) int {
	t.Helper()
	n, err := strconv.Atoi(git(t, dir, "rev-list", "--count", "HEAD"))
	if err != nil {
		t.Fatalf("parse commit count: %v", err)
	}
	return n
}

func readFile(t *testing.T, dir, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return data
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
