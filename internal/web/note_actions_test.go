package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestNoteActionsInHeaderAboveBody(t *testing.T) {
	h := newTestServer(testNote("human/2026/12/2026-12-12-t.md", "alpha", "T", "# T\n\nbody")).Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/2026-12-12-t.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	deleteAt := strings.Index(body, `action="/n/human/2026/12/2026-12-12-t.md/delete"`)
	noteBody := strings.Index(body, `class="note-body"`)
	if deleteAt < 0 || noteBody < 0 || deleteAt > noteBody {
		t.Fatalf("delete action must render in the header (delete=%d body=%d)", deleteAt, noteBody)
	}
	if strings.Contains(body, "confirm") {
		t.Fatal("delete must not ask for confirmation")
	}
	if strings.Contains(body, "← all notes") {
		t.Fatal("back link must be gone")
	}
}
