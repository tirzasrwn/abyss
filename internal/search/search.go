package search

import "abyss/internal/store"

type Hit struct {
	Note    store.Note
	Score   int
	Snippet string
}

func Query(notes []store.Note, q string, limit int) []Hit { return nil }

func Context(notes []store.Note, project string, limit int) []store.Note { return nil }
