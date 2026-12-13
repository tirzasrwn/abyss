package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"abyss/internal/config"
	"abyss/internal/gitx"
)

func filesServer(t *testing.T, root string) http.Handler {
	t.Helper()
	return New(config.Config{Addr: "127.0.0.1:7777"}, &fakeNotes{}, &gitx.Repo{Dir: root}, nil).Handler()
}

func writeRepoFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFilesServesImage(t *testing.T) {
	root := t.TempDir()
	data := []byte("\x89PNG\r\n\x1a\nfake")
	writeRepoFile(t, root, "agent/2026/12/shot.png", data)
	h := filesServer(t, root)

	rec := do(t, h, http.MethodGet, "/files/agent/2026/12/shot.png", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("content-type %q, want image/png", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, max-age=60" {
		t.Errorf("cache-control %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("x-content-type-options %q, want nosniff", got)
	}
	if rec.Body.String() != string(data) {
		t.Errorf("body mismatch: %q", rec.Body.String())
	}
}

func TestFilesRejectsSymlinkOutsideRepo(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "agent", "2026", "12", "leak.png")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	h := filesServer(t, root)

	rec := do(t, h, http.MethodGet, "/files/agent/2026/12/leak.png", "", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("symlink escape: status %d, body %q", rec.Code, rec.Body.String())
	}
}

func TestFilesRejectsTraversalAndMarkdown(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, root, "agent/2026/12/note.md", []byte("# note"))
	writeRepoFile(t, root, "agent/2026/12/shot.exe", []byte("MZ"))
	writeRepoFile(t, root, "docs/2026/12/x.png", []byte("png"))
	writeRepoFile(t, root, "foo.json", []byte("{}"))
	h := filesServer(t, root)

	for _, target := range []string{
		"/files/%2e%2e/%2e%2e/etc/passwd.png",
		"/files/agent/%2e%2e/secret.png",
		"/files/agent/2026/12/note.md",
		"/files/agent/2026/12/shot.exe",
		"/files/agent",
		"/files/agent/2026/12/missing.png",
		"/files/docs/2026/12/x.png",
		"/files/foo.json",
	} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", target, rec.Code)
		}
	}

	if _, ok := safeFileRef("/etc/passwd.png"); ok {
		t.Error("safeFileRef accepted an absolute path")
	}
	if _, ok := safeFileRef("agent/../x.png"); ok {
		t.Error("safeFileRef accepted a dot-dot segment")
	}
}

func TestFilesSvgGetsCSP(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, root, "human/2026/12/d.svg", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"))
	h := filesServer(t, root)

	rec := do(t, h, http.MethodGet, "/files/human/2026/12/d.svg", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("content-type %q, want image/svg+xml", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'" {
		t.Errorf("csp %q, want default-src 'none'", got)
	}
}

func TestFilesSupportsRange(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, root, "agent/2026/12/data.json", []byte(`{"a":1}`))
	h := filesServer(t, root)

	req := httptest.NewRequest(http.MethodGet, "/files/agent/2026/12/data.json", nil)
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Range", "bytes=1-3")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status %d, want 206", rec.Code)
	}
	if got := rec.Body.String(); got != `"a"` {
		t.Errorf("range body %q", got)
	}
}
