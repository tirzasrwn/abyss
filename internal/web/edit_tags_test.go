package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestEditFormPrefillsTags(t *testing.T) {
	h := newTestServer(testNote("human/2026/12/2026-12-12-t.md", "alpha", "T", "body")).Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-t.md/edit", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	// The visible input keeps the value so the form still submits without JS.
	if !strings.Contains(body, `id="tag-input"`) || !strings.Contains(body, `value="alpha"`) {
		t.Fatalf("tags input not prefilled: %s", body)
	}
}
