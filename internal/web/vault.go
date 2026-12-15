package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"abyss/internal/gitx"
	"abyss/internal/store"
	"abyss/internal/vault"
)

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func readJSON(r *http.Request, dst any, max int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, max))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing data after JSON value")
	}
	return nil
}

func vaultError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vault.ErrExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "vault already exists"})
	case errors.Is(err, vault.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "changed since it was read"})
	case errors.Is(err, vault.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid vault input"})
	case errors.Is(err, store.ErrStale):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "note changed since it was read"})
	case errors.Is(err, store.ErrTagsRequired):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a note needs at least one tag"})
	case errors.Is(err, os.ErrNotExist):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	default:
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func (s *Server) handleVaultPage(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, r, s.vault, pageData{Title: "private vault", Nav: "vault", Vault: true, VaultView: "list", Query: r.URL.Query().Get("q")})
}

func (s *Server) renderVaultShell(w http.ResponseWriter, r *http.Request, view string) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, r, s.vault, pageData{Title: "private vault", Nav: "vault", Vault: true, VaultView: view, Query: r.URL.Query().Get("q")})
}

func (s *Server) handleVaultTagsPage(w http.ResponseWriter, r *http.Request) {
	s.renderVaultShell(w, r, "tags")
}

func (s *Server) handleVaultTagPage(w http.ResponseWriter, r *http.Request) {
	s.renderVaultShell(w, r, "tag")
}

func (s *Server) handleVaultGraphPage(w http.ResponseWriter, r *http.Request) {
	s.renderVaultShell(w, r, "graph")
}

func (s *Server) handleVaultChangePage(w http.ResponseWriter, r *http.Request) {
	s.renderVaultShell(w, r, "change")
}

func (s *Server) handleVaultNewPage(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, r, s.vault, pageData{Title: "private vault", Nav: "vault", Vault: true, VaultView: "new", Query: r.URL.Query().Get("q")})
}

func (s *Server) handleVaultNotePage(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	if !validVaultID(id) {
		http.NotFound(w, r)
		return
	}
	view := "note"
	if strings.HasSuffix(r.URL.Path, "/edit") {
		view = "edit"
	}
	s.renderPage(w, r, s.vault, pageData{Title: "private vault", Nav: "vault", Vault: true, VaultView: view, Query: r.URL.Query().Get("q")})
}

func validVaultID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func (s *Server) handleVaultMeta(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	m, exists, err := s.Vault.Meta()
	if err != nil {
		vaultError(w, err)
		return
	}
	if !exists {
		writeJSON(w, http.StatusOK, map[string]bool{"exists": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exists": true, "meta": m})
}

func (s *Server) handleVaultSetup(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var m vault.Meta
	if err := readJSON(r, &m, 1<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meta"})
		return
	}
	if err := s.Vault.Setup(m, s.SyncFn); err != nil {
		var conflict *gitx.ConflictError
		if errors.As(err, &conflict) {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "sync conflict: " + strings.Join(conflict.Files, ", "),
			})
			return
		}
		if errors.Is(err, vault.ErrSync) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "cannot verify vault against the remote: " + err.Error(),
			})
			return
		}
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultNotes(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	blobs, err := s.Vault.Notes()
	if err != nil {
		vaultError(w, err)
		return
	}
	if blobs == nil {
		blobs = []vault.Blob{}
	}
	writeJSON(w, http.StatusOK, blobs)
}

func (s *Server) handleVaultBlob(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	env, prev, err := s.Vault.Blob(id)
	if err != nil {
		vaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "prev": prev, "envelope": env})
}

func (s *Server) handleVaultPut(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Prev     string         `json:"prev"`
		Envelope vault.Envelope `json:"envelope"`
	}
	if err := readJSON(r, &body, 8<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid note"})
		return
	}
	if err := s.Vault.Put(r.PathValue("id"), body.Envelope, body.Prev); err != nil {
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultDelete(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Prev string `json:"prev"`
	}
	if err := readJSON(r, &body, 1<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if err := s.Vault.Delete(r.PathValue("id"), body.Prev); err != nil {
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultSource(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	rel := r.PathValue("path")
	if !safeRef(rel) {
		http.NotFound(w, r)
		return
	}
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	tags := note.Tags
	if tags == nil {
		tags = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rel": note.Rel, "title": note.Title, "tags": tags, "body": string(note.Body),
		"created": note.Created, "updated": note.Updated, "author": note.Author,
	})
}

func (s *Server) handleVaultSourceDelete(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Rel     string    `json:"rel"`
		Updated time.Time `json:"updated"`
	}
	if err := readJSON(r, &body, 1<<20); err != nil || !safeRef(body.Rel) || body.Updated.IsZero() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid note or missing updated"})
		return
	}
	if err := s.Store.Delete(store.WriteOpts{Actor: store.Human, IfUpdated: body.Updated}, body.Rel); err != nil {
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultPublish(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Author string   `json:"author"`
		Title  string   `json:"title"`
		Tags   []string `json:"tags"`
		Body   string   `json:"body"`
	}
	if err := readJSON(r, &body, 8<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid note"})
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a note needs a title"})
		return
	}
	actor := store.Human
	switch body.Author {
	case "", "human":
	case "agent":
		actor = store.Agent
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "author must be human or agent"})
		return
	}
	tags := make([]string, 0, len(body.Tags))
	for _, t := range body.Tags {
		if strings.TrimSpace(t) != "" {
			tags = append(tags, t)
		}
	}
	if len(tags) == 0 {
		tags = []string{"untagged"}
	}
	note, err := s.Store.Create(store.CreateOpts{
		Tags: tags, Title: title, Body: []byte(body.Body), Actor: actor, Now: s.Now(),
	})
	if err != nil {
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]string{"rel": note.Rel})
}

func (s *Server) handleVaultRekey(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Meta  vault.Meta        `json:"meta"`
		Notes []vault.RekeyNote `json:"notes"`
	}
	if err := readJSON(r, &body, 64<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid rekey request"})
		return
	}
	if err := s.Vault.Rekey(body.Meta, body.Notes); err != nil {
		vaultError(w, err)
		return
	}
	s.Touch()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultRender(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.Vault == nil {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if err := readJSON(r, &body, 1<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	html := renderMarkdown("private/note", []byte(body.Body))
	writeJSON(w, http.StatusOK, map[string]string{"html": string(html)})
}
