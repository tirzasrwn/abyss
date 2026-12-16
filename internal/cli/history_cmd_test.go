package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func strPtr(s string) *string { return &s }

func TestHistoryListsCommitsNewestFirst(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	if _, err := f.st.Update(store.WriteOpts{
		Actor: store.Agent,
		Tags:  []string{"demo"},
		Title: strPtr("New Title"),
	}, n.Rel, []byte("new body\n")); err != nil {
		t.Fatalf("Update: %v", err)
	}

	code, out, errs := runCLI(t, nil, "history", n.Rel)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines %q", lines)
	}
	first := strings.Split(lines[0], "\t")
	if len(first) != 4 {
		t.Fatalf("bad row %q", lines[0])
	}
	if !strings.HasPrefix(first[3], "note: update ") {
		t.Fatalf("newest commit not first: %q", lines[0])
	}
	if len(first[0]) != 7 || first[2] != "Tester" {
		t.Fatalf("unexpected columns %q", first)
	}
	if _, err := time.Parse(time.RFC3339, first[1]); err != nil {
		t.Fatalf("date %q: %v", first[1], err)
	}
	if !strings.HasPrefix(lines[1], "note: add ") && !strings.Contains(lines[1], "note: add ") {
		t.Fatalf("oldest commit missing: %q", lines[1])
	}

	code, out, errs = runCLI(t, nil, "history", n.Rel, "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var commits []struct {
		Hash    string `json:"hash"`
		Short   string `json:"short"`
		Author  string `json:"author"`
		Date    string `json:"date"`
		Subject string `json:"subject"`
	}
	if err := json.Unmarshal([]byte(out), &commits); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(commits) != 2 {
		t.Fatalf("commits %+v", commits)
	}
	if commits[0].Hash == "" || !strings.HasPrefix(commits[0].Hash, commits[0].Short) {
		t.Fatalf("hash/short: %+v", commits[0])
	}
	if commits[0].Author != "Tester" || !strings.HasPrefix(commits[0].Subject, "note: update ") {
		t.Fatalf("commit fields: %+v", commits[0])
	}
	if _, err := time.Parse(time.RFC3339, commits[0].Date); err != nil {
		t.Fatalf("json date %q: %v", commits[0].Date, err)
	}

	code, out, errs = runCLI(t, nil, "history", n.Rel, "--limit", "1", "--json")
	if code != 0 {
		t.Fatalf("limit code %d, stderr %q", code, errs)
	}
	if err := json.Unmarshal([]byte(out), &commits); err != nil {
		t.Fatalf("limit json: %v", err)
	}
	if len(commits) != 1 {
		t.Fatalf("limit commits %+v", commits)
	}
}

func TestHistoryEmptyAndErrors(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2099/01/2099-01-01-untracked.md"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(f.repoDir, filepath.FromSlash(rel))), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.repoDir, filepath.FromSlash(rel)), []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCLI(t, nil, "history", rel)
	if code != 0 || out != "" {
		t.Fatalf("empty history code %d out %q stderr %q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "history", rel, "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty json code %d out %q stderr %q", code, out, errs)
	}

	if code, _, _ := runCLI(t, nil, "history"); code != 2 {
		t.Fatalf("missing ref code %d", code)
	}
	if code, _, _ := runCLI(t, nil, "history", rel, "extra"); code != 2 {
		t.Fatalf("extra arg code %d", code)
	}
	code, out, errs = runCLI(t, nil, "history", "missing-ref")
	if code == 0 || out != "" || !strings.Contains(errs, "missing-ref") {
		t.Fatalf("bad ref code %d out %q stderr %q", code, out, errs)
	}
}

func TestShowDiffAndInvalidRev(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	if _, err := f.st.Update(store.WriteOpts{
		Actor: store.Agent,
		Tags:  []string{"demo"},
		Title: strPtr("hello"),
	}, n.Rel, []byte("new body\n")); err != nil {
		t.Fatalf("Update: %v", err)
	}
	commits, err := f.repo.History(n.Rel)
	if err != nil || len(commits) == 0 {
		t.Fatalf("History: %v %+v", err, commits)
	}
	rev := commits[0].Hash

	code, out, errs := runCLI(t, nil, "show", n.Rel, rev)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, n.Rel) || !strings.Contains(out, "-old body") || !strings.Contains(out, "+new body") {
		t.Fatalf("diff output %q", out)
	}

	code, jsonOut, errs := runCLI(t, nil, "show", n.Rel, rev, "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var view struct {
		Rel  string `json:"rel"`
		Rev  string `json:"rev"`
		Diff string `json:"diff"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &view); err != nil {
		t.Fatalf("json: %v (%q)", err, jsonOut)
	}
	if view.Rel != n.Rel || view.Rev != rev || view.Diff != out {
		t.Fatalf("view %+v, want rel %q rev %q diff %q", view, n.Rel, rev, out)
	}

	code, out, errs = runCLI(t, nil, "show", n.Rel, "not-a-rev")
	if code == 0 || out != "" || strings.TrimSpace(errs) == "" {
		t.Fatalf("invalid rev code %d out %q stderr %q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "show", n.Rel, "deadbeef")
	if code == 0 || out != "" || strings.TrimSpace(errs) == "" {
		t.Fatalf("unknown rev code %d out %q stderr %q", code, out, errs)
	}
	if code, _, _ := runCLI(t, nil, "show", n.Rel); code != 2 {
		t.Fatalf("missing rev code %d", code)
	}
	if code, _, _ := runCLI(t, nil, "show", n.Rel, rev, "extra"); code != 2 {
		t.Fatalf("extra arg code %d", code)
	}
	if code, _, _ := runCLI(t, nil, "show", n.Rel, rev, "--bogus"); code != 2 {
		t.Fatalf("bad flag code %d", code)
	}
}

func TestRestoreRestoresBodyTagsAndTitleInNewCommit(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "Old Title", "old body\n", store.Agent, noteTime(2026, 12, 12))
	if _, err := f.st.Update(store.WriteOpts{
		Actor: store.Agent,
		Tags:  []string{"beta"},
		Title: strPtr("New Title"),
	}, n.Rel, []byte("new body\n")); err != nil {
		t.Fatalf("Update: %v", err)
	}
	commits, err := f.repo.History(n.Rel)
	if err != nil || len(commits) < 2 {
		t.Fatalf("History: %v %+v", err, commits)
	}
	oldRev := commits[len(commits)-1].Hash

	code, out, errs := runCLI(t, nil, "restore", n.Rel, oldRev)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != n.Rel+"\n" {
		t.Fatalf("stdout %q, want rel", out)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "old body\n" {
		t.Fatalf("body %q", got.Body)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "demo" {
		t.Fatalf("tags %v", got.Tags)
	}
	if got.Title != "Old Title" {
		t.Fatalf("title %q", got.Title)
	}
	after, err := f.repo.History(n.Rel)
	if err != nil || len(after) != len(commits)+1 {
		t.Fatalf("history after restore: %v %+v", err, after)
	}
}

func TestRestoreStaleGuardRefusesAndForceOverrides(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body\n", store.Agent, noteTime(2020, 1, 2))
	loaded := n.Updated
	commits, err := f.repo.History(n.Rel)
	if err != nil || len(commits) == 0 {
		t.Fatalf("History: %v %+v", err, commits)
	}
	oldRev := commits[0].Hash
	if _, err := f.st.Update(store.WriteOpts{Actor: store.Agent}, n.Rel, []byte("concurrent body\n")); err != nil {
		t.Fatalf("concurrent update: %v", err)
	}

	code, out, errs := runCLI(t, nil, "restore", n.Rel, oldRev, "--if-updated", loaded.Format(time.RFC3339))
	if code != 1 || out != "" {
		t.Fatalf("stale restore code %d out %q stderr %q", code, out, errs)
	}
	if !strings.Contains(errs, loaded.Format(time.RFC3339)) {
		t.Fatalf("stderr missing loaded timestamp: %q", errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "concurrent body\n" {
		t.Fatalf("stale restore overwrote body: %q", got.Body)
	}

	code, _, errs = runCLI(t, nil, "restore", n.Rel, oldRev, "--if-updated", loaded.Format(time.RFC3339), "--force")
	if code != 0 {
		t.Fatalf("forced restore code %d, stderr %q", code, errs)
	}
	got, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "old body\n" {
		t.Fatalf("forced restore body %q", got.Body)
	}
}

func TestRestoreHumanProtection(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "old body\n", store.Human, noteTime(2026, 12, 12))
	commits, err := f.repo.History(n.Rel)
	if err != nil || len(commits) == 0 {
		t.Fatalf("History: %v %+v", err, commits)
	}
	oldRev := commits[0].Hash
	if _, err := f.st.Update(store.WriteOpts{Actor: store.Human}, n.Rel, []byte("new body\n")); err != nil {
		t.Fatalf("human update: %v", err)
	}

	code, out, errs := runCLI(t, nil, "restore", n.Rel, oldRev)
	if code != 1 || out != "" || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("unprotected restore code %d out %q stderr %q", code, out, errs)
	}
	got, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "new body\n" {
		t.Fatalf("human note changed: %q", got.Body)
	}

	code, out, errs = runCLI(t, nil, "restore", n.Rel, oldRev, "--author", "human")
	if code != 1 || out != "" || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("human actor without flag code %d out %q stderr %q", code, out, errs)
	}

	code, out, errs = runCLI(t, nil, "restore", n.Rel, oldRev, "--allow-human-write")
	if code != 0 || out != n.Rel+"\n" {
		t.Fatalf("allowed restore code %d out %q stderr %q", code, out, errs)
	}
	got, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(got.Body) != "old body\n" {
		t.Fatalf("restored body %q", got.Body)
	}
}

func TestRestoreRejectsBadRevAndArgs(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "body\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "restore", n.Rel, "not-a-rev")
	if code == 0 || out != "" || !strings.Contains(strings.ToLower(errs), "rev") {
		t.Fatalf("invalid rev code %d out %q stderr %q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "restore", n.Rel, "deadbeef")
	if code == 0 || out != "" || !strings.Contains(strings.ToLower(errs), "rev") && !strings.Contains(strings.ToLower(errs), "deadbeef") {
		t.Fatalf("unknown rev code %d out %q stderr %q", code, out, errs)
	}
	if code, _, _ := runCLI(t, nil, "restore", n.Rel); code != 2 {
		t.Fatalf("missing rev code %d", code)
	}
	if code, _, _ := runCLI(t, nil, "restore", n.Rel, "deadbeef", "--badflag"); code != 2 {
		t.Fatalf("bad flag code %d", code)
	}
	code, out, errs = runCLI(t, nil, "restore", "missing-ref", "deadbeef")
	if code == 0 || out != "" || strings.TrimSpace(errs) == "" {
		t.Fatalf("bad ref code %d out %q stderr %q", code, out, errs)
	}
}
