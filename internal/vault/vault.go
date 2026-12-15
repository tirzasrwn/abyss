package vault

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"abyss/internal/gitx"
)

const (
	Dir      = "private"
	MetaName = "vault.json"
	NoteExt  = ".note"

	maxBlob = 5 << 20
)

var (
	ErrExists   = errors.New("vault: already exists")
	ErrConflict = errors.New("vault: changed since it was read")
	ErrInvalid  = errors.New("vault: invalid input")
	ErrSync     = errors.New("vault: sync failed")
)

type Check struct {
	Nonce string `json:"nonce"`
	CT    string `json:"ct"`
}

type Meta struct {
	Version int    `json:"version"`
	KDF     string `json:"kdf"`
	Iter    int    `json:"iter"`
	Salt    string `json:"salt"`
	Check   Check  `json:"check"`
}

type Envelope struct {
	Version int    `json:"v"`
	Nonce   string `json:"nonce"`
	CT      string `json:"ct"`
}

type Blob struct {
	ID    string    `json:"id"`
	Size  int64     `json:"size"`
	Mtime time.Time `json:"mtime"`
	Prev  string    `json:"prev"`
}

type Vault struct {
	repo string
	git  *gitx.Repo
}

func Open(repo string, git *gitx.Repo) *Vault {
	return &Vault{repo: repo, git: git}
}

func (v *Vault) metaPath() string { return filepath.Join(v.repo, Dir, MetaName) }

func (v *Vault) notePath(id string) string {
	return filepath.Join(v.repo, Dir, id+NoteExt)
}

func (v *Vault) Meta() (Meta, bool, error) {
	data, err := os.ReadFile(v.metaPath())
	if errors.Is(err, os.ErrNotExist) {
		return Meta{}, false, nil
	}
	if err != nil {
		return Meta{}, false, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := validateMeta(m); err != nil {
		return Meta{}, false, err
	}
	return m, true, nil
}

func (v *Vault) Setup(m Meta, sync func(context.Context) error) error {
	if err := validateMeta(m); err != nil {
		return err
	}
	exists, err := fileExists(v.metaPath())
	if err != nil {
		return err
	}
	if exists {
		return ErrExists
	}
	if sync != nil {
		if err := sync(context.Background()); err != nil {
			return fmt.Errorf("%w: %w", ErrSync, err)
		}
	}
	unlock, err := v.lock()
	if err != nil {
		return err
	}
	defer unlock()
	exists, err = fileExists(v.metaPath())
	if err != nil {
		return err
	}
	if exists {
		return ErrExists
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(v.repo, Dir), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(v.metaPath(), data, 0o644); err != nil {
		return err
	}
	return v.commit(filepath.Join(Dir, MetaName), "vault: init private vault")
}

func (v *Vault) Notes() ([]Blob, error) {
	entries, err := os.ReadDir(filepath.Join(v.repo, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	blobs := make([]Blob, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, NoteExt) {
			continue
		}
		id := strings.TrimSuffix(name, NoteExt)
		if !validID(id) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(v.repo, Dir, name))
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, Blob{ID: id, Size: info.Size(), Mtime: info.ModTime(), Prev: hash(data)})
	}
	sort.Slice(blobs, func(i, j int) bool { return blobs[i].ID < blobs[j].ID })
	return blobs, nil
}

func (v *Vault) Blob(id string) (Envelope, string, error) {
	if !validID(id) {
		return Envelope{}, "", ErrInvalid
	}
	data, err := os.ReadFile(v.notePath(id))
	if err != nil {
		return Envelope{}, "", err
	}
	var e Envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return Envelope{}, "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := validateEnvelope(e); err != nil {
		return Envelope{}, "", err
	}
	return e, hash(data), nil
}

func (v *Vault) Put(id string, e Envelope, prev string) error {
	if !validID(id) {
		return ErrInvalid
	}
	if err := validateEnvelope(e); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	unlock, err := v.lock()
	if err != nil {
		return err
	}
	defer unlock()

	path := v.notePath(id)
	current, readErr := os.ReadFile(path)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	existed := readErr == nil
	if prev == "" {
		if existed {
			return ErrConflict
		}
	} else {
		if !existed || hash(current) != prev {
			return ErrConflict
		}
	}
	if err := os.MkdirAll(filepath.Join(v.repo, Dir), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(path, data, 0o644); err != nil {
		return err
	}
	msg := "vault: add private/" + id + NoteExt
	if existed {
		msg = "vault: update private/" + id + NoteExt
	}
	return v.commit(filepath.Join(Dir, id+NoteExt), msg)
}

func (v *Vault) Delete(id, prev string) error {
	if !validID(id) {
		return ErrInvalid
	}
	unlock, err := v.lock()
	if err != nil {
		return err
	}
	defer unlock()

	path := v.notePath(id)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if prev == "" || hash(data) != prev {
		return ErrConflict
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return v.commit(filepath.Join(Dir, id+NoteExt), "vault: delete private/"+id+NoteExt)
}

func (v *Vault) lock() (func(), error) {
	if v.git == nil {
		return func() {}, nil
	}
	return v.git.Lock()
}

func (v *Vault) commit(rel, msg string) error {
	if v.git == nil {
		return nil
	}
	return v.git.Commit([]string{rel}, msg)
}

func validateMeta(m Meta) error {
	if m.Version != 1 || m.KDF != "pbkdf2-sha256" {
		return fmt.Errorf("%w: unsupported meta version or kdf", ErrInvalid)
	}
	if m.Iter < 100_000 || m.Iter > 5_000_000 {
		return fmt.Errorf("%w: iteration count out of range", ErrInvalid)
	}
	salt, err := base64.StdEncoding.DecodeString(m.Salt)
	if err != nil || len(salt) != 16 {
		return fmt.Errorf("%w: salt must be 16 bytes", ErrInvalid)
	}
	nonce, err := base64.StdEncoding.DecodeString(m.Check.Nonce)
	if err != nil || len(nonce) != 12 {
		return fmt.Errorf("%w: check nonce must be 12 bytes", ErrInvalid)
	}
	ct, err := base64.StdEncoding.DecodeString(m.Check.CT)
	if err != nil || len(ct) == 0 {
		return fmt.Errorf("%w: check ciphertext is required", ErrInvalid)
	}
	return nil
}

func validateEnvelope(e Envelope) error {
	if e.Version != 1 {
		return fmt.Errorf("%w: unsupported envelope version", ErrInvalid)
	}
	nonce, err := base64.StdEncoding.DecodeString(e.Nonce)
	if err != nil || len(nonce) != 12 {
		return fmt.Errorf("%w: nonce must be 12 bytes", ErrInvalid)
	}
	ct, err := base64.StdEncoding.DecodeString(e.CT)
	if err != nil || len(ct) == 0 || len(ct) > maxBlob {
		return fmt.Errorf("%w: ciphertext size out of range", ErrInvalid)
	}
	return nil
}

func validID(id string) bool {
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

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
