# Abyss: single-page live editor (Obsidian-style)

**Status:** draft for builder check
**Date:** 2026-12-12
**Supersedes:** the two-pane editor and the separate view/edit split in
`2026-12-12-editor-tags-design.md`.

## Intent

One page per note, always editable. Opening a note shows rendered Markdown
inline; clicking places the cursor in the source at that spot; Markdown syntax
hides itself when the cursor is elsewhere; edits save themselves. There is no
separate "view" page, no edit button, no save/cancel bar, and a new note opens
straight into the editor. The reference is Obsidian's Live Preview, not
WYSIWYG: the document on disk stays plain Markdown.

## Goals

- `/n/<path>` is the editor and the reader. `/n/<path>/edit` redirects there.
- Rendered inline: headings, bold/italic, inline code, links, lists,
  blockquotes, tables (source-styled), code blocks (highlighted), mermaid
  diagrams, images.
- Syntax (`#`, `**`, backticks, link URLs, fence markers) hidden unless the
  cursor is on that line/element.
- Autosave: debounce after typing, immediate flush on blur/navigation.
- Title and tags editable in place at the top (frontmatter is not shown).
- New note: small create form, then straight into the live editor.
- Delete stays in the header; stale writes never overwrite silently.
- Works without JS: the server-rendered article is what the page contains until
  the editor boots.

## Non-goals

- Real WYSIWYG (ProseMirror/Milkdown); Markdown stays canonical.
- Collaborative editing, presence, undo history across sessions.
- Rendering tables as editable grids, or inline image resizing.
- Changing the CLI, tags model, search, or sync behaviour.

## Anti-goals

- Two sources of truth: the Markdown file is the document, the editor is a
  view of it. No hidden HTML store.
- Silent overwrite on stale save, or a save that loses text typed while a
  request is in flight.
- A page that requires npm at runtime; the CM6 bundle is vendored and static.
- Losing the no-JS reading path.

## Constraints

- Go 1.27 server, `go:embed`, offline; no runtime network.
- CodeMirror 6 is bundled once with esbuild (dev-only) and the output is
  committed under `internal/web/assets/cm6/` (~700 KB minified). No CDN.
- Markdown rendering stays server-side for the fallback; the client decorations
  use CM6's own Markdown parser only for hiding syntax and placing widgets.
- The CM6 document is the **body only**; frontmatter (`title`, `tags`,
  `created`, `updated`, `Extra`) stays server-managed and is edited through the
  top bar fields, never as text. Saving sends `body` + `title` + `tags` +
  `updated`; the store regenerates frontmatter.
- Autosave protocol reuses `POST /n/<path>` with `updated`; conflicts return
  409 and the client keeps local text.
- Autosave commits are coalesced: a save amends the previous autosave commit
  for the same note when it is the HEAD, younger than 30 minutes, and authored
  by the same identity; otherwise it creates a new commit. Manual/CLI writes
  never amend.
- Existing tests keep passing except where the view/edit split is the point.

## Approaches considered

**A. CM6 live preview (chosen).** Markdown source stays canonical; a
`ViewPlugin` walks the syntax tree and replaces markers with widgets/decorations
when the cursor is outside them. Closest to Obsidian, no lossy round-trip, but
the most custom JS and one build step.

**B. Milkdown/ProseMirror WYSIWYG.** True rendered editing out of the box, but
Markdown round-trip (mermaid, tables, frontmatter) can drift and the bundle is
bigger. Rejected: the file on disk must stay exactly the user's Markdown.

**C. Block-level click-to-edit, no dependencies.** Reliable and small, but
Notion-like rather than Obsidian; rejected by the human.

## Design

### Page and routes

- `GET /n/{path}` renders `article.note-body` (server, unchanged) plus the
  editor shell: title input, tags input, autosave status, header actions.
- `live.js` boots CM6 on a hidden textarea/div, replaces the rendered article
  with the editor, and keeps the rendered HTML as the no-JS fallback.
- `GET /n/{path}/edit` → 302 to `/n/{path}`.
- `POST /n/{path}` accepts form fields `body`, `title`, `tags`, `updated`,
  `force` and returns JSON `{ok:true, updated:"…"}`; stale → 409
  `{ok:false, error:"stale", updated:"…"}`; title/tags validation → 422
  `{ok:false, error:"title"|"tags", message}`. Non-JS submits still work: when
  the request does not accept JSON, keep the current redirect behaviour.
- `GET /new` keeps the create form (title, tags); `POST /new` creates the note
  with an empty body and redirects to `/n/<rel>` (the editor). Without JS the
  note is created but not editable — the no-JS page is the read-only article.
- The non-JSON branch of `POST /n/<path>` (form submit → redirect) stays for
  compatibility and tests; the page does not render a plain textarea.

### Autosave

- 700 ms debounce after the last change; flush on blur, `visibilitychange`,
  and before unload (`sendBeacon` or `fetch(..., {keepalive:true})`).
- One request in flight; typing during a request queues exactly one follow-up.
- Server response carries the new `updated`; the client stores it for the next
  save. 409 shows a thin banner ("note changed elsewhere — reload / keep
  editing") and pauses autosave until resolved.
- Status text in the page header: `saved 12:03`, `saving…`, `offline`,
  `conflict`.

### Live preview decorations

Built as CM6 extensions:

- Hide `#` heading markers (keep size/weight via line decorations), `**`/`_`
  and `` ` `` pairs, link `](url)` targets, list markers stay visible, quote
  markers stay visible.
- Cursor rule: a marker is visible while the selection touches its line or
  range, hidden otherwise; recomputed on selection/doc change.
- Mermaid fenced blocks: replace with a rendered diagram widget when the cursor
  is outside the fence; clicking places the cursor inside the source. Widget
  re-renders on doc change (debounced) and on theme change.
- Images (`![alt](src)`): replace with the image widget from `/files/…`;
  broken images show the alt text plus the path.
- Properties are not part of the editor document: title and tags live in the
  top bar and are sent alongside the body on save.
- Code fences: syntax-highlighted through highlight.js inside the block, with
  fence markers hidden when the cursor is outside.

### Reading affordances in the same page

- TOC: built from the CM6 Markdown tree (h2/h3), same right rail, `t` toggles.
- Progress bar follows the editor scroller.
- `?q=` becomes a CM6 search highlight (mark decorations, `n`/`N` cycle);
  `j/k`, `g/G`, `?` help keep working outside inputs.
- Links: `ctrl/cmd+click` opens, plain click places the cursor.

### Build and assets

- `package.json` (devDependencies: `@codemirror/*`, `esbuild`) +
  `internal/web/assets/cm6/build.mjs`; `make cm6` builds
  `cm6.bundle.js` + `cm6.css`; both are committed. Runtime never needs npm.
- The live-preview extensions (syntax hiding, mermaid/image widgets, TOC,
  search marks) are authored as committed source under
  `internal/web/assets/cm6/src/` and bundled together; `live.js` only boots the
  bundle and wires autosave/top bar, so decorations are reviewable Go-adjacent
  source rather than minified artifact logic.
- Vendored bundle pinned; sizes and versions recorded in
  `internal/web/assets/cm6/README`.

### Files

- Modify: `internal/web/handlers_note.go` (JSON save, `/edit` redirect, view
  data), `internal/web/templates/view.html` (shell + fallback), `layout.html`
  (status area, scripts), `style.css` (editor + widgets, remove split layout),
  `web.go` (asset routes if needed).
- Add: `assets/cm6/*` (bundle, css, build script, README), `assets/live.js`,
  `package.json`.
- Tests: Go handler tests for JSON save/409/422, `/edit` redirect, fallback
  markup, autosave contract in `live.js` (string contract), asset tests.

## Breaking changes

- No separate view/edit pages; `/edit` redirects.
- Save/cancel buttons and the split pane disappear.
- `POST /n/{path}` answers JSON to `fetch` clients; non-JS keeps redirects.
- New notes open in the editor, not the reader.

## Risks

- CM6 decoration code is the risky part: correctness of hide/show around the
  cursor, and performance on long notes (viewport-only decorations, no
  full-document widgets).
- Mermaid widgets inside the editor can loop if re-render triggers doc changes;
  widgets must render from a snapshot and never write to the document.
- Autosave failure modes (offline, conflict, unload) need explicit UI; a lost
  keystroke is worse than an extra request.
- Bundle size grows the binary; acceptable (~700 KB) and recorded.

## Verification

- Go: `gofmt`, `vet`, `test`.
- Browser (headless + manual): open note → editor boots, syntax hides, cursor
  line shows markers; type → autosave; reload → same content; two tabs → 409
  banner; mermaid renders and updates; images render; no-JS page still readable.
- E2E: add `scripts/e2e.sh` to the repo (the project has no harness today) and
  cover `/edit` redirect, JSON save, 409 stale, new note opens the editor, and
  the no-JS article path.

## Left to the builder

- Exact marker-hiding rules per syntax node, and which list markers stay.
- Widget throttle numbers and whether mermaid re-renders per keystroke.
- Whether the properties strip is always visible or toggled.
- `sendBeacon` versus `keepalive` for unload saves.
