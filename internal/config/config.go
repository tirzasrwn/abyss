package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Config is the on-disk configuration at ~/.config/abyss/config.
type Config struct {
	Remote   string
	Username string
	Email    string
	APIKey   string
	Clone    string
	Addr     string
}

// Path returns $ABYSS_CONFIG when set, else <user config dir>/abyss/config.
func Path() string {
	if p := os.Getenv("ABYSS_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "abyss", "config")
}

func Load() (Config, error) { return LoadFrom(Path()) }

// LoadFrom reads path; a missing file yields the default config.
func LoadFrom(path string) (Config, error) {
	c := Config{Clone: defaultClone(), Addr: "127.0.0.1:7777"}
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return Config{}, err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return Config{}, fmt.Errorf("config %s is readable by others; run: chmod 600 %s", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "remote":
			c.Remote = value
		case "username":
			c.Username = value
		case "email":
			c.Email = value
		case "api_key":
			c.APIKey = value
		case "clone":
			c.Clone = expandHome(value)
		case "addr":
			c.Addr = value
		}
	}
	return c, nil
}

// Save writes all keys with mode 0600.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	lines := []string{
		"remote = " + c.Remote,
		"username = " + c.Username,
		"email = " + c.Email,
		"api_key = " + c.APIKey,
		"clone = " + c.Clone,
		"addr = " + c.Addr,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func (c Config) Validate() error {
	for _, f := range []struct{ name, value string }{
		{"remote", c.Remote},
		{"username", c.Username},
		{"email", c.Email},
		{"api_key", c.APIKey},
	} {
		if strings.TrimSpace(f.value) == "" {
			return fmt.Errorf("config: %s is required", f.name)
		}
	}
	remote := strings.ToLower(c.Remote)
	if !strings.HasPrefix(remote, "https://") && !strings.HasPrefix(remote, "file://") {
		return fmt.Errorf("config: remote must be an https:// URL (file:// is allowed for local use)")
	}
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return fmt.Errorf("config: addr %q is not host:port", c.Addr)
	}
	if host != "localhost" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("config: addr %q is not loopback", c.Addr)
		}
	}
	return nil
}

// AskpassPath is the helper script git runs for credentials.
func AskpassPath() string { return filepath.Join(filepath.Dir(Path()), "askpass") }

// EnsureAskpass writes the askpass wrapper next to the config. Git invokes
// GIT_ASKPASS with only a prompt argument, so the wrapper supplies the
// subcommand.
func EnsureAskpass() error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = os.Args[0]
	}
	script := "#!/bin/sh\nexec " + shellQuote(exe) + " askpass \"$@\"\n"
	path := AskpassPath()
	if current, err := os.ReadFile(path); err == nil && string(current) == script {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".askpass-*")
	if err != nil {
		return err
	}
	if _, err := tmp.WriteString(script); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o700); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// GitEnv never carries the API key; askpass reads it from the config file.
func (c Config) GitEnv() []string {
	return []string{
		"GIT_ASKPASS=" + AskpassPath(),
		"ABYSS_CONFIG=" + Path(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=credential.helper",
		"GIT_CONFIG_VALUE_0=",
	}
}

func defaultClone() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "~/.local/share/abyss"
	}
	return filepath.Join(home, ".local", "share", "abyss")
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
