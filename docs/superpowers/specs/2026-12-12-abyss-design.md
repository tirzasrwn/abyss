# Abyss — Design

**Status:** approved-pending (draft for builder check)
**Date:** 2026-12-12
**Source:** PRD v0.5 (`PRD.md`, user-authored)

## Intent

Abyss gives an AI agent durable project memory. Notes live as markdown in one
git repo; the agent writes through a CLI, the human uses a local web UI, both
share one Go core. The agent's job on every session: `context` or `search`
first, save findings as it works, never touch `human/` unasked.

Success: a fresh agent session on project X recovers prior findings in one
command, and the human can read/edit the same notes comfortably in a browser.

## Goals / non-goals / anti-goals

Goals (from PRD): storage in git, `human/` vs `agent/` permission split, CLI,
local server-rendered web UI, fuzzy full-text search, sync with rebase retry,
shipped `SKILL.md`.

Non-goals: hosted/multi-user, auth, real-time collab, mobile, WYSIWYG, search
index, watch daemon outside `serve`.

Anti-goals (failure even if it runs):
- Agent silently rewrites or deletes human notes outside the approved path.
- API key leaks: into the repo, commit metadata, process args, logs, or a
  world-readable config.
- Auto-push that runs when `serve` is not up, or a rebase that guesses its
  way through a conflict.
- Web UI reachable from anything but loopback.

## Constraints

- Go 1.27, idiomatic, one module, one binary.
- Works offline against the local clone; network only for sync.
- Data is the git repo; no other database, no server state.
- Platforms: Linux first, macOS supported (both have `flock` and `GIT_ASKPASS`).
  Windows is out of scope for v1; no build-tag abstraction is written for it.

## Approaches considered

**Git access.** (a) Shell out to the `git` binary. (b) go-git library.
Picked (a): real `pull --rebase`, native conflict reporting, correct HTTPS
credential prompting, and far less code. Cost: `git` must be installed, which
is already true for anyone using this. go-git's auth and rebase edge cases
would cost more than the wrapper.

**Editor.** (a) Plain textarea. (b) Split live preview. (c) CodeMirror.
Human picked (c), then chose CodeMirror 5 over 6: CM5 ships a UMD file, so the
markdown mode, keymap and editor CSS are vendored under
`internal/web/assets/` with no npm or build step, and the app still works
offline. Rendering happens in Go (goldmark); preview is a server round-trip,
not a second markdown implementation in JS.

**Search.** Scan all files per query vs build an index. Picked scan: notes are
plain files, human-scale volume, and scanning keeps the repo the only source of
truth. Index later if it gets slow.

## Architecture

```
cmd/abyss/main.go        flag parsing only, dispatches
internal/config          ~/.config/abyss/config parse, perms, askpass
internal/store           note paths, frontmatter, read/write/delete, permissions
internal/search          scan + rank + snippet
internal/gitx            commit, sync, lock, auth env
internal/cli             subcommands, text/JSON output
internal/web             handlers, templates (embed), assets (embed)
```

Core API is actor-aware so the CLI cannot bypass the rules:

```go
type Actor int // ActorAgent, ActorHuman

type Store struct{ repo string }

func (s *Store) Create(a Actor, opts CreateOpts) (Note, error)
func (s *Store) Read(a Actor, rel string) (Note, error)
func (s *Store) Update(a Actor, rel string, body []byte, o WriteOpts) error
func (s *Store) Delete(a Actor, rel string, o WriteOpts) error
```

`WriteOpts.AllowHuman` is the only way an agent write to `human/` is accepted;
only the CLI `--allow-human-write` flag sets it, and only when the human asked.
Every mutation commits immediately through `gitx`.

## Storage format

Repo layout:

```
human/2026/12/2026-12-12-<slug>.md
agent/2026/12/2026-12-12-<slug>.md
```

Frontmatter (YAML, parsed with `gopkg.in/yaml.v3`):

```yaml
---
project: abyss            # required, non-empty
title: Sync conflict flow  # optional, derived if absent
created: 2026-12-12T09:14:00+07:00
updated: 2026-12-12T10:02:00+07:00
---
```

Missing/invalid `project` is a validation error on write; a legacy note found
without it is still readable and searchable, flagged as `project: (none)`.
Title resolution: frontmatter → first `# ` heading → slug.

Slug: lowercased title or `--title`, non-alnum → `-`, collapsed, trimmed, max
60 chars; collision appends `-2`, `-3`.

### Project names

`project:` is canonicalized on write so exact-match `context` cannot drift:
lowercase, characters outside `[a-z0-9._-]` become `-`, collapse repeats,
trim `-`, max 64, must be non-empty. `Web UI`, `web ui`, and `web-ui` all land
on `web-ui`; validation reports the canonical form it stored.

The agent must not invent names. `abyss projects` lists every project with its
note count, and `ls --project P` filters; `SKILL.md` tells the agent to run
`projects` first and reuse an existing name. Web new/edit forms offer the known
projects as a datalist.

## Config

`~/.config/abyss/config`, `0600`, `key = value` lines:

```
remote   = https://github.com/<user>/abyss-notes.git
username = <user>
email    = <user@example.com>
api_key  = <token>
clone    = ~/.local/share/abyss
addr     = 127.0.0.1:7777
```

- `abyss init` writes it, reads the key from stdin or `ABYSS_API_KEY` (never a
  flag, which would land in shell history). It clones the remote, or `git init`
  + remote + first push when the remote is empty.
- On load, config with group/world access bits is a hard error naming the
  `chmod 600` fix.
- Auth: `GIT_ASKPASS=<path to this binary>` plus `abyss askpass` subcommand that
  answers Username/Password from config; `GIT_TERMINAL_PROMPT=0`; credential
  helpers disabled for the invocation. Key never appears in a URL, argv, or log.

## CLI

```
abyss init --remote URL --username U --email E [--clone PATH]
abyss new --project P [--title T] [--author agent|human] [--file -]
          [--allow-human-write]
abyss read <ref>
abyss edit <ref> [--file -] [--allow-human-write]
abyss rm <ref> [--allow-human-write]
abyss ls [--project P] [--author agent|human] [--json]
abyss projects [--json]
abyss search <query...> [--project P] [--limit N] [--json]
abyss context <project> [--limit N]
abyss sync [--json]
abyss serve [--addr HOST:PORT]
abyss skill [--install PATH]
```

- Every actor-scoped command takes `--author` (default `agent`). `--author
  human` on `new`/`edit`/`rm` requires `--allow-human-write` exactly like the
  write path into an existing `human/` note; without it the actor is `agent`
  and any `human/` write is refused. The human normally never needs the CLI,
  but the flag matrix stays uniform.
- Body input: `--file PATH` reads that file, `--file -` reads stdin, and no
  `--file` reads stdin only when stdin is not a TTY. `new` without a body
  creates an empty note; `edit` without a body source is an error rather than a
  no-op. No terminal-editor integration in v1.

- `<ref>` is a repo-relative path, or any unique suffix (`2026-12-12-sync`);
  ambiguous suffix is an error listing candidates.
- `search` prints `path\tscore\tsnippet` per hit; `--json` emits an array.
- `context` prints each matching note as `## path` + body, newest first, capped
  by `--limit` (default 50).
- Errors to stderr with non-zero exit, stdout reserved for data. Refusals are
  explicit: `refusing to write human/ note: pass --allow-human-write`.
- `rm` requires the file to be tracked (`git ls-files --error-unmatch`), so
  history always has a copy. Untracked → refuse.
- `skill` prints the embedded `SKILL.md`; `--install` writes it where asked.

## Web UI

Single binary serving `127.0.0.1:7777`. stdlib `net/http` + `html/template`,
goldmark for markdown, assets embedded.

Routes:

```
GET  /                      index: recent notes, grouped by project, search box
GET  /search?q=             results with snippets
GET  /n/{path}              rendered note, edit + delete + backlinks-to-project
GET  /n/{path}/edit         CodeMirror editor
POST /n/{path}              save (commit) → redirect to view
GET  /new                  new-note form (author: human|agent, project, title)
POST /new                   create → redirect to editor
POST /n/{path}/delete       delete with confirm page
POST /preview               render markdown fragment for the editor preview pane
POST /sync                  manual sync, shows result
GET  /static/*              embedded assets
```

- Editor: vendored CodeMirror 5 (markdown mode, keymap, search), Catppuccin
  theme, form POST submit, Cmd/Ctrl-S submits, dirty-state guard, toolbar
  buttons (heading, bold, code, link, list). Preview toggle posts to
  `/preview` (debounced) so rendered output always matches goldmark.
- Theme: Catppuccin Latte (light) / Macchiato (dark) via
  `prefers-color-scheme`, no toggle state to persist. (A manual toggle is
  listed as a builder call, not a requirement.)
- No login, so loopback only: bind to `127.0.0.1` (config `addr` must be
  loopback or the server refuses to start) and reject requests whose `Host`
  header is not loopback (DNS-rebinding). Mutating requests must be
  same-origin (`Origin`/`Sec-Fetch-Site`) — cheap CSRF defense.
- Sync status shown in the header: last sync time, pending/failed state,
  re-run button.

## Search

Tokenize query on whitespace, lowercase. Candidate requires every token to
appear in `path + title + body`. Score: title/path hit +10, phrase hit +5,
body occurrences ×2 (cap 20), recency bonus up to +3. Snippet: 160 chars
around the earliest match, match line only. Default limit 20.

`context <project>` is exact `project:` equality, ordered by `updated`
descending, full bodies.

## Locking, concurrency, sync

`flock` of `<clone>/.git/abyss.lock` plus an in-process mutex for the server.
The lock is taken by `store` and spans each whole mutation — resolve ref →
permission check → existence/tracked check → write → commit — so two `new`
calls cannot race onto one slug and a delete cannot interleave with an update.
Sync takes the same lock for its whole pull/rebase/push sequence.

Stale writes: `Update` and the web save form carry the `updated` value the
editor loaded. If the note's current `updated` differs, the save is refused
(HTTP 409 with a copy-the-text page, CLI error naming both versions) instead
of silently overwriting a concurrent write. `--force` on the CLI and a
confirm checkbox in the web editor override it. Deleting a note whose
`updated` changed needs the same confirmation.

Manual/auto sync:
1. Require clean worktree; anything uncommitted means someone edited by hand →
   abort with the file list, never autostash.
2. `git pull --rebase` (no guessing).
3. `git push`. If rejected, one retry: pull --rebase, push again.
4. Rebase conflict → `git rebase --abort`, return error naming conflicted files.

Commit on every mutation: `git add <path>` + `git commit` with
`-c user.name`/`-c user.email` from config (no separate agent identity, no
hooks surprises from a global template beyond what the user configured).

Auto sync: `serve` only. A timer resets to 10 minutes on each successful write;
when it fires, sync runs. If it fails, the timer re-arms at 10 minutes and
keeps retrying while the tree is dirty-free and `serve` is alive; last error is
surfaced in the UI. CLI never starts this timer.

## Permissions summary

| Actor | human/ | agent/ |
|---|---|---|
| Human (web, `--author human`) | read/write/delete | read/write/delete |
| Agent (default CLI) | read only; write only with `--allow-human-write` | read/write/delete |

Delete additionally requires a tracked file for both actors.

## Testing

Unit: frontmatter round-trip and missing-project validation, project
canonicalization, slug/path generation, permission matrix (table test over
actor × folder × op × allow-human flag), config parse and perm rejection,
search ranking/snippets, ref resolution, stale-write detection.

Integration: sync against a local bare repo (`file://` remote) covering
push-reject retry and an induced conflict; delete-untracked refusal; commit
identity.

Web: `httptest` for index/view/save/delete, agent-mode refusal, loopback Host
and same-origin checks.

## Milestones

1. `config` + `store` (paths, frontmatter, permissions) with tests.
2. `gitx` (commit, sync, lock, askpass) + `init`.
3. CLI read/create/update/delete/ls.
4. Search + `context` + `projects`.
5. Web read-only (index, view, search, theme).
6. Web write + CodeMirror + preview.
7. Auto sync timer + status UI.
8. `SKILL.md` + `skill` subcommand + README.

## Left to the builder

- Which CM5 addons beyond markdown mode/keymap are worth vendoring, and the
  Catppuccin theme CSS values for the editor surface.
- Snippet/score tuning after real notes exist.
- Whether to persist a manual light/dark override.
- Whether `context` should paginate.
