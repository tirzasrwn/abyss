package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"abyss/internal/store"
)

// MaxHomeTags is how many tags the home strip shows. Pinned tags take the
// front, in pin order, and the highest-count tags fill the rest.
const MaxHomeTags = 15

// pinsFile is the on-disk shape; both lists keep pin order.
type pinsFile struct {
	Tags  []string `json:"tags"`
	Notes []string `json:"notes,omitempty"`
}

// readPins returns the pinned tags in pin order. Pins are app state, not note
// content, so the file sits next to the config file instead of in the repo; a
// missing or unreadable file just means no pins.
func (s *Server) readPinsFile() pinsFile {
	if s.PinsPath == "" {
		return pinsFile{}
	}
	raw, err := os.ReadFile(s.PinsPath)
	if err != nil {
		return pinsFile{}
	}
	var f pinsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return pinsFile{}
	}
	return f
}

func (s *Server) readPins() []string {
	return cleanPins(s.readPinsFile().Tags)
}

func (s *Server) readNotePins() []string {
	return cleanNotePins(s.readPinsFile().Notes)
}

func (s *Server) writePins(tags []string) error {
	f := s.readPinsFile()
	f.Tags = tags
	f.Notes = cleanNotePins(f.Notes)
	return s.writePinsFile(f)
}

func (s *Server) writeNotePins(notes []string) error {
	f := s.readPinsFile()
	f.Tags = cleanPins(f.Tags)
	f.Notes = notes
	return s.writePinsFile(f)
}

func (s *Server) writePinsFile(f pinsFile) error {
	if s.PinsPath == "" {
		return errors.New("pins are not configured")
	}
	dir := filepath.Dir(s.PinsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, "pins-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	return os.Rename(name, s.PinsPath)
}

// cleanNotePins drops invalid paths, duplicates and blanks so a hand-edited
// file cannot pin arbitrary files.
func cleanNotePins(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		rel := strings.TrimSpace(raw)
		if !safeRef(rel) || seen[rel] {
			continue
		}
		seen[rel] = true
		out = append(out, rel)
	}
	return out
}

// cleanPins canonicalizes, drops dupes and caps the list, so a hand-edited
// file cannot put junk in the strip.
func cleanPins(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		tag, err := store.CanonicalTag(raw)
		if err != nil || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) == MaxHomeTags {
			break
		}
	}
	return out
}

// homeTags orders the strip: pinned tags first, sorted by count like the
// rest, then the top tags by count, at most MaxHomeTags. A pin whose tag no
// longer exists is skipped.
func homeTags(counts []store.TagCount, pins []string, limit int) []store.TagCount {
	byTag := make(map[string]store.TagCount, len(counts))
	for _, c := range counts {
		byTag[c.Tag] = c
	}
	out := make([]store.TagCount, 0, limit)
	seen := make(map[string]bool, limit)
	for _, pin := range pins {
		if c, ok := byTag[pin]; ok && !seen[pin] {
			out = append(out, c)
			seen[pin] = true
		}
	}
	// Count order, not pin time, so the busiest pinned tag leads.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	for _, c := range counts {
		if len(out) == limit {
			break
		}
		if seen[c.Tag] {
			continue
		}
		out = append(out, c)
		seen[c.Tag] = true
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// pin returns the list with tag at the end, unless it is already pinned or the
// list is full.
func pin(tags []string, tag string) []string {
	for _, t := range tags {
		if t == tag {
			return tags
		}
	}
	if len(tags) >= MaxHomeTags {
		return tags
	}
	return append(append([]string{}, tags...), tag)
}

func unpin(tags []string, tag string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if t != tag {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) handlePin(w http.ResponseWriter, r *http.Request) {
	if s.PinsPath == "" {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	tag, err := store.CanonicalTag(r.PostFormValue("tag"))
	if err != nil {
		http.Error(w, "bad tag", http.StatusBadRequest)
		return
	}
	action := r.PostFormValue("action")
	if action != "pin" && action != "unpin" {
		http.Error(w, "bad action", http.StatusBadRequest)
		return
	}
	next := backPath(r.PostFormValue("next"))

	s.pinsMu.Lock()
	tags := s.readPins()
	if action == "pin" {
		tags = pin(tags, tag)
	} else {
		tags = unpin(tags, tag)
	}
	err = s.writePins(tags)
	s.pinsMu.Unlock()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// backPath keeps the redirect local: only a rooted path without a host is
// accepted, anything else falls back to the home page.
func backPath(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	if u, err := url.Parse(next); err != nil || u.IsAbs() || u.Host != "" {
		return "/"
	}
	return next
}

func pinNote(notes []string, rel string) []string {
	for _, n := range notes {
		if n == rel {
			return notes
		}
	}
	return append(append([]string{}, notes...), rel)
}

func unpinNote(notes []string, rel string) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		if n != rel {
			out = append(out, n)
		}
	}
	return out
}

func (s *Server) handlePinNote(w http.ResponseWriter, r *http.Request) {
	if s.PinsPath == "" {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	rel := strings.TrimSpace(r.PostFormValue("rel"))
	if !safeRef(rel) {
		http.Error(w, "bad note", http.StatusBadRequest)
		return
	}
	action := r.PostFormValue("action")
	if action != "pin" && action != "unpin" {
		http.Error(w, "bad action", http.StatusBadRequest)
		return
	}
	next := backPath(r.PostFormValue("next"))

	s.pinsMu.Lock()
	notes := s.readNotePins()
	if action == "pin" {
		notes = pinNote(notes, rel)
	} else {
		notes = unpinNote(notes, rel)
	}
	err := s.writeNotePins(notes)
	s.pinsMu.Unlock()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}
