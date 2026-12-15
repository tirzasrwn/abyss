package store

import (
	"path/filepath"
	"testing"
)

func TestPrivateVaultIsNotANote(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "private/vault.json"), `{"version":1}`)
	writeFile(t, filepath.Join(repo, "private/0123456789abcdef0123456789abcdef.note"), `{"v":1,"nonce":"","ct":""}`)
	s, err := Open(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := s.List(Filter{})
	if err != nil || len(notes) != 0 {
		t.Fatalf("notes=%v err=%v", notes, err)
	}
	if _, err := Resolve(repo, "private/0123456789abcdef0123456789abcdef.note"); err == nil {
		t.Fatal("private path resolved as a note")
	}
}
