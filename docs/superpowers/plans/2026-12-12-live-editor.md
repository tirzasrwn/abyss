# Live editor (single page, CM6) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One page per note: CM6 live preview with hidden Markdown syntax, autosave, no separate view/edit pages, new note opens the editor.

**Architecture:** Go serves the note and a JSON autosave endpoint; a vendored CM6 bundle renders the body with syntax-hiding decorations and mermaid/image widgets; `live.js` boots the bundle and runs the autosave state machine; the server-rendered article stays as the no-JS fallback.

**Tech Stack:** Go 1.27, `html/template`, existing store/gitx; CodeMirror 6 bundled once with esbuild (dev-only) and committed; mermaid and highlight.js already vendored.

**Spec:** `docs/superpowers/specs/2026-12-12-live-editor-design.md`

## Global Constraints

- Offline runtime: no CDN, no npm at run time. `make cm6` is dev-only.
- The CM6 document is the note **body only**; frontmatter stays server-managed (`title`/`tags` via top bar).
- Markdown on disk remains canonical; decorations never rewrite the document.
- Autosave: 700 ms debounce, one request in flight, flush on blur/unload, 409 pauses autosave until reload or explicit overwrite (`force`).
- Autosave commits coalesce: amend the previous `note: autosave <rel>` commit when it is HEAD, same path, ≤30 min old; CLI/manual writes keep `note: update`.
- No raw HTML in notes; rehype-style escaping unchanged.
- No-JS path renders the same article as today.
- Existing tests keep passing except where removing the split page is the point.

## Reviewer Focus

1. **Syntax hiding around the cursor**: markers reappear exactly on the touched line, not on neighbouring lines; moving away hides them again; no flicker loop.
2. **Autosave correctness**: keystrokes during an in-flight save queue exactly one follow-up; unload flush does not lose the last characters; 409 keeps local text and never forces.
3. **Widgets never mutate the document**: mermaid/image widgets render from a snapshot and cannot trigger `onChange`; broken diagrams/images degrade to source.
4. **No-JS/JS-off**: the article is readable, inputs inert, no error; boot failure leaves the article intact.
5. **Commit noise**: a 5-minute editing session produces one autosave commit, not dozens; manual edits are never amended.

---

### Task 1 (worker `autosave`): JSON save, `/edit` redirect, new-note flow, commit coalescing

**Files:** `internal/web/handlers_note.go`, `internal/web/handlers_new.go`, `internal/store/mutate.go`, `internal/gitx/gitx.go`, tests in `internal/{web,store,gitx}`.

**Interfaces produced:**
- `POST /n/{path}` with `Accept: application/json` returns:
  `200 {"ok":true,"updated":"RFC3339"}` ·
  `409 {"ok":false,"error":"stale","updated":"<current>"}` ·
  `422 {"ok":false,"error":"title"|"tags","message":"…"}` ·
  `404 {"ok":false,"error":"missing"}`.
  Without that header, behaviour stays as today (303/409 page).
- `GET /n/{path}/edit` → 302 to `/n/{path}`.
- `POST /new` accepts an empty `body` and redirects to `/n/<rel>`.
- `store.WriteOpts.Autosave bool`; autosave commit message `note: autosave <rel>`, amended when HEAD matches and is ≤30 min old (`gitx.Repo.HeadSubject`, `HeadUnix`, `AmendCommit(paths,msg)`); manual saves still `note: update <rel>`.
- `pageData` gains `Autosave bool` (view template renders title/tags inputs + status area) and `View` stays the fallback article.

- [ ] Tests: JSON success/stale/validation/missing; `/edit` 302; new note with empty body; amend coalescing (two autosaves inside window → one commit, reset timestamp for a third >window → new commit); manual update after autosave → no amend.
- [ ] Implement; `gofmt`, `vet`, `go test ./...`. Commit `hro(autosave): …`.

### Task 2 (worker `cm6`): bundle pipeline + live-preview extensions

**Files:** `package.json`, `internal/web/assets/cm6/build.mjs`, `internal/web/assets/cm6/src/{index.js,hide.js,widgets.js,toc.js,theme.css}`, committed `cm6.bundle.js` + `cm6.css`, `internal/web/assets/cm6/README`.

**Interfaces produced:**
- Build: `npm ci && node internal/web/assets/cm6/build.mjs` (or `make cm6`) emits an IIFE bundle exposing `window.AbyssCM6`:
  `createEditor({parent, doc, query, onChange(doc), onToc(list)})` returning
  `{getDoc(), setDoc(doc), destroy(), focus(), setQuery(q), scrollToMatch(i), matchCount()}`.
- Deps: `@codemirror/{state,view,language,lang-markdown,search,commands}`, `@lezer/highlight`, `esbuild` (devDependencies only).
- Decorations: hide `#` heading markers (style via line classes), emphasis/strong/backtick markers, link `](url)`; show markers on the cursor line/range; images → image widget (`/files/…`); mermaid fences → rendered diagram widget (mermaid global, strict, theme from CSS vars, re-render on `abyss:theme`), code fences keep hljs highlighting; broken widget → source visible.
- `query` marks via CM6 search; `toc()` from Markdown headings (h2/h3).
- README records versions, bundle sizes, build command.

- [ ] Set up `package.json` + build script; produce a minimal editor bundle first (markdown language, no decorations) and prove it loads.
- [ ] Add syntax hiding + line classes + widgets; `cm6/src` stays readable source.
- [ ] Node smoke test (`node --check` on src + a headless bundle load) and commit both bundle and source. Commit `hro(cm6): …`.

### Task 3 (worker `live-ui`): boot, autosave state machine, status, conflict banner

**Files:** `internal/web/assets/live.js`, `internal/web/templates/view.html`, `layout.html`, `internal/web/assets/editor.js` removal/cleanup, `internal/web/live_test.go`.

**Interfaces consumed:** Task 1 JSON contract, Task 2 `AbyssCM6`.

- [ ] Replace the article with the editor on boot; keep the article when JS is off or boot throws (try/catch leaves the fallback).
- [ ] Autosave: title/tags/body changes, 700 ms debounce, single in-flight + one queued follow-up, `keepalive` unload flush, status text `saved HH:MM`/`saving…`/`conflict`/`offline`.
- [ ] 409 banner: `reload` (fetch note HTML/JSON and setDoc) and `overwrite` (force save). No automatic force.
- [ ] Wire TOC panel (`t`), progress, `?q=` search with `n`/`N`, `?` help, `/` header focus; delete form hidden `updated` follows the latest save.
- [ ] Tests: template hooks (`#live-body`, `#live-status`, banner ids), JS contract strings, boot fallback markup. Commit `hro(live-ui): …`.

### Task 4 (worker `css-live`): editor and widget styling

**Files:** `internal/web/assets/style.css`, `internal/web/assets/cm6/theme.css` (only if Task 2 left tokens), `internal/web/style_test.go`.

- [ ] Full-height editor page (reuse `body.editor-page` rules), top properties bar (title/tags/status/save-state), TOC rail, progress, conflict banner.
- [ ] CM6 theme from Catppuccin vars: headings, emphasis, code, links, lists; line classes for headings; cursor-visible markers in `--overlay1`.
- [ ] Widgets: mermaid block frame, image frame with caption (alt), broken-widget fallback, code block frame.
- [ ] Remove split-pane rules that no longer apply; keep fluid width, tables, tag chips, search styles intact. Both themes.
- [ ] Test assertions on new selectors; browser screenshots for both themes. Commit `hro(css-live): …`.

### Task 5 (lead): integration, e2e script, browser verification, summary

- [ ] Merge branches, gate, review panes per worker.
- [ ] Add `scripts/e2e.sh` (repo) covering `/edit` redirect, JSON save 200/409/422, new note → editor, no-JS article, mermaid render.
- [ ] Headless browser (CDP): syntax hidden/shown on cursor line, type → autosave status, reload persistence, two-tab conflict banner, mermaid follows theme toggle, images render.
- [ ] Summary + user approval before merging to `master`.
