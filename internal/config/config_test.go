package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func valid() Config {
	return Config{
		Remote:   "https://github.com/u/notes.git",
		Username: "u",
		Email:    "u@example.com",
		APIKey:   "tok-123",
		Clone:    "/tmp/notes",
		Addr:     "127.0.0.1:7777",
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	want := valid()
	if err := Save(p, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode %o, want 600", perm)
	}
	got, err := LoadFrom(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadRejectsLoosePermissions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	if err := Save(p, valid()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadFrom(p)
	if err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("got %v, want error naming chmod 600", err)
	}
}

func TestValidateRequiresFields(t *testing.T) {
	for _, field := range []string{"Remote", "Username", "Email", "APIKey"} {
		c := valid()
		switch field {
		case "Remote":
			c.Remote = ""
		case "Username":
			c.Username = ""
		case "Email":
			c.Email = ""
		case "APIKey":
			c.APIKey = ""
		}
		if err := c.Validate(); err == nil {
			t.Errorf("%s empty: no error", field)
		}
	}
	if err := valid().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestValidateRejectsNonHTTPSRemote(t *testing.T) {
	c := valid()
	c.Remote = "git@github.com:x/y.git"
	if err := c.Validate(); err == nil {
		t.Fatal("scp-style remote accepted")
	}
}

func TestValidateRejectsPublicAddr(t *testing.T) {
	c := valid()
	c.Addr = "0.0.0.0:7777"
	if err := c.Validate(); err == nil {
		t.Fatal("public addr accepted")
	}
}

func TestDefaults(t *testing.T) {
	home, _ := os.UserHomeDir()
	got, err := LoadFrom(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("load missing: %v", err)
	}
	if want := filepath.Join(home, ".local", "share", "abyss"); got.Clone != want {
		t.Fatalf("clone %q, want %q", got.Clone, want)
	}
	if got.Addr != "127.0.0.1:7777" {
		t.Fatalf("addr %q", got.Addr)
	}
}

func TestPathUsesAbyssConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "custom")
	t.Setenv("ABYSS_CONFIG", p)
	if got := Path(); got != p {
		t.Fatalf("Path() = %q, want %q", got, p)
	}
}

func TestGitEnvHasNoKey(t *testing.T) {
	c := valid()
	c.APIKey = "super-secret-key"
	env := c.GitEnv()
	var hasPrompt, hasAskpass bool
	for _, e := range env {
		if strings.Contains(e, c.APIKey) {
			t.Fatalf("env leaks API key: %q", e)
		}
		if e == "GIT_TERMINAL_PROMPT=0" {
			hasPrompt = true
		}
		if strings.HasPrefix(e, "GIT_ASKPASS=") {
			hasAskpass = true
		}
	}
	if !hasPrompt {
		t.Error("GIT_TERMINAL_PROMPT=0 missing")
	}
	if !hasAskpass {
		t.Error("GIT_ASKPASS missing")
	}
}
