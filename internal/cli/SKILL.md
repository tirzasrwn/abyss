---
name: abyss
description: Project memory for Abyss, a markdown note repo shared with the human. Use at the start of a session to recall project context, while working to save findings, and before ending to sync.
---

# Abyss

Abyss is a git-backed markdown note repo shared by an agent and a human. The
agent writes under `agent/`, the human's notes live under `human/`.

## Start of a session

1. `abyss projects` — learn the canonical project names.
2. `abyss context <project>` — full notes for that project, newest first.
3. If the project is unknown or context is thin: `abyss search <terms>`.

Reuse an existing project name exactly. Do not invent variants; `Web UI` and
`web-ui` are the same project only because Abyss canonicalizes on write.

## Save findings

```bash
printf '%s\n' "## Finding" "" "What I learned..." \
  | abyss new --project <project> --title "Cache invalidation on deploy" --file -
```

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

## Output

`ls`, `projects`, and `search` print tab-separated text, one record per line.
`context` prints markdown sections (`## path` + body). All four accept `--json`
when you need to parse the output.
