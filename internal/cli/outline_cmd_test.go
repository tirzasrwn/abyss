package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"abyss/internal/search"
	"abyss/internal/store"
)

func TestOutlineTextTSV(t *testing.T) {
	f := newFixture(t)
	body := "# Top\n\n```\n# Hidden\n```\n## Fitur \n### Detail\n"
	n := f.create("work", "Outline Note", body, store.Agent, noteTime(2026, 12, 16))

	var out, errb bytes.Buffer
	code := cmdOutline([]string{n.Rel}, &out, &errb)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	want := "1\t1\tTop\n6\t2\tFitur\n7\t3\tDetail\n"
	if out.String() != want {
		t.Fatalf("output %q, want %q", out.String(), want)
	}
}

func TestOutlineJSONShapeAndEmptyArray(t *testing.T) {
	f := newFixture(t)

	empty := f.create("work", "No Headings", "just text\n", store.Agent, noteTime(2026, 12, 16))
	var out, errb bytes.Buffer
	code := cmdOutline([]string{empty.Rel, "--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("empty json code %d, stderr %q", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("empty json %q, want []", out.String())
	}

	note := f.create("work", "With Headings", "# Top\ntext\n## Fitur \n", store.Agent, noteTime(2026, 12, 16))
	out.Reset()
	errb.Reset()
	code = cmdOutline([]string{"--json", note.Rel}, &out, &errb)
	if code != 0 {
		t.Fatalf("json code %d, stderr %q", code, errb.String())
	}
	var got []search.Heading
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("json decode: %v (%q)", err, out.String())
	}
	want := []search.Heading{
		{Level: 1, Text: "Top", Line: 1},
		{Level: 2, Text: "Fitur", Line: 3},
	}
	if len(got) != len(want) {
		t.Fatalf("json headings %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("json heading %d = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestOutlineMissingRefAndArgErrors(t *testing.T) {
	newFixture(t)

	var out, errb bytes.Buffer
	if code := cmdOutline([]string{"nope"}, &out, &errb); code != 1 {
		t.Fatalf("missing ref code %d, want 1 (stderr %q)", code, errb.String())
	}
	if out.Len() != 0 {
		t.Fatalf("missing ref stdout %q", out.String())
	}

	errb.Reset()
	if code := cmdOutline(nil, &out, &errb); code != 2 {
		t.Fatalf("no args code %d, want 2 (stderr %q)", code, errb.String())
	}

	errb.Reset()
	if code := cmdOutline([]string{"one", "two"}, &out, &errb); code != 2 {
		t.Fatalf("extra args code %d, want 2 (stderr %q)", code, errb.String())
	}
}
