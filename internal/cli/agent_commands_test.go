package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/store"
)

func TestRunAppendBriefChanges(t *testing.T) {
	f := newFixture(t)
	n := f.create("demo", "cache notes", "# Cache\n\n> summary words here\n\n## One\nbody\n## Two\nmore\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, strings.NewReader("## Lihat juga\n\n- other\n"), "append", n.Rel, "--file", "-")
	if code != 0 || out != "" {
		t.Fatalf("append: code=%d out=%q stderr=%q", code, out, errs)
	}
	got := f.read(n.Rel)
	if !strings.HasSuffix(got, "body\n## Two\nmore\n\n## Lihat juga\n\n- other\n") {
		t.Fatalf("append body = %q", got)
	}

	code, out, errs = runCLI(t, nil, "brief", "--tag", "demo", "--json")
	if code != 0 {
		t.Fatalf("brief: code=%d stderr=%q", code, errs)
	}
	var briefs []struct {
		Rel      string   `json:"rel"`
		Title    string   `json:"title"`
		Tags     []string `json:"tags"`
		Updated  string   `json:"updated"`
		Summary  string   `json:"summary"`
		Headings []string `json:"headings"`
	}
	if err := json.Unmarshal([]byte(out), &briefs); err != nil {
		t.Fatalf("brief json: %v (%q)", err, out)
	}
	if len(briefs) != 1 || briefs[0].Rel != n.Rel || briefs[0].Summary != "summary words here" ||
		len(briefs[0].Headings) != 4 || briefs[0].Headings[0] != "# Cache" ||
		briefs[0].Headings[2] != "## Two" || briefs[0].Headings[3] != "## Lihat juga" || briefs[0].Updated == "" {
		t.Fatalf("brief = %+v", briefs)
	}

	code, out, errs = runCLI(t, nil, "changes", "--since", "1h", "--json")
	if code != 0 {
		t.Fatalf("changes: code=%d stderr=%q", code, errs)
	}
	var changes []struct {
		Status  string `json:"status"`
		Rel     string `json:"rel"`
		Commit  string `json:"commit"`
		Date    string `json:"date"`
		Subject string `json:"subject"`
	}
	if err := json.Unmarshal([]byte(out), &changes); err != nil {
		t.Fatalf("changes json: %v (%q)", err, out)
	}
	found := false
	for _, c := range changes {
		if c.Rel == n.Rel && c.Status == "A" && strings.HasPrefix(c.Subject, "note: add ") {
			found = true
		}
	}
	if !found {
		t.Fatalf("changes missing added note: %+v", changes)
	}

	code, out, _ = runCLI(t, nil, "changes", "--since", "2999-01-01", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("future changes: code=%d out=%q", code, out)
	}
}

func TestRunHelpForAgentCommands(t *testing.T) {
	for _, tc := range []struct{ cmd, want string }{
		{"append", "--if-updated"},
		{"brief", "--limit"},
		{"changes", "--since"},
	} {
		code, out, _ := runCLI(t, nil, "help", tc.cmd)
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Fatalf("help %s: code=%d out=%q", tc.cmd, code, out)
		}
	}
	code, out, _ := runCLI(t, nil, "-h")
	if code != 0 || !strings.Contains(out, "append") || !strings.Contains(out, "brief") || !strings.Contains(out, "changes") {
		t.Fatalf("global help: code=%d out=%q", code, out)
	}
}
