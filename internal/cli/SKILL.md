---
name: abyss
description: Project memory for Abyss, a markdown note repo shared with the human. Use at the start of a session to recall project context, while working to save findings, when editing or auditing existing notes (tag cleanup, broken diagrams, stale indexes), and before ending to sync.
---

# Abyss

Abyss is a git-backed markdown note repo shared by an agent and a human. The
agent writes under `agent/`, the human's notes live under `human/`.

Notes carry one or more **tags** (frontmatter `tags:`). The web UI can pin tags
and individual notes; pinned notes are listed at `/pins`. A tag is a canonical
slug: lowercase `[a-z0-9._-]`, so `Web UI` and `web-ui` are the same tag.

## Start of a session

1. `abyss tags` — list every tag with its note count.
2. `abyss context <tag>` — full notes for that tag, newest first.
3. If the tag is unknown or context is thin: `abyss search <terms>` or
   `abyss search --json <terms>`.
4. Already have a reference note? `abyss related <ref> [--json]` ranks nearby
   notes by shared tags plus title/body terms (heuristic only, no embeddings;
   default 5, `--limit 0` all). It returns no snippets, so `abyss read` the
   promising hits. Use it before creating a note to avoid duplicates and to
   find cross-links.
5. To skim instead of loading full bodies, `abyss brief [--tag <tag>] [--limit N] [query...]`
   prints one TSV row per note: rel, title, tags, updated, first blockquote
   summary, headings. Default limit 20; `--limit 0` all. Read full notes only
   after picking them.
6. Before resuming work, `abyss changes --since <24h|7d|RFC3339|YYYY-MM-DD>`
   lists notes added/modified/deleted in git history since the cutoff, newest
   first (`--json` available).
7. For a long note, `abyss outline <ref>` lists heading line numbers; read only
   the needed slice with `abyss read <ref> --section "<heading>"` or
   `abyss read <ref> --lines A-B` (1-based body lines, frontmatter excluded).
8. Unfinished work across notes: `abyss tasks [--tag T] [--open|--done] [--json]`
   extracts Markdown checkboxes; toggle one with `abyss task <ref> --line N --done|--open`.
   Incoming references: `abyss backlinks <ref> [--json]` lists notes whose body
   mentions that rel. `abyss history <ref>`, `abyss show <ref> <rev>`, and
   `abyss restore <ref> <rev>` inspect and restore note revisions.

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

Write the H1 yourself. The `title:` frontmatter is what `abyss ls` and search
show, but it is not part of the body, so a note without an H1 opens as a wall
of text starting mid-air. Batch-imported notes tend to lose this; keep it.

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

## Tags: few, reused, shared vocabulary

Tag quality decides whether `abyss context` and `abyss tags` stay usable, and
it decays fast during bulk imports because every note is written in isolation.

- Reuse what `abyss tags` already prints. A synonym you invent (a second word
  for Go, for "learning") does not merge later on its own: one real corpus
  ended up with `go` (19 notes) and `golang` (8 notes) sharing **zero** notes,
  plus `learning`/`belajar`, `personal`/`personal-project`, and
  `docs`/`dokumen`/`dokumentasi`.
- Aim for a project tag plus one or two field tags. Past roughly six tags the
  note usually has no focus rather than many connections.
- A tag only one note uses does not help you find anything, and 200 of them
  turn `abyss tags` into noise. Names of small repos and one-off tools belong
  in the title; keep tags for domains you will revisit (`tapera`, `sso`,
  `postgres`, `learning`).
- Keep one spelling per concept. When two tags mean the same thing, merge them
  in one pass instead of using both (see Batch edits below).

## Index notes

An `index`/`peta` note that lists projects or topics is the human's map, and a
stale map is worse than no map. When you add a note that belongs to an
existing index, update the index in the same session: the row, the per-section
counts, and any folder/total numbers in the title.

Never write a count you did not recompute. Prefix the claim with what it
counts ("46 note, 47 folder") and verify it:

```bash
abyss ls --json | jq 'length'
abyss ls --json | jq -r '.[] | select(.tags|index("work")) | .rel' | wc -l
```

## When the human says "remember this"

Phrases like "ingat ini", "catat ini", "simpan ini", "remember this", "save this
to memory", or "masukkan ke abyss" mean: create the note now, do not ask for
confirmation and do not wait until the end of the session.

1. Decide the tag: reuse one from `abyss tags` when it fits, otherwise create a
   short new one; add `laporan` only when the text is a report.
2. Pick a title that states what the note is about, not "notes" or "catatan".
3. Write the body in the note shape above (mermaid first, summary with the words
   a future query will use).
4. Pipe it: `abyss new --tag <tag> --title "<title>" --file -` and print the
   returned repo path.
5. Run `abyss sync` unless the human explicitly said to keep it local; an
   explicit memory request means it should survive this machine.

## Save findings

```bash
printf '%s\n' "## Finding" "" "What I learned..." \
  | abyss new --tag <tag> --tag <other-tag> --title "Cache invalidation on deploy" --file -
```

- Repeat `--tag` for a multi-tag note; `--tags a,b` is the same as
  `--tag a --tag b`. At least one tag is required.
- `--project` still works but is deprecated and maps to a single tag; it
  prints a warning. Do not use it in new scripts.
- Related note already exists? Add a `## Lihat juga` section pointing at it
  with one line on why, instead of writing the material twice; `new --link VAL`
  / `new --source VAL` and `append --link VAL` / `append --source VAL` add
  those bullets automatically. Prefer `abyss append <ref> --file -` for
  additions: it keeps the existing body, inserts a blank line separator when
  needed, rejects empty input, and commits `note: append <rel>`.
  `append --section "Judul"` adds a new `## Judul` heading (duplicate title is
  refused; update one section in place with `abyss edit <ref> --section "Judul"
  --file -`), and both print `rel<TAB>start-end` for the changed section. Pass
  `--if-updated <updated>` when you read the note first (`--force` only
  bypasses stale checks). Merging or deleting notes is the human's decision,
  not yours. `abyss tag suggest <ref>` ranks existing tags before inventing a
  new one.

## Edit an existing note

`abyss edit <ref> --file -` — the body comes from stdin or a file, and
frontmatter is regenerated by the tool. `--tag` **replaces the whole tag list**:
passing two tags on a note that had eight leaves it with two and warns on
stderr; always send the complete final list, or use repeatable `--add-tag` /
`--rm-tag` to modify existing tags without resending the rest. There is still
no tags-only `edit`; `abyss tag` is for that.

```bash
# read current tags, then send body + full tag list
abyss ls --json | jq -r '.[] | select(.rel=="agent/2026/12/x.md") | .tags | join(",")'
abyss edit <ref> --tag a --tag b --file -   # a and b are ALL tags, not a patch
abyss edit <ref> --add-tag infra --rm-tag draft --file body.md
```

- Body only. The tool computes the body itself when writing; `edit` now refuses
  input that still starts with a frontmatter block, but `abyss read` prints
  frontmatter by default. Use `abyss read <ref> --body` to get a body safe to
  pass back:

```bash
abyss read agent/2026/12/x.md --body > body.md
abyss edit agent/2026/12/x.md --file body.md
abyss lint            # flags unclosed/malformed/duplicate frontmatter
abyss lint --fix      # one commit: add missing H1 + drop duplicate frontmatter block
```

- `abyss edit <ref> --section "Judul" --file -` replaces only that uniquely
  named section through before the next same-or-higher heading, with guard
  section ada dan tidak duplikat; input without its heading gets the original
  heading prepended. It prints `rel<TAB>start-end`. `read --section "Judul"`
  round-trips into it.
- Recover by restoring the last good revision with
  `abyss history <ref>` + `abyss restore <ref> <rev>` (a new commit, history
  untouched), or inspect a diff with `abyss show <ref> <rev>`.

- After any scripted edit, check the body line count did not shrink:

```bash
# run inside the repo (~/.local/share/abyss)
git show HEAD~1:agent/2026/12/x.md | wc -l   # before the edit
wc -l agent/2026/12/x.md                     # after the edit
```

- `edit` normalizes line endings (CRLF → LF). A one-line change on a CRLF note
  therefore looks like a whole-file rewrite in `git diff --stat`; judge by line
  count, not diff size.
- `<ref>` is a repo-relative path (`agent/2026/12/2026-12-12-x.md`) or any
  unique suffix (`2026-12-12-x`).
- `edit` guards only its own read→write window. To protect against a change
  since your earlier `abyss read`, pass
  `--if-updated <the updated: value you read>`; a changed note is refused with
  both timestamps. Pass `--force` only when you mean to overwrite. An empty
  body is refused unless `--force` is also passed, so a missing pipe cannot
  wipe a note.
- Never delete a note unless the human asked. Untracked notes cannot be deleted
  at all.

## Checkboxes and backlinks

- `abyss tasks [--tag T] [--open|--done] [--json]` — checkbox lines (`-`, `*`,
  `+` with `[ ]`, `[x]`, `[X]`) outside fences; TSV `state,rel,line,text`.
- `abyss backlinks <ref> [--json]` — other notes whose body contains the target
  rel verbatim. Check before changing or removing references.
- `abyss outline <ref> [--json]` + `abyss read <ref> --section/--lines` —
  progressive reading: headings first, then only the relevant body slice.

## Batch edits

Scripted passes over many notes (tag merges, cross-links, diagrams) are the
riskiest operation here because one bad loop damages every note it touches.
Do it in this order:

1. Dry run: print `old tags → new tags` for every candidate, plus the count.
2. Apply with `abyss edit` per note, sending the full tag list.
3. Verify: total notes unchanged, no note has zero tags, no body shrank, then
   `abyss tags` shows the merged names gone.

```bash
abyss tags | awk '$2==1' | wc -l        # size of the single-use tail
abyss tags | wc -l                      # total distinct tags
```

## Sync and remote state

Every write is committed locally. Auto sync runs only while `abyss serve` is
running (10 minutes after the last write). When the remote must be current right
away, run `abyss sync`. A conflict is reported with the file list, never
auto-resolved.

Judge backup state with `abyss sync` followed by `git status -sb`. Do **not**
conclude the backup is broken because plain `git` cannot reach the remote:
`git ls-remote` may fail with `could not read Username for 'https://github.com'`
while `abyss sync` succeeds, because abyss authenticates with its own stored
token. The only real signal is `git status -sb` showing `## main...origin/main`
with no `ahead` marker after a sync.

## Never read the config file

`~/.config/abyss/config` holds the API token in plaintext. Never `cat`, `grep`,
open, or copy it, not even to debug. Use `abyss` commands only. If a token does
appear in your context, say so immediately and tell the human to rotate it.

## Updating stale notes

Agent notes go stale. You may update a note under `agent/` without being asked
when a claim in it is contradicted by the current repo — but verify before you
rewrite:

- Read the whole note first; list which claims you intend to change.
- Check each one against the code, config, or command output now, and cite the
  evidence in the updated text (path, symbol, commit, error).
- Change the smallest set of lines. Keep tables and diagrams that are still
  accurate; update only the parts that moved.
- Keep the title and tags unless they are wrong (then `abyss tag` or `--title`).
- Write with `abyss edit <rel> --file -`; pass `--if-updated` with the value you
  read so a concurrent write is caught. `abyss sync` when done.
- If you cannot verify a claim, leave it (or mark it "perlu dicek") rather than
  deleting context on a guess.
- Never edit `human/` this way; that always needs the human's explicit request.

## Human notes

`human/` is read-only for the agent. Read it freely (`abyss read <ref>`). Write
to it only when the human explicitly asked in this conversation, and only with
`--allow-human-write`.

## Verify before claiming a fix

Cheap checks that catch the failures above:

```bash
# no note lost its tags, corpus size sane
abyss ls --json | jq '[.[] | select((.tags|length)==0)] | length'
# tag/H1/link/mermaid hygiene, including mermaid ';' in Note over and clock timestamps
abyss lint
grep -rn 'Note over .*;' agent/ --include='*.md'
# optional: render and look for new errors in the viewer cache
find ~/.cache/jiaoren -name '*.err' -newermt '-10 minutes'
```

## Private vault

`private/` is the human's encrypted vault. Its `*.note` files are AES-GCM
ciphertext and `private/vault.json` holds only KDF parameters; the passphrase
never touches this machine's CLI. Never read, decrypt, guess, edit or delete
anything under `private/`, and never treat a vault file as a note. The CLI
cannot resolve these paths; do not work around that with shell commands.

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
