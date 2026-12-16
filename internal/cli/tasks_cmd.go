package cli

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"abyss/internal/search"
	"abyss/internal/store"
)

type taskOut struct {
	State string `json:"state"`
	Rel   string `json:"rel"`
	Line  int    `json:"line"`
	Text  string `json:"text"`
}

func cmdTasks(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag"}, []string{"json", "open", "done"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "tasks takes no positional arguments")
	}
	if p.bools["open"] && p.bools["done"] {
		return usage(stderr, "tasks: --open and --done cannot be combined")
	}
	tag := ""
	if raw, ok := p.values["tag"]; ok {
		tag, err = store.CanonicalTag(raw)
		if err != nil {
			return usage(stderr, err.Error())
		}
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{Tag: tag})
	if err != nil {
		return fail(stderr, err)
	}
	tasks := search.Tasks(notes)
	filtered := make([]search.Task, 0, len(tasks))
	for _, task := range tasks {
		if p.bools["open"] && task.Done {
			continue
		}
		if p.bools["done"] && !task.Done {
			continue
		}
		filtered = append(filtered, task)
	}
	if p.bools["json"] {
		out := make([]taskOut, 0, len(filtered))
		for _, task := range filtered {
			out = append(out, taskOut{
				State: taskState(task.Done),
				Rel:   task.Note.Rel,
				Line:  task.Line,
				Text:  task.Text,
			})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, task := range filtered {
		fmt.Fprintf(stdout, "%s\t%s\t%d\t%s\n",
			oneLine(taskState(task.Done)),
			oneLine(task.Note.Rel),
			task.Line,
			oneLine(task.Text),
		)
	}
	return 0
}

func taskState(done bool) string {
	if done {
		return "done"
	}
	return "open"
}

func cmdTask(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"line", "author", "if-updated"}, []string{"done", "open", "force", "allow-human-write"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "task needs exactly one ref")
	}
	if p.bools["done"] == p.bools["open"] {
		return usage(stderr, "task: pass exactly one of --done or --open")
	}
	line, err := strconv.Atoi(p.values["line"])
	if err != nil || line < 1 {
		return usage(stderr, "task: --line must be a positive integer")
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "task: --if-updated must be an RFC3339 timestamp")
		}
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	note, err := e.st.ReadActor(actor, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	if !p.bools["force"] && !loaded.IsZero() && !note.Updated.Equal(loaded) {
		return fail(stderr, fmt.Errorf("%w: on disk %s, editor loaded %s; reread or pass --force",
			store.ErrStale, note.Updated.Format(time.RFC3339), loaded.Format(time.RFC3339)))
	}
	body, err := toggleTaskLine(note.Body, line, p.bools["done"])
	if err != nil {
		return fail(stderr, err)
	}
	if bytes.Equal(body, note.Body) {
		return 0
	}
	ifUpdated := loaded
	if ifUpdated.IsZero() {
		ifUpdated = note.Updated
	}
	if _, err := e.st.Update(store.WriteOpts{
		Actor:      actor,
		AllowHuman: allow,
		IfUpdated:  ifUpdated,
		Force:      p.bools["force"],
	}, note.Rel, body); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// toggleTaskLine flips only the checkbox state byte on the 1-based body line,
// using search.Tasks' line/fence rules so numbering matches `abyss tasks`.
func toggleTaskLine(body []byte, line int, done bool) ([]byte, error) {
	lines := strings.Split(string(body), "\n")
	if line > len(lines) {
		return nil, fmt.Errorf("task: line %d is out of range (body has %d lines)", line, len(lines))
	}
	found := false
	doneNow := false
	for _, task := range search.Tasks([]store.Note{{Body: body}}) {
		if task.Line == line {
			found = true
			doneNow = task.Done
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("task: line %d is not a checkbox line", line)
	}
	if doneNow == done {
		return body, nil
	}
	raw := lines[line-1]
	trimmed := strings.TrimSpace(raw)
	pos := strings.Index(raw, trimmed) + 3
	b := []byte(raw)
	if done {
		b[pos] = 'x'
	} else {
		b[pos] = ' '
	}
	lines[line-1] = string(b)
	return []byte(strings.Join(lines, "\n")), nil
}
