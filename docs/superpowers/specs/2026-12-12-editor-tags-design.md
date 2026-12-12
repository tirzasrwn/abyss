# Abyss: split editor, fluid width, live search, tags

**Status:** draft for builder check
**Date:** 2026-12-12
**Supersedes:** the single-`project` model in `2026-12-12-abyss-design.md` §Storage,
and the 78ch measure / toggle-preview / single-snippet decisions there.

## Intent

Three ergonomics fixes and one data-model change:

1. Editing should feel like markdownlivepreview.com: source and rendered output
   side by side, live.
2. The note page should use the window width instead of a fixed 78ch column
   (tables and screenshots currently squeeze into it).
3. Search should run as you type and list every occurrence of the query, in a
   minimal list, not one snippet per note.
4. `project:` is too narrow: notes need several tags so one note can link to
   many contexts. That is a breaking change to the data model, CLI, web UI and
   the agent skill.

The human chose the mass-migration route (D2) over keeping `project` as a
permanent alias: every existing note gets rewritten once.

## Goals

- Split editor: CodeMirror left, live render right, one save action, usable
  down to a narrow window.
- Fluid reading column; tables, code and images use the available width.
- Live search with per-occurrence results (note header once, then line rows),
  keyboard navigable, no score chrome.
- `tags:` list in frontmatter, canonical per tag, multi-tag per note, tag pages
  and tag chips, migration for existing notes.
- Agent surface stays coherent: `context <tag>` keeps working, `--tag`
  replaces `--project`, `SKILL.md` updated.

## Non-goals

- Hierarchical tags (`a/b`), tag renaming/merging tools, per-tag permissions.
- WYSIWYG; the editor stays markdown source + rendered preview.
- Search index; still a scan, now with a JSON endpoint.
- Multiple tag fields for "project vs topic"; one flat tag list.

## Anti-goals

- Silent data loss during migration: no note loses its old `project` value, and
  the migration is one reviewable commit.
- Two renderers drifting: preview keeps using the Go goldmark pipeline.
- A search UI that hides matches behind `score` or paginates one hit per note.
- Losing no-JS usability: `/search` still renders server-side results.

## Constraints

- Go 1.27, one binary, embedded assets, offline, no new Go dependencies.
- Tags are canonical slugs (lowercase `[a-z0-9._-]`, max 64) like the old
  project names, so `Web UI` and `web-ui` are the same tag.
- Every note keeps at least one tag; migration assigns `untagged` when the old
  note had no project either.
- Existing routes keep working; `/search` gains a JSON sibling.

## Approaches

**Editor.** A1 split with the existing `/preview` (chosen): no new renderer, no
new dependency, ~150 ms debounce is imperceptible on loopback. Client-side
markdown-it (A2) would be instant but introduces a second renderer that can
disagree with the published page. Keeping the toggle (A3) does not meet the
ask.

**Width.** B1 fluid, no cap (chosen): `main` fills the window with padding;
tables/code/images use it. Remaining risk is long prose lines, accepted by the
human. B2's prose cap contradicts "ikuti window".

**Search.** C1 JSON endpoint + client list (chosen): one round trip per debounce,
server keeps token AND matching and ranking, client only renders. C3 preloading
the corpus is faster to type into but duplicates the corpus in the browser and
makes memory grow with the note count.

**Tags.** D2 chosen: rewrite all notes to `tags:` in one migration commit.
D1 (legacy alias forever) was rejected because the model stays half-migrated.
The reader still tolerates a stray `project:` on a hand-pasted note and folds
it into tags on read; it is never written again.

## Design

### Data model

Frontmatter becomes:

```yaml
---
tags: [tarantula-v2, backend, docs]
title: Peta docs
created: 2026-12-12T17:52:00+07:00
updated: 2026-12-12T17:52:00+07:00
---
```

- `store.Note{Rel, Tags []string, Title, Created, Updated, Body, Author}`.
- `CanonicalTag(s) (string, error)`; `CanonicalTags([]string)` canonicalizes,
  dedupes, sorts, rejects empty; a note needs ≥ 1 tag.
- Read compatibility: a `project:` key is canonicalized and appended to `Tags`
  when `tags` is absent/empty. `Format` never emits `project`.
- `Parse` canonicalizes, dedupes, sorts and drops empty entries of an existing
  `tags:` list. A note with no tags at all parses with `Tags: []` (it is not
  silently labelled); the migration is what assigns `untagged`.
- Unknown frontmatter keys are preserved: `Note` carries `Extra map[string]any`
  (everything outside tags/title/created/updated/project) and `Format` re-emits
  them, so no write or migration drops a hand-added key.
- `store.Filter{Tag string, Author Actor}`; `CountTags(notes)`.
- `CreateOpts.Tags []string`. Tags are editable after creation:
  `WriteOpts.Tags []string` where `nil` keeps the note's current tags and a
  non-nil slice replaces them (empty slice → `ErrTagsRequired`).

### Migration

`abyss migrate-tags [--dry-run]`:

1. Load config/env, take the git lock.
2. Refuse a dirty worktree (same `ErrDirty` contract as sync).
3. Walk `human/` + `agent/`, for each note: `Tags` empty → derive from
   `project:`; still empty → `untagged`. Only notes whose tags were empty (or
   whose file still carries `project:`) are rewritten; `created`/`updated` keep
   their exact values, body bytes stay byte-identical, and unknown frontmatter
   keys survive via `Extra`.
4. Dry run prints per-note `old → new` counts and exits 0 without writing.
5. Real run rewrites all notes in one commit
   `migrate: project → tags (<n> notes)` and prints the count.
6. Idempotent: a second run finds nothing to change and writes no commit.

The repo is synced before migrating (recommended in the report, not enforced);
a migration commit that conflicts on push is reported like any other conflict.

### CLI

- `new --tag a --tag b` (repeatable; also accepts `--tags a,b` for one-shot
  scripts), `--project` accepted but deprecated, mapped to a single tag and
  reported on stderr.
- `ls [--tag T] [--author A]`; output `rel\ttags\ttitle` (tags comma-joined).
- `tags` (was `projects`) lists `tag\tcount`.
- `context <tag>` unchanged in name and behaviour.
- `read` prints raw file. `search` keeps its tab rows (one per note) and its
  `--json` becomes the same envelope as the web: `{"query":…,"notes":[…]}`
  where each note carries `tags` and `matches` (line + snippet). This is the
  documented breaking change for scripts and for `SKILL.md`.
- `migrate-tags` added as above.
- `SKILL.md`: run `abyss tags` to learn names, then `context`/`search`; save
  with one or more `--tag`.

### Web

- Index becomes a flat recent list (no per-tag grouping) plus a tag list with
  counts; a multi-tag note appears once in the recent list and under each of
  its tag pages.
- Note view: tag chips linking to `/tags/<tag>`; meta line shows author/date.
- `/tags/{tag}`: note list for that tag (reuse the index list partial).
- Index: recent notes + a compact tag cloud/list with counts.
- New/edit forms: one tags text input (comma separated) plus a `<datalist>` of
  existing tags. Store canonicalizes on write; the form echoes the canonical
  result.
- `/search`: shell page that renders server-side results for no-JS, and is
  progressively replaced by the live list. `/search.json?q=` returns:

```json
{"query":"iais","notes":[{"rel":"agent/.../x.md","title":"…","tags":["…"],
 "matches":[{"line":42,"snippet":"… **IAIS** (Indeks Ancaman) …"}]}]}
```

- `/search.json` caps 10 matches per note and 100 notes; token AND matching per
  the current search package, ordering unchanged (score desc, rel asc), score
  not returned to the UI.
- A **match** is one source line that contains at least one query token. A note
  that qualifies only via its path or title appears with `matches: []` and the
  UI shows its title row alone. A line is listed once even when several tokens
  hit it. No-JS `/search` and `abyss search` keep one row per note (first
  snippet); only the JSON payload and the live UI carry all matches.
- Client: 120 ms debounce, abort in-flight request, `↑/↓/Enter` navigation,
  `Esc` clears, `?q=` synced via `history.replaceState`, tokens wrapped in
  `<mark>`, match rows show `line N` and go to `/n/<rel>?q=<token>#L<N>`; the
  viewer scrolls to `#L<N>` when present.
- Heading anchors are untouched; line anchors are computed client-side from
  rendered blocks? No: line numbers refer to source lines, so the viewer
  cannot map them to DOM. Resolution: the match row links to
  `/n/<rel>?q=<token>` (highlight all, first hit) and the snippet row's line
  number is informational. A follow-up can add source-line mapping.

### Split editor

`GET /n/{path}/edit` renders a two-pane form:

- Left: CodeMirror (existing init), fills the pane height, `resize` aware.
- Right: `#preview.note-body` rendered by `/preview` on a 150 ms debounce, with
  `window.abyssViewer.enhance()` after each swap (mermaid, hljs, marks).
- Split 50/50 above 900px, stacked below; each pane scrolls independently.
- One sticky action bar: `save`, `cancel`, dirty-state guard, Ctrl/Cmd-S.
- The toolbar stays above the source pane.
- `/preview` keeps accepting `rel` so relative images resolve.

### Fluid width

- `main { max-width: none; padding: 1.5rem 2rem 4rem }`.
- Prose has no cap; `p` keeps `text-align: justify` only where it already was,
  now within the wide column.
- Tables, `pre`, images fill the column; `pre`/table keep their own overflow
  scroll for very wide content.
- TOC rail behaviour unchanged; at ≥1200px the content leaves room for it via
  `padding-right`.

## Breaking changes

- `store.Note.Project` → `Note.Tags`; `Filter.Project` → `Filter.Tag`;
  `CreateOpts.Project` → `CreateOpts.Tags`; `CountProjects` → `CountTags`.
- CLI `--project` deprecated; JSON output `project` → `tags`.
- Frontmatter `project:` → `tags:`; one migration commit rewrites history of
  every note file.
- `abyss projects` → `abyss tags` (old name still accepted with a warning).
- `SKILL.md` rewritten for tags.

## Migration and rollout

1. Ship the code with read compatibility for `project`.
2. Run `abyss migrate-tags --dry-run`, review the counts.
3. Run `abyss migrate-tags`, then `abyss sync`.
4. Other clones pull; any clone with the old frontmatter still reads fine.

## Testing

- Store: tags parse/format round-trip, legacy `project` fold, canonicalization,
  dedupe/sort/drop-empty on read, `Extra` key preservation, ≥1 tag validation on
  create and replace, `WriteOpts.Tags` nil-vs-replace semantics, filter by tag,
  `CountTags`.
- Migration: dry run writes nothing; real run rewrites all notes in one commit;
  second run is a no-op; `untagged` fallback.
- CLI: repeated `--tag`, `--tags a,b`, deprecated `--project` warning, zero-tag
  error, `edit --tag` replacement, JSON envelope, `tags`/`context`/`search`,
  migration command.
- Web: `/tags/<tag>` page, chips on view, tag datalist on forms, split-editor
  markup + preview hook, `/search.json` shape and caps, no-JS `/search` still
  renders hits.
- Search: `Matches` returns every matching line per note, caps enforced,
  ordering matches the existing ranking.
- Browser (headless): split editor renders on typing, preview matches view;
  live search list updates and marks all occurrences; fluid width with a wide
  table; two color schemes.
- E2E: init → new with tags → tags/context/search JSON → migration on a legacy
  note → serve routes.

## Risks

- The migration commit is a whole-repo rewrite; a conflicting push is reported,
  never auto-resolved.
- Tag typos fragment memory; canonicalization + datalist + `tags` listing are
  the mitigation, no merging tool in v1.
- Live search on every keystroke costs a full scan per request; fine at
  human-scale corpora, and the debounce plus abort keeps typing smooth.
- Fluid prose can produce very long lines on ultrawide monitors; accepted.

## Left to the builder

- Tag input control (plain comma input vs chips), and where the datalist lives.
- Whether the editor preview uses scroll sync.
- Per-note/total match caps if 10/100 proves wrong.
- Sticky action-bar layout details.
