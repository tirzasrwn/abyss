package search

import (
	"reflect"
	"strings"
	"testing"
)

func TestOutlineExtractsATXHeadings(t *testing.T) {
	body := strings.Join([]string{
		"# Top",
		"",
		"## Fitur ",
		"body text",
		"```go",
		"# hidden in backticks",
		"```",
		"~~~",
		"## hidden in tildes",
		"~~~",
		"### Deep ###",
		"####### not a heading",
		"#nospace",
	}, "\n") + "\n"

	got := Outline([]byte(body))
	want := []Heading{
		{Level: 1, Text: "Top", Line: 1},
		{Level: 2, Text: "Fitur", Line: 3},
		{Level: 3, Text: "Deep ###", Line: 11},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Outline() = %#v, want %#v", got, want)
	}
}

func TestOutlineEmptyBodyReturnsEmptySlice(t *testing.T) {
	got := Outline(nil)
	if got == nil || len(got) != 0 {
		t.Fatalf("Outline(nil) = %#v, want non-nil empty", got)
	}
}
