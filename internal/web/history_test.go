package web

import (
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/store"
)

func newHistoryServer(t *testing.T) (*Server, *store.Store, *gitx.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	id := gitx.Ident{Name: "Test Author", Email: "test@example.com"}
	if err := gitx.Init(dir, "", id, nil); err != nil {
		t.Fatal(err)
	}
	repo, err := gitx.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	repo.Ident = id
	st, err := store.Open(dir, repo)
	if err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{Addr: "127.0.0.1:7777"}, st, repo, nil)
	s.searchFn = simpleSearch
	return s, st, repo, dir
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func historyNote(t *testing.T, st *store.Store, title string, tags []string, body string) store.Note {
	t.Helper()
	n, err := st.Create(store.CreateOpts{
		Actor: store.Human, Title: title, Tags: tags, Body: []byte(body),
		Now: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func updateHistoryNote(t *testing.T, st *store.Store, rel, title string, tags []string, body string) store.Note {
	t.Helper()
	cur, err := st.ReadActor(store.Human, rel)
	if err != nil {
		t.Fatal(err)
	}
	n, err := st.Update(store.WriteOpts{
		Actor: store.Human, IfUpdated: cur.Updated, Tags: tags, Title: &title,
	}, rel, []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestHistoryPageListsCommitsNewestFirst(t *testing.T) {
	s, st, _, dir := newHistoryServer(t)
	n := historyNote(t, st, "Old Title", []string{"alpha"}, "# Old\n\nfirst body\n")
	updateHistoryNote(t, st, n.Rel, "New Title", []string{"beta"}, "# New\n\nsecond body\n")
	newer := gitOut(t, dir, "rev-parse", "HEAD")
	older := gitOut(t, dir, "rev-parse", "HEAD~1")

	rec := do(t, s.Handler(), http.MethodGet, "/n/"+n.Rel+"/history", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"New Title",
		`href="/n/` + n.Rel + `"`,
		newer[:7], older[:7],
		"note: update " + n.Rel,
		"note: add " + n.Rel,
		"Test Author",
		`href="/n/` + n.Rel + `/history/` + newer + `"`,
		`action="/n/` + n.Rel + `/restore`,
		`name="rev" value="` + older + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("history page missing %q", want)
		}
	}
	if strings.Index(body, newer[:7]) > strings.Index(body, older[:7]) {
		t.Error("history commits are not newest first")
	}
	wantDate := gitOut(t, dir, "log", "-1", "--format=%cs")
	if !strings.Contains(body, wantDate) {
		t.Error("history page missing date")
	}
}

func TestHistoryDiffEscapesHTMLAndShowsChanges(t *testing.T) {
	s, st, _, dir := newHistoryServer(t)
	n := historyNote(t, st, "Note", []string{"alpha"}, "# Old\n\nold line\n<script>alert(1)</script>\n")
	updateHistoryNote(t, st, n.Rel, "Note", []string{"alpha"}, "# New\n\nnew line\n<b>bold</b>\n")
	head := gitOut(t, dir, "rev-parse", "HEAD")

	rec := do(t, s.Handler(), http.MethodGet, "/n/"+n.Rel+"/history/"+head, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<pre") {
		t.Fatalf("diff not rendered in pre:\n%s", body)
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("diff HTML was not escaped")
	}
	for _, want := range []string{
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"new line",
		"old line",
		`class="diff-add"`,
		`class="diff-del"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("diff page missing %q", want)
		}
	}
}

func TestHistoryDiffInvalidRevRejected(t *testing.T) {
	s, st, _, _ := newHistoryServer(t)
	n := historyNote(t, st, "Note", []string{"alpha"}, "body\n")
	h := s.Handler()
	for _, rev := range []string{"-p", "--output=/tmp/x", "abc", "zzzz", strings.Repeat("a", 41)} {
		rec := do(t, h, http.MethodGet, "/n/"+n.Rel+"/history/"+url.PathEscape(rev), "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("rev %q: status %d, want 404", rev, rec.Code)
		}
	}
	// A valid-looking hex revision that does not exist.
	rec := do(t, h, http.MethodGet, "/n/"+n.Rel+"/history/deadbeef", "", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown rev: status %d, want 404", rec.Code)
	}
}

func TestRestoreCreatesNewCommitWithOldContentAndRedirects(t *testing.T) {
	s, st, _, dir := newHistoryServer(t)
	n := historyNote(t, st, "Old Title", []string{"alpha"}, "# Old\n\nold body\n")
	oldRev := gitOut(t, dir, "rev-parse", "HEAD")
	cur := updateHistoryNote(t, st, n.Rel, "New Title", []string{"beta"}, "# New\n\nnew body\n")
	headBefore := gitOut(t, dir, "rev-parse", "HEAD")
	countBefore := gitOut(t, dir, "rev-list", "--count", "HEAD")

	form := url.Values{
		"rev":     {oldRev},
		"updated": {cur.Updated.Format(time.RFC3339)},
	}
	rec := do(t, s.Handler(), http.MethodPost, "/n/"+n.Rel+"/restore?author=human",
		"", strings.NewReader(form.Encode()), map[string]string{
			"Origin":       "http://127.0.0.1:7777",
			"Content-Type": "application/x-www-form-urlencoded",
		})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/n/"+n.Rel+"?author=human" {
		t.Fatalf("Location = %q", loc)
	}

	got, err := st.ReadActor(store.Human, n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Old Title" || len(got.Tags) != 1 || got.Tags[0] != "alpha" || string(got.Body) != "# Old\n\nold body\n" {
		t.Fatalf("restored note = %+v", got)
	}
	headAfter := gitOut(t, dir, "rev-parse", "HEAD")
	if headAfter == headBefore || headAfter == oldRev {
		t.Fatal("restore did not create a new commit")
	}
	countAfter := gitOut(t, dir, "rev-list", "--count", "HEAD")
	if countAfter == countBefore {
		t.Fatal("commit count did not grow")
	}
	if !strings.Contains(gitOut(t, dir, "log", "--all", "--format=%H"), oldRev) {
		t.Fatal("old history was lost")
	}
}

func TestRestoreStaleRefused(t *testing.T) {
	s, st, _, dir := newHistoryServer(t)
	n := historyNote(t, st, "Old Title", []string{"alpha"}, "old body\n")
	oldRev := gitOut(t, dir, "rev-parse", "HEAD")
	updateHistoryNote(t, st, n.Rel, "New Title", []string{"beta"}, "new body\n")
	headBefore := gitOut(t, dir, "rev-parse", "HEAD")

	form := url.Values{
		"rev":     {oldRev},
		"updated": {time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)},
	}
	rec := do(t, s.Handler(), http.MethodPost, "/n/"+n.Rel+"/restore", "",
		strings.NewReader(form.Encode()), map[string]string{
			"Origin":       "http://127.0.0.1:7777",
			"Content-Type": "application/x-www-form-urlencoded",
		})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409: %s", rec.Code, rec.Body.String())
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD"); got != headBefore {
		t.Fatal("stale restore modified history")
	}
	got, err := st.ReadActor(store.Human, n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "New Title" {
		t.Fatalf("stale restore changed title to %q", got.Title)
	}
}

func TestHistoryLinkOnViewPage(t *testing.T) {
	rel := "human/2026/12/2026-12-12-t.md"
	h := newTestServer(testNote(rel, "alpha", "T", "# T\n\nbody")).Handler()
	rec := do(t, h, http.MethodGet, "/n/"+rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/n/` + rel + `/history"`,
		`href="/n/` + rel + `/edit"`,
		`action="/n/` + rel + `/delete"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("view page missing %q", want)
		}
	}
}

func TestNoteUnderHistoryDirectoryStillRenders(t *testing.T) {
	rel := "human/history/2026-12-12-t.md"
	h := newTestServer(testNote(rel, "alpha", "History Dir Note", "# T\n\nbody")).Handler()
	rec := do(t, h, http.MethodGet, "/n/"+rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "History Dir Note") {
		t.Fatal("note under history/ directory did not render")
	}
}

func TestParseDiffContentLinesStartingPlusMinus(t *testing.T) {
	diff := "diff --git a/x b/x\n" +
		"--- a/x\n" +
		"+++ b/x\n" +
		"@@ -1,2 +1,2 @@\n" +
		"---bar\n" +
		"+++foo\n"
	lines := parseDiff(diff)
	var add, del *diffLine
	for i := range lines {
		switch lines[i].Class {
		case "diff-add":
			add = &lines[i]
		case "diff-del":
			del = &lines[i]
		}
	}
	if add == nil || add.Sign != "+" || add.Text != "++foo" {
		t.Fatalf("add line = %+v, want sign + text ++foo", add)
	}
	if del == nil || del.Sign != "-" || del.Text != "--bar" {
		t.Fatalf("del line = %+v, want sign - text --bar", del)
	}
	if lines[1].Class != "diff-meta" || lines[2].Class != "diff-meta" {
		t.Fatalf("file headers should stay meta: %+v %+v", lines[1], lines[2])
	}
}

func TestRestoreRejectsRevisionWithoutTags(t *testing.T) {
	s, st, repo, dir := newHistoryServer(t)
	rel := "human/2026/12/2026-12-12-legacy.md"
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("legacy body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := repo.Commit([]string{rel}, "note: add legacy"); err != nil {
		t.Fatal(err)
	}
	legacyRev := gitOut(t, dir, "rev-parse", "HEAD")
	cur, err := st.ReadActor(store.Human, rel)
	if err != nil {
		t.Fatal(err)
	}
	title := "Tagged"
	cur, err = st.Update(store.WriteOpts{
		Actor: store.Human, IfUpdated: cur.Updated, Tags: []string{"alpha"}, Title: &title,
	}, rel, []byte("tagged body\n"))
	if err != nil {
		t.Fatal(err)
	}
	headBefore := gitOut(t, dir, "rev-parse", "HEAD")

	form := url.Values{
		"rev":     {legacyRev},
		"updated": {cur.Updated.Format(time.RFC3339)},
	}
	rec := do(t, s.Handler(), http.MethodPost, "/n/"+rel+"/restore", "",
		strings.NewReader(form.Encode()), map[string]string{
			"Origin":       "http://127.0.0.1:7777",
			"Content-Type": "application/x-www-form-urlencoded",
		})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD"); got != headBefore {
		t.Fatal("rejected restore modified history")
	}
	got, err := st.ReadActor(store.Human, rel)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Tagged" || len(got.Tags) != 1 || got.Tags[0] != "alpha" {
		t.Fatalf("rejected restore changed note: %+v", got)
	}
}

func TestHistoryPagesDoNotUseNotePageLayout(t *testing.T) {
	s, st, _, dir := newHistoryServer(t)
	n := historyNote(t, st, "Note", []string{"alpha"}, "# Old\n\nbody\n")
	updateHistoryNote(t, st, n.Rel, "Note", []string{"alpha"}, "# New\n\nupdated\n")
	head := gitOut(t, dir, "rev-parse", "HEAD")
	h := s.Handler()

	for _, path := range []string{
		"/n/" + n.Rel + "/history",
		"/n/" + n.Rel + "/history/" + head,
	} {
		rec := do(t, h, http.MethodGet, path, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "note-page") {
			t.Errorf("%s: non-note page must not carry note-page class", path)
		}
		if strings.Contains(body, "toc-closed") {
			t.Errorf("%s: non-note page must not carry toc-closed class", path)
		}
	}

	rec := do(t, h, http.MethodGet, "/n/"+n.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("note view: status %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, "note-page") {
		t.Error("note view must keep note-page class")
	}
}

func TestHistoryMissingOrUnsafeNoteIs404(t *testing.T) {
	s, st, _, _ := newHistoryServer(t)
	n := historyNote(t, st, "Note", []string{"alpha"}, "body\n")
	h := s.Handler()
	for _, target := range []string{
		"/n/human/2026/12/nope.md/history",
		"/n/%2e%2e/escape.md/history",
		"/n/" + n.Rel + "/history/not-hex",
	} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", target, rec.Code)
		}
	}
}

func TestHistoryUntrackedNoteShowsEmptyState(t *testing.T) {
	s, _, _, dir := newHistoryServer(t)
	rel := "human/2026/12/2026-12-12-untracked.md"
	note := testNote(rel, "alpha", "Untracked", "body\n")
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, note.Format(), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := do(t, s.Handler(), http.MethodGet, "/n/"+rel+"/history", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.ToLower(rec.Body.String()), "no history") {
		t.Errorf("expected empty state, got:\n%s", rec.Body.String())
	}
}
