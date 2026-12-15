package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"abyss/internal/store"
)

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		in   string
		want time.Time
	}{
		{"2026-12-01T08:30:00+07:00", time.Date(2026, 12, 1, 1, 30, 0, 0, time.UTC)},
		{"2026-12-01", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{"24h", now.Add(-24 * time.Hour)},
		{"7d", now.Add(-7 * 24 * time.Hour)},
		{"1w", now.Add(-7 * 24 * time.Hour)},
		{"9999-12-31T23:59:59Z", time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := parseSince(tc.in, now)
		if err != nil {
			t.Fatalf("parseSince(%q): %v", tc.in, err)
		}
		if !got.Equal(tc.want) {
			t.Fatalf("parseSince(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{
		"", "nope", "0s", "-1h", "0d", "-1d", "0w", "1x", "d", "w", "2026-13-01",
		"999999999999999999d", "999999999999999999w", "200000d", "20001w", "2562048h",
	} {
		if got, err := parseSince(in, now); err == nil {
			t.Fatalf("parseSince(%q) = %v, want error", in, got)
		}
	}
}

func runChangesCmd(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := cmdChanges(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestChangesCmdUsageErrors(t *testing.T) {
	newFixture(t)
	cases := [][]string{
		{},
		{"--since"},
		{"--since", "bad"},
		{"--since", "0s"},
		{"--since", "2000-01-01", "extra"},
	}
	for _, args := range cases {
		code, _, _ := runChangesCmd(args...)
		if code != 2 {
			t.Fatalf("cmdChanges(%v) = %d, want 2", args, code)
		}
	}
}

func TestChangesCmdEmptyRepo(t *testing.T) {
	newFixture(t)
	code, out, errs := runChangesCmd("--since", "2000-01-01")
	if code != 0 || out != "" || errs != "" {
		t.Fatalf("text: code=%d out=%q err=%q", code, out, errs)
	}
	code, out, errs = runChangesCmd("--since", "2000-01-01", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" || errs != "" {
		t.Fatalf("json: code=%d out=%q err=%q", code, out, errs)
	}
}

func TestChangesCmdTextAndJSON(t *testing.T) {
	f := newFixture(t)
	old := nowFunc
	nowFunc = func() time.Time { return time.Now() }
	t.Cleanup(func() { nowFunc = old })

	agent := f.create("demo", "agent note", "body", store.Agent, noteTime(2026, 12, 12))
	human := f.create("demo", "human note", "body", store.Human, noteTime(2026, 12, 13))
	want := map[string]store.Note{agent.Rel: agent, human.Rel: human}

	code, out, errs := runChangesCmd("--since", "1h")
	if code != 0 || errs != "" {
		t.Fatalf("text: code=%d err=%q", code, errs)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %q", lines)
	}
	for _, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			t.Fatalf("cols = %q", cols)
		}
		if _, ok := want[cols[1]]; !ok {
			t.Fatalf("unexpected rel %q", cols[1])
		}
		if cols[0] != "A" {
			t.Fatalf("status = %q", cols[0])
		}
		if len(cols[2]) != 7 {
			t.Fatalf("commit = %q", cols[2])
		}
		if _, err := time.Parse(time.RFC3339, cols[3]); err != nil || !strings.HasSuffix(cols[3], "Z") {
			t.Fatalf("date = %q: %v", cols[3], err)
		}
		if cols[4] != "note: add "+cols[1] {
			t.Fatalf("subject = %q", cols[4])
		}
	}

	code, out, errs = runChangesCmd("--since", "2000-01-01", "--json")
	if code != 0 || errs != "" {
		t.Fatalf("json: code=%d err=%q", code, errs)
	}
	var rows []struct {
		Status  string `json:"status"`
		Rel     string `json:"rel"`
		Commit  string `json:"commit"`
		Date    string `json:"date"`
		Subject string `json:"subject"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("json %q: %v", out, err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		if _, ok := want[r.Rel]; !ok {
			t.Fatalf("unexpected rel %q", r.Rel)
		}
		if r.Status != "A" || len(r.Commit) != 7 || r.Subject != "note: add "+r.Rel {
			t.Fatalf("row = %+v", r)
		}
		if _, err := time.Parse(time.RFC3339, r.Date); err != nil || !strings.HasSuffix(r.Date, "Z") {
			t.Fatalf("date = %q: %v", r.Date, err)
		}
	}

	code, out, errs = runChangesCmd("--since", "9999-12-31T23:59:59Z", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" || errs != "" {
		t.Fatalf("filtered json: code=%d out=%q err=%q", code, out, errs)
	}
	code, out, errs = runChangesCmd("--since", "9999-12-31T23:59:59Z")
	if code != 0 || out != "" || errs != "" {
		t.Fatalf("filtered text: code=%d out=%q err=%q", code, out, errs)
	}
}
