# Sidebar Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move navigation, author filter, sync and theme into a hideable left sidebar; keep search and page actions in the top bar.

**Architecture:** `layout.html` becomes a flex shell (`aside#sidebar` + `.main`). An inline head script applies the stored hidden state before paint; `assets/sidebar.js` toggles it and persists to `localStorage`. `pageData.Nav` marks the active link.

**Tech Stack:** Go `html/template`, embedded assets, plain ES2020, no new dependency.

**Spec:** `docs/superpowers/specs/2026-12-13-sidebar-layout-design.md`

## Global Constraints

- The author-filter link markup stays exactly `<a class="current" href="/?author=agent">` / `<a href="/?author=human">` so existing tests hold.
- No JS is required to read, edit, search or sync: the sidebar is visible without JS.
- Sidebar state key: `abyss-sidebar`, values `shown` / `hidden`; default hidden at ≤900px.
- No backend or store change.

## Review Focus

- A note page in the editor: save/cancel must stay reachable while the sidebar is hidden.
- The author filter must survive hiding/showing the sidebar (no page reload).
- A narrow window (≤900px) opening a fresh profile must start with the sidebar hidden.
- The search form must keep the hidden `author` input when filtered.

---

### Task 1: Shell markup and page data

**Files:**
- Modify: `internal/web/handlers.go` (`pageData.Nav`)
- Modify: `internal/web/handlers_index.go`, `handlers_tags.go`, `handlers_search.go`, `handlers_note.go`, `graph.go`
- Modify: `internal/web/templates/layout.html`
- Test: `internal/web/sidebar_test.go` (create)

**Interfaces:**
- Produces: `pageData.Nav string`; markup `aside#sidebar`, `button#sidebar-toggle[aria-controls=sidebar]`, `.side-nav a.active`.

- [ ] **Step 1: Write the failing test**

```go
func TestLayoutHasSidebar(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{`id="sidebar"`, `id="sidebar-toggle"`, `aria-controls="sidebar"`, `class="active" href="/"`} {
		if !strings.Contains(body, want) { t.Fatalf("missing %q", want) }
	}
}
```

- [ ] **Step 2: Run it, expect failure** — `go test ./internal/web/ -run TestLayoutHasSidebar -v`

- [ ] **Step 3: Implement**

- Add `Nav string` to `pageData`; set `"notes"` (index, note, editor), `"tags"` (tags, tag), `"graph"` (graph), `"search"` (search).
- Restructure `layout.html`: `<div class="app"><aside class="side" id="sidebar">brand, + new note, nav (notes/tags/graph with authorURL), author filter, sync block, theme toggle</aside><div class="main"><header class="site">toggle, search form, toc, note actions, editor actions</header><main>{{template "content"}}</main></div></div>`.
- Keep `note-list` in `layout.html` unchanged.

- [ ] **Step 4: Run tests** — `go test ./internal/web/`, expect PASS.

### Task 2: Sidebar styling and hide toggle

**Files:**
- Modify: `internal/web/assets/style.css`
- Create: `internal/web/assets/sidebar.js`
- Modify: `internal/web/templates/layout.html` (inline head script + script tag)
- Test: `internal/web/assets_test.go` or `sidebar_test.go`

**Interfaces:**
- Produces: `html[data-sidebar="hidden"]` state; `#sidebar-toggle` click handler; `localStorage["abyss-sidebar"]`.

- [ ] **Step 1: Write the failing test** — assert the layout ships the toggle script and the inline default:

```go
func TestLayoutShipsSidebarScript(t *testing.T) {
	body := getBody(t, "/")
	for _, want := range []string{`src="/static/sidebar.js"`, `abyss-sidebar`} { ... }
}
```

- [ ] **Step 2: Run it, expect failure.**

- [ ] **Step 3: Implement**

- Inline head script: read `abyss-sidebar`; set `data-sidebar="hidden"` when stored `hidden`, or when nothing is stored and `matchMedia("(max-width: 900px)").matches`.
- `sidebar.js`: toggle attribute, persist, keep `aria-expanded` in sync; no-op without the button.
- CSS: `.app { display:flex; min-height:100vh }`, `.side { flex:0 0 224px; … }`, `html[data-sidebar="hidden"] .side { display:none }`, top bar layout, sidebar nav/footer styles; keep the existing `.author-filter` rules.
- Register `sidebar.js` in the layout with `defer`.

- [ ] **Step 4: Run the gate** — `gofmt -l . && go vet ./... && go test ./...`.

### Task 3: Visual check

- [ ] Build, `serve` on a spare port, screenshot with geckodriver at 1440×1000 with the sidebar shown and hidden, and check the editor page actions are still visible.

## Self-review

Spec coverage: shell, sidebar contents, hide + persistence, narrow default, filter markup preserved, page actions. No backend task because none is needed.
