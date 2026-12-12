package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestNoteActionsAboveBody(t *testing.T) {
	h := newTestServer(testNote("human/2026/12/2026-12-12-t.md", "alpha", "T", "# T\n\nbody")).Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-t.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	actions := strings.Index(body, `class="actions note-actions"`)
	noteBody := strings.Index(body, `class="note-body"`)
	if actions < 0 || noteBody < 0 || actions > noteBody {
		t.Fatalf("actions must render above the note body (actions=%d body=%d)", actions, noteBody)
	}
	if strings.Contains(body, "<footer") {
		t.Fatal("old footer actions still present")
	}
}
