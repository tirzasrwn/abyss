package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newAppendNote(t *testing.T, st *Store, a Actor, body string) Note {
	t.Helper()
	n, err := st.Create(CreateOpts{
		Tags:  []string{"demo"},
		Title: "Title",
		Body:  []byte(body),
		Actor: a,
		Now:   testNow,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return n
}

func TestAppendSeparators(t *testing.T) {
	for _, tc := range []struct {
		name     string
		original string
		addition string
		want     string
	}{
		{"empty body", "", "new", "new"},
		{"no trailing newline", "old", "new", "old\n\nnew"},
		{"one trailing newline", "old\n", "new\n", "old\n\nnew\n"},
		{"blank line already", "old\n\n", "new", "old\n\nnew"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := newTestStore(t)
			n := newAppendNote(t, st, Agent, tc.original)
			got, err := st.Append(WriteOpts{Actor: Agent}, n.Rel, []byte(tc.addition))
			if err != nil {
				t.Fatalf("Append: %v", err)
			}
			if string(got.Body) != tc.want {
				t.Fatalf("body = %q, want %q", got.Body, tc.want)
			}
			if !got.Updated.After(n.Updated) {
				t.Fatalf("updated = %v, want after %v", got.Updated, n.Updated)
			}
		})
	}
}

func TestAppendRejectsEmptyAddition(t *testing.T) {
	for _, addition := range []string{"", "   ", "\n\t \n"} {
		st, dir := newTestStore(t)
		n := newAppendNote(t, st, Agent, "body\n")
		beforeFile, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
		if err != nil {
			t.Fatal(err)
		}
		beforeCommits := commitCount(t, dir)
		_, err = st.Append(WriteOpts{Actor: Agent}, n.Rel, []byte(addition))
		if err == nil || !strings.Contains(err.Error(), "addition is empty") {
			t.Fatalf("addition %q: err = %v", addition, err)
		}
		afterFile, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
		if string(afterFile) != string(beforeFile) {
			t.Fatalf("addition %q changed file", addition)
		}
		if got := commitCount(t, dir); got != beforeCommits {
			t.Fatalf("addition %q made commit %d -> %d", addition, beforeCommits, got)
		}
	}
}

func TestAppendPreservesTagsAndTitleAndCommits(t *testing.T) {
	st, dir := newTestStore(t)
	n := newAppendNote(t, st, Agent, "old")
	// Add an unmodelled frontmatter key to check Extra survives.
	cur, err := st.readRel(n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	cur.Extra = map[string]any{"custom": "keep"}
	if err := st.write(cur); err != nil {
		t.Fatal(err)
	}
	if subj := git(t, dir, "log", "-1", "--format=%s"); subj != "note: add "+n.Rel {
		t.Fatalf("setup subject = %q", subj)
	}

	got, err := st.Append(WriteOpts{Actor: Agent}, n.Rel, []byte("new"))
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got.Rel != n.Rel || got.Title != "Title" {
		t.Fatalf("note = %+v", got)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "demo" {
		t.Fatalf("tags = %v", got.Tags)
	}
	if got.Extra["custom"] != "keep" {
		t.Fatalf("extra = %v", got.Extra)
	}
	if subj := git(t, dir, "log", "-1", "--format=%s"); subj != "note: append "+n.Rel {
		t.Fatalf("subject = %q", subj)
	}
	onDisk, err := st.readRel(n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk.Body) != "old\n\nnew" {
		t.Fatalf("disk body = %q", onDisk.Body)
	}
	if onDisk.Extra["custom"] != "keep" {
		t.Fatalf("disk extra = %v", onDisk.Extra)
	}
}

func TestAppendStaleAndPermissions(t *testing.T) {
	st, dir := newTestStore(t)
	n := newAppendNote(t, st, Agent, "body\n")
	loaded := n.Updated
	time.Sleep(2 * time.Millisecond)
	first, err := st.Append(WriteOpts{Actor: Agent}, n.Rel, []byte("one"))
	if err != nil {
		t.Fatalf("first append: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.Append(WriteOpts{Actor: Agent, IfUpdated: loaded}, n.Rel, []byte("two"))
	if !errors.Is(err, ErrStale) {
		t.Fatalf("stale err = %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
	if string(after) != string(before) {
		t.Fatalf("stale append changed file")
	}
	if _, err := st.Append(WriteOpts{Actor: Agent, IfUpdated: loaded, Force: true}, n.Rel, []byte("two")); err != nil {
		t.Fatalf("force append: %v", err)
	}
	got, err := st.ReadActor(Agent, n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != "body\n\none\n\ntwo" || got.Updated.Before(first.Updated.Truncate(time.Second)) {
		t.Fatalf("body = %q updated = %v", got.Body, got.Updated)
	}

	human := newAppendNote(t, st, Human, "human\n")
	humanBefore, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(human.Rel)))
	_, err = st.Append(WriteOpts{Actor: Agent}, human.Rel, []byte("blocked"))
	if !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("human refusal err = %v", err)
	}
	after, _ = os.ReadFile(filepath.Join(dir, filepath.FromSlash(human.Rel)))
	if string(after) != string(humanBefore) {
		t.Fatalf("refused append changed human note")
	}
	if _, err := st.Append(WriteOpts{Actor: Agent, AllowHuman: true}, human.Rel, []byte("allowed")); err != nil {
		t.Fatalf("allowed append: %v", err)
	}
	got, err = st.ReadActor(Agent, human.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != "human\n\nallowed" {
		t.Fatalf("human body = %q", got.Body)
	}
}

func TestAppendPermissionMatrix(t *testing.T) {
	for _, tc := range []struct {
		name       string
		actor      Actor
		folder     Actor
		allowHuman bool
		wantErr    bool
	}{
		{"agent-agent", Agent, Agent, false, false},
		{"agent-human-denied", Agent, Human, false, true},
		{"agent-human-allowed", Agent, Human, true, false},
		{"human-agent", Human, Agent, false, false},
		{"human-human", Human, Human, false, false},
		{"unknown-actor", Actor("robot"), Agent, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, dir := newTestStore(t)
			n := newAppendNote(t, st, tc.folder, "body\n")
			before, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
			if err != nil {
				t.Fatal(err)
			}
			_, err = st.Append(WriteOpts{Actor: tc.actor, AllowHuman: tc.allowHuman}, n.Rel, []byte("extra"))
			if (err != nil) != tc.wantErr {
				t.Fatalf("append err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !errors.Is(err, ErrNotAllowed) {
				t.Fatalf("append err = %v, want ErrNotAllowed", err)
			}
			after, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n.Rel)))
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantErr {
				if string(after) != string(before) {
					t.Fatalf("refused append changed file: %q", after)
				}
				return
			}
			got, err := st.ReadActor(Agent, n.Rel)
			if err != nil {
				t.Fatal(err)
			}
			if string(got.Body) != "body\n\nextra" {
				t.Fatalf("body = %q", got.Body)
			}
		})
	}
}

func TestAppendRollsBackOnCommitFailure(t *testing.T) {
	st, dir := newTestStore(t)
	n := newAppendNote(t, st, Agent, "old body")
	path := filepath.Join(dir, filepath.FromSlash(n.Rel))
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	before := readFile(t, dir, n.Rel)
	beforeHead := git(t, dir, "rev-parse", "HEAD")
	beforeIndex := git(t, dir, "ls-files", "--stage", "--", n.Rel)
	enablePreCommitFailure(t, dir)

	if _, err := st.Append(WriteOpts{Actor: Agent}, n.Rel, []byte("new")); err == nil {
		t.Fatal("Append succeeded with failing pre-commit hook, want error")
	}
	if got := readFile(t, dir, n.Rel); !reflect.DeepEqual(got, before) {
		t.Fatalf("note not restored: %q", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat note: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("restored mode = %o, want 600", fi.Mode().Perm())
	}
	if got := git(t, dir, "ls-files", "--stage", "--", n.Rel); got != beforeIndex {
		t.Fatalf("index not restored: %q, want %q", got, beforeIndex)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatalf("HEAD moved: %s -> %s", beforeHead, got)
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree dirty after rollback: %q", status)
	}
}
