package cli

import (
	"strings"
	"testing"
)

func TestGlobalHelp(t *testing.T) {
	code, out, _ := runCLI(t, nil, "-h")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"Usage: abyss", "Commands:", "search", "tag", "tag merge"} {
		if !strings.Contains(out, want) {
			t.Errorf("global help missing %q", want)
		}
	}
}

func TestCommandHelp(t *testing.T) {
	code, out, _ := runCLI(t, nil, "new", "-h")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(out, "--tag") || !strings.Contains(out, "--file") {
		t.Fatalf("new help: %q", out)
	}
	code, out, _ = runCLI(t, nil, "help", "search")
	if code != 0 || !strings.Contains(out, "--json") {
		t.Fatalf("help search: %d %q", code, out)
	}
	code, out, _ = runCLI(t, nil, "help", "tag")
	if code != 0 || !strings.Contains(out, "tag merge") || !strings.Contains(out, "--dry-run") {
		t.Fatalf("help tag: %d %q", code, out)
	}
}

func TestUnknownCommandHelpFallsBack(t *testing.T) {
	code, out, _ := runCLI(t, nil, "help", "nope")
	if code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(out, "Usage: abyss") {
		t.Fatalf("fallback help: %q", out)
	}
}

func TestVersionFlag(t *testing.T) {
	code, out, _ := runCLI(t, nil, "--version")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	if !matchSemver(out) {
		t.Fatalf("version output %q is not semver", out)
	}
}

func matchSemver(s string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), "abyss ")
	if !ok {
		return false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}
