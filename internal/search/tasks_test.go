package search

import (
	"testing"

	"abyss/internal/store"
)

func taskNote(rel, body string) store.Note {
	return store.Note{Rel: rel, Body: []byte(body)}
}

func TestTasksExtractsMarkersStatesIndentAndTrim(t *testing.T) {
	notes := []store.Note{taskNote("a.md", "- [ ] first\n* [x] second  \n+ [X] third\n    - [ ] indented\n\t* [x] tabbed\n")}
	got := Tasks(notes)
	want := []Task{
		{Note: notes[0], Line: 1, Done: false, Text: "first"},
		{Note: notes[0], Line: 2, Done: true, Text: "second"},
		{Note: notes[0], Line: 3, Done: true, Text: "third"},
		{Note: notes[0], Line: 4, Done: false, Text: "indented"},
		{Note: notes[0], Line: 5, Done: true, Text: "tabbed"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tasks %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i].Note.Rel != want[i].Note.Rel || got[i].Line != want[i].Line || got[i].Done != want[i].Done || got[i].Text != want[i].Text {
			t.Fatalf("task %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTasksAllowsEmptyTextAndNoSpaceAfterBox(t *testing.T) {
	notes := []store.Note{taskNote("a.md", "- [ ]\n- [x]   \n- [ ]tight\n")}
	got := Tasks(notes)
	want := []struct {
		line int
		done bool
		text string
	}{
		{1, false, ""},
		{2, true, ""},
		{3, false, "tight"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tasks %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].Line != w.line || got[i].Done != w.done || got[i].Text != w.text {
			t.Fatalf("task %d = %+v, want line=%d done=%v text=%q", i, got[i], w.line, w.done, w.text)
		}
	}
}

func TestTasksIgnoresNonTasks(t *testing.T) {
	body := "- not a task\n- [y] invalid\n- [] invalid\n-[ ] missing space\n1. [ ] ordered\n[x] no marker\nplain text\n"
	got := Tasks([]store.Note{taskNote("a.md", body)})
	if len(got) != 0 {
		t.Fatalf("got %+v, want no tasks", got)
	}
}

func TestTasksIgnoresFencedCodeBlocks(t *testing.T) {
	body := "- [ ] real one\n```md\n- [ ] in backtick fence\n```\n- [ ] real two\n~~~\n- [x] in tilde fence\n~~~\n"
	got := Tasks([]store.Note{taskNote("a.md", body)})
	if len(got) != 2 {
		t.Fatalf("got %d tasks %+v, want 2", len(got), got)
	}
	if got[0].Line != 1 || got[0].Text != "real one" {
		t.Fatalf("first task %+v", got[0])
	}
	if got[1].Line != 5 || got[1].Text != "real two" {
		t.Fatalf("second task %+v", got[1])
	}
}

func TestTasksOrderAndLineNumbersAcrossNotes(t *testing.T) {
	notes := []store.Note{
		taskNote("a.md", "intro\n- [ ] a1\n\n- [x] a2\n"),
		taskNote("b.md", "- [ ] b1\n"),
	}
	got := Tasks(notes)
	if len(got) != 3 {
		t.Fatalf("got %d tasks %+v, want 3", len(got), got)
	}
	if got[0].Note.Rel != "a.md" || got[0].Line != 2 || got[0].Text != "a1" {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Note.Rel != "a.md" || got[1].Line != 4 || got[1].Text != "a2" || !got[1].Done {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2].Note.Rel != "b.md" || got[2].Line != 1 || got[2].Text != "b1" {
		t.Fatalf("got[2] = %+v", got[2])
	}
}

func TestTasksEmpty(t *testing.T) {
	if got := Tasks(nil); len(got) != 0 {
		t.Fatalf("got %+v, want empty", got)
	}
}
