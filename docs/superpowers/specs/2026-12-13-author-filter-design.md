# Author filter for the web UI — design

## Intent

The web UI always mixes `agent/` and `human/` notes. The store already models
authorship (`Note.Author`, `store.Filter.Author`) and the CLI exposes it
(`abyss ls --author agent|human`), but no web route uses it. The human wants to
look at one side at a time, or at both.

## Goals

- A header control `all | agent | human` on every page; the choice lives in the
  URL as `?author=agent|human` (absent or anything else means all).
- The filter applies to every list the web UI renders: home (notes, tag cloud,
  pagination), `/tags`, `/tags/{tag}`, `/search`, `/search.json`, and the graph
  (`/graph`, `/graph.json`).
- Links that stay inside a filtered list keep the filter: pagination, per-page,
  tag cloud, note-list tag links, the graph link, and the search form.
- Selecting a filter does not lose the current view (`/tags/abyss` stays on that
  tag), and invalid values fall back to all rather than erroring.

## Non-goals

- No filter on note pages themselves (a note is either agent's or human's; the
  filter only chooses which list to show). The header still renders there and
  preserves the parameter for the next list hop.
- No new persistence (cookie/session). The URL is the state.
- No CLI change: `--author` already exists there.

## Approaches considered

1. **URL parameter plus one shared template helper (picked).** Handlers parse
   `author`, pass `store.Filter{Author: ...}`, and every list template builds
   filtered links through `authorURL(base, author)`. Explicit, shareable,
   bookmarkable, no JS needed for the control.
2. **Cookie or session state.** No URL noise, but invisible state, breaks
   multiple tabs, and needs middleware for every route. Rejected.
3. **Client-side filtering in JS.** Duplicates the store filter, breaks without
   JS, and the graph endpoint would still send both authors. Rejected.

## Design

- `parseAuthor(r)` returns `(store.Actor, string)`; only `agent` and `human`
  survive, otherwise empty (all).
- `pageData` gains `AuthorFilter string`. `renderPage`/`renderPageStatus` take
  the request so `pageData.Self = r.URL.RequestURI()` is always set.
- Template func `authorURL(base, author)` parses `base`, deletes `author`, sets
  it when non-empty, and returns path+query. Used by the header, pagination,
  per-page links, tag links, note-list tag links, and the graph link.
- Templates: the header control is three links; the search form carries a
  hidden `author` input; `<body>` gains `data-author` for `search.js` and
  `graph.js`; note-list moves to `layout.html` (one definition) and receives
  `pageData`, so `$.AuthorFilter` is reachable inside the loop.
- Handlers with a filter: `handleIndex`, `handleTags`, `handleTag`,
  `handleSearch`, `handleSearchJSON`, `handleGraph`, `handleGraphJSON`, plus
  `handleNote`/`handleEdit` (header continuity only). Tag counts come from the
  filtered note set via `store.CountTags`.
- `search.js` (three fetch sites) and `graph.js` append `author` from
  `document.body.dataset.author`; no other JS change.

## Tests

Web handler tests with `fakeNotes`: agent-only home, filtered tag cloud and tag
page, filtered search and `/search.json`, filtered `/graph.json`, invalid value
falls back to all, and the header renders the three links with the current one
marked.
