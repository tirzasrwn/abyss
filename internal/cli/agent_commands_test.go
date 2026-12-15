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

func TestRunOutlineTasksBacklinks(t *testing.T) {
	f := newFixture(t)
	a := f.create("demo", "long note", "# Title\n\n> sum\n\n## One\n- [ ] open one\n- [x] done two\n### Deep\ntext\n## Two\n- [ ] open two\n", store.Agent, noteTime(2026, 12, 12))
	b := f.create("demo", "ref note", "See `"+a.Rel+"` for details.\n", store.Agent, noteTime(2026, 12, 12))

	code, out, errs := runCLI(t, nil, "outline", a.Rel, "--json")
	if code != 0 {
		t.Fatalf("outline: code=%d stderr=%q", code, errs)
	}
	var headings []struct {
		Level int    `json:"level"`
		Text  string `json:"text"`
		Line  int    `json:"line"`
	}
	if err := json.Unmarshal([]byte(out), &headings); err != nil {
		t.Fatalf("outline json: %v (%q)", err, out)
	}
	if len(headings) != 4 || headings[1].Line != 5 || headings[1].Level != 2 || headings[1].Text != "One" {
		t.Fatalf("headings = %+v", headings)
	}

	code, out, errs = runCLI(t, nil, "read", a.Rel, "--lines", "5-7")
	if code != 0 || out != "## One\n- [ ] open one\n- [x] done two\n" {
		t.Fatalf("read lines: code=%d out=%q stderr=%q", code, out, errs)
	}
	code, out, errs = runCLI(t, nil, "read", a.Rel, "--section", "one")
	if code != 0 || !strings.HasPrefix(out, "## One\n") || !strings.Contains(out, "### Deep\ntext\n") || strings.Contains(out, "## Two") {
		t.Fatalf("read section: code=%d out=%q stderr=%q", code, out, errs)
	}

	code, out, errs = runCLI(t, nil, "tasks", "--tag", "demo", "--open", "--json")
	if code != 0 {
		t.Fatalf("tasks open: code=%d stderr=%q", code, errs)
	}
	var tasks []struct {
		State string `json:"state"`
		Rel   string `json:"rel"`
		Line  int    `json:"line"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(out), &tasks); err != nil {
		t.Fatalf("tasks json: %v (%q)", err, out)
	}
	if len(tasks) != 2 || tasks[0].State != "open" || tasks[0].Text != "open one" ||
		tasks[1].Text != "open two" || tasks[0].Line != 6 || tasks[1].Line != 11 {
		t.Fatalf("open tasks = %+v", tasks)
	}

	code, out, errs = runCLI(t, nil, "backlinks", a.Rel, "--json")
	if code != 0 {
		t.Fatalf("backlinks: code=%d stderr=%q", code, errs)
	}
	var links []struct {
		Rel   string   `json:"rel"`
		Title string   `json:"title"`
		Tags  []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(out), &links); err != nil {
		t.Fatalf("backlinks json: %v (%q)", err, out)
	}
	if len(links) != 1 || links[0].Rel != b.Rel || links[0].Title != "ref note" || len(links[0].Tags) != 1 || links[0].Tags[0] != "demo" {
		t.Fatalf("backlinks = %+v", links)
	}
}

func TestRunHelpForAgentCommands(t *testing.T) {
	for _, tc := range []struct{ cmd, want string }{
		{"append", "--if-updated"},
		{"brief", "--limit"},
		{"changes", "--since"},
		{"outline", "--json"},
		{"tasks", "--open"},
		{"backlinks", "--json"},
	} {
		code, out, _ := runCLI(t, nil, "help", tc.cmd)
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Fatalf("help %s: code=%d out=%q", tc.cmd, code, out)
		}
	}
	code, out, _ := runCLI(t, nil, "-h")
	for _, want := range []string{"append", "brief", "changes", "outline", "tasks", "backlinks"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("global help missing %q: code=%d out=%q", want, code, out)
		}
	}
}
