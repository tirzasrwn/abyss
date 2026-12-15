package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"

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
	return dec.Decode(dst)
}

func vaultError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vault.ErrExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "vault already exists"})
	case errors.Is(err, vault.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "changed since it was read"})
	case errors.Is(err, vault.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid vault input"})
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
	s.renderPage(w, r, s.vault, pageData{Title: "private vault", Nav: "vault"})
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

func (s *Server) handleVaultRender(w http.ResponseWriter, r *http.Request) {
	noStore(w)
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
