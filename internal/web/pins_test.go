package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"abyss/internal/store"
)

func pinnedServer(t *testing.T, notes ...store.Note) (*Server, string) {
	t.Helper()
	s := newTestServer(notes...)
	s.PinsPath = filepath.Join(t.TempDir(), "pins.json")
	return s, s.PinsPath
}

func pinForm(tag, action, next string) map[string]string {
	return map[string]string{"tag": tag, "action": action, "next": next}
}

func TestHomeTagsPutsPinsFirstThenTopCounts(t *testing.T) {
	counts := []store.TagCount{
		{Tag: "big", Count: 9},
		{Tag: "medium", Count: 5},
		{Tag: "small", Count: 1},
	}
	got := homeTags(counts, []string{"small"}, 3)
	if len(got) != 3 || got[0].Tag != "small" || got[1].Tag != "big" || got[2].Tag != "medium" {
		t.Fatalf("order = %v, want small,big,medium", got)
	}
	// A pin whose tag vanished is skipped, and the cap holds.
	got = homeTags(counts, []string{"gone", "medium"}, 2)
	if len(got) != 2 || got[0].Tag != "medium" || got[1].Tag != "big" {
		t.Fatalf("order = %v, want medium,big", got)
	}
}

// TestPinnedTagsSortByCount: pins sit in front, but among themselves the
// busiest tag leads, not the one pinned last.
func TestPinnedTagsSortByCount(t *testing.T) {
	s, _ := pinnedServer(t,
		testNote("human/2026/12/a.md", "alpha", "A", "x"),
		testNote("human/2026/12/b.md", "beta", "B", "x"),
		testNote("human/2026/12/c.md", "beta", "C", "x"),
	)
	h := s.Handler()

	// Pin alpha first, then the busier beta.
	for _, tag := range []string{"alpha", "beta"} {
		rec := postForm(t, h, "/pin", pinForm(tag, "pin", "/"))
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("pin %s: status %d", tag, rec.Code)
		}
	}

	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	body := rec.Body.String()
	beta := strings.Index(body, `>beta `)
	alpha := strings.Index(body, `>alpha `)
	if beta < 0 || alpha < 0 || beta > alpha {
		t.Fatalf("pinned order wrong, want beta before alpha (beta=%d alpha=%d)", beta, alpha)
	}

	// Unpin beta and it leaves the file; the storage order stays pin time.
	rec = postForm(t, h, "/pin", pinForm("beta", "unpin", "/"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("unpin: status %d", rec.Code)
	}
	if got := s.readPins(); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("pins = %v, want [alpha]", got)
	}
}

func TestPinsCapAtFifteenAndIgnoreDuplicates(t *testing.T) {
	notes := make([]store.Note, 0, 16)
	for i := 0; i < 16; i++ {
		notes = append(notes, testNote(fmt.Sprintf("human/2026/12/n%02d.md", i), fmt.Sprintf("tag%02d", i), "N", "x"))
	}
	s, path := pinnedServer(t, notes...)
	h := s.Handler()

	for i := 0; i < 16; i++ {
		postForm(t, h, "/pin", pinForm(fmt.Sprintf("tag%02d", i), "pin", "/"))
	}
	pins := s.readPins()
	if len(pins) != MaxHomeTags {
		t.Fatalf("pins = %d, want %d", len(pins), MaxHomeTags)
	}
	// Re-pinning an existing tag is a no-op, not a duplicate.
	postForm(t, h, "/pin", pinForm("tag00", "pin", "/"))
	if got := s.readPins(); len(got) != MaxHomeTags {
		t.Fatalf("repin changed count to %d", len(got))
	}

	// The file is plain JSON next to the config, readable by hand.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pins: %v", err)
	}
	if !strings.Contains(string(raw), `"tags"`) {
		t.Fatalf("pins file shape: %s", raw)
	}
}

func TestPinRejectsBadInput(t *testing.T) {
	s, _ := pinnedServer(t, testNote("human/2026/12/a.md", "alpha", "A", "x"))
	h := s.Handler()

	for _, form := range []map[string]string{
		{"tag": "", "action": "pin"},
		{"tag": "alpha", "action": "toggle"},
	} {
		rec := postForm(t, h, "/pin", form)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("form %v: status %d, want 400", form, rec.Code)
		}
	}
}

func TestPinRedirectStaysLocal(t *testing.T) {
	cases := map[string]string{
		"/":                      "/",
		"/?page=2&author=agent":  "/?page=2&author=agent",
		"":                       "/",
		"https://evil.example/x": "/",
		"//evil.example/x":       "/",
		"/ok":                    "/ok",
		"relative/path":          "/",
	}
	for next, want := range cases {
		if got := backPath(next); got != want {
			t.Errorf("backPath(%q) = %q, want %q", next, got, want)
		}
	}
}

// TestTagsPageCarriesPinButtons pins where the buttons live: the tags page,
// with the pinned row marked and its button toggled to unpin.
func TestTagsPageCarriesPinButtons(t *testing.T) {
	s, path := pinnedServer(t,
		testNote("human/2026/12/a.md", "alpha", "A", "x"),
		testNote("human/2026/12/b.md", "beta", "B", "x"),
	)
	if err := os.WriteFile(path, []byte(`{"tags":["beta"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rec := do(t, h, http.MethodGet, "/tags", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`data-tag="beta" class="pinned"`,
		`name="action" value="unpin"`,
		`aria-pressed="true"`,
		`name="next" value="/tags"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("tags page missing %q", want)
		}
	}
	if !strings.Contains(body, `name="action" value="pin"`) {
		t.Error("unpinned tag has no pin form")
	}
}

func TestPinUnavailableWithoutPinsPath(t *testing.T) {
	h := newTestServer(testNote("human/2026/12/a.md", "alpha", "A", "x")).Handler()
	rec := postForm(t, h, "/pin", pinForm("alpha", "pin", "/"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
}

func notePinForm(rel, action, next string) map[string]string {
	return map[string]string{"rel": rel, "action": action, "next": next}
}

func TestPinNoteAndPinsPageKeepPinOrderAndSkipMissing(t *testing.T) {
	s, _ := pinnedServer(t,
		testNote("human/2026/12/a.md", "alpha", "A note", "x"),
		testNote("human/2026/12/b.md", "beta", "B note", "x"),
		testNote("human/2026/12/c.md", "gamma", "C note", "x"),
	)
	h := s.Handler()
	for _, rel := range []string{"human/2026/12/c.md", "human/2026/12/a.md"} {
		rec := postForm(t, h, "/pin-note", notePinForm(rel, "pin", "/"))
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("pin %s: status %d", rel, rec.Code)
		}
	}
	if got := s.readNotePins(); len(got) != 2 || got[0] != "human/2026/12/c.md" || got[1] != "human/2026/12/a.md" {
		t.Fatalf("note pins = %v", got)
	}
	if err := os.WriteFile(s.PinsPath, []byte(`{"tags":[],"notes":["human/2026/12/c.md","human/2026/12/gone.md","human/2026/12/a.md"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := do(t, h, http.MethodGet, "/pins", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pins status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Pinned notes") || strings.Contains(body, "B note") {
		t.Errorf("pins page body wrong")
	}
	c := strings.Index(body, "C note")
	a := strings.Index(body, "A note")
	if c < 0 || a < 0 || c > a {
		t.Errorf("pins page order wrong: c=%d a=%d", c, a)
	}
	if strings.Contains(body, `name="action" value="pin"`) {
		t.Error("pinned rows should show unpin action")
	}
	rec = postForm(t, h, "/pin-note", notePinForm("human/2026/12/c.md", "unpin", "/pins"))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/pins" {
		t.Fatalf("unpin redirect: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	got := s.readNotePins()
	if len(got) != 2 || got[0] != "human/2026/12/gone.md" || got[1] != "human/2026/12/a.md" {
		t.Fatalf("after unpin = %v", got)
	}
}

func TestHomeShowsNotePinToggleState(t *testing.T) {
	s, path := pinnedServer(t, testNote("human/2026/12/a.md", "alpha", "A note", "x"))
	if err := os.WriteFile(path, []byte(`{"tags":["alpha"],"notes":["human/2026/12/a.md"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rec := do(t, h, http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`action="/pin-note"`, `name="action" value="unpin"`, `aria-pressed="true"`, `class="pinned"`} {
		if !strings.Contains(body, want) {
			t.Errorf("home missing %q", want)
		}
	}
}

func TestNotePageHeaderShowsPinToggle(t *testing.T) {
	s, path := pinnedServer(t, testNote("human/2026/12/a.md", "alpha", "A note", "x"))
	if err := os.WriteFile(path, []byte(`{"tags":["alpha"],"notes":["human/2026/12/a.md"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rec := do(t, h, http.MethodGet, "/n/human/2026/12/a.md", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`action="/pin-note"`, `name="action" value="unpin"`, `class="icon-btn icon-pin"`, `aria-pressed="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("note page missing %q", want)
		}
	}
}

func TestNotePinKeepsTagPinsAndRejectsBadInput(t *testing.T) {
	s, path := pinnedServer(t, testNote("human/2026/12/a.md", "alpha", "A note", "x"))
	h := s.Handler()
	postForm(t, h, "/pin", pinForm("alpha", "pin", "/"))
	postForm(t, h, "/pin-note", notePinForm("human/2026/12/a.md", "pin", "/"))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"tags"`) || !strings.Contains(string(raw), `"notes"`) {
		t.Fatalf("pins file lost tags: %s", raw)
	}
	for _, form := range []map[string]string{
		{"rel": "../x.md", "action": "pin"},
		{"rel": "human/2026/12/a.md", "action": "toggle"},
	} {
		rec := postForm(t, h, "/pin-note", form)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("bad form %v: status %d, want 400", form, rec.Code)
		}
	}
}
