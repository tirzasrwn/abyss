package store

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
