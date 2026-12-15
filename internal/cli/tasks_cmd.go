package cli

import (
	"fmt"
	"io"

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
