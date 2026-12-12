package store

func ListNotes(repo string) ([]Note, error) { return nil, nil }

func Resolve(repo, ref string) (string, error) { return "", ErrAmbiguousRef }

func CountProjects(notes []Note) []ProjectCount { return nil }
