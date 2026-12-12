---
name: abyss
description: Project memory for Abyss, a markdown note repo shared with the human. Use at the start of a session to recall project context, while working to save findings, and before ending to sync.
---

# Abyss

Abyss is a git-backed markdown note repo shared by an agent and a human. The
agent writes under `agent/`, the human's notes live under `human/`.

Notes carry one or more **tags** (frontmatter `tags:`). A tag is a canonical
slug: lowercase `[a-z0-9._-]`, so `Web UI` and `web-ui` are the same tag.

## Start of a session

1. `abyss tags` — list every tag with its note count.
2. `abyss context <tag>` — full notes for that tag, newest first.
3. If the tag is unknown or context is thin: `abyss search <terms>` or
   `abyss search --json <terms>`.

Tags are not a closed list: `abyss tags` shows what exists, and you may create
a new tag when a note does not fit any of them. Prefer an existing tag when it
genuinely fits, avoid near-duplicates (`web-ui` vs `webui`), and let the store
canonicalize the slug. New tags show up in `abyss tags` once the note is saved.

## How to write a note

**Mermaid first.** If one diagram replaces two paragraphs, draw the diagram.
The note exists so a human and a later agent understand it without this
conversation, and a diagram carries structure faster than prose.

No mandatory template. Shape follows the content; a good default is an H1
title, a short blockquote summary (2-3 lines), then the sections the material
actually needs. Tables for comparisons and numbers, code blocks for paths,
commands, and verbatim errors. Stop when the material is covered — do not add
"next steps", "decisions and reasons", or other boilerplate sections unless
they carry real information.

Mermaid rules (invalid diagrams render as errors):

- Diagram types: flow/decision `flowchart TD`, interactions
  `sequenceDiagram`, lifecycle `stateDiagram-v2`, domain `mindmap`, schedule
  `gantt`, chronology `timeline`, proportions `pie`, code/db
  `classDiagram`/`erDiagram`.
- Quote labels containing `()[]{}:;,` (`A["biaya (USD)"]`), never put a literal
  `"` inside a quoted label, no `;` in sequence messages, no `:` in `timeline`
  events.
- One diagram must render on its own; do not reference another diagram.

Language follows the human (Indonesian notes: Indonesian prose, technical
terms, paths and identifiers verbatim). No emoji, no filler.

**Put the search keywords in the summary.** Fuzzy search matches tokens
literally, so a synonym that never appears in the note cannot find it. In the
first two sentences of the blockquote name the system/component, the symptom,
and the words a future query is likely to use — both Indonesian and English
where they differ (`login` / `auth` / `authentication`, `gagal` / `error`).
The title should already say what the note is about.

## Save findings

```bash
printf '%s\n' "## Finding" "" "What I learned..." \
  | abyss new --tag <tag> --tag <other-tag> --title "Cache invalidation on deploy" --file -
```

- Repeat `--tag` for a multi-tag note; `--tags a,b` is the same as
  `--tag a --tag b`. At least one tag is required.
- `--project` still works but is deprecated and maps to a single tag; it
  prints a warning. Do not use it in new scripts.
- Change a note's tags later with `abyss edit <ref> --tag a --tag b --file -`.
  `edit` without `--tag` keeps the current tags.

```bash
printf '%s\n' "Updated body..." | abyss edit <ref> --file -
```

- `<ref>` is a repo-relative path (`agent/2026/12/2026-12-12-x.md`) or any
  unique suffix (`2026-12-12-x`).
- `edit` guards only its own read→write window. To protect against a change
  since your earlier `abyss read`, pass
  `--if-updated <the updated: value you read>`; a changed note is refused with
  both timestamps. Pass `--force` only when you mean to overwrite.
- Never delete a note unless the human asked. Untracked notes cannot be deleted
  at all.

## Never read the config file

`~/.config/abyss/config` holds the API token in plaintext. Never `cat`, `grep`,
open, or copy it, not even to debug. Use `abyss` commands only. If a token does
appear in your context, say so immediately and tell the human to rotate it.

## Human notes

`human/` is read-only for the agent. Read it freely (`abyss read <ref>`). Write
to it only when the human explicitly asked in this conversation, and only with
`--allow-human-write`.

## Sync

Every write is committed locally. Auto sync runs only while `abyss serve` is
running (10 minutes after the last write). When the remote must be current right
away, run `abyss sync`. A conflict is reported with the file list, never
auto-resolved.

## Migration

The repo moved from a single `project:` key to `tags:`. Run
`abyss migrate-tags --dry-run` to see what would change, then `abyss migrate-tags`
to rewrite legacy notes in one commit. `project:` is never written again; the
reader still folds a stray one into tags. Notes without any old project get the
`untagged` tag. The command refuses a dirty worktree and is idempotent.

## Output

- `ls` prints `rel<TAB>tags<TAB>title`.
- `tags` prints `tag<TAB>count` (alias `projects` is deprecated).
- `search` prints `rel<TAB>score<TAB>snippet`; `context` prints markdown
  sections (`## path` + body).
- `--json` for `search` returns the same envelope as the web endpoint:

```json
{"query":"iais","notes":[{"rel":"agent/.../x.md","title":"…","tags":["…"],
 "matches":[{"line":42,"snippet":"… **IAIS** …"}]}]}
```

`matches` is always an array (a note can qualify only via its title or path, so
it may be empty). `ls`, `tags`, `context` and `sync` also accept `--json`.
