package config

import "errors"

// Config is the on-disk configuration at ~/.config/abyss/config.
type Config struct {
	Remote   string
	Username string
	Email    string
	APIKey   string
	Clone    string
	Addr     string
}

func Path() string { return "" }

func Load() (Config, error) { return Config{}, errors.New("config: not implemented") }

func LoadFrom(path string) (Config, error) { return Config{}, errors.New("config: not implemented") }

func Save(path string, c Config) error { return errors.New("config: not implemented") }

func (c Config) Validate() error { return errors.New("config: not implemented") }

func (c Config) GitEnv() []string { return nil }
