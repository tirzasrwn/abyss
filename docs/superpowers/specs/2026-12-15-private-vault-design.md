# Abyss: encrypted private vault

**Status:** draft for approval
**Date:** 2026-12-15
**Related:** `2026-12-12-abyss-design.md` (storage, permissions), `2026-12-12-editor-tags-design.md` (tags, editor)

## Intent

The human keeps some notes that no agent may read: personal, sensitive, or
simply "not for the agent". Today every note lives as plaintext in the git
clone, so `abyss search`, `grep ~/.local/share/abyss`, `git log -p` and any
shell command the agent runs can read all of them.

The human chose encryption at rest with the key held by the browser
(approach C3 below), not by the server. The passphrase never leaves the
browser tab; the server stores and serves ciphertext only. That keeps the
agent out even while the vault is open in the human's browser, which a
server-side key would not: `guard` provides no authentication, so any local
process could call the decrypted endpoint.

## Goals

- A separate private area in the web UI where the human creates, reads, edits,
  searches and deletes notes with markdown and tag support.
- Notes are AES-256-GCM ciphertext on disk and in git. Title, tags, body and
  timestamps are all inside the ciphertext; the file name is random.
- The passphrase is entered in the browser, never sent to the server, never
  stored, never committed, never logged. Derivation and decryption happen in
  the browser via WebCrypto. The server holds no key and can decrypt nothing.
- The agent surface stays exactly as it is: the CLI never lists, searches,
  resolves or reads a private note, and an attempt is refused. No agent command
  exposes the vault.
- Existing notes, routes, editor, search, tags, graph and sync keep working
  unchanged. Private notes are backed up like any other file, as ciphertext.
- Losing the browser tab, a manual lock, or closing the browser makes the vault
  unreadable until the passphrase is entered again. No key material is written
  to disk, browser storage or a cookie.
- The human can move a note both ways: a `human/` or `agent/` note into the
  vault (make private), and a vault note back out to `human/` or `agent/`
  (publish), keeping title, tags and body. Moving never loses the note: if one
  half fails, the note stays in its original place and the UI says so.

## Non-goals

- Recovering lost data. No key escrow, no reset link, no recovery phrase. A
  forgotten passphrase means the private notes are gone; the UI says so before
  setup and cannot change that.
- Erasing plaintext that is already in git history or on the remote. Moving an
  existing note into the vault is supported, but the old plaintext versions
  stay in history and remain agent-readable; the UI says this before the move.
  Removing them needs a separate history rewrite and is out of scope.
- Bulk moves, moving a note between `human/` and `agent/`, or merging two notes
  into one.
- Protecting against a malicious process that reads the browser's memory
  (`ptrace`, remote debugging port) or the screen. The boundary is: files,
  git, the remote, the agent CLI and the agent's ordinary shell commands.
- Private attachments or images. `/files/` keeps serving only `human/` and
  `agent/`; a private note's relative image will not load.
- Integrity against a hostile local process. Such a process can delete or
  overwrite ciphertext, exactly as it can delete any note file; git history
  recovers it. No confidentiality is lost.
- Encrypting `human/` or `agent/` notes, per-note keys, sharing a private note
  with the agent, multi-user access, or a CLI/`abyss vault` command.
- Hiding that a vault exists. `private/vault.json`, the number of ciphertext
  files and their commit times are visible. Only content and metadata inside
  each note are secret.

## Anti-goals

- Passphrase or derived key touching the server, the repository, a temp file,
  a log line, a cookie, localStorage or a commit. Tests assert the server never
  receives either, and that ciphertext contains no title, tag or body.
- Silent loss: every write is atomic and committed like an existing note; a
  write against a changed file is rejected; a corrupt note is reported and
  never deleted automatically. A move either finishes or leaves the note in its
  original place with both halves reported; no note disappears.
- Leaking private content into the normal UI in either state: index, search,
  tags, graph, files and search JSON never see a private title or tag.
- Breaking the agent contract: no existing CLI output changes for existing
  notes, and no private path becomes resolvable.

## Constraints

- Go 1.27, one binary, embedded assets, no new Go module dependencies. The
  browser uses WebCrypto (`crypto.subtle`), which is built in.
- The private vault lives in the same clone and repository as the other notes,
  under `private/`, so existing sync/backup covers it. Only ciphertext is ever
  committed.
- The server stays loopback-only and server-rendered elsewhere; the existing
  `guard` still enforces loopback and same-origin POSTs. Vault routes are served
  by the same binary.
- `store` continues to walk only `human/` and `agent/`, which is what keeps
  `private/` invisible to `ls`, `tags`, `search`, `context`, `read`, `edit`
  and `rm` without new filters.
- Private notes may carry zero or more tags (canonical slugs, same character
  rules as public notes). Tags are canonicalised in the browser because the
  server never sees them. A title is required; the file name is opaque.
- The only request the server ever sees in plaintext is `/vault/render`, which
  turns a body into HTML for the reader and the editor preview. It stores
  nothing, logs nothing, and returns `Cache-Control: no-store`.

## Approaches

**Hiding level (decided with the human).**

- A1 app-level filter: exclude a `private/` folder or tag from CLI commands.
  Cheapest, but the agent's shell (`grep`, `cat`, `git show`) still reads the
  plaintext, so it fails the requirement.
- A2 local-only folder outside the synced clone: hidden from CLI and from
  GitHub, still plaintext on disk and readable with `grep`. Fails the
  requirement and loses remote backup.
- A3 encryption at rest (chosen): content is ciphertext everywhere except the
  human's browser tab.

**Where the key lives (the builder check's highest finding).**

- C1 server-side key: the passphrase unlocks the Go process, which then serves
  decrypted notes. Simpler, but any local process with the same UID can
  `curl 127.0.0.1:7777/vault/...` while it is unlocked, so it fails the
  requirement.
- C2 server-side key plus an unlock token (random cookie issued at unlock and
  required by every vault route). Stops a naive `curl`, but the token and the
  rendered plaintext are still reachable by the same UID (`/proc`, browser
  profile), and it adds server state for partial protection.
- C3 client-side key (chosen): the browser derives the key from the
  passphrase, decrypts fetched envelopes and encrypts before sending. The
  server only ever holds ciphertext, so there is nothing to protect with a
  token. A local `curl` gets ciphertext.

**UI surface.** U1 a separate `/vault` mini-app (chosen) rather than mixing
private notes into the normal views: no leak paths through existing handlers
and no crypto state in `store`. Because the key lives in page memory, `/vault`
must not reload during use; it is one page that renders list, reader and
editor client-side over `fetch`. U2 (server-rendered vault pages) would reload
on every navigation and therefore lose the key each time.

**Backup.** B1 same repo, ciphertext synced to the remote (chosen); B2 a second
local repo without remote adds machinery for no security gain once content is
encrypted.

## Design

### Storage layout

```text
private/vault.json            # plaintext KDF parameters + passphrase verifier
private/<32 hex chars>.note   # one AES-256-GCM envelope per private note
```

`vault.json` (no secret content; binary fields base64):

```json
{"version":1,"kdf":"pbkdf2-sha256","iter":600000,"salt":"<16B>",
 "check":{"nonce":"<12B>","ct":"<GCM ciphertext of the check string>"}}
```

- Check plaintext: `abyss-vault-check-v1`, encrypted in the browser with the
  derived key and a random nonce. Successful authenticated decryption proves
  the passphrase; failure re-renders the unlock form.
- KDF: PBKDF2-HMAC-SHA256 in WebCrypto, 32-byte AES-GCM key, default 600 000
  iterations, 16-byte random salt generated at setup. Iterations and salt are
  read from `vault.json`, not hardcoded, so old vaults stay readable.
- Note id: 16 random bytes hex, generated in the browser. No date, slug, tag
  or title in the path.
- Envelope: `{"v":1,"nonce":"<12B b64>","ct":"<b64>"}`; `ct` is AES-256-GCM of
  the JSON payload with AAD `abyss-private-v1:<id>`, binding ciphertext to its
  file name and format version. Copying a file over another id fails to
  decrypt.
- Payload JSON: `{"title","tags":[...],"body","created","updated"}` with times
  RFC3339; empty tags serialise as `[]`.

### Client (`/vault` page)

- One HTML shell, one `vault.js`, one small style sheet, embedded like the
  other assets. Unlock, list, reader, editor and preview all happen without a
  page load, so the `CryptoKey` (non-extractable, AES-GCM) stays in page
  memory. Manual lock, a reload, or closing the page discards it.
- Unlock: `GET /vault/meta` → `{exists, version, kdf, iter, salt, check}`;
  derive in WebCrypto; decrypt `check`; on success decrypt the note list.
- List: `GET /vault/notes` → `[{id, size, mtime}]` (ciphertext metadata only);
  the browser fetches each envelope, decrypts, and renders title/tags/updated.
  Sorted by decrypted `updated`; search filters the decrypted list in the
  browser (every token must appear in title, tags or body).
- Reader: decrypt body, `POST /vault/render` with `{"body": "..."}` → HTML from
  the existing goldmark pipeline (same mermaid/table behaviour). The request
  is stateless and `no-store`.
- Editor: same layout/assets as the normal editor, but save sends ciphertext:
  `PUT /vault/notes/{id}` with `{envelope, prev}` where `prev` is the SHA-256
  of the envelope the browser loaded (empty for a new note). The server checks
  `prev` against the current file and returns 409 on mismatch, giving the same
  "changed since you opened it" protection as normal notes without seeing
  plaintext. New notes generate the id in the browser; a collision returns 409
  and the browser regenerates it.
- Delete: `POST /vault/notes/{id}/delete` with `prev`; confirmation in the UI.
  The server removes the ciphertext and commits. Git history keeps the old
  ciphertext.
- Tag input is canonicalised in the browser with the same rules as
  `store.CanonicalTag`: lowercase, `[a-z0-9._-]` only, runs collapsed, max 64,
  duplicates dropped.
- The page sets `Cache-Control: no-store` on itself and every vault response
  never appears in the back/forward cache (`pageshow` clears the key).

### Server

- New `internal/vault` package owns the repository side and no crypto:

```go
type Vault struct{ /* repo path, *gitx.Repo */ }

func Open(repo string, git *gitx.Repo) *Vault
func (v *Vault) Meta() (Meta, error)              // vault.json, or Exists=false
func (v *Vault) Setup(m Meta, sync func(context.Context) error) error
func (v *Vault) Notes() ([]Blob, error)           // id, size, mtime
func (v *Vault) Blob(id string) ([]byte, string, error) // envelope, sha256
func (v *Vault) Put(id string, envelope []byte, prev string) error
func (v *Vault) Delete(id, prev string) error
```

- `Meta`/`Setup` validate only the public shape: version, kdf name, iteration
  bounds (100 000–5 000 000), salt 16 bytes, check nonce 12 bytes, ciphertext
  present. `Setup` then calls the existing `SyncFn` **before** writing: a
  successful pull is required, and if `private/vault.json` exists locally or
  arrives from the remote it refuses. Offline setup is refused with a clear
  message; a second clone can never replace the salt and orphan the first
  clone's notes.
- `Put`/`Delete` validate id (`^[0-9a-f]{32}$`), envelope shape, base64 sizes,
  and a 5 MiB cap; compare `prev` with the current file hash; write atomically;
  commit `vault: add|update|delete private/<id>.note`; then `Touch()` in the
  web handler so auto-sync treats it like any note. A `vault.json` conflict
  during sync is fatal and reported, never auto-rebased.
- `New(cfg, notes, repo, syncFn)` in `internal/web` gains a `Vault *vault.Vault`
  field (nil disables the routes, keeping existing tests untouched);
  `cmd serve` opens it from the same repo.

### Routes

| Route | Purpose |
|---|---|
| `GET /vault` | embedded HTML shell for the mini-app |
| `GET /vault/meta` | `vault.json` contents; `exists:false` when unset |
| `POST /vault/setup` | write `vault.json` after the remote check |
| `GET /vault/notes` | ciphertext list (id, size, mtime) |
| `GET /vault/notes/{id}` | envelope + its SHA-256 |
| `PUT /vault/notes/{id}` | write envelope, `prev` guard |
| `POST /vault/notes/{id}/delete` | delete envelope, `prev` guard |
| `GET /vault/source/{path...}` | plaintext of a public note, for make-private |
| `POST /vault/source/delete` | delete the public original after the vault copy exists |
| `POST /vault/publish` | create a `human/` or `agent/` note from a decrypted body |
| `POST /vault/render` | ephemeral markdown → HTML, plaintext never stored |

All vault routes send `Cache-Control: no-store`. No passphrase, key or
plaintext is accepted anywhere except `/vault/render`'s body.

### Moving notes between public and private

**Make private** (`human/` or `agent/` → vault):

1. The normal note page gets a **make private** action linking to
   `/vault?move=<rel>`.
2. The vault app unlocks first if needed, then `GET /vault/source/<rel>` returns
   `{rel, title, tags, body, created, updated, author}` for that existing note.
3. The browser encrypts it as a new vault envelope (random id) and `PUT`s it.
4. Only after that succeeds, `POST /vault/source/delete` removes the original
   with its `updated` value as the stale guard.
5. If the delete fails because the note changed, the browser deletes the new
   envelope again and reports both sides, leaving the original untouched.

The UI shows the history warning before step 2: the plaintext already in git
history and on the remote stays readable; only the new vault copy and later
edits are protected.

**Publish** (vault → `human/` or `agent/`):

1. The reader/editor gets a **publish** action with an author choice, default
   `human`.
2. The browser decrypts the note (it already holds the key), then
   `POST /vault/publish` creates a normal note via `store.Create` with the same
   title, tags and body. An empty tag list becomes `untagged`, because public
   notes require at least one tag.
3. Only after creation succeeds, the browser deletes the envelope with its
   `prev` guard.
4. If the envelope delete fails, the new public note stays and the UI reports
   both paths; the human deletes the stale envelope explicitly. Nothing is
   rolled back behind their back.

Both directions are explicit actions with a confirmation; no note is moved by
automatic sync or by opening it.

### Agent surface

- `store.listRels` continues to walk only `human/` and `agent/`, so `private/`
  is invisible to `ls`, `tags`, `search`, `context`, `read`, `edit` and `rm`;
  `Resolve` cannot return a `private/` path. Tests lock this in.
- `SKILL.md` gains one rule: `private/` is the human's encrypted vault; never
  read, decrypt, guess or modify it; its ciphertext is not a note. No CLI
  command, flag or output mentions a passphrase.
- A private note's title and tags are ciphertext and its file name is random.

### Sync and failure behavior

- Setup and every vault write commit under `private/`; the existing auto-sync
  and manual `sync` push the ciphertext exactly like notes and never decrypt.
- Setup requires a successful pull first (see above). A rebase conflict on
  `vault.json` stops with the file list; no auto-resolution, no plaintext.
- Malformed `vault.json`: `/vault` shows the error and leaves the file alone.
  An envelope that fails shape validation is reported; it is never deleted.
- A note that fails GCM authentication in the browser (corrupt, tampered, or
  the wrong key) is shown as unreadable in the list with its id and size; the
  human can delete it explicitly or restore it from git. Nothing is rewritten.

### Tests

- `internal/vault`: setup validation (bad iteration bounds, salt size),
  setup refuses when a vault exists locally or after the sync stub, `Put`
  rejects bad ids/shapes/oversize, `prev` mismatch returns 409, atomic write,
  commit per mutation, blob hash stable.
- `internal/cli` / `internal/store`: a `private/` file never appears in `ls`,
  `search`, `context`, `tags`; `read private/...` fails; existing note
  behaviour unchanged.
- `internal/web`: vault routes disabled when `Vault == nil`; meta/notes/blob/
  put/delete round-trip with a precomputed envelope fixture; every vault
  response carries `no-store`; index/search/tags/graph/search JSON contain no
  private content; `/vault/render` stores nothing and escapes as today.
- `internal/web` moves: source returns a normal note, delete refuses a stale
  `updated`, publish creates in the chosen folder and maps empty tags to
  `untagged`; a simulated failure on either second half leaves the original
  note in place.
- Browser crypto is covered by a small in-page self-check plus the Go tests
  above; no JS test framework is added. A manual check decrypts one note,
  reloads the page and confirms the vault is locked again.
- `go test ./...`, `gofmt`, `go vet` pass. `go.mod` unchanged.

## What is left to the builder

- Markup, CSS classes and interactions of the one-page vault (list/reader/
  editor), matching the existing look; whether the list pages or scrolls.
- Form field names, error/flash wording, and the "forgot passphrase" paragraph
  (it cannot recover).
- Whether the vault list shows created or updated time, and exact search
  ranking (substring tokens, newest first is enough).
- Whether tags may be empty in the editor (the model allows it; publish maps an
  empty list to `untagged`).
- How to share the goldmark renderer between `/preview` and `/vault/render`
  without duplicating it.
- Exact wording of the move confirmation, and whether the make-private entry
  point is a button on the note page or a menu item.
