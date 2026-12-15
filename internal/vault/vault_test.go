package vault

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"abyss/internal/gitx"
)

func newVault(t *testing.T) (*Vault, string) {
	t.Helper()
	repoDir := t.TempDir()
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}
	if err := gitx.Init(repoDir, "", id, nil); err != nil {
		t.Fatal(err)
	}
	repo, err := gitx.Open(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	repo.Ident = id
	return Open(repoDir, repo), repoDir
}

func validMeta() Meta {
	return Meta{Version: 1, KDF: "pbkdf2-sha256", Iter: 600000,
		Salt: base64.StdEncoding.EncodeToString(make([]byte, 16)),
		Check: Check{
			Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)),
			CT:    "AAAA",
		}}
}

func validEnvelope() Envelope {
	return Envelope{Version: 1, Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)), CT: "AAAA"}
}

func testID(n byte) string {
	out := make([]byte, 32)
	for i := range out {
		out[i] = "0123456789abcdef"[int(n)%16]
	}
	return string(out)
}

func TestSetupRefusesWhenVaultExists(t *testing.T) {
	v, repo := newVault(t)
	if err := os.MkdirAll(filepath.Join(repo, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, Dir, MetaName)
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := v.Setup(validMeta(), nil); !errors.Is(err, ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
}

func TestSetupRefusesWhenSyncBringsVault(t *testing.T) {
	v, repo := newVault(t)
	sentinel := []byte(`{"version":1,"from":"remote"}`)
	sync := func(context.Context) error {
		if err := os.MkdirAll(filepath.Join(repo, Dir), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(repo, Dir, MetaName), sentinel, 0o644)
	}
	if err := v.Setup(validMeta(), sync); !errors.Is(err, ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
	got, err := os.ReadFile(filepath.Join(repo, Dir, MetaName))
	if err != nil || string(got) != string(sentinel) {
		t.Fatalf("pulled vault was overwritten: %q, %v", got, err)
	}
}

func TestSetupValidatesMeta(t *testing.T) {
	v, repo := newVault(t)
	bad := validMeta()
	bad.Iter = 99_999
	if err := v.Setup(bad, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("low iter err = %v", err)
	}
	bad = validMeta()
	bad.Salt = base64.StdEncoding.EncodeToString(make([]byte, 15))
	if err := v.Setup(bad, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("short salt err = %v", err)
	}
	if err := v.Setup(validMeta(), nil); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, Dir, MetaName)); err != nil {
		t.Fatalf("meta missing: %v", err)
	}
	if meta, exists, err := v.Meta(); err != nil || !exists || meta.Iter != 600000 {
		t.Fatalf("meta = %+v exists=%v err=%v", meta, exists, err)
	}
}

func TestPutCreateUpdateDelete(t *testing.T) {
	v, repo := newVault(t)
	id := testID(1)
	env := validEnvelope()
	if err := v.Put(id, env, ""); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, prev, err := v.Blob(id)
	if err != nil || got.Nonce != env.Nonce || prev == "" {
		t.Fatalf("blob = %+v prev=%q err=%v", got, prev, err)
	}
	env.CT = "BBBB"
	if err := v.Put(id, env, prev); err != nil {
		t.Fatalf("update: %v", err)
	}
	_, prev2, err := v.Blob(id)
	if err != nil || prev2 == prev {
		t.Fatalf("update did not change hash: %q -> %q (%v)", prev, prev2, err)
	}
	if err := v.Delete(id, prev2); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, Dir, id+NoteExt)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("note still exists: %v", err)
	}
}

func TestPutPrevMismatch(t *testing.T) {
	v, repo := newVault(t)
	id := testID(2)
	if err := v.Put(id, validEnvelope(), ""); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(repo, Dir, id+NoteExt))
	env := validEnvelope()
	env.CT = "CCCC"
	if err := v.Put(id, env, strings.Repeat("0", 64)); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	after, _ := os.ReadFile(filepath.Join(repo, Dir, id+NoteExt))
	if string(before) != string(after) {
		t.Fatalf("conflict changed bytes: %q -> %q", before, after)
	}
}

func TestPutRejectsBadInput(t *testing.T) {
	v, _ := newVault(t)
	bad := validEnvelope()
	bad.Nonce = base64.StdEncoding.EncodeToString(make([]byte, 11))
	cases := []struct {
		name string
		id   string
		env  Envelope
	}{
		{"id", "XYZ", validEnvelope()},
		{"nonce", testID(3), bad},
		{"version", testID(3), Envelope{Version: 2, Nonce: validEnvelope().Nonce, CT: "AAAA"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := v.Put(tc.id, tc.env, ""); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestBlobRejectsTamperedEnvelope(t *testing.T) {
	v, repo := newVault(t)
	id := testID(4)
	if err := os.MkdirAll(filepath.Join(repo, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, Dir, id+NoteExt)
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.Blob(id); err == nil {
		t.Fatal("tampered envelope parsed")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("tampered file was removed: %v", err)
	}
}

func TestNotesListsOnlyNoteFiles(t *testing.T) {
	v, repo := newVault(t)
	if err := v.Setup(validMeta(), nil); err != nil {
		t.Fatal(err)
	}
	id := testID(5)
	if err := v.Put(id, validEnvelope(), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, Dir, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	blobs, err := v.Notes()
	if err != nil || len(blobs) != 1 || blobs[0].ID != id || blobs[0].Size <= 0 {
		t.Fatalf("blobs = %+v err=%v", blobs, err)
	}
	if blobs[0].Mtime.IsZero() || time.Since(blobs[0].Mtime) > time.Minute {
		t.Fatalf("mtime = %v", blobs[0].Mtime)
	}
}

func TestSetupSerializesConcurrent(t *testing.T) {
	v, _ := newVault(t)
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	sync := func(context.Context) error {
		started <- struct{}{}
		<-release
		return nil
	}
	errc := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errc <- v.Setup(validMeta(), sync) }()
	}
	<-started
	<-started
	close(release)
	err1, err2 := <-errc, <-errc
	ok, exists := 0, 0
	for _, err := range []error{err1, err2} {
		if err == nil {
			ok++
		} else if errors.Is(err, ErrExists) {
			exists++
		} else {
			t.Fatalf("unexpected err: %v", err)
		}
	}
	if ok != 1 || exists != 1 {
		t.Fatalf("ok=%d exists=%d (%v, %v)", ok, exists, err1, err2)
	}
}

func TestSetupWrapsSyncError(t *testing.T) {
	v, _ := newVault(t)
	want := errors.New("offline")
	err := v.Setup(validMeta(), func(context.Context) error { return want })
	if !errors.Is(err, ErrSync) || !errors.Is(err, want) {
		t.Fatalf("err = %v, want ErrSync wrapping %v", err, want)
	}
}

func TestRekeyReplacesMetaAndAllNotes(t *testing.T) {
	v, _ := newVault(t)
	if err := v.Setup(validMeta(), nil); err != nil {
		t.Fatal(err)
	}
	ids := []string{testID(1), testID(2)}
	for _, id := range ids {
		if err := v.Put(id, validEnvelope(), ""); err != nil {
			t.Fatal(err)
		}
	}
	newMeta := validMeta()
	newMeta.Iter = 700000
	newMeta.Salt = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	notes := make([]RekeyNote, 0, len(ids))
	for i, id := range ids {
		e := validEnvelope()
		e.CT = []string{"BBBB", "CCCC"}[i]
		notes = append(notes, RekeyNote{ID: id, Envelope: e})
	}
	if err := v.Rekey(newMeta, notes); err != nil {
		t.Fatalf("rekey: %v", err)
	}
	gotMeta, exists, err := v.Meta()
	if err != nil || !exists || gotMeta.Iter != 700000 || gotMeta.Salt != newMeta.Salt {
		t.Fatalf("meta = %+v exists=%v err=%v", gotMeta, exists, err)
	}
	for i, id := range ids {
		got, _, err := v.Blob(id)
		if err != nil || got.CT != notes[i].Envelope.CT {
			t.Fatalf("note %s = %+v err=%v", id, got, err)
		}
	}
}

func TestRekeyRejectsIncompleteSet(t *testing.T) {
	v, _ := newVault(t)
	if err := v.Setup(validMeta(), nil); err != nil {
		t.Fatal(err)
	}
	id := testID(3)
	if err := v.Put(id, validEnvelope(), ""); err != nil {
		t.Fatal(err)
	}
	oldMeta := validMeta()
	oldMeta.Iter = 700000
	if err := v.Rekey(oldMeta, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing note err = %v, want ErrInvalid", err)
	}
	if got, _, err := v.Meta(); err != nil || got.Iter != 600000 {
		t.Fatalf("meta changed on rejected rekey: %+v err=%v", got, err)
	}
	if _, _, err := v.Blob(id); err != nil {
		t.Fatalf("note damaged on rejected rekey: %v", err)
	}
	bad := RekeyNote{ID: id, Envelope: Envelope{Version: 2}}
	if err := v.Rekey(oldMeta, []RekeyNote{bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad envelope err = %v, want ErrInvalid", err)
	}
}
