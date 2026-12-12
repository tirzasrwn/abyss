# Abyss Viewer — Design

**Status:** draft for builder check
**Date:** 2026-12-12
**Reference:** jiaoren (`~/personal/mdview`), `laporan-jr` skill
**Related:** `docs/superpowers/specs/2026-12-12-abyss-design.md`

## Intent

The note viewer is where the human actually reads. Today it is a bare
`system-ui` 16px column with almost no heading scale, flat code blocks and
one-pixel tables — it does not carry the notes' shape: H1, blockquote summary,
H2 sections, comparison tables, mermaid diagrams, verbatim evidence. jiaoren
renders exactly that shape well, and the human already reads their reports in
it. Abyss's viewer should feel like jr inside the browser, while staying one
offline binary in Go.

## Goals

- Typography parity with jiaoren's reader: Catppuccin role palette, monospace
  body, justified prose, narrow measure, real heading scale, block rhythm.
- Full GFM: tables (with alignment), task lists, strikethrough, footnotes.
- Mermaid fences drawn as diagrams, offline, without a build step.
- Reader affordances: table of contents, reading progress, in-note search
  highlight arriving from `/search`, keyboard navigation, diagram zoom.
- Notes stay readable with JS disabled (mermaid source shown as code, TOC
  absent).
- No CDN, no runtime network, no new Go module dependency.

## Non-goals

- Jump list, block stepping, drag-to-copy, copy-CSV on table hover, image
  captions, live reload (jr-specific; browser has its own copy/zoom/reload).
- Server-side mermaid rendering (needs Node/Chromium).
- Syntax highlighting beyond a vendored highlight.js; no line numbers.
- Editing-surface changes; the CodeMirror editor keeps its behaviour.

## Anti-goals

- A page that only works online or after npm install.
- Note-controlled HTML or JS execution: raw HTML stays disabled in goldmark,
  highlight.js runs on text only, mermaid `securityLevel: strict`.
- Losing the plain-markdown fallback: every enhancement must be an
  enhancement.
- Theme drift between the note page, the editor and mermaid diagrams.

## Constraints

- Go 1.27, stdlib `net/http`/`html/template`, goldmark, `go:embed`; Linux and
  macOS; loopback only; Catppuccin Latte/Macchiato via `prefers-color-scheme`.
- All assets vendored under `internal/web/assets/`, served from the binary.
- Existing routes and the `Notes` interface stay as they are; add one query
  parameter to the note view.

## Approaches considered

**A. CSS overhaul + vendored JS (chosen by the human).** Rebuild `style.css`
around jiaoren's palette/metrics; vendor `mermaid.min.js` (v10 UMD),
`highlight.min.js`, two FiraCode woff2 faces; one handwritten `viewer.js`
(TOC, progress, keyboard, search highlight, mermaid init, diagram zoom).
Trade: ~200 lines of JS to maintain and mermaid renders client-side.

**B. Ready-made stylesheet + mermaid from CDN.** Fastest, but violates the
offline binary and does not look like jr.

**C. Server-side mermaid (mmdc/Chromium).** Closest to jr, but adds Node and
Chromium plus per-page render latency for a local app. Rejected.

## Design

### Palette and type

Full Catppuccin role set from `mdview/src/theme.rs` (base, mantle, crust,
surface0-2, overlay0-2, text, subtext0-1, blue, lavender, red, green, yellow,
peach, mauve, teal) as CSS variables for both Latte and Macchiato.

- Body: FiraCode Regular/Bold woff2 (vendored, OFL, attribution in
  `internal/web/assets/fonts/README`), 16px, line-height 1.6,
  `text-align: justify`, measure `min(78ch, 100%)` so mono prose keeps a
  book-like column. No automatic hyphenation: notes are mixed Indonesian and
  English, and `hyphens: auto` with one `<html lang>` would hyphenate one
  language wrongly. If rivers ever annoy, the fix is a per-note `lang:`
  frontmatter field, not a global guess.
- Heading scale 2.0 / 1.6 / 1.35 / 1.15 / 1.0rem, bold, margins from jr's
  block gap (~0.7 line); `h1` gets a hairline rule in `surface0`.
- Inline code on `surface0`; code blocks on `crust` with a 1px `surface0`
  border, radius 8px, 13px mono, horizontal scroll.
- Links `blue`; hover underline with underline offset; visited unchanged.
- Blockquote = callout: 3px `lavender` bar, `mantle` background, italic off,
  used by the reports' summary block.
- Tables: `surface0` borders, `mantle` header, 0.55rem/0.8rem padding, zebra
  `base`/`mantle` only on hover, alignment honoured.
- Images capped to viewport height (80vh), centered, radius 6px.
- Footnotes, task lists, strikethrough, `<kbd>` styled from palette.

### Index, search, editor

Same tokens; index becomes a tighter list (project heading with count,
monospace titles, subtext dates); search results highlight the query term in
the snippet. Editor page keeps CodeMirror but adopts the new palette and the
same measure, with the preview pane styled by the reader CSS.

### Title and body H1

Reports start with `# Judul`. Rendering the frontmatter title as an `<h1>` on
top of that would print the title twice. The view template therefore drops its
own `<h1>` when the rendered body already contains an `<h1>`, and falls back to
a title `<h1>` when it does not. `TestViewRendersMarkdown` is updated to assert
exactly one `<h1>` in both cases.

### Note images

Evidence screenshots are part of the report shape, so notes need their images.
Add one read-only route `GET /files/{path...}` serving non-markdown files under
`human/` and `agent/`: same traversal guard as note routes (reject `..`,
absolute paths, backslashes, dot segments), `.md` refused (notes are read
through the note route), extension→content-type whitelist (png, jpg, jpeg, gif,
webp, svg, pdf, txt, csv, json), `Cache-Control: private, max-age=60`, and no
directory listing. Missing file → 404. SVG is served with
`Content-Type: image/svg+xml` and `Content-Security-Policy: default-src 'none'`
so an embedded SVG cannot run script in the app origin. Renderer hook: relative
image URLs in a note resolve against the note's own directory (`/files/<dir>/`).

### Preview parity

The editor's preview runs the same pipeline as the reader: after each debounced
preview swap, `viewer.js` assigns heading ids, builds the TOC (suppressed in
the pane), highlights code and renders mermaid lazily. The editor page ships
mermaid and highlight.js too; cost is one parse of the vendored assets, already
cached by the browser.

### Table of contents

Client-side, from `h2`/`h3` inside `.note-body`; GitHub-style slugs assigned to
headings by `viewer.js` so anchors work for view and preview. Fixed right rail
when viewport ≥ 1200px, otherwise a `t`-toggled overlay. Active entry tracked
with `IntersectionObserver`. Hidden when fewer than two headings.

### Reading progress and keyboard

3px bar at the top edge, `lavender` fill, width = scroll ratio, `aria-hidden`.
Keys (ignored while an input/textarea/CodeMirror has focus): `j`/`k` scroll,
`g`/`G` top/bottom, `t` TOC, `?` shortcut overlay, `Esc` closes overlays.
`/` focuses the header search box.

### In-note search highlight

`/search` result links append the query: `/n/<rel>?q=<terms>`. The view
handler passes `q` to the template; `viewer.js` splits `q` on whitespace and
highlights every token separately (matching search's all-tokens semantics),
wrapping matches in `<mark>` case-insensitively, skipping
`pre`/`code`/`script`/`style`; it scrolls the first hit into view and `n`/`N`
jump between hits. The search-results snippet highlight uses the same
token list, so a multi-word query looks the same on both pages. No matches →
small status line "no match".

### Mermaid and highlighting

`mermaid.min.js` (10.9.x UMD) vendored; `theme: 'base'` with
`themeVariables` filled from the active palette; re-initialise on
`prefers-color-scheme` change and when the TOC overlay toggles is not needed.
Fences are rendered by goldmark as `<pre class="mermaid">` (goldmark-highlight
is not used; a small renderer hook marks `language-mermaid` blocks) so the
source is visible without JS. A render error is caught per block and shows the
source plus a muted error line — never a blank page.

`highlight.min.js` + a handwritten Catppuccin token CSS (`hljs-keyword`,
`string`, `number`, `comment`, `title`, `attr`, …) run on `pre code` after
highlight.js parses `language-*`; unknown languages are left plain. Mermaid
blocks are excluded.

Diagram zoom: clicking a rendered diagram opens a full-screen overlay
(background `crust`, diagram centered, `Esc`/click closes, scroll pans). No pan
math, no library.

### Files

- Modify: `internal/web/assets/style.css` (rewrite), `templates/view.html`
  (TOC/progress/help markup, conditional title), `templates/layout.html`
  (script tags, help overlay), `handlers.go` (pass `q`, `/files/` route,
  relative image rewriting), `web.go` (asset routes/files, view data),
  `templates/search.html` (token highlight).
- Add: `assets/viewer.js`, `assets/mermaid.min.js`, `assets/highlight.min.js`,
  `assets/highlight-catppuccin.css`, `assets/fonts/{FiraCode-Regular.woff2,
  FiraCode-Bold.woff2,README}`.
- Tests: `internal/web/*_test.go` (GFM table/task/footnote/fence markup, one
  `<h1>` in both title cases, `q` passthrough, assets 200, `/files/` serve +
  traversal + `.md` refusal + SVG CSP, no raw HTML), plus the existing suite.

### Verification

- `go vet`, `go test ./...`, `gofmt`.
- `abyss serve` + `curl` per asset and per markup contract.
- Real-browser check with a note shaped like a `laporan-jr` report (summary
  blockquote, mermaid flowchart, table, code fence) in both color schemes;
  screenshot both, using Orca's embedded browser or `xvfb-run` — never the
  human's display.

## Risks

- Mermaid 10 UMD is ~2.8 MB and parse cost grows with diagram count; diagrams
  render lazily on first intersection to keep the page responsive.
- Justified monospace can produce rivers; `hyphens: auto` plus a 78ch cap keeps
  lines close to jr's and the fallback is `text-align: start` via a one-line
  media query if it looks bad.
- Font licensing (FiraCode is OFL) requires the attribution file.
- Vendor files are pinned; hashes go in a README next to them.

## Left to the builder

- Exact type-scale values and spacing after seeing real notes.
- TOC breakpoint and whether the overlay is a drawer or a centered panel.
- Final key list and whether `/` should intercept browser quick-find.
- Which highlight.js language set to vendor (start with Go, JS/TS, Python,
  Bash, JSON, YAML, SQL, Rust, Markdown).
- Whether index/search pages need their own TOC-like grouping.
- Whether a future per-note `lang:` field is worth adding for hyphenation.
