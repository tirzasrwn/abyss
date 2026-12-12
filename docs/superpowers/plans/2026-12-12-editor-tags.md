# Editor, Fluid Width, Live Search, Tags — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Split live-preview editor, fluid note width, live search listing every occurrence, and a breaking move from `project:` to multi-tag `tags:` with a mass migration.

**Architecture:** `store` owns tags (canonicalization, legacy fold, `Extra` key preservation) and migration; `search` gains per-line `Matches`; web gets `/search.json`, `/tags/{tag}`, a live search script and a two-pane editor; CSS goes fluid. Handlers are split per area first so the parallel work never edits the same file.

**Tech Stack:** Go 1.27, goldmark, `html/template`, `go:embed`, existing vendored JS (CodeMirror, mermaid, highlight.js), plain JS.

**Spec:** `docs/superpowers/specs/2026-12-12-editor-tags-design.md`

## Global Constraints

- No new Go dependencies; all JS/CSS vendored; offline.
- Tags canonical: lowercase `[a-z0-9._-]`, repeats collapsed, max 64, dedupe+sort, ≥1 required on create/replace.
- `project:` is read-only compatibility: folded into tags on read, never written.
- Unknown frontmatter keys survive every write (`Note.Extra`).
- Migration is one commit, only touches notes that need it, keeps `created`/`updated` and body bytes exact.
- `/search.json` shape: `{"query":string,"notes":[{"rel","title","tags","matches":[{"line":int,"snippet":string}]}]}`; 10 matches/note, 100 notes; match = source line with ≥1 token.
- Split editor keeps goldmark as the only renderer (`POST /preview`).
- `main` is fluid (`max-width: none`); TOC rail behaviour unchanged.
- Existing tests must keep passing except where the tags rename is the point.

## Review Focus

1. **Migration on a legacy note** with `project:`, extra keys, and a body containing `---`: tags derived, extra key kept, body byte-identical, `updated` unchanged, second run no-op.
2. **Tag editing**: `WriteOpts.Tags == nil` keeps tags; `[]` is an error; replacement canonicalizes; view/edit forms echo canonical tags.
3. **Live search**: typing shows every matching line, no duplicate row for a line, token marks, request abort on fast typing, `?q=` synced, no-JS page still lists notes.
4. **Split editor**: preview matches view output (mermaid, hljs, marks) after debounce; dirty guard intact; save still stale-protected; narrow window stacks.
5. **Fluid layout**: very wide table/code scroll inside their box, page itself never scrolls horizontally; TOC rail does not cover content or header controls.

---

### Task 1 (lead): store tags + handler split baseline

**Files:** `internal/store/*`, `internal/search/search.go`, `internal/cli/*`, `internal/web/*` (mechanical), `internal/web/handlers_*.go` (split)

**Interfaces produced:**
- `Note.Tags []string`, `Note.Extra map[string]any`
- `CanonicalTag(string) (string, error)`, `CanonicalTags([]string) ([]string, error)`, `ErrTagsRequired`
- `Filter{Tag, Author}`, `CountTags([]Note) []TagCount`, `TagCount{Tag, Count}`
- `CreateOpts.Tags []string`; `WriteOpts.Tags []string` (nil keeps, non-nil replaces)
- `search.Match{Line int; Snippet string}`, `search.NoteHits{Note store.Note; Score int; Matches []Match}`
- `MigrateTags(repo string, git *gitx.Repo, dry bool) (MigrationReport, error)`, `MigrationReport{Changed, Untagged []string}`
- handlers split: `handlers.go` (pageData/renderPage/renderMarkdown guard), `handlers_note.go`, `handlers_index.go`, `handlers_search.go`, `handlers_new.go`, `handlers_tags.go` (stub), `files.go`

- [ ] Write store tests for canonical tags, legacy fold, Extra preservation, nil/replace write semantics → fail.
- [ ] Implement tags in parse/format/create/update/count; rename call sites in search/cli/web mechanically; update existing tests.
- [ ] Split `handlers.go` by area without behaviour change; register `/tags/{tag}` returning 404 placeholder.
- [ ] Add `search.Matches` skeleton returning note hits with one match per line (behaviour completed in Task 3; the signature is shared).
- [ ] `gofmt`/`go vet`/`go test ./...` green. Commit `feat: tags data model and handler split baseline`.

### Task 2 (worker `migrate`): migration command, CLI tags surface, SKILL

**Files:** `internal/store/migrate.go`, `internal/cli/commands.go`, `internal/cli/cli.go`, `internal/cli/output.go`, `internal/cli/SKILL.md`, tests.

**Interfaces:** consumes Task 1; produces `abyss migrate-tags [--dry-run]`, `new/edit --tag` (repeatable) + `--tags a,b`, `--project` deprecated warning, `tags` command (`projects` alias with warning), `search --json` envelope.

- [ ] Tests: dry-run writes nothing; real run rewrites legacy note (tags from project, Extra kept, created/updated unchanged, body identical); second run no commit; zero-tag create errors; `--tags a,b`; `--project` warning; `tags` counts; `edit --tag` replaces.
- [ ] Implement; `SKILL.md` rewritten for `abyss tags` + `context` + `--tag`.
- [ ] Gate: `gofmt`/`vet`/`test`; commit `hro(migrate): …`.

### Task 3 (worker `search`): per-line matches, JSON endpoint, live UI

**Files:** `internal/search/search.go`, `internal/web/handlers_search.go`, `internal/web/templates/search.html`, `internal/web/assets/search.js`, `internal/web/templates/layout.html` (script tag), tests.

**Interfaces:** consumes `search.Match/NoteHits`; produces `GET /search.json`, live list UI.

- [ ] Tests: `Matches` lists one row per matching line, all tokens required for candidacy, path-only note returns empty matches, caps 10/100, ordering unchanged; `/search.json` shape + content type; no-JS `/search` still server-rendered.
- [ ] Implement `Matches`, JSON handler, `search.js` (120 ms debounce, AbortController, ↑/↓/Enter, `?q=` replaceState, token marks, line labels, click → `/n/<rel>?q=`), abort previous render.
- [ ] Gate; commit `hro(search): …`.

### Task 4 (worker `editor`): split editor + fluid CSS

**Files:** `internal/web/templates/editor.html`, `internal/web/assets/editor.js`, `internal/web/assets/style.css`, tests.

**Interfaces:** consumes `/preview` (already accepts `rel`); produces two-pane editor, fluid `main`.

- [ ] Tests: editor page contains `#source-pane`, `#preview-pane`, sticky action bar; CSS has `max-width: none`, 50/50 split rule, stack breakpoint, no prose cap; `style_test` updated.
- [ ] Implement split (CodeMirror left, `#preview` right, 150 ms debounce, `enhance()` after swap, each pane scrolls), fluid `main` with 2rem padding, `padding-right` room for the TOC rail ≥1200px, tables/`pre` local scroll.
- [ ] Headless browser check: type → preview renders mermaid/hljs; wide table at 1600px does not scroll page.
- [ ] Gate; commit `hro(editor): …`.

### Task 5 (worker `tags-web`): tag pages, chips, index, forms

**Files:** `internal/web/handlers_index.go`, `internal/web/handlers_new.go`, `internal/web/handlers_tags.go`, `internal/web/templates/{index,view,new,editor,tag}.html`, tests.

**Interfaces:** consumes `Note.Tags`, `CountTags`; produces `/tags/{tag}`, chips, flat index + tag cloud, tag input on new/edit.

- [ ] Tests: chips link to `/tags/<tag>`; `/tags/<tag>` lists only notes with that tag; unknown tag 404; index is flat recent + tag counts; new/edit form has `name="tags"` with datalist; zero tags → 400 with message suggesting `untagged`; canonical tags echoed after save.
- [ ] Implement handlers/templates; `parseTags` helper (comma split → `CanonicalTags`).
- [ ] Gate; commit `hro(tags-web): …`.

### Task 6 (lead): integration, migration rehearsal, e2e, summary

- [ ] Merge branches, gate (`gofmt`/`vet`/`test`), review panes per worker.
- [ ] Run `migrate-tags --dry-run` on a copy of the demo repo, then real run; verify diff only touches frontmatter of legacy notes.
- [ ] Browser pass on the demo repo: split editor, live search list with multiple matches, tag page, fluid width, both schemes.
- [ ] Update e2e script (tags, `/search.json`, `/tags/…`, migration) and run it.
- [ ] Summary + user approval before merging to `master`.
