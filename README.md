# Abyss

Markdown notes in one git repo, shared by a human and an AI agent: a local web
UI for the human, a CLI for the agent, one Go core for both.

- `human/` and `agent/` separate authorship; the CLI refuses agent writes to
  `human/` unless you pass `--allow-human-write`.
- Every note carries at least one tag (frontmatter `tags:`); `abyss context <tag>`
  returns all of it.
- Every write is committed locally. Auto sync runs only while `abyss serve` is
  running (10 minutes after the last write).
- Pin tags and notes from the web UI; pinned notes live on `/pins`.

## Install

```bash
go install ./cmd/abyss
```

## First run

```bash
abyss init --remote https://github.com/<you>/abyss-notes.git \
  --username <you> --email <you@example.com>
# reads the API key from stdin, ABYSS_API_KEY, or an existing config api_key
# (never from a flag, so it stays out of shell history)
```

Config is written to `~/.config/abyss/config` with mode `0600`:

```
remote   = https://github.com/<you>/abyss-notes.git
username = <you>
email    = <you@example.com>
api_key  = <token>
clone    = ~/.local/share/abyss
addr     = 127.0.0.1:7777
```

The key is fed to git through `abyss askpass`; it never enters a URL, argv, or a
log line. A config readable by others is refused.

## CLI

```
abyss --version
abyss new --tag T [--tag T2] [--tags a,b] [--title T] [--author agent|human] [--file -] [--link VALUE]... [--source VALUE]... [--allow-human-write]
abyss read <ref> [--body | --no-frontmatter] [--lines A-B | --section "Heading"]
abyss outline <ref> [--json]
abyss edit <ref> [--section "Judul"] [--file -] [--tag ... | --add-tag T... --rm-tag T...] [--if-updated RFC3339] [--allow-human-write] [--force]
abyss append <ref> [--file -] [--section "Judul"] [--link VALUE]... [--source VALUE]... [--if-updated RFC3339] [--force] [--allow-human-write]
abyss tag <ref> [--set a,b] [--add x] [--rm y] [--json]
abyss tag suggest [<ref> | --title T [--text B | --body B]] [--limit N] [--json]
abyss task <ref> --line N (--done | --open) [--if-updated RFC3339] [--force] [--allow-human-write]
abyss history <ref> [--limit N] [--json]
abyss show <ref> <rev> [--json]
abyss restore <ref> <rev> [--if-updated RFC3339] [--force] [--allow-human-write]
abyss rm <ref> [--allow-human-write]
abyss ls [--tag T] [--author agent|human] [--json]
abyss tags [--json]
abyss lint [--json] [--fix [--allow-human-write]]
abyss search <query...> [--tag T] [--limit N] [--json]
abyss context <tag> [--limit N] [--json]
abyss brief [--tag T] [--limit N] [--json] [query...]
abyss changes --since <RFC3339|YYYY-MM-DD|duration> [--json]
abyss tasks [--tag T] [--open | --done] [--json]
abyss backlinks <ref> [--json]
abyss sync
abyss serve [--addr 127.0.0.1:7777]
abyss skill [--install PATH]
```

`<ref>` is a path or a unique suffix. Body input: `--file PATH`, `--file -`, or
stdin when it is not a TTY. `append` adds a section without rewriting the body;
`brief` prints a compact note index for agents; `changes` lists note commits
since a cutoff. `outline` and `read --section/--lines` slice large notes by
body line; `read --body` prints frontmatter-free body; `edit` refuses bodies
that still start with frontmatter; `lint` checks frontmatter blocks.
`edit --section` replaces one uniquely named section and prints `rel<TAB>start-end`; `append --section` refuses an existing heading and also prints that summary range. `lint --fix` repairs missing H1 and duplicate frontmatter in one commit; `tasks` extracts Markdown checkboxes and `task` toggles one atomically;
`history`/`show`/`restore` mirror the web history UI; `tag suggest` ranks
existing tags; `backlinks` lists notes referencing a rel. `projects` and
`--project` still work as deprecated aliases for `tags` and `--tag`.

## Permissions

| Actor | `human/` | `agent/` |
|---|---|---|
| Human (web UI) | read/write/delete | read/write/delete |
| Agent (CLI) | read; write only with `--allow-human-write` | read/write/delete |

Deleting also requires the note to be tracked by git, so history keeps a copy.

## Web UI

```bash
abyss serve
```

Server-rendered pages on loopback only (foreign `Host` headers are rejected,
mutating requests must be same-origin). Catppuccin Latte/Macchiato follows the
system color scheme. Navigation, the `all / agent / human` author filter (every
list, via `?author=`), sync status and the theme switch live in a left sidebar
that collapses to an icon rail (toggle at its top) and remembers the choice. Editing uses a
vendored CodeMirror; preview is rendered by the same Go renderer as the
published note.

## Agent skill

```bash
abyss skill --install ~/.config/opencode/skills/abyss/SKILL.md
```

## Development

```bash
make test   # go vet ./... && go test ./...
make build  # ./bin/abyss
```

Data is plain markdown; the repo is the only database.

Private notes live under `private/` as ciphertext; the web UI unlocks them in
the browser, and a forgotten passphrase cannot be recovered.

## License

MIT — see `LICENSE`.
