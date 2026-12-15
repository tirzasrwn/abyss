package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillPrintsEmbeddedDoc(t *testing.T) {
	code, out, errs := runCLI(t, strings.NewReader(""), "skill")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != SkillDoc() {
		t.Fatalf("stdout differs from embedded doc")
	}
	for _, want := range []string{"abyss tags", "abyss context", "abyss new", "abyss sync", "abyss related", "--tag"} {
		if !strings.Contains(out, want) {
			t.Fatalf("doc missing %q", want)
		}
	}
}

func TestSkillInstallWritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skills", "abyss", "SKILL.md")
	code, out, errs := runCLI(t, strings.NewReader(""), "skill", "--install", path)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	if out != "" {
		t.Fatalf("stdout %q", out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read installed doc: %v", err)
	}
	if !bytes.Equal(data, []byte(SkillDoc())) {
		t.Fatalf("installed bytes differ")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}
