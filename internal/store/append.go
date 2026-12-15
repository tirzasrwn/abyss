package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

	path := filepath.Join(s.repo, filepath.FromSlash(rel))
	fi, err := os.Stat(path)
	if err != nil {
		return Note{}, err
	}
	orig, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	indexSnapshot, err := snapshotMergeIndex(s.repo, []string{rel})
	if err != nil {
		return Note{}, err
	}
	plan := mergePlan{rel: rel, note: n, orig: orig, mode: fi.Mode().Perm()}

	if err := s.write(plan.note); err != nil {
		if rerr := restoreMergeFiles(s.repo, []mergePlan{plan}); rerr != nil {
			return Note{}, fmt.Errorf("%w (restore failed: %v)", err, rerr)
		}
		return Note{}, err
	}
	if err := s.git.Commit([]string{rel}, "note: append "+rel); err != nil {
		ferr := restoreMergeFiles(s.repo, []mergePlan{plan})
		ierr := restoreMergeIndex(s.repo, []string{rel}, indexSnapshot)
		if ferr != nil || ierr != nil {
			var parts []string
			if ferr != nil {
				parts = append(parts, "files: "+ferr.Error())
			}
			if ierr != nil {
				parts = append(parts, "index: "+ierr.Error())
			}
			return Note{}, fmt.Errorf("%w (restore failed: %s)", err, strings.Join(parts, "; "))
		}
		return Note{}, err
	}
	return plan.note, nil
}
