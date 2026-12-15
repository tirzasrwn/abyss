package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/store"
)

type fixture struct {
	t       *testing.T
	root    string
	repoDir string
	cfgPath string
	cfg     config.Config
	repo    *gitx.Repo
	st      *store.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}
	if err := gitx.Init(repoDir, "", id, nil); err != nil {
		t.Fatalf("gitx.Init: %v", err)
	}
	repo, err := gitx.Open(repoDir)
	if err != nil {
		t.Fatalf("gitx.Open: %v", err)
	}
	repo.Ident = id
	st, err := store.Open(repoDir, repo)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	cfg := config.Config{
		Remote:   "https://example.com/abyss.git",
		Username: id.Name,
		Email:    id.Email,
		APIKey:   "tok-123",
		Clone:    repoDir,
		Addr:     "127.0.0.1:7777",
	}
	cfgPath := filepath.Join(root, "config")
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	t.Setenv("ABYSS_CONFIG", cfgPath)
	return &fixture{t: t, root: root, repoDir: repoDir, cfgPath: cfgPath, cfg: cfg, repo: repo, st: st}
}

func runCLI(t *testing.T, in io.Reader, args ...string) (int, string, string) {
	t.Helper()
	old := stdin
	stdin = in
	defer func() { stdin = old }()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func (f *fixture) create(project, title, body string, actor store.Actor, now time.Time) store.Note {
	f.t.Helper()
	n, err := f.st.Create(store.CreateOpts{
		Tags:  []string{project},
		Title: title,
		Body:  []byte(body),
		Actor: actor,
		Now:   now,
	})
	if err != nil {
		f.t.Fatalf("Create %q: %v", title, err)
	}
	return n
}

func (f *fixture) read(rel string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.repoDir, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func noteTime(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
}

func TestNewPrintsRelPath(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("hello body"), "new", "--project", "Demo", "--title", "hello", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	if !regexp.MustCompile(`^agent/\d{4}/\d{2}/\d{4}-\d{2}-\d{2}-hello\.md$`).MatchString(rel) {
		t.Fatalf("rel %q", rel)
	}
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "demo" || !strings.Contains(string(n.Body), "hello body") {
		t.Fatalf("note %+v body %q", n, n.Body)
	}
}

func TestNewWithoutBodySourceCreatesEmptyNote(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, nil, "new", "--project", "demo", "--title", "empty")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(n.Body) != 0 {
		t.Fatalf("body %q", n.Body)
	}
}

func TestNewRejectsHumanAuthorWithoutFlag(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("body"), "new", "--project", "demo", "--title", "x", "--author", "human", "--file", "-")
	if code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("stderr %q", errs)
	}
	if _, err := os.Stat(filepath.Join(f.repoDir, "human")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(f.repoDir, "human"))
		if len(entries) > 0 {
			t.Fatalf("human note was written")
		}
	}
}

func TestNewHumanWithFlag(t *testing.T) {
	newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader("human body"), "new", "--project", "demo", "--title", "x", "--author", "human", "--allow-human-write", "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.HasPrefix(out, "human/") {
		t.Fatalf("rel %q", out)
	}
}

func TestReadPrintsRawFile(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "body", store.Agent, noteTime(2026, 12, 12))
	code, out, errs := runCLI(t, strings.NewReader(""), "read", n.Rel)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != f.read(n.Rel) {
		t.Fatalf("read output does not match raw file:\n%q\n%q", out, f.read(n.Rel))
	}
	if !strings.HasPrefix(out, "---\n") {
		t.Fatalf("frontmatter missing: %q", out)
	}
}

func TestReadMissingRefExitsOne(t *testing.T) {
	newFixture(t)
	code, out, errs := runCLI(t, strings.NewReader(""), "read", "nope")
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "nope") {
		t.Fatalf("stderr %q", errs)
	}
}

func TestEditUpdatesBody(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	code, _, errs := runCLI(t, strings.NewReader("new body"), "edit", n.Rel, "--file", "-")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.Contains(string(parsed.Body), "new body") {
		t.Fatalf("body %q", parsed.Body)
	}
}

func TestEditRequiresBody(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	code, out, errs := runCLI(t, nil, "edit", n.Rel)
	if code != 1 {
		t.Fatalf("code %d, want 1 (stderr %q)", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "--file") && !strings.Contains(errs, "body") {
		t.Fatalf("stderr %q", errs)
	}
	if after := f.read(n.Rel); after != before {
		t.Fatalf("note changed")
	}
}

func TestEditRefusesEmptyBody(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2026, 12, 12))
	before := f.read(n.Rel)
	code, _, errs := runCLI(t, strings.NewReader(""), "edit", n.Rel, "--file", "-")
	if code != 1 || !strings.Contains(errs, "--force") {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if after := f.read(n.Rel); after != before {
		t.Fatalf("empty edit touched the note")
	}
	code, _, errs = runCLI(t, strings.NewReader(""), "edit", n.Rel, "--file", "-", "--force")
	if code != 0 {
		t.Fatalf("forced empty edit: code %d, stderr %q", code, errs)
	}
}

// hookReader runs hook on its first Read, then yields data. It lets a test
// simulate a concurrent writer between the CLI's note read and its update.
type hookReader struct {
	once sync.Once
	hook func()
	data string
	sent bool
}

func (r *hookReader) Read(p []byte) (int, error) {
	r.once.Do(r.hook)
	if r.sent {
		return 0, io.EOF
	}
	r.sent = true
	return copy(p, r.data), nil
}

func TestEditStaleWithoutForceFails(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2020, 1, 2))
	in := &hookReader{data: "new body", hook: func() {
		future := noteTime(2031, 1, 1)
		cur, err := f.st.ReadActor(store.Agent, n.Rel)
		if err != nil {
			t.Fatalf("ReadActor: %v", err)
		}
		cur.Updated = future
		if err := os.WriteFile(filepath.Join(f.repoDir, filepath.FromSlash(n.Rel)), cur.Format(), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}}
	code, _, errs := runCLI(t, in, "edit", n.Rel, "--file", "-")
	if code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if !strings.Contains(errs, "2031") || !strings.Contains(errs, "2020") {
		t.Fatalf("stderr does not carry both timestamps: %q", errs)
	}
}

func TestEditForceOverridesStale(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2020, 1, 2))
	in := &hookReader{data: "forced body", hook: func() {
		cur, err := f.st.ReadActor(store.Agent, n.Rel)
		if err != nil {
			t.Fatalf("ReadActor: %v", err)
		}
		cur.Updated = noteTime(2031, 1, 1)
		if err := os.WriteFile(filepath.Join(f.repoDir, filepath.FromSlash(n.Rel)), cur.Format(), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}}
	code, _, errs := runCLI(t, in, "edit", n.Rel, "--file", "-", "--force")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	parsed, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.Contains(string(parsed.Body), "forced body") {
		t.Fatalf("body %q", parsed.Body)
	}
}

func TestEditHumanRefusedAndAllowed(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "old", store.Human, noteTime(2026, 12, 12))
	code, _, errs := runCLI(t, strings.NewReader("x"), "edit", n.Rel, "--file", "-")
	if code != 1 || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	code, _, errs = runCLI(t, strings.NewReader("x"), "edit", n.Rel, "--file", "-", "--allow-human-write")
	if code != 0 {
		t.Fatalf("allowed edit: code %d, stderr %q", code, errs)
	}
}

func TestLsFiltersAndJSON(t *testing.T) {
	f := newFixture(t)
	f.create("demo", "one", "body", store.Agent, noteTime(2026, 12, 12))
	f.create("other", "two", "body", store.Agent, noteTime(2026, 12, 13))
	f.create("demo", "human", "body", store.Human, noteTime(2026, 12, 14))

	code, out, errs := runCLI(t, strings.NewReader(""), "ls")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines %q", lines)
	}
	for _, line := range lines {
		if cols := strings.Split(line, "\t"); len(cols) != 3 || !strings.HasSuffix(cols[0], ".md") {
			t.Fatalf("bad line %q", line)
		}
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "ls", "--project", "Demo", "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var notes []struct {
		Rel   string   `json:"rel"`
		Tags  []string `json:"tags"`
		Title string   `json:"title"`
	}
	if err := json.Unmarshal([]byte(out), &notes); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(notes) != 2 || notes[0].Tags[0] != "demo" || notes[1].Tags[0] != "demo" {
		t.Fatalf("notes %+v", notes)
	}

	code, out, _ = runCLI(t, strings.NewReader(""), "ls", "--author", "human")
	if code != 0 || len(strings.Split(strings.TrimSpace(out), "\n")) != 1 {
		t.Fatalf("human filter code %d out %q", code, out)
	}
}

func TestTagsCountsAndLegacy(t *testing.T) {
	f := newFixture(t)
	f.create("demo", "one", "body", store.Agent, noteTime(2026, 12, 12))
	f.create("demo", "two", "body", store.Agent, noteTime(2026, 12, 13))
	f.create("other", "three", "body", store.Agent, noteTime(2026, 12, 14))
	legacy := filepath.Join(f.repoDir, "agent", "2019", "legacy.md")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("old note\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errs := runCLI(t, strings.NewReader(""), "tags")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.Contains(out, "demo\t2") || !strings.Contains(out, "other\t1") {
		t.Fatalf("out %q", out)
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "tags", "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var projects []struct {
		Tag   string `json:"tag"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(out), &projects); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	seen := map[string]int{}
	for _, p := range projects {
		seen[p.Tag] = p.Count
	}
	if seen["demo"] != 2 || seen["other"] != 1 {
		t.Fatalf("tag counts %+v", projects)
	}
}

func TestSearchOutputAndJSON(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "cache notes", "redis cache invalidation is hard\nsecond line\n", store.Agent, noteTime(2026, 12, 12))
	f.create("other", "unrelated", "nothing here\n", store.Agent, noteTime(2026, 12, 13))

	code, out, errs := runCLI(t, strings.NewReader(""), "search", "redis", "cache")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	line := strings.TrimSpace(out)
	cols := strings.Split(line, "\t")
	if len(cols) != 3 || cols[0] != n.Rel || cols[2] == "" {
		t.Fatalf("line %q", line)
	}
	if !strings.Contains(cols[2], "redis") {
		t.Fatalf("snippet %q", cols[2])
	}

	code, out, errs = runCLI(t, strings.NewReader(""), "search", "redis", "--json")
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errs)
	}
	var env struct {
		Query string `json:"query"`
		Notes []struct {
			Rel     string   `json:"rel"`
			Tags    []string `json:"tags"`
			Title   string   `json:"title"`
			Matches []struct {
				Line    int    `json:"line"`
				Snippet string `json:"snippet"`
			} `json:"matches"`
		} `json:"notes"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if env.Query != "redis" || len(env.Notes) != 1 || env.Notes[0].Rel != n.Rel {
		t.Fatalf("envelope %+v", env)
	}
	if len(env.Notes[0].Tags) != 1 || env.Notes[0].Tags[0] != "demo" || env.Notes[0].Title != n.Title {
		t.Fatalf("note %+v", env.Notes[0])
	}
}

func TestContextPrintsBodiesNewestFirst(t *testing.T) {
	f := newFixture(t)
	older := f.create("demo", "older", "older body", store.Agent, noteTime(2020, 1, 1))
	newer := f.create("demo", "newer", "newer body", store.Agent, noteTime(2021, 1, 1))
	f.create("other", "elsewhere", "nope", store.Agent, noteTime(2022, 1, 1))

	code, out, errs := runCLI(t, strings.NewReader(""), "context", "Demo")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if !strings.HasPrefix(out, "## ") {
		t.Fatalf("out %q", out)
	}
	if strings.Contains(out, "elsewhere") {
		t.Fatalf("other project leaked: %q", out)
	}
	if strings.Index(out, newer.Rel) > strings.Index(out, older.Rel) {
		t.Fatalf("not newest first: %q", out)
	}
	if !strings.Contains(out, "newer body") || !strings.Contains(out, "older body") {
		t.Fatalf("bodies missing: %q", out)
	}

	code, out, _ = runCLI(t, strings.NewReader(""), "context", "demo", "--limit", "1")
	if code != 0 || strings.Count(out, "## ") != 1 {
		t.Fatalf("limit code %d out %q", code, out)
	}
}

func TestRmUntrackedExitsOne(t *testing.T) {
	f := newFixture(t)
	rel := "agent/2019/untracked.md"
	p := filepath.Join(f.repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCLI(t, strings.NewReader(""), "rm", rel)
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "not tracked") {
		t.Fatalf("stderr %q", errs)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("file removed: %v", err)
	}
}

func TestRmHumanRefusedWithoutFlag(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "human note", "body", store.Human, noteTime(2026, 12, 12))
	code, _, errs := runCLI(t, strings.NewReader(""), "rm", n.Rel)
	if code != 1 || !strings.Contains(errs, "--allow-human-write") {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(f.repoDir, filepath.FromSlash(n.Rel))); err != nil {
		t.Fatalf("file removed: %v", err)
	}
	code, _, errs = runCLI(t, strings.NewReader(""), "rm", n.Rel, "--author", "human", "--allow-human-write")
	if code != 0 {
		t.Fatalf("allowed rm code %d, stderr %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(f.repoDir, filepath.FromSlash(n.Rel))); !os.IsNotExist(err) {
		t.Fatalf("file still present")
	}
}

func TestSyncReportsConflictExitOne(t *testing.T) {
	root := t.TempDir()
	bare := filepath.Join(root, "remote.git")
	gitOutLocal(t, "", "init", "-q", "--bare", "-b", "main", bare)
	url := "file://" + filepath.ToSlash(bare)
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}

	dirA := filepath.Join(root, "a")
	if err := gitx.Clone(dirA, url, id, nil); err != nil {
		t.Fatalf("Clone A: %v", err)
	}
	rA, err := gitx.Open(dirA)
	if err != nil {
		t.Fatal(err)
	}
	rA.Ident = id
	stA, _ := store.Open(dirA, rA)
	if err := os.WriteFile(filepath.Join(dirA, "seed.md"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rA.Commit([]string{"seed.md"}, "seed"); err != nil {
		t.Fatal(err)
	}
	syncRepo(t, rA)
	n, err := stA.Create(store.CreateOpts{Tags: []string{"demo"}, Title: "conflict", Body: []byte("base\n"), Actor: store.Agent})
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	syncRepo(t, rA)

	dirB := filepath.Join(root, "b")
	if err := gitx.Clone(dirB, url, id, nil); err != nil {
		t.Fatalf("Clone B: %v", err)
	}
	rB, err := gitx.Open(dirB)
	if err != nil {
		t.Fatal(err)
	}
	rB.Ident = id
	stB, _ := store.Open(dirB, rB)

	if _, err := stA.Update(store.WriteOpts{Actor: store.Agent}, n.Rel, []byte("line A\n")); err != nil {
		t.Fatalf("Update A: %v", err)
	}
	syncRepo(t, rA)
	if _, err := stB.Update(store.WriteOpts{Actor: store.Agent}, n.Rel, []byte("line B\n")); err != nil {
		t.Fatalf("Update B: %v", err)
	}

	cfgPath := filepath.Join(root, "config-b")
	cfg := config.Config{
		Remote:   url,
		Username: id.Name,
		Email:    id.Email,
		APIKey:   "tok-123",
		Clone:    dirB,
		Addr:     "127.0.0.1:7777",
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ABYSS_CONFIG", cfgPath)

	code, out, errs := runCLI(t, strings.NewReader(""), "sync")
	if code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, n.Rel) {
		t.Fatalf("stderr does not name conflict file: %q", errs)
	}
	if status := gitOutLocal(t, dirB, "status", "--porcelain"); status != "" {
		t.Fatalf("worktree not clean: %q", status)
	}
	if branch := strings.TrimSpace(gitOutLocal(t, dirB, "rev-parse", "--abbrev-ref", "HEAD")); branch != "main" {
		t.Fatalf("branch %q", branch)
	}
}

func TestInitEmptyRemote(t *testing.T) {
	root := t.TempDir()
	bare := filepath.Join(root, "remote.git")
	gitOutLocal(t, "", "init", "-q", "--bare", "-b", "main", bare)
	cfgPath := filepath.Join(root, "config")
	clone := filepath.Join(root, "clone")
	t.Setenv("ABYSS_CONFIG", cfgPath)

	code, out, errs := runCLI(t, strings.NewReader("secret-token\n"),
		"init", "--remote", "file://"+filepath.ToSlash(bare),
		"--username", "Tester", "--email", "tester@example.com", "--clone", clone)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	cfg, err := config.LoadFrom(cfgPath)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.APIKey != "secret-token" || cfg.Username != "Tester" || cfg.Clone != clone {
		t.Fatalf("config %+v", cfg)
	}
	fi, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %v", fi.Mode().Perm())
	}
	if status := gitOutLocal(t, clone, "status", "--porcelain"); status != "" {
		t.Fatalf("clone dirty: %q", status)
	}
	if refs := gitOutLocal(t, bare, "show-ref", "--heads"); strings.TrimSpace(refs) == "" {
		t.Fatalf("remote has no refs")
	}

	// A second init against a non-empty remote must clone it instead of
	// initialising an empty repo.
	clone2 := filepath.Join(root, "clone2")
	code, _, errs = runCLI(t, strings.NewReader("secret-token\n"),
		"init", "--remote", "file://"+filepath.ToSlash(bare),
		"--username", "Tester", "--email", "tester@example.com", "--clone", clone2)
	if code != 0 {
		t.Fatalf("second init code %d, stderr %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(clone2, ".gitignore")); err != nil {
		t.Fatalf("clone2 missing seeded file: %v", err)
	}
}

func TestInitUsesConfigAPIKey(t *testing.T) {
	root := t.TempDir()
	bare := filepath.Join(root, "remote.git")
	gitOutLocal(t, "", "init", "-q", "--bare", "-b", "main", bare)
	cfgPath := filepath.Join(root, "config")
	clone := filepath.Join(root, "clone")
	t.Setenv("ABYSS_CONFIG", cfgPath)
	t.Setenv("ABYSS_API_KEY", "")
	if err := config.Save(cfgPath, config.Config{
		Remote: "file://" + filepath.ToSlash(bare), Username: "Tester",
		Email: "tester@example.com", APIKey: "from-config", Clone: clone,
		Addr: "127.0.0.1:7777",
	}); err != nil {
		t.Fatal(err)
	}

	code, _, errs := runCLI(t, strings.NewReader(""),
		"init", "--remote", "file://"+filepath.ToSlash(bare),
		"--username", "Tester", "--email", "tester@example.com", "--clone", clone)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	cfg, err := config.LoadFrom(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "from-config" {
		t.Fatalf("api key %q", cfg.APIKey)
	}
}

func TestAskpass(t *testing.T) {
	newFixture(t)
	if code, out, errs := runCLI(t, strings.NewReader(""), "askpass", "Username for 'https://github.com':"); code != 0 || out != "Tester\n" {
		t.Fatalf("username code %d out %q err %q", code, out, errs)
	}
	if code, out, errs := runCLI(t, strings.NewReader(""), "askpass", "Password for 'https://Tester@github.com':"); code != 0 || out != "tok-123\n" {
		t.Fatalf("password code %d out %q err %q", code, out, errs)
	}
	if code, out, _ := runCLI(t, strings.NewReader(""), "askpass", "Are you sure?"); code != 1 || out != "" {
		t.Fatalf("unknown prompt code %d out %q", code, out)
	}
}

func TestUnknownCommandAndUsage(t *testing.T) {
	newFixture(t)
	if code, _, errs := runCLI(t, strings.NewReader(""), "bogus"); code != 2 || !strings.Contains(errs, "Usage: abyss") {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if code, _, errs := runCLI(t, strings.NewReader("")); code != 2 || !strings.Contains(errs, "Usage: abyss") {
		t.Fatalf("no args code %d stderr %q", code, errs)
	}
	if code, _, _ := runCLI(t, strings.NewReader(""), "read"); code != 2 {
		t.Fatalf("read without ref code %d", code)
	}
}

func gitOutLocal(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmdArgs := args
	if dir != "" {
		cmdArgs = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", cmdArgs...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func syncRepo(t *testing.T, r *gitx.Repo) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.Sync(ctx, nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
}

func TestEditIfUpdatedDetectsEarlierRead(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "hello", "old body", store.Agent, noteTime(2020, 1, 2))
	loaded := n.Updated
	if _, err := f.st.Update(store.WriteOpts{Actor: store.Agent}, n.Rel, []byte("concurrent body")); err != nil {
		t.Fatalf("concurrent update: %v", err)
	}

	code, _, errs := runCLI(t, strings.NewReader("mine"), "edit", n.Rel,
		"--if-updated", loaded.Format(time.RFC3339), "--file", "-")
	if code != 1 {
		t.Fatalf("stale edit code %d, want 1", code)
	}
	if !strings.Contains(errs, "2020") {
		t.Fatalf("stderr missing loaded timestamp: %q", errs)
	}
	after, err := store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.Contains(string(after.Body), "concurrent body") {
		t.Fatalf("stale edit overwrote body: %q", after.Body)
	}

	code, _, errs = runCLI(t, strings.NewReader("mine"), "edit", n.Rel,
		"--if-updated", loaded.Format(time.RFC3339), "--force", "--file", "-")
	if code != 0 {
		t.Fatalf("forced edit code %d, stderr %q", code, errs)
	}
	after, err = store.Parse(n.Rel, []byte(f.read(n.Rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.Contains(string(after.Body), "mine") {
		t.Fatalf("forced edit body %q", after.Body)
	}
}

func TestContextJSON(t *testing.T) {
	f := newFixture(t)
	f.create("demo", "one", "first body", store.Agent, noteTime(2020, 1, 1))
	f.create("demo", "two", "second body", store.Agent, noteTime(2021, 1, 1))

	code, out, errs := runCLI(t, strings.NewReader(""), "context", "demo", "--json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	var notes []struct {
		Rel     string   `json:"rel"`
		Tags    []string `json:"tags"`
		Title   string   `json:"title"`
		Author  string   `json:"author"`
		Updated string   `json:"updated"`
		Body    string   `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &notes); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(notes) != 2 {
		t.Fatalf("notes %+v", notes)
	}
	if notes[0].Rel != "agent/2021/01/2021-01-01-two.md" || !strings.Contains(notes[0].Body, "second body") {
		t.Fatalf("newest first: %+v", notes)
	}
	if notes[0].Tags[0] != "demo" || notes[0].Author != "agent" || notes[0].Updated == "" {
		t.Fatalf("fields: %+v", notes[0])
	}
}

func TestInitRejectsNonHTTPSRemote(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config")
	t.Setenv("ABYSS_CONFIG", cfgPath)
	code, out, errs := runCLI(t, strings.NewReader("secret-token\n"),
		"init", "--remote", "git@github.com:x/y.git",
		"--username", "Tester", "--email", "tester@example.com",
		"--clone", filepath.Join(root, "clone"))
	if code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errs, "https") {
		t.Fatalf("stderr %q", errs)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("config written for rejected remote")
	}
}

func TestAskpassEmptyValueExitsOne(t *testing.T) {
	t.Setenv("ABYSS_CONFIG", filepath.Join(t.TempDir(), "missing-config"))
	for _, prompt := range []string{"Username for 'https://x':", "Password for 'https://x':"} {
		code, out, _ := runCLI(t, strings.NewReader(""), "askpass", prompt)
		if code != 1 || out != "" {
			t.Fatalf("%q: code %d out %q", prompt, code, out)
		}
	}
}

func TestCLIIgnoresPrivateVault(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.repoDir, "private")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0123456789abcdef0123456789abcdef.note"), []byte(`{"v":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, nil, "ls")
	if code != 0 || strings.Contains(out, "private") {
		t.Fatalf("ls=%q code=%d", out, code)
	}
	code, out, _ = runCLI(t, nil, "search", "anything")
	if code != 0 || strings.Contains(out, "private") {
		t.Fatalf("search=%q code=%d", out, code)
	}
	code, _, _ = runCLI(t, nil, "read", "private/0123456789abcdef0123456789abcdef.note")
	if code == 0 {
		t.Fatal("read private/ succeeded")
	}
}
