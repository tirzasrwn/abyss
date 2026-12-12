package store

import "time"

func Slug(title string) string { return "" }

func CanonicalProject(s string) (string, error) { return "", ErrProjectRequired }

func RelPath(a Actor, now time.Time, slug string) string { return "" }

func Parse(rel string, data []byte) (Note, error) { return Note{}, ErrProjectRequired }

func (n Note) Format() []byte { return nil }
