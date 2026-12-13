# Author Filter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Filter every web UI list by note author (`all`, `agent`, `human`) through a `?author=` URL parameter.

**Architecture:** Handlers parse `author`, pass `store.Filter{Author}` to `Store.List`, and render list links through a shared `authorURL` template helper. The URL is the only state; invalid values mean all. List JS (`search.js`, `graph.js`) appends the author from `document.body.dataset.author`.

**Tech Stack:** Go 1.27, `net/http` (Go 1.22 mux), `html/template`, `internal/store`, `internal/search`, plain ES2020 assets.

**Spec:** `docs/superpowers/specs/2026-12-13-author-filter-design.md`

## Global Constraints

- Only `agent` and `human` are valid; anything else (including `all`, empty, garbage) means no filter.
- No new dependencies, no cookie/session, no CLI change.
- `/graph.json` must filter the same way as the lists; graph JS must request the filtered endpoint.
- Every existing test must keep passing; `gofmt -l .` stays empty and `go vet ./...` clean.

## Review Focus

- A filtered home page whose tag cloud still counts the other author's notes (walk: filter agent on `/`, counts must match the shown notes).
- Pagination and per-page links that drop the filter (click "next" while filtered).
- `/search.json` fired by JS without `author` while the page is filtered (quick results and live search must agree with `/search`).
- A graph deep link `/graph?author=human` whose canvas still shows both authors.
- Invalid `?author=nobody` causing a 500 or an empty page instead of the unfiltered list.

---

### Task 1: Filter the server-side lists

**Files:**
- Modify: `internal/web/web.go` (`pageData`, render signatures)
- Modify: `internal/web/handlers.go` (helper `authorURL`)
- Modify: `internal/web/handlers_index.go`
- Modify: `internal/web/handlers_tags.go`
- Modify: `internal/web/handlers_search.go`
- Modify: `internal/web/handlers_note.go`
- Modify: `internal/web/handlers_new.go`
- Test: `internal/web/author_test.go` (create)

**Interfaces:**
- Produces: `parseAuthor(r *http.Request) (store.Actor, string)` in `web.go`; `pageData.AuthorFilter string`; `pageData.Self string`; `renderPage(w, r, tmpl, data)` and `renderPageStatus(w, r, tmpl, data, status)`; `authorURL(base, author string) string`.

- [ ] **Step 1: Write the failing tests** in `internal/web/author_test.go`

Use the existing `fakeNotes`, `do` and `newTestServer` helpers from `web_test.go`. Create notes through `fakeNotes.notes` with `Author: store.Agent` / `store.Human` and bodies/tags, then assert:

```go
func TestIndexFiltersByAuthor(t *testing.T) {
	// server with one agent note "Agent Only" and one human note "Human Only"
	// GET /?author=agent must contain "Agent Only" and not "Human Only"
	// GET /?author=nobody must contain both
}

func TestTagCloudAndTagsPageFollowAuthorFilter(t *testing.T) {
	// agent note tagged agenttag, human note tagged humantag
	// GET /?author=agent: body contains "agenttag", not "humantag"
	// GET /tags?author=human: contains "humantag", not "agenttag"
}

func TestTagPageFiltersByAuthor(t *testing.T) {
	// both notes tagged shared
	// GET /tags/shared?author=human shows "Human Only" only
}

func TestSearchAndSearchJSONFilterByAuthor(t *testing.T) {
	// both bodies contain "needle"
	// GET /search?q=needle&author=agent: agent title present, human absent
	// GET /search.json?q=needle&author=human: decoded notes length 1, rel of human note
}
```

- [ ] **Step 2: Run the tests, expect failure**

Run: `go test ./internal/web/ -run 'Author' -v`. Expected: FAIL (filter ignored; assertions find the other author).

- [ ] **Step 3: Implement `parseAuthor` and the page data field** in `internal/web/web.go`

```go
// parseAuthor reads ?author. Only agent and human filter; anything else is all.
func parseAuthor(r *http.Request) (store.Actor, string) {
	switch v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("author"))); v {
	case string(store.Agent), string(store.Human):
		return store.Actor(v), v
	}
	return "", ""
}
```

Add `AuthorFilter string` to `pageData` in `handlers.go`; set `data.Self = r.URL.RequestURI()` in `renderPageStatus`, which requires adding `r *http.Request` as the second parameter of both render functions (update every caller).

- [ ] **Step 4: Apply the filter in the handlers**

- `handleIndex`: `author, raw := parseAuthor(r)`; `notes, err := s.Store.List(store.Filter{Author: author})`; `counts := store.CountTags(notes)` (drop the separate `s.Store.Tags()` call); `data.AuthorFilter = raw`.
- `handleTags`: same list+counts derivation, `data.AuthorFilter = raw`.
- `handleTag`: list with the filter, then keep the tag match; `data.AuthorFilter = raw`.
- `handleSearch`: list with the filter; `data.AuthorFilter = raw`.
- `handleSearchJSON`: list with the filter.
- `handleNote` and `handleEdit`: set `AuthorFilter` from `parseAuthor` (header continuity only; no list change).

- [ ] **Step 5: Add the `authorURL` template helper** in `handlers.go`

```go
// authorURL returns base with its author parameter replaced (empty means all).
func authorURL(base, author string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Del("author")
	if author != "" {
		q.Set("author", author)
	}
	u.RawQuery = q.Encode()
	return u.RequestURI()
}
```

Register it in `mustPage`'s `template.FuncMap` next to `highlight`.

- [ ] **Step 6: Run the tests, expect pass**

Run: `go test ./internal/web/ -run 'Author' -v` then `go test ./...`. Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/web/author_test.go internal/web/web.go internal/web/handlers.go internal/web/handlers_index.go internal/web/handlers_tags.go internal/web/handlers_search.go internal/web/handlers_note.go internal/web/handlers_new.go
git commit -m "feat(web): filter note lists by author"
```

### Task 2: Header control and filter-preserving links

**Files:**
- Modify: `internal/web/templates/layout.html`
- Modify: `internal/web/templates/index.html`
- Modify: `internal/web/templates/tag.html`
- Modify: `internal/web/templates/tags.html`
- Modify: `internal/web/templates/search.html`
- Modify: `internal/web/assets/search.js`
- Modify: `internal/web/assets/style.css` (small `.author-filter` rule)
- Test: `internal/web/author_test.go`

**Interfaces:**
- Consumes: `authorURL(base, author)`, `pageData.AuthorFilter`, `pageData.Self`.
- Produces: `<body data-author="...">`, `.author-filter` links with class `current` on the active one.

- [ ] **Step 1: Write the failing test**

```go
func TestHeaderRendersAuthorFilter(t *testing.T) {
	// GET /?author=agent
	// body contains href="/?author=agent" with class "current"
	// body contains /?author=human link
	// GET /?author=agent then <body ... data-author="agent">
}
```

- [ ] **Step 2: Run it, expect failure**

Run: `go test ./internal/web/ -run TestHeaderRendersAuthorFilter -v`. Expected: FAIL.

- [ ] **Step 3: Implement the header and link updates**

- `layout.html`: add `<nav class="author-filter" aria-label="author filter">` with three links `{{authorURL .Self ""}}`, `{{authorURL .Self "agent"}}`, `{{authorURL .Self "human"}}`, labels `all`, `agent`, `human`; mark active with `{{if eq .AuthorFilter ""}}current{{end}}` (and the matching value). Add `data-author="{{.AuthorFilter}}"` to `<body>`. Make the brand link `{{authorURL "/" .AuthorFilter}}`. Add a hidden `<input name="author" value="{{.AuthorFilter}}">` inside the search form when `.AuthorFilter` is non-empty. Move the `note-list` definition here, receiving `pageData`, using `{{authorURL (printf "/tags/%s" .) $.AuthorFilter}}` for tag links.
- `index.html`: delete its `note-list` block; call `{{template "note-list" .}}`; wrap every pager/per-page/tag-cloud/tags-link href with `{{authorURL … .AuthorFilter}}`.
- `tag.html`: delete its `note-list` block; filter the graph link with `authorURL`.
- `tags.html`: wrap tag hrefs with `authorURL`.
- `search.js`: add

```js
function authorQS() {
  var a = document.body.getAttribute('data-author');
  return a ? '&author=' + encodeURIComponent(a) : '';
}
```

and append `authorQS()` to all three `/search.json?q=…` fetch URLs.
- `style.css`: `.author-filter a.current { font-weight: 700; }` plus inline spacing consistent with `.graph-link`.

- [ ] **Step 4: Run tests**

Run: `go test ./...`. Expected: PASS. Also `go build ./...`.

- [ ] **Step 5: Commit**

```bash
git add internal/web/templates internal/web/assets/search.js internal/web/assets/style.css internal/web/author_test.go
git commit -m "feat(web): author filter control and linked URLs"
```

### Task 3: Graph filtering

**Files:**
- Modify: `internal/web/graph.go`
- Modify: `internal/web/assets/graph.js`
- Test: `internal/web/author_test.go`

**Interfaces:**
- Consumes: `parseAuthor`, `pageData.AuthorFilter`, `body.dataset.author`.
- Produces: `/graph.json?author=agent` returns only agent notes plus the tags they carry.

- [ ] **Step 1: Write the failing test**

```go
func TestGraphJSONFiltersByAuthor(t *testing.T) {
	// agent note + human note
	// GET /graph.json?author=agent
	// decode: exactly one note node, its Rel is the agent note
}
```

- [ ] **Step 2: Run it, expect failure**

Run: `go test ./internal/web/ -run TestGraphJSONFiltersByAuthor -v`. Expected: FAIL (two note nodes).

- [ ] **Step 3: Implement**

- `handleGraphJSON`: `author, _ := parseAuthor(r)`; list with `store.Filter{Author: author}`.
- `handleGraph`: set `AuthorFilter` from `parseAuthor` so the header and `data-author` carry it.
- `graph.js` `load()`: `var a = document.body.getAttribute("data-author"); fetch("/graph.json" + (a ? "?author=" + encodeURIComponent(a) : ""))`.

- [ ] **Step 4: Run tests and the gate**

Run: `gofmt -l . && go vet ./... && go test ./...`. Expected: no `gofmt` output, PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/web/graph.go internal/web/assets/graph.js internal/web/author_test.go
git commit -m "feat(web): filter the graph by author"
```

## Self-review

- Spec coverage: header control (Task 2), home/tags/tag/search/JSON (Task 1), graph (Task 3), invalid fallback (Task 1 test), link preservation (Task 2), note pages header-only (Task 1 step 4).
- No task adds a cookie or a CLI flag.
- Types: `AuthorFilter` is always the raw valid value; `parseAuthor` returns both actor and raw so templates and `Filter` cannot disagree.
