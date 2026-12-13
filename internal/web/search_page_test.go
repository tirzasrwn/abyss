package web

import (
	"net/http"
	"strings"
	"testing"
)

// The no-JS page keeps server-rendered hits; the script replaces the list only
// once it finds #search-live.
func TestSearchPageKeepsServerHitsForNoJS(t *testing.T) {
	h := newTestServer(
		testNote("agent/2026/12/2026-12-12-cache.md", "infra", "Redis cache", "We use redis for the cache layer."),
	).Handler()

	rec := do(t, h, http.MethodGet, "/search?q=redis", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	asset := do(t, h, http.MethodGet, "/static/search.js", "", nil, nil)
	if asset.Code != http.StatusOK {
		t.Fatalf("search.js status %d", asset.Code)
	}
	if !strings.Contains(asset.Body.String(), "/search.json?q=") {
		t.Errorf("search.js does not call /search.json")
	}

	body := rec.Body.String()
	for _, want := range []string{
		`id="search-static"`,
		`id="search-live"`,
		`<mark>redis</mark> for the cache`,
		`Redis cache`,
		`/static/search.js?v=`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("search page missing %q", want)
		}
	}
}
