package web

import (
	"net/http"
	"regexp"
	"testing"
	"time"
)

func TestListsShowUpdatedTime(t *testing.T) {
	note := testNote("human/2026/12/a.md", "web-ui", "A", "x")
	note.Updated = time.Date(2026, 12, 13, 9, 41, 0, 0, time.UTC)
	h := newTestServer(note).Handler()
	re := regexp.MustCompile(`2026-12-13 09:41`)

	for _, target := range []string{"/", "/tags/web-ui"} {
		rec := do(t, h, http.MethodGet, target, "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, rec.Code)
		}
		if !re.MatchString(rec.Body.String()) {
			t.Errorf("%s: missing updated time", target)
		}
	}
}
