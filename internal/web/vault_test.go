package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestVaultRoutesDisabledWithoutVault(t *testing.T) {
	s := newTestServer()
	rec := do(t, s.Handler(), http.MethodGet, "/vault/meta", "", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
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
	for _, want := range []string{`id="vault-title"`, `id="vault-tags"`, `id="vault-body"`, `id="vault-preview"`, `id="vault-save"`, `id="vault-delete"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
}
