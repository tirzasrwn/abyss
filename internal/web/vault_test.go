package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/store"
	"abyss/internal/vault"
)

func newVaultServer(t *testing.T) (*Server, string) {
	t.Helper()
	repoDir := t.TempDir()
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}
	if err := gitx.Init(repoDir, "", id, nil); err != nil {
		t.Fatal(err)
	}
	repo, err := gitx.Open(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	repo.Ident = id
	st, err := store.Open(repoDir, repo)
	if err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{Addr: "127.0.0.1:7777"}, st, repo, nil)
	s.searchFn = simpleSearch
	s.Vault = vault.Open(repoDir, repo)
	return s, repoDir
}

func testMeta() vault.Meta {
	return vault.Meta{Version: 1, KDF: "pbkdf2-sha256", Iter: 600000,
		Salt:  base64.StdEncoding.EncodeToString(make([]byte, 16)),
		Check: vault.Check{Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)), CT: "AAAA"}}
}

func testEnvelope() vault.Envelope {
	return vault.Envelope{Version: 1, Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)), CT: "AAAA"}
}

func postJSON(t *testing.T, s *Server, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Origin", "http://127.0.0.1:7777")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestVaultMetaEmpty(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault/meta", "", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"exists":false`) {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestVaultSetupAndMeta(t *testing.T) {
	s, repo := newVaultServer(t)
	resp := postJSON(t, s, "/vault/setup", testMeta())
	if resp.Code != http.StatusOK {
		t.Fatalf("setup status = %d", resp.Code)
	}
	if _, err := os.Stat(filepath.Join(repo, vault.Dir, vault.MetaName)); err != nil {
		t.Fatalf("meta missing: %v", err)
	}
	rec := do(t, s.Handler(), http.MethodGet, "/vault/meta", "", nil, nil)
	if !strings.Contains(rec.Body.String(), `"exists":true`) {
		t.Fatalf("meta = %q", rec.Body.String())
	}
	resp = postJSON(t, s, "/vault/setup", testMeta())
	if resp.Code != http.StatusConflict {
		t.Fatalf("second setup status = %d, want 409", resp.Code)
	}
}

func TestVaultSetupRejectsUnknownFields(t *testing.T) {
	s, repo := newVaultServer(t)
	body := map[string]any{
		"version": 1, "kdf": "pbkdf2-sha256", "iter": 600000,
		"salt":       base64.StdEncoding.EncodeToString(make([]byte, 16)),
		"check":      map[string]string{"nonce": base64.StdEncoding.EncodeToString(make([]byte, 12)), "ct": "AAAA"},
		"passphrase": "must-not-arrive",
	}
	resp := postJSON(t, s, "/vault/setup", body)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.Code)
	}
	if _, err := os.Stat(filepath.Join(repo, vault.Dir, vault.MetaName)); !os.IsNotExist(err) {
		t.Fatalf("vault written despite unknown field: %v", err)
	}
}

func TestVaultBlobPutDelete(t *testing.T) {
	s, _ := newVaultServer(t)
	if resp := postJSON(t, s, "/vault/setup", testMeta()); resp.Code != http.StatusOK {
		t.Fatalf("setup status = %d", resp.Code)
	}
	id := strings.Repeat("a", 32)
	env := testEnvelope()
	req := newJSONRequest(t, http.MethodPut, "/vault/notes/"+id, map[string]any{"prev": "", "envelope": env})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}

	got := do(t, s.Handler(), http.MethodGet, "/vault/notes/"+id, "", nil, nil)
	if got.Code != http.StatusOK {
		t.Fatalf("blob status = %d", got.Code)
	}
	var blob struct {
		ID       string         `json:"id"`
		Prev     string         `json:"prev"`
		Envelope vault.Envelope `json:"envelope"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &blob); err != nil {
		t.Fatal(err)
	}
	if blob.ID != id || blob.Prev == "" || blob.Envelope.CT != "AAAA" {
		t.Fatalf("blob = %+v", blob)
	}

	env.CT = "BBBB"
	req = newJSONRequest(t, http.MethodPut, "/vault/notes/"+id, map[string]any{"prev": blob.Prev, "envelope": env})
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d", rec.Code)
	}
	req = newJSONRequest(t, http.MethodPut, "/vault/notes/"+id, map[string]any{"prev": blob.Prev, "envelope": env})
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale status = %d, want 409", rec.Code)
	}

	got = do(t, s.Handler(), http.MethodGet, "/vault/notes/"+id, "", nil, nil)
	if err := json.Unmarshal(got.Body.Bytes(), &blob); err != nil {
		t.Fatal(err)
	}
	resp := postJSON(t, s, "/vault/notes/"+id+"/delete", map[string]string{"prev": blob.Prev})
	if resp.Code != http.StatusOK {
		t.Fatalf("delete status = %d", resp.Code)
	}
	if got := do(t, s.Handler(), http.MethodGet, "/vault/notes/"+id, "", nil, nil); got.Code != http.StatusNotFound {
		t.Fatalf("after delete status = %d", got.Code)
	}
}

func TestVaultNoStoreOnEveryRoute(t *testing.T) {
	s, _ := newVaultServer(t)
	for _, target := range []string{"/vault/meta", "/vault/notes"} {
		rec := do(t, s.Handler(), http.MethodGet, target, "", nil, nil)
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s Cache-Control = %q", target, got)
		}
	}
	rec := do(t, s.Handler(), http.MethodPost, "/vault/render", "127.0.0.1:7777", strings.NewReader(`{"body":"# Hi"}`), map[string]string{"Origin": "http://127.0.0.1:7777"})
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("render Cache-Control = %q", got)
	}
}

func TestVaultRenderIsStateless(t *testing.T) {
	s, repo := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodPost, "/vault/render", "127.0.0.1:7777", strings.NewReader(`{"body":"# Hi"}`), map[string]string{"Origin": "http://127.0.0.1:7777"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1") {
		t.Fatalf("render status=%d body=%q", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repo, vault.Dir)); !os.IsNotExist(err) {
		t.Fatalf("render created private/: %v", err)
	}
}

func TestVaultPrivateContentNotInExistingRoutes(t *testing.T) {
	s, repo := newVaultServer(t)
	if err := os.MkdirAll(filepath.Join(repo, vault.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := "PRIVATE-SENTINEL"
	if err := os.WriteFile(filepath.Join(repo, vault.Dir, strings.Repeat("b", 32)+vault.NoteExt), []byte("needle "+sentinel), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/search?q=needle", "/search.json?q=needle", "/tags", "/graph"} {
		rec := do(t, s.Handler(), http.MethodGet, target, "", nil, nil)
		if strings.Contains(rec.Body.String(), sentinel) {
			t.Fatalf("%s leaked the private sentinel", target)
		}
	}
}

func newJSONRequest(t *testing.T, method, target string, body any) *http.Request {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, target, strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Origin", "http://127.0.0.1:7777")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestVaultPageRendersShell(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`id="vault-app"`, `/static/vault.js?`, `href="/vault"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestVaultEditorPageHasFields(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault", "", nil, nil)
	body := rec.Body.String()
	for _, want := range []string{`id="note-form"`, `id="title"`, `id="tag-editor"`, `id="body"`, `id="preview"`, `id="vault-save"`, `id="vault-cancel"`, `id="vault-note-edit"`, `id="vault-note-delete"`, `id="vault-new"`, `id="vault-lock"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func seedPublicNote(t *testing.T, s *Server, actor store.Actor, title, tag, body string) store.Note {
	t.Helper()
	n, err := s.Store.Create(store.CreateOpts{
		Tags: []string{tag}, Title: title, Body: []byte(body), Actor: actor, Now: s.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := s.Store.ReadActor(store.Human, n.Rel)
	if err != nil {
		t.Fatal(err)
	}
	return reloaded
}

func TestVaultSourceReturnsPublicNote(t *testing.T) {
	s, _ := newVaultServer(t)
	n := seedPublicNote(t, s, store.Human, "Source Note", "topic", "# Source\n\nbody")
	rec := do(t, s.Handler(), http.MethodGet, "/vault/source/"+n.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Rel    string   `json:"rel"`
		Title  string   `json:"title"`
		Tags   []string `json:"tags"`
		Body   string   `json:"body"`
		Author string   `json:"author"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Rel != n.Rel || got.Title != "Source Note" || len(got.Tags) != 1 || got.Tags[0] != "topic" || got.Author != "human" || !strings.Contains(got.Body, "body") {
		t.Fatalf("source = %+v", got)
	}
}

func TestVaultSourceRejectsUnsafeRef(t *testing.T) {
	s, _ := newVaultServer(t)
	for _, target := range []string{"/vault/source/private/x.md", "/vault/source/human/does-not-exist.md"} {
		rec := do(t, s.Handler(), http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", target, rec.Code)
		}
	}
}

func TestVaultSourceDeleteStaleGuard(t *testing.T) {
	s, _ := newVaultServer(t)
	n := seedPublicNote(t, s, store.Human, "Delete Me", "topic", "# D\n")
	resp := postJSON(t, s, "/vault/source/delete", map[string]any{"rel": n.Rel, "updated": n.Updated.Add(time.Hour)})
	if resp.Code != http.StatusConflict {
		t.Fatalf("stale delete status = %d, want 409", resp.Code)
	}
	if _, err := s.Store.ReadActor(store.Human, n.Rel); err != nil {
		t.Fatalf("stale delete removed the note: %v", err)
	}
	resp = postJSON(t, s, "/vault/source/delete", map[string]any{"rel": n.Rel, "updated": n.Updated})
	if resp.Code != http.StatusOK {
		t.Fatalf("delete status = %d: %s", resp.Code, resp.Body.String())
	}
}

func TestVaultPublishCreatesNote(t *testing.T) {
	s, _ := newVaultServer(t)
	resp := postJSON(t, s, "/vault/publish", map[string]any{
		"author": "agent", "title": "Published", "tags": []string{}, "body": "# Published\n",
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("publish status = %d: %s", resp.Code, resp.Body.String())
	}
	var got struct {
		Rel string `json:"rel"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Rel, "agent/") {
		t.Fatalf("rel = %q", got.Rel)
	}
	n, err := s.Store.ReadActor(store.Human, got.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "untagged" || string(n.Body) != "# Published\n" || n.Author != store.Agent {
		t.Fatalf("published note = %+v", n)
	}
}

func TestVaultPublishRejectsBadAuthor(t *testing.T) {
	s, _ := newVaultServer(t)
	resp := postJSON(t, s, "/vault/publish", map[string]any{"author": "root", "title": "X", "tags": []string{"a"}, "body": "x"})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.Code)
	}
}

func TestNotePageHasMakePrivateLink(t *testing.T) {
	s, _ := newVaultServer(t)
	n := seedPublicNote(t, s, store.Human, "Move Me", "topic", "# Move\n")
	rec := do(t, s.Handler(), http.MethodGet, "/n/"+n.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `href="/vault?move=`+strings.ReplaceAll(n.Rel, "/", "%2f")+`"`) {
		t.Fatalf("missing make-private link in %s", rec.Body.String())
	}
}

func TestVaultSetupSyncFailureMessages(t *testing.T) {
	s, repo := newVaultServer(t)
	s.SyncFn = func(context.Context) error { return errors.New("remote unreachable") }
	resp := postJSON(t, s, "/vault/setup", testMeta())
	if resp.Code != http.StatusServiceUnavailable || !strings.Contains(resp.Body.String(), "remote unreachable") {
		t.Fatalf("offline status=%d body=%q", resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repo, vault.Dir, vault.MetaName)); !os.IsNotExist(err) {
		t.Fatal("vault written despite failed sync")
	}
	s.SyncFn = func(context.Context) error {
		return &gitx.ConflictError{Files: []string{"private/vault.json"}}
	}
	resp = postJSON(t, s, "/vault/setup", testMeta())
	if resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "private/vault.json") {
		t.Fatalf("conflict status=%d body=%q", resp.Code, resp.Body.String())
	}
}

func TestVaultRoutesDisabledWithoutVault(t *testing.T) {
	s := newTestServer()
	h := s.Handler()
	cases := []struct {
		method, target, body string
	}{
		{http.MethodGet, "/vault", ""},
		{http.MethodGet, "/vault/meta", ""},
		{http.MethodPost, "/vault/setup", "{}"},
		{http.MethodGet, "/vault/notes", ""},
		{http.MethodGet, "/vault/notes/" + strings.Repeat("a", 32), ""},
		{http.MethodPut, "/vault/notes/" + strings.Repeat("a", 32), "{}"},
		{http.MethodPost, "/vault/notes/" + strings.Repeat("a", 32) + "/delete", "{}"},
		{http.MethodGet, "/vault/source/human/x.md", ""},
		{http.MethodPost, "/vault/source/delete", "{}"},
		{http.MethodPost, "/vault/publish", "{}"},
		{http.MethodPost, "/vault/render", `{"body":"# x"}`},
		{http.MethodPost, "/vault/rekey", "{}"},
	}
	for _, tc := range cases {
		rec := do(t, h, tc.method, tc.target, "127.0.0.1:7777", strings.NewReader(tc.body), map[string]string{"Origin": "http://127.0.0.1:7777"})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want 404", tc.method, tc.target, rec.Code)
		}
	}
}

func TestVaultSourceDeleteRequiresUpdated(t *testing.T) {
	s, _ := newVaultServer(t)
	n := seedPublicNote(t, s, store.Human, "Keep Me", "topic", "# K\n")
	resp := postJSON(t, s, "/vault/source/delete", map[string]any{"rel": n.Rel})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.Code)
	}
	if _, err := s.Store.ReadActor(store.Human, n.Rel); err != nil {
		t.Fatalf("note deleted without updated guard: %v", err)
	}
}

func TestVaultNotesExposesPrevForBroken(t *testing.T) {
	s, repo := newVaultServer(t)
	if err := os.MkdirAll(filepath.Join(repo, vault.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("c", 32)
	if err := s.Vault.Put(id, testEnvelope(), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, vault.Dir, id+vault.NoteExt), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := do(t, s.Handler(), http.MethodGet, "/vault/notes", "", nil, nil)
	var blobs []vault.Blob
	if err := json.Unmarshal(rec.Body.Bytes(), &blobs); err != nil {
		t.Fatal(err)
	}
	if len(blobs) != 1 || blobs[0].ID != id || len(blobs[0].Prev) != 64 {
		t.Fatalf("blobs = %+v", blobs)
	}
	if got := do(t, s.Handler(), http.MethodGet, "/vault/notes/"+id, "", nil, nil); got.Code != http.StatusBadRequest {
		t.Fatalf("broken blob status = %d", got.Code)
	}
	resp := postJSON(t, s, "/vault/notes/"+id+"/delete", map[string]string{"prev": blobs[0].Prev})
	if resp.Code != http.StatusOK {
		t.Fatalf("delete broken status = %d: %s", resp.Code, resp.Body.String())
	}
}

func TestVaultPublishValidation(t *testing.T) {
	s, _ := newVaultServer(t)
	resp := postJSON(t, s, "/vault/publish", map[string]any{"author": "human", "title": "T", "tags": []string{"", "  "}, "body": "x"})
	if resp.Code != http.StatusOK {
		t.Fatalf("blank tags status = %d: %s", resp.Code, resp.Body.String())
	}
	var got struct {
		Rel string `json:"rel"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	n, err := s.Store.ReadActor(store.Human, got.Rel)
	if err != nil || len(n.Tags) != 1 || n.Tags[0] != "untagged" {
		t.Fatalf("tags = %v err=%v", n.Tags, err)
	}
	resp = postJSON(t, s, "/vault/publish", map[string]any{"author": "human", "title": "   ", "tags": []string{"a"}, "body": "x"})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("blank title status = %d, want 400", resp.Code)
	}
}

func TestVaultSetupRejectsTrailingJSON(t *testing.T) {
	s, repo := newVaultServer(t)
	meta, _ := json.Marshal(testMeta())
	body := string(meta) + `{"passphrase":"smuggled"}`
	rec := do(t, s.Handler(), http.MethodPost, "/vault/setup", "127.0.0.1:7777", strings.NewReader(body), map[string]string{"Origin": "http://127.0.0.1:7777"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("trailing JSON status = %d, want 400", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(repo, vault.Dir, vault.MetaName)); !os.IsNotExist(err) {
		t.Fatal("vault written despite trailing JSON")
	}
}

func TestVaultNotePagesServeShell(t *testing.T) {
	s, _ := newVaultServer(t)
	id := strings.Repeat("a", 32)
	for _, target := range []string{"/vault/n/" + id, "/vault/n/" + id + "/edit"} {
		rec := do(t, s.Handler(), http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="vault-app"`) {
			t.Fatalf("%s status=%d", target, rec.Code)
		}
	}
	rec := do(t, s.Handler(), http.MethodGet, "/vault/n/not-an-id", "", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad id status = %d, want 404", rec.Code)
	}
}

func TestVaultNewPageServesShell(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault/new", "", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "editor-page") {
		t.Fatalf("status=%d body missing editor-page", rec.Code)
	}
}

func TestVaultRekey(t *testing.T) {
	s, _ := newVaultServer(t)
	if resp := postJSON(t, s, "/vault/setup", testMeta()); resp.Code != http.StatusOK {
		t.Fatalf("setup status = %d", resp.Code)
	}
	id := strings.Repeat("a", 32)
	blob := map[string]any{"prev": "", "envelope": testEnvelope()}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, newJSONRequest(t, http.MethodPut, "/vault/notes/"+id, blob))
	if rec.Code != http.StatusOK {
		t.Fatalf("put status=%d", rec.Code)
	}
	newMeta := testMeta()
	newMeta.Iter = 700000
	newEnv := testEnvelope()
	newEnv.CT = "BBBB"
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, newJSONRequest(t, http.MethodPost, "/vault/rekey", map[string]any{
		"meta":  newMeta,
		"notes": []map[string]any{{"id": id, "envelope": newEnv}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("rekey status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("rekey Cache-Control = %q", got)
	}
	metaRec := do(t, s.Handler(), http.MethodGet, "/vault/meta", "", nil, nil)
	if !strings.Contains(metaRec.Body.String(), "700000") {
		t.Fatalf("meta not updated: %s", metaRec.Body.String())
	}
	blobRec := do(t, s.Handler(), http.MethodGet, "/vault/notes/"+id, "", nil, nil)
	if !strings.Contains(blobRec.Body.String(), "BBBB") {
		t.Fatalf("blob not updated: %s", blobRec.Body.String())
	}
}

func TestVaultChangePassphraseFormPresent(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault", "", nil, nil)
	body := rec.Body.String()
	for _, want := range []string{`id="vault-change-pass"`, `id="vault-change-form"`, `id="change-old"`, `id="change-new"`, `id="change-confirm"`, `id="vault-change-cancel"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestVaultChangePassphrasePage(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault/change-passphrase", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}
