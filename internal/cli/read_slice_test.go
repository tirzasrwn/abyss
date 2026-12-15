package cli

import (
	"testing"

	"abyss/internal/store"
)

func TestReadRawUnchangedWithFrontmatter(t *testing.T) {
	f := newFixture(t)
	n := f.create("work", "Raw Note", "# Top\nbody\n", store.Agent, noteTime(2026, 12, 16))

	code, out, errs := runCLI(t, nil, "read", n.Rel)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if want := f.read(n.Rel); out != want {
		t.Fatalf("raw read %q, want byte-exact %q", out, want)
	}
	if out == string(n.Body) {
		t.Fatalf("raw read unexpectedly stripped frontmatter: %q", out)
	}
}

func TestReadLinesInclusiveClampAndPastEOF(t *testing.T) {
	f := newFixture(t)
	n := f.create("work", "Slice Note", "l1\nl2\nl3\nl4\n", store.Agent, noteTime(2026, 12, 16))

	cases := []struct {
		name string
		flag string
		want string
	}{
		{name: "inclusive", flag: "2-3", want: "l2\nl3\n"},
		{name: "clamp end", flag: "3-99", want: "l3\nl4\n"},
		{name: "past eof", flag: "9-10", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errs := runCLI(t, nil, "read", n.Rel, "--lines", tc.flag)
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, errs)
			}
			if out != tc.want {
				t.Fatalf("output %q, want %q", out, tc.want)
			}
		})
	}
}

func TestReadLinesInvalidRangeUsage(t *testing.T) {
	f := newFixture(t)
	n := f.create("work", "Slice Note", "l1\nl2\n", store.Agent, noteTime(2026, 12, 16))

	for _, bad := range []string{"0-2", "2-1", "1-", "-1-2", "a-b", "1-2-3", ""} {
		t.Run(bad, func(t *testing.T) {
			code, out, errs := runCLI(t, nil, "read", n.Rel, "--lines", bad)
			if code != 2 {
				t.Fatalf("--lines %q code %d, want 2 (stderr %q)", bad, code, errs)
			}
			if out != "" {
				t.Fatalf("--lines %q stdout %q", bad, out)
			}
		})
	}
}

func TestReadSectionCaseInsensitiveAndBoundaries(t *testing.T) {
	f := newFixture(t)
	body := "# Top\nintro\n## Fitur\nfeature details\n### Detail\ndetail text\n## Next\nnext text\n"
	n := f.create("work", "Section Note", body, store.Agent, noteTime(2026, 12, 16))

	code, out, errs := runCLI(t, nil, "read", n.Rel, "--section", "fitur")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	want := "## Fitur\nfeature details\n### Detail\ndetail text\n"
	if out != want {
		t.Fatalf("output %q, want %q", out, want)
	}

	code, out, errs = runCLI(t, nil, "read", n.Rel, "--section", "DETAIL")
	if code != 0 {
		t.Fatalf("deeper code %d, stderr %q", code, errs)
	}
	if want := "### Detail\ndetail text\n"; out != want {
		t.Fatalf("deeper output %q, want %q", out, want)
	}

	code, out, errs = runCLI(t, nil, "read", n.Rel, "--section", "next")
	if code != 0 {
		t.Fatalf("eof section code %d, stderr %q", code, errs)
	}
	if want := "## Next\nnext text\n"; out != want {
		t.Fatalf("eof output %q, want %q", out, want)
	}
}

func TestReadSectionNotFoundAndBothFlags(t *testing.T) {
	f := newFixture(t)
	n := f.create("work", "Section Note", "# Top\nbody\n", store.Agent, noteTime(2026, 12, 16))

	code, out, errs := runCLI(t, nil, "read", n.Rel, "--section", "Missing")
	if code != 1 {
		t.Fatalf("missing section code %d, want 1 (stderr %q)", code, errs)
	}
	if out != "" {
		t.Fatalf("missing section stdout %q", out)
	}

	code, out, errs = runCLI(t, nil, "read", n.Rel, "--lines", "1-1", "--section", "Top")
	if code != 2 {
		t.Fatalf("both flags code %d, want 2 (stderr %q)", code, errs)
	}
	if out != "" {
		t.Fatalf("both flags stdout %q", out)
	}
}
