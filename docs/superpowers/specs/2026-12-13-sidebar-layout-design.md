# Sidebar layout — design

## Intent

The header carries everything at once: brand, search, author filter, sync,
theme, graph, new note, edit/delete, save/cancel, contents. Every control has
the same visual weight, so nothing reads as primary. Split navigation and
account-level controls into a left sidebar, keep the top bar for search and
page actions, and let the sidebar be hidden.

## Goals

- Two-column shell: a 224px sidebar and a main column.
- Sidebar: brand, `+ new note` (primary), `notes / tags / graph`, author filter
  (`all / agent / human`), sync state + sync button, theme toggle.
- Top bar (main column): sidebar toggle, search, and the page's own actions
  (contents on a note, edit/delete on a note, save/cancel in the editor).
- The sidebar can be hidden with a toggle in the top bar; the choice survives
  reloads (`localStorage["abyss-sidebar"] = shown|hidden`). Without JS it stays
  visible, and no-JS pages keep working.
- On viewports ≤ 900px the sidebar starts hidden unless the stored choice says
  shown.
- The author filter keeps its current URL markup, so existing tests and links
  keep working.

## Non-goals

- No backend change; no new endpoints.
- No icon rail, no drag-resize, no per-page sidebar contents.
- No change to the note/editor rendering or the graph canvas.

## Approaches considered

1. **Fixed sidebar plus a hide toggle (picked).** Simple flex shell, one
   `data-sidebar` attribute on `<html>`, tiny script, no layout jump thanks to
   an inline head script.
2. **Icon rail at narrow widths.** More CSS states, and the user asked for
   hide, not shrink.
3. **Second header row (mockup B).** Rejected by the user.

## Design

- `pageData.Nav` (`notes|tags|graph|search`) marks the active sidebar link; set
  in each list handler.
- `layout.html` becomes `<div class="app"><aside id="sidebar">…</aside>
  <div class="main"><header class="site">…</header><main>…</main></div></div>`.
- Inline head script applies the stored/default hidden state before paint;
  `assets/sidebar.js` owns the click toggle and `aria-expanded`.
- CSS: `.app` flex, `.side` fixed basis, `html[data-sidebar="hidden"] .side
  { display: none }`, top bar flex with search growing and actions right.
- Sidebar filter links keep `authorURL`; nav links also keep the current filter.

## Tests

- A rendered page contains `aside#sidebar`, the toggle (`aria-controls`), and
  the three author links.
- Existing author-filter tests keep passing unchanged.
- Editor and note pages still render their page actions inside the top bar.
