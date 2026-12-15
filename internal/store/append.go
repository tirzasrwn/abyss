package store

import (
	"bytes"
	"fmt"
	"time"
)

// Append adds addition to the end of a note body after permission and stale
// checks. A blank line separates non-empty existing bodies from the addition.
func (s *Store) Append(w WriteOpts, ref string, addition []byte) (Note, error) {
	unlock, err := s.git.Lock()
	if err != nil {
		return Note{}, err
	}
	defer unlock()

	rel, err := Resolve(s.repo, ref)
	if err != nil {
		return Note{}, err
	}
	if err := authorize(w.Actor, rel, w.AllowHuman); err != nil {
		return Note{}, err
	}
	n, err := s.readRel(rel)
	if err != nil {
		return Note{}, err
	}
	if err := staleErr(n, w); err != nil {
		return Note{}, err
	}
	if len(bytes.TrimSpace(addition)) == 0 {
		return Note{}, fmt.Errorf("store: addition is empty")
	}

	var sep []byte
	switch {
	case len(n.Body) == 0:
	case bytes.HasSuffix(n.Body, []byte("\n\n")):
	case bytes.HasSuffix(n.Body, []byte("\n")):
		sep = []byte("\n")
	default:
		sep = []byte("\n\n")
	}
	body := make([]byte, 0, len(n.Body)+len(sep)+len(addition))
	body = append(body, n.Body...)
	body = append(body, sep...)
	body = append(body, addition...)
	n.Body = body
	n.Updated = time.Now().UTC()
	if err := s.write(n); err != nil {
		return Note{}, err
	}
	if err := s.git.Commit([]string{rel}, "note: append "+rel); err != nil {
		return Note{}, err
	}
	return n, nil
}
