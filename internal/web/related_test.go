package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestViewShowsBacklinksAndRelated(t *testing.T) {
	target := testNote("human/2026/12/2026-12-12-target.md", "infra", "Target Note", "self reference human/2026/12/2026-12-12-target.md")
	related := testNote("agent/2026/12/2026-12-12-related.md", "infra", "Related Note", "cache plan")
	backlink := testNote("agent/2026/12/2026-12-12-backlink.md", "web", "Backlink Note", "see human/2026/12/2026-12-12-target.md for details")

	h := newTestServer(target, related, backlink).Handler()
	rec := do(t, h, http.MethodGet, "/n/"+target.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	at := strings.Index(body, `class="note-related"`)
	if at < 0 {
		t.Fatalf("missing related section:\n%s", body)
	}
	section := body[at:]
	if !strings.Contains(section, "Backlinks") || !strings.Contains(section, "Related") {
		t.Fatalf("missing headings:\n%s", section)
	}
	if !strings.Contains(section, `href="/n/`+backlink.Rel+`"`) {
		t.Errorf("backlink link missing:\n%s", section)
	}
	if !strings.Contains(section, `href="/n/`+related.Rel+`"`) {
		t.Errorf("related link missing:\n%s", section)
	}
	if strings.Contains(section, target.Rel) || strings.Contains(section, `href="/n/`+target.Rel+`"`) {
		t.Errorf("target listed as its own backlink/related:\n%s", section)
	}
}

func TestViewRelatedPreservesAuthorFilter(t *testing.T) {
	target := testNote("human/2026/12/2026-12-12-target.md", "infra", "Target Note", "alpha")
	related := testNote("agent/2026/12/2026-12-12-related.md", "infra", "Related Note", "beta")
	backlink := testNote("agent/2026/12/2026-12-12-backlink.md", "web", "Backlink Note", target.Rel)

	h := newTestServer(target, related, backlink).Handler()
	rec := do(t, h, http.MethodGet, "/n/"+target.Rel+"?author=human", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, rel := range []string{related.Rel, backlink.Rel} {
		if !strings.Contains(body, `href="/n/`+rel+`?author=human"`) {
			t.Errorf("link for %s missing author filter:\n%s", rel, body)
		}
	}
}

func TestViewOmitsRelatedWhenNone(t *testing.T) {
	target := testNote("human/2026/12/2026-12-12-target.md", "lone", "Target Note", "alpha beta")
	h := newTestServer(target).Handler()
	rec := do(t, h, http.MethodGet, "/n/"+target.Rel, "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `class="note-related"`) {
		t.Errorf("empty related section rendered:\n%s", rec.Body.String())
	}
}
