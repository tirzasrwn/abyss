package cli

import (
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func withNow(t *testing.T, at time.Time) {
	t.Helper()
	old := nowFunc
	nowFunc = func() time.Time { return at }
	t.Cleanup(func() { nowFunc = old })
}

func noteCount(t *testing.T, repoDir string) int {
	t.Helper()
	notes, err := store.ListNotes(repoDir)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	return len(notes)
}

func TestNewWithTemplate(t *testing.T) {
	f := newFixture(t)
	withNow(t, time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))

	code, out, errs := runCLI(t, nil, "new", "--template", "laporan", "--tag", "laporan", "--title", "Laporan X")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	if !strings.HasPrefix(rel, "agent/2026/12/2026-12-15-") {
		t.Fatalf("rel %q", rel)
	}
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	body := string(n.Body)
	for _, want := range []string{"# Laporan X", "2026-12-15", "## Ringkasan"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if strings.Contains(body, "{{") {
		t.Errorf("placeholder left in body: %q", body)
	}
	if n.Created.Format("2006-01-02") != "2026-12-15" {
		t.Errorf("created %s", n.Created.Format(time.RFC3339))
	}
}

func TestNewRejectsUnknownTemplate(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{
		{"new", "--template", "nope", "--tag", "demo", "--title", "x"},
		{"new", "--template=", "--tag", "demo", "--title", "x"},
	} {
		code, out, errs := runCLI(t, nil, args...)
		if code == 0 {
			t.Fatalf("%v: code 0", args)
		}
		if out != "" {
			t.Fatalf("%v: stdout %q", args, out)
		}
		for _, want := range []string{"insiden", "laporan", "cheatsheet", "brd"} {
			if !strings.Contains(errs, want) {
				t.Errorf("%v: stderr %q missing %q", args, errs, want)
			}
		}
	}
	if got := noteCount(t, f.repoDir); got != 0 {
		t.Fatalf("notes created: %d", got)
	}
}

func TestNewRejectsTemplateWithBodySource(t *testing.T) {
	f := newFixture(t)
	cases := [][]string{
		{"new", "--template", "laporan", "--tag", "demo", "--title", "x", "--file", "-"},
		{"new", "--template", "laporan", "--tag", "demo", "--title", "x"},
	}
	for _, args := range cases {
		code, out, errs := runCLI(t, strings.NewReader("explicit body"), args...)
		if code != 2 {
			t.Fatalf("%v: code %d, stderr %q", args, code, errs)
		}
		if out != "" {
			t.Fatalf("%v: stdout %q", args, out)
		}
		if !strings.Contains(errs, "--template") || !strings.Contains(errs, "--file") && !strings.Contains(errs, "stdin") {
			t.Errorf("%v: stderr %q", args, errs)
		}
	}
	if got := noteCount(t, f.repoDir); got != 0 {
		t.Fatalf("notes created: %d", got)
	}
}

func TestNewTemplateRequiresTitle(t *testing.T) {
	f := newFixture(t)
	for _, title := range []string{"", "   "} {
		code, out, errs := runCLI(t, nil, "new", "--template", "laporan", "--tag", "demo", "--title", title)
		if code != 2 {
			t.Fatalf("title %q: code %d, stderr %q", title, code, errs)
		}
		if out != "" {
			t.Fatalf("title %q: stdout %q", title, out)
		}
		if !strings.Contains(errs, "--title") {
			t.Errorf("title %q: stderr %q", title, errs)
		}
	}
	if got := noteCount(t, f.repoDir); got != 0 {
		t.Fatalf("notes created: %d", got)
	}
}

func TestNewWithoutTemplateStillAllowsEmptyNote(t *testing.T) {
	f := newFixture(t)
	code, out, errs := runCLI(t, nil, "new", "--tag", "demo")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	rel := strings.TrimSuffix(out, "\n")
	n, err := store.Parse(rel, []byte(f.read(rel)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(n.Body) != 0 {
		t.Fatalf("body %q", n.Body)
	}
}

func TestNewHelpListsTemplates(t *testing.T) {
	code, out, _ := runCLI(t, nil, "new", "-h")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"--template", "insiden", "laporan", "cheatsheet", "brd"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q: %q", want, out)
		}
	}
}
