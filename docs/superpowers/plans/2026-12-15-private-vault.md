# Private Vault Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an encrypted, browser-side-decrypted private vault to abyss, invisible and unreadable to the agent, with explicit moves between public notes and the vault.

**Architecture:** A new `internal/vault` package stores one `vault.json` (KDF parameters + verifier) and opaque AES-256-GCM envelopes under `private/` in the existing clone. The web UI serves a one-page `/vault` app that derives the key with WebCrypto, decrypts envelopes in the browser, and sends only ciphertext back. Move flows compose that with the existing store: make-private encrypts a public note then deletes it, publish creates a public note then deletes the envelope. The server never receives a passphrase or key; `POST /vault/render` is the single stateless endpoint that turns a decrypted body into HTML and stores nothing.

**Tech Stack:** Go 1.27 stdlib, `internal/gitx`, embedded HTML/CSS/JS assets, browser WebCrypto (PBKDF2-HMAC-SHA256 + AES-256-GCM).

**Spec:** `docs/superpowers/specs/2026-12-15-private-vault-design.md`

## Global Constraints

- No new Go module dependencies; `go.mod`/`go.sum` unchanged.
- Passphrase and derived key never reach the server, a file, a log, a cookie, localStorage or a commit.
- Server-side storage is ciphertext only; the only plaintext request is `POST /vault/render`, which persists and logs nothing.
- KDF: PBKDF2-HMAC-SHA256, 32-byte key, default 600 000 iterations, 16-byte salt, iterations accepted in 100 000–5 000 000 from `vault.json`.
- AES-256-GCM: 12-byte random nonce per encryption; AAD `abyss-private-v1:<id>`; note id is 32 lowercase hex chars; envelope cap 5 MiB.
- `private/` must never be visible to the existing CLI or web routes; `store.listRels` keeps walking only `human/` and `agent/`.
- Every vault response carries `Cache-Control: no-store`.
- Existing routes, templates, tests and agent-visible output stay unchanged for existing notes.
- Passphrase minimum 12 characters, enforced in the browser only; no recovery path.
- Moving a note between public and private either completes or leaves the
  original in place; no note may disappear on a partial failure.
- Moving a public note into the vault does not remove plaintext already in git
  history or on the remote; the UI warns before every make-private.

## Review Focus

- Passphrase or key reaching the server or browser storage: `POST /vault/setup` must reject unknown fields, and no handler may accept or persist a passphrase/key.
- Private title/tag/body leaking through `/`, `/search`, `/search.json`, `/tags`, `/graph`: every existing route stays free of the private sentinel in both locked and unlocked states.
- Setup on a second clone clobbering the salt: a sync that brings an existing `private/vault.json` must make `Setup` refuse and leave the local file absent.
- Concurrent save overwriting newer ciphertext: `prev` mismatch returns 409 and leaves the file byte-identical.
- Corrupt or tampered envelope: invalid JSON/base64/AAD must be reported, never silently deleted or rewritten.
- Partial move: the second half failing (stale public note, failed envelope delete) must leave the original note readable and both sides reported.

---

### Task 1: `internal/vault` repository package

**Files:**
- Create: `internal/vault/vault.go`
- Create: `internal/vault/vault_test.go`

**Interfaces:**
- Consumes: `gitx.Open`, `(*gitx.Repo).Lock`, `(*gitx.Repo).Commit`, `gitx.Init` (tests).
- Produces:
  - `const Dir = "private"`, `const MetaName = "vault.json"`, `const NoteExt = ".note"`
  - `type Check struct { Nonce string; CT string }` (JSON `nonce`, `ct`)
  - `type Meta struct { Version int; KDF string; Iter int; Salt string; Check Check }`
  - `type Envelope struct { Version int; Nonce string; CT string }` (JSON `v`, `nonce`, `ct`)
  - `type Blob struct { ID string; Size int64; Mtime time.Time }`
  - `var ErrExists, ErrConflict, ErrInvalid error`
  - `func Open(repo string, git *gitx.Repo) *Vault`
  - `func (v *Vault) Meta() (Meta, bool, error)`
  - `func (v *Vault) Setup(m Meta, sync func(context.Context) error) error`
  - `func (v *Vault) Notes() ([]Blob, error)`
  - `func (v *Vault) Blob(id string) (Envelope, string, error)`
  - `func (v *Vault) Put(id string, e Envelope, prev string) error`
  - `func (v *Vault) Delete(id, prev string) error`

- [ ] **Step 1: Write the failing tests**

In `internal/vault/vault_test.go` create a helper and the first tests:

```go
func newVault(t *testing.T) (*Vault, string) {
	t.Helper()
	repoDir := t.TempDir()
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}
	if err := gitx.Init(repoDir, "", id, nil); err != nil { t.Fatal(err) }
	repo, err := gitx.Open(repoDir)
	if err != nil { t.Fatal(err) }
	repo.Ident = id
	return Open(repoDir, repo), repoDir
}

func validMeta() Meta {
	return Meta{Version: 1, KDF: "pbkdf2-sha256", Iter: 600000,
		Salt: base64.StdEncoding.EncodeToString(make([]byte, 16)),
		Check: Check{Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)), CT: "AAAA"}}
}

func validEnvelope() Envelope {
	return Envelope{Version: 1, Nonce: base64.StdEncoding.EncodeToString(make([]byte, 12)), CT: "AAAA"}
}
```

Tests to write (names and assertions):

```go
func TestSetupRefusesWhenVaultExists(t *testing.T)          // write private/vault.json, Setup -> ErrExists
func TestSetupRefusesWhenSyncBringsVault(t *testing.T)      // sync stub writes private/vault.json, Setup -> ErrExists, local file still absent
func TestSetupValidatesMeta(t *testing.T)                   // iter 99_999 -> ErrInvalid; salt 15 bytes -> ErrInvalid; Setup writes + commits on success
func TestPutCreateUpdateDelete(t *testing.T)                // Put(id, env, "") creates; Blob returns same envelope and sha; Put(id, env2, sha) updates; Delete(id, sha2) removes; git log has 3 commits
func TestPutPrevMismatch(t *testing.T)                      // Put with wrong prev -> ErrConflict and file bytes unchanged
func TestPutRejectsBadInput(t *testing.T)                   // id "XYZ", nonce 11 bytes, ct over maxBlob -> ErrInvalid
func TestBlobRejectsTamperedEnvelope(t *testing.T)          // write "not json" to private/<id>.note -> Blob error, file still present
func TestNotesListsOnlyNoteFiles(t *testing.T)              // vault.json + <id>.note -> one Blob with size/mtime
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/vault`
Expected: FAIL, package or symbols undefined.

- [ ] **Step 3: Implement the package**

Rules to implement in `internal/vault/vault.go`:

- `Meta`: read `private/vault.json`; `os.ErrNotExist` → `Meta{}, false, nil`; validate and return true.
- `validateMeta`: version 1, kdf `pbkdf2-sha256`, iter 100 000–5 000 000, salt decodes to 16 bytes, check nonce 12 bytes, check CT non-empty.
- `Setup`: `ErrExists` if local file exists; call `sync` when non-nil and return a wrapped error if it fails; `ErrExists` again if the pull brought a file; create `private/`, write `vault.json` atomically (temp + rename), commit `vault: init private vault`.
- `Notes`: list `private/*.note`, ignore everything else, stat each, sort by id; return `Blob` with size and mtime.
- `Blob`: validate id, read `private/<id>.note`, parse and validate envelope, return it plus `sha256` hex of the stored bytes. Unknown id → error wrapping `os.ErrNotExist`.
- `Put`: validate id and envelope (version 1, nonce 12 bytes, 0 < decoded CT ≤ 5 MiB), take the git lock, compare `prev` with the current file hash (`prev == ""` means the file must not exist), atomically write canonical `json.Marshal(e)` bytes, commit `vault: add|update private/<id>.note`.
- `Delete`: validate id, require a matching `prev`, remove the file, commit `vault: delete private/<id>.note`.
- All mismatches return `ErrConflict`; shape problems return `ErrInvalid`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/vault`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/vault
git commit -m "feat(vault): add encrypted vault storage"
```

---

### Task 2: Web routes for the vault (server side)

**Files:**
- Create: `internal/web/vault.go`
- Create: `internal/web/vault_test.go`
- Modify: `internal/web/web.go` — add `Vault *vault.Vault` field and register routes in `Handler`
- Modify: `internal/cli/commands.go` — set `srv.Vault` in `cmdServe`

**Interfaces:**
- Consumes: Task 1 types and methods.
- Produces:
  - `Server.Vault *vault.Vault` (nil disables every `/vault*` route with 404)
  - `GET /vault/meta` → `{"exists":false}` or the `vault.Meta` JSON
  - `POST /vault/setup` → body `vault.Meta`, `200 {"ok":true}`, `409` on `ErrExists`
  - `GET /vault/notes` → `[]vault.Blob`
  - `GET /vault/notes/{id}` → `{"id","prev","envelope"}`
  - `PUT /vault/notes/{id}` → body `{"prev","envelope"}`, `200 {"ok":true}`, `409` on conflict
  - `POST /vault/notes/{id}/delete` → body `{"prev"}`, `200 {"ok":true}`
  - `POST /vault/render` → body `{"body"}`, `200 {"html"}`; nothing persisted

- [ ] **Step 1: Write the failing tests**

In `internal/web/vault_test.go` build a server on a real temp repo and git:

```go
func newVaultServer(t *testing.T) (*Server, string) {
	t.Helper()
	repoDir := t.TempDir()
	id := gitx.Ident{Name: "Tester", Email: "tester@example.com"}
	if err := gitx.Init(repoDir, "", id, nil); err != nil { t.Fatal(err) }
	repo, err := gitx.Open(repoDir)
	if err != nil { t.Fatal(err) }
	repo.Ident = id
	s := newTestServer()
	s.Vault = vault.Open(repoDir, repo)
	return s, repoDir
}
```

Tests to write:

```go
func TestVaultRoutesDisabledWithoutVault(t *testing.T)  // GET /vault/meta -> 404
func TestVaultMetaEmpty(t *testing.T)                   // {"exists":false}
func TestVaultSetupAndMeta(t *testing.T)                // POST meta -> 200; GET meta -> exists true; second setup -> 409; file committed
func TestVaultSetupRejectsUnknownFields(t *testing.T)   // body with extra "passphrase" -> 400, no vault written
func TestVaultBlobPutDelete(t *testing.T)               // PUT create -> GET returns prev; PUT with prev -> 200; PUT stale prev -> 409; DELETE -> 200; GET -> 404
func TestVaultNoStoreOnEveryRoute(t *testing.T)          // every /vault* response has Cache-Control: no-store
func TestVaultRenderIsStateless(t *testing.T)            // POST body "# Hi" -> html contains <h1>; repo has no new files/commits
func TestVaultPrivateContentNotInExistingRoutes(t *testing.T) // create private/<id>.note containing sentinel; /, /search, /search.json, /tags, /graph never contain it
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/web -run TestVault`
Expected: FAIL, routes/field undefined.

- [ ] **Step 3: Implement `internal/web/vault.go` and wire it up**

- Add helpers `writeJSON(w, status, v)` and `readJSON(r, dst, maxBytes)`; `json.Decoder.DisallowUnknownFields()`.
- `POST /vault/setup`: decode `vault.Meta`, call `s.Vault.Setup(m, s.SyncFn)`, map `ErrExists`→409, `ErrInvalid`→400, success→`s.Touch()` and `{"ok":true}`.
- `GET /vault/notes/{id}`: `s.Vault.Blob(id)`, map not-exist→404, return `{"id":id,"prev":sha,"envelope":env}`.
- `PUT /vault/notes/{id}`: decode `{Prev string, Envelope vault.Envelope}`, call `Put`, `ErrConflict`→409, `ErrInvalid`→400, success→`Touch()`.
- `POST /vault/notes/{id}/delete`: decode `{Prev string}`, call `Delete`, same mapping.
- `POST /vault/render`: decode `{Body string}` (1 MiB cap), return `{"html": string(renderMarkdown("private/note", []byte(body)))}`.
- `GET /vault`: render `mustPage("vault.html")` with `pageData{Title:"vault", Nav:"vault"}`.
- Every handler starts with `w.Header().Set("Cache-Control","no-store")`; `nil` `s.Vault` returns 404.
- In `Handler()` register the routes above; in `cmdServe` set `srv.Vault = vault.Open(e.cfg.Clone, e.repo)`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/web -run TestVault` then `go test ./internal/web`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/web/vault.go internal/web/vault_test.go internal/web/web.go internal/cli/commands.go
git commit -m "feat(web): serve ciphertext vault routes"
```

---

### Task 3: `/vault` page shell, unlock, list and reader

**Files:**
- Create: `internal/web/templates/vault.html`
- Create: `internal/web/assets/vault.js`
- Create: `internal/web/assets/vault.css` or append a scoped block to `style.css`
- Modify: `internal/web/templates/layout.html` — sidebar link to `/vault`

**Interfaces:**
- Consumes: Task 2 routes and envelope/meta JSON shapes.
- Produces: page markup ids used by Task 4: `#vault-app`, `#vault-unlock`, `#vault-setup`, `#vault-lock`, `#vault-list`, `#vault-search`, `#vault-new`, `#vault-reader`, `#vault-editor`, `#vault-error`.

- [ ] **Step 1: Write the failing Go test**

In `internal/web/vault_test.go`:

```go
func TestVaultPageRendersShell(t *testing.T) {
	s, _ := newVaultServer(t)
	rec := do(t, s.Handler(), http.MethodGet, "/vault", "", nil, nil)
	if rec.Code != http.StatusOK { t.Fatalf("status %d", rec.Code) }
	body := rec.Body.String()
	for _, want := range []string{`id="vault-app"`, `/static/vault.js?`, `href="/vault"`} {
		if !strings.Contains(body, want) { t.Fatalf("missing %q", want) }
	}
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./internal/web -run TestVaultPage`
Expected: FAIL (template/asset missing).

- [ ] **Step 3: Add the template, the asset and the sidebar link**

`vault.html` defines `{{define "content"}}` with: a heading, `#vault-error`, `#vault-setup` form (passphrase + confirm + warning text, hidden), `#vault-unlock` form (passphrase, hidden), `#vault-app` (hidden) containing `#vault-toolbar` (search `#vault-search`, `#vault-new`, `#vault-lock`), `#vault-list`, `#vault-reader` and `#vault-editor` placeholders. Include `<script defer src="{{asset "vault.js"}}"></script>` at the end of the content block.

`layout.html`: add one nav link after graph:

```html
<a{{if eq .Nav "vault"}} class="active"{{end}} href="/vault" title="private vault">
  <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg>
  <span class="nav-label">vault</span>
</a>
```

- [ ] **Step 4: Implement `vault.js` unlock/list/reader**

Structure as one IIFE with `"use strict"` and module-level `state = {key:null, meta:null, notes:[]}`:

- `b64(bytes)`, `unb64(str)`, `encJSON()`, `decJSON()` using `crypto.subtle`; AAD `"abyss-private-v1:" + id`; check blob uses no AAD.
- `deriveKey(pass, meta)` returns a non-extractable AES-GCM `CryptoKey` via PBKDF2 (import raw passphrase, derive key with salt, iterations, SHA-256).
- On load: `GET /vault/meta`; `exists:false` → show `#vault-setup`, else `#vault-unlock`.
- Setup submit: validate 12 chars and confirmation, generate 16 random salt bytes, derive, encrypt the check constant `abyss-vault-check-v1` with a random 12-byte nonce, `POST /vault/setup` with the meta JSON; then unlock.
- Unlock submit: derive, `decJSON` the check; GCM failure shows `wrong passphrase`; success hides forms, shows `#vault-app`, calls `loadNotes()`.
- `loadNotes()`: `GET /vault/notes`, `Promise.all` each `GET /vault/notes/{id}`, `decJSON(envelope, id)` into `{id, prev, title, tags, body, created, updated}`; a failed decrypt keeps `{id, prev, broken:true}`. Render the list with `textContent` only, newest updated first.
- `#vault-search` input filters `state.notes` by lowercase tokens over title, tags and body.
- Clicking a note: `POST /vault/render` with its body, set `#vault-reader` inner HTML to the returned `html`, unhide it, call `window.abyssViewer.enhance(reader)`.
- `#vault-lock` and `pagehide` clear `state.key` and show the unlock form; `pageshow` with `event.persisted` also locks.

- [ ] **Step 5: Verify syntax and pass the test**

Run: `node --check internal/web/assets/vault.js && go test ./internal/web -run TestVaultPage`
Expected: syntax OK, PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/web/templates/vault.html internal/web/assets/vault.js internal/web/assets/style.css internal/web/templates/layout.html internal/web/vault_test.go
git commit -m "feat(web): add vault unlock and reader UI"
```

---

### Task 4: Vault editor, save, delete and preview

**Files:**
- Modify: `internal/web/assets/vault.js`
- Modify: `internal/web/templates/vault.html`
- Modify: `internal/web/vault_test.go`

**Interfaces:**
- Consumes: Task 3 page ids and `state.notes`.
- Produces: client functions `openEditor(note)`, `saveNote()`, `deleteNote()`, `preview()`; uses `PUT /vault/notes/{id}` and `POST /vault/notes/{id}/delete`.

- [ ] **Step 1: Write the failing test**

`TestVaultEditorPageHasFields` asserts the page contains `id="vault-title"`, `id="vault-tags"`, `id="vault-body"`, `id="vault-preview"`, `id="vault-save"`, `id="vault-delete"`.

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./internal/web -run TestVaultEditorPage`
Expected: FAIL.

- [ ] **Step 3: Implement the editor**

- Add fields inside `#vault-editor`: title input `#vault-title`, tags input `#vault-tags`, textarea `#vault-body`, preview `#vault-preview`, save `#vault-save`, delete `#vault-delete`, cancel.
- `openEditor(note)`: fill fields from `note` or empty for new; hide reader/list, show editor.
- `saveNote()`: canonicalise tags in the browser (lowercase, keep `[a-z0-9._-]`, collapse runs, trim, max 64, dedupe); id = existing id or 32 hex chars from `crypto.getRandomValues`; payload `{title,tags,body,created,updated}` with `updated = new Date().toISOString()` and `created` kept; encrypt with AAD `abyss-private-v1:<id>`; `PUT /vault/notes/{id}` body `{prev, envelope}`; `409` → show "note changed in another tab, reload" and keep the editor open with the typed text; success → reload list and reader.
- `deleteNote()`: `confirm("delete this note?")`, `POST /vault/notes/{id}/delete` with `prev`, then reload list.
- `preview()`: debounce 250 ms, `POST /vault/render`, set `#vault-preview` inner HTML, call `window.abyssViewer.enhance(preview)`.
- New note: `#vault-new` opens an empty editor with `prev = ""`.

- [ ] **Step 4: Run the tests and the syntax check**

Run: `node --check internal/web/assets/vault.js && go test ./internal/web`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/web/assets/vault.js internal/web/templates/vault.html internal/web/vault_test.go
git commit -m "feat(web): add vault editor and save/delete"
```

---

### Task 5: Move notes between public and private

**Files:**
- Modify: `internal/web/vault.go` — add source/delete/publish handlers
- Modify: `internal/web/web.go` — register the three routes
- Modify: `internal/web/templates/view.html` — **make private** link
- Modify: `internal/web/templates/vault.html` — publish author control
- Modify: `internal/web/assets/vault.js` — move flows
- Modify: `internal/web/vault_test.go`

**Interfaces:**
- Consumes: Tasks 1–4, plus `safeRef`, `Store.ReadActor`, `Store.Delete`, `Store.Create`.
- Produces:
  - `GET /vault/source/{path...}` → `{rel,title,tags,body,created,updated,author}`; 404 unless a `human/` or `agent/` note.
  - `POST /vault/source/delete` body `{rel, updated}` → `{ok:true}`; 409 on `store.ErrStale`, 404 when absent.
  - `POST /vault/publish` body `{author,title,tags,body}` → `{rel}`; empty tags become `["untagged"]`; author is `human` or `agent`, default human.

- [ ] **Step 1: Write the failing tests**

```go
func TestVaultSourceReturnsPublicNote(t *testing.T)   // seed fakeNotes with a human note; GET /vault/source/human/... -> JSON body/title/tags
func TestVaultSourceRejectsUnsafeRef(t *testing.T)     // private/../x.md and missing note -> 404
func TestVaultSourceDeleteStaleGuard(t *testing.T)     // delete with wrong updated -> 409, note still listed
func TestVaultPublishCreatesNote(t *testing.T)         // author agent, tags [] -> file under agent/ with tag untagged
func TestVaultPublishRejectsBadAuthor(t *testing.T)    // author "root" -> 400
func TestNotePageHasMakePrivateLink(t *testing.T)      // GET /n/human/... contains href="/vault?move=human/..."
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/web -run 'VaultSource|VaultPublish|MakePrivate'`
Expected: FAIL, routes missing.

- [ ] **Step 3: Implement the server handlers**

- `GET /vault/source/{path...}`: `safeRef(rel)` required; `s.Store.ReadActor(store.Human, rel)`; not-exist → 404; return the note fields as JSON.
- `POST /vault/source/delete`: decode `{Rel string, Updated time.Time}`; require `safeRef`; `s.Store.Delete(store.WriteOpts{Actor: store.Human, IfUpdated: updated}, rel)`; map `store.ErrStale`→409, not-exist→404; `Touch()` on success.
- `POST /vault/publish`: decode `{Author, Title, Tags, Body}`; author must be `human` or `agent` (empty means human); empty/blank tags → `[]string{"untagged"}`; `s.Store.Create(store.CreateOpts{Tags: tags, Title: title, Body: []byte(body), Actor: actor, Now: s.Now()})`; map `store.ErrTagsRequired`→400; `Touch()`; return `{"rel": note.Rel}`.
- Register `GET /vault/source/{path...}`, `POST /vault/source/delete`, `POST /vault/publish`; keep `no-store` and the nil-vault 404.

- [ ] **Step 4: Add the make-private link and the client move flows**

- `view.html`: add an anchor near the note actions: `<a class="icon-btn" href="/vault?move={{.Rel}}">make private</a>`. It appears only on the normal note page.
- `vault.js` on load reads `?move=`: after unlock, `GET /vault/source/<rel>`, then `confirm("…plaintext lama tetap ada di git history/remote…")`; on accept encrypt and PUT the new envelope, then `POST /vault/source/delete` with `updated`. If the delete fails, `DELETE /vault/notes/<id>` with the new `prev` to roll back and show both sides' status. Clear the query string with `history.replaceState` afterwards.
- Publish control in the reader/editor: author `<select id="vault-author">` (`human`, `agent`), a `publish` button; send `{author,title,tags,body}`, on success `POST /vault/notes/{id}/delete` with `prev`, then show the new `/n/<rel>` link. If the delete fails, keep both and report both paths.

- [ ] **Step 5: Run tests and the syntax check**

Run: `node --check internal/web/assets/vault.js && go test ./internal/web`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/web/vault.go internal/web/web.go internal/web/vault_test.go internal/web/templates/view.html internal/web/templates/vault.html internal/web/assets/vault.js
git commit -m "feat(web): move notes between public and private"
```

---

### Task 6: Agent surface, docs and final verification

**Files:**
- Create: `internal/store/private_test.go`
- Modify: `internal/cli/cli_test.go` — add the CLI assertion
- Modify: `internal/cli/SKILL.md` — add the `private/` rule
- Modify: `README.md` — one short "private vault" line with the no-recovery warning

**Interfaces:**
- Consumes: Tasks 1–5.
- Produces: tests that pin the agent contract.

- [ ] **Step 1: Write the failing tests**

`internal/store/private_test.go`:

```go
func TestPrivateVaultIsNotANote(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "private/vault.json"), `{"version":1}`)
	writeFile(t, filepath.Join(repo, "private/0123456789abcdef0123456789abcdef.note"), `{"v":1,"nonce":"","ct":""}`)
	s, err := Open(repo, nil)
	if err != nil { t.Fatal(err) }
	notes, err := s.List(Filter{})
	if err != nil || len(notes) != 0 { t.Fatalf("notes=%v err=%v", notes, err) }
	if _, err := Resolve(repo, "private/0123456789abcdef0123456789abcdef.note"); err == nil {
		t.Fatal("private path resolved as a note")
	}
}
```

`internal/cli/cli_test.go`:

```go
func TestCLIIgnoresPrivateVault(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.repoDir, "private")
	if err := os.MkdirAll(dir, 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(dir, "0123456789abcdef0123456789abcdef.note"), []byte(`{"v":1}`), 0o644); err != nil { t.Fatal(err) }
	code, out, _ := runCLI(t, nil, "ls")
	if code != 0 || strings.Contains(out, "private") { t.Fatalf("ls=%q code=%d", out, code) }
	code, out, _ = runCLI(t, nil, "search", "anything")
	if code != 0 || strings.Contains(out, "private") { t.Fatalf("search=%q code=%d", out, code) }
	code, _, _ = runCLI(t, nil, "read", "private/0123456789abcdef0123456789abcdef.note")
	if code == 0 { t.Fatal("read private/ succeeded") }
}
```

- [ ] **Step 2: Run them to verify the current state**

Run: `go test ./internal/store ./internal/cli -run 'Private|IgnoresPrivate'`
Expected: store test PASS, CLI test PASS (the design relies on the existing walk); if either fails, fix the walker, not the test.

- [ ] **Step 3: Update the agent docs**

Append to `internal/cli/SKILL.md` under the human-notes section:

```markdown
## Private vault

`private/` is the human's encrypted vault. Its `*.note` files are AES-GCM
ciphertext and `private/vault.json` holds only KDF parameters; the passphrase
never touches this machine's CLI. Never read, decrypt, guess, edit or delete
anything under `private/`, and never treat a vault file as a note. The CLI
cannot resolve these paths; do not work around that with shell commands.
```

Add one line to `README.md`:

```markdown
Private notes live under `private/` as ciphertext; the web UI unlocks them in
the browser, and a forgotten passphrase cannot be recovered.
```

- [ ] **Step 4: Run the full gate**

Run: `gofmt -l . && go vet ./... && go test ./... && git status --short`
Expected: `gofmt -l` prints nothing, vet and tests pass, `git status` shows only the intended edits.

- [ ] **Step 5: Manual browser smoke (human)**

Run: `go run ./cmd/abyss serve`, open `http://127.0.0.1:7777/vault`, set a passphrase, create a note with a title, tag and mermaid block, save, reload the page (must be locked again), unlock and verify the note, then close the tab and confirm the server stores only `private/*.note` and `private/vault.json` with no plaintext in `git log -p`. Then: make-private an existing `human/` note (warning shown, original gone, vault copy readable), publish it back to `agent/` (new note visible at `/n/agent/...`, envelope gone), and confirm the old plaintext is still visible in `git log -p` as the warning said.

- [ ] **Step 6: Commit**

```bash
git add internal/store/private_test.go internal/cli/cli_test.go internal/cli/SKILL.md README.md
git commit -m "docs(skill): mark private vault off-limits to the agent"
```
