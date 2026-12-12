package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestHeaderSearchIsButtonlessAndHasQuickResults(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`id="quick-results"`, `name="q"`, `autocomplete="off"`} {
		if !strings.Contains(body, want) {
			t.Errorf("layout missing %s", want)
		}
	}
	if strings.Contains(body, `type="submit">search`) {
		t.Error("header search button must be gone")
	}
}
