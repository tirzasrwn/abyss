# Agent CLI trio Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `abyss append`, `abyss brief`, and `abyss changes` for agent workflows, each in its own worker worktree, then wire dispatch/help/docs in the lead checkout.

**Architecture:** Each feature lives in new files only (`store/append.go`, `search/brief.go`, `gitx/changes.go` plus `cli/*_cmd.go`) so three workers never touch shared files. The lead wires `cli.go`, `help.go`, README, and SKILL.md after merging the three branches.

**Tech Stack:** Go 1.27.4, stdlib, existing goldmark/yaml deps; tests `go test ./...`.

**Spec:** `docs/superpowers/specs/2026-12-15-agent-cli-append-brief-changes-design.md`

## Global Constraints

- No new dependencies. No changes to shared wiring files by workers:
  `internal/cli/cli.go`, `internal/cli/help.go`, `README.md`,
  `internal/cli/SKILL.md`, `PRD.md`.
- Each worker writes tests first (TDD), runs `gofmt -l .`, `go vet ./...`,
  `go test ./...`, leaves worktree clean, commits on `orch/<slug>`, never pushes.
- Reports go to `~/.herdr/worktrees/abyss/.tasks/<slug>.report.md`, outside the worktree.

## Review Focus

- Append separator when body is empty, lacks trailing newline, ends with one newline, or already ends with a blank line.
- Append on `human/` without `--allow-human-write` must leave file unchanged; stale `--if-updated` refused unless `--force`.
- Brief: fenced code blocks must not leak blockquote/headings; `--limit 0` returns all; JSON empty is `[]`.
- Changes: empty repo returns no error; non-note files ignored; deleted/added/modified statuses preserved; invalid `--since` refused.

---

### Task A (worker `append`): `abyss append`

**Files:**
- Create: `internal/store/append.go`, `internal/store/append_test.go`
- Create: `internal/cli/append_cmd.go`, `internal/cli/append_cmd_test.go`

**Interfaces:**
- Produces: `func (s *Store) Append(w WriteOpts, ref string, addition []byte) (Note, error)`
- Produces (package cli, unexported): `func cmdAppend(args []string, in io.Reader, stdout, stderr io.Writer) int`
- CLI tests call `cmdAppend` directly because `cli.go` dispatch is wired by the lead.

- [ ] **Step 1: Store tests first**
  In `internal/store/append_test.go` write failing tests:
  `TestAppendSeparators` covering `"" + "new" -> "new"`, `"old" + "new" -> "old\n\nnew"`,
  `"old\n" + "new\n" -> "old\n\nnew\n"`, `"old\n\n" + "new" -> "old\n\nnew"`;
  `TestAppendRejectsEmptyAddition`; `TestAppendPreservesTagsAndTitleAndCommits`
  checking `git log -1 --format=%s` equals `note: append <rel>`;
  `TestAppendStaleAndPermissions` (`ErrStale`, `ErrNotAllowed`, `--force` via `Force: true`).
- [ ] **Step 2: Run `go test ./internal/store -run TestAppend` (FAIL).**
- [ ] **Step 3: Implement `Store.Append`** in `internal/store/append.go`:
  lock repo, resolve ref, `authorize(w.Actor, rel, w.AllowHuman)`, `readRel`,
  `staleErr(n, w)`, reject `len(bytes.TrimSpace(addition)) == 0`, build body with
  the separator rule, set `Updated = time.Now().UTC()`, `write(n)`,
  `git.Commit([]string{rel}, "note: append "+rel)`. Preserve `Tags`, `Title`, `Extra`.
- [ ] **Step 4: Run `go test ./internal/store -run TestAppend` (PASS).**
- [ ] **Step 5: CLI tests first** in `internal/cli/append_cmd_test.go` using `newFixture`, `f.create`,
  direct `cmdAppend`: success leaves old body + blank line + new section and prints
  nothing; `--if-updated` stale returns 1 without changing file; `--force` succeeds;
  missing body / empty stdin / missing ref returns 1/2; human note refused without
  flag and allowed with it.
- [ ] **Step 6: Implement `cmdAppend`** in `internal/cli/append_cmd.go`:
  parse value flags `author`, `file`, `if-updated`; bool flags `allow-human-write`, `force`;
  exactly one positional ref; same actor/allow/stale pre-read pattern as `cmdEdit`;
  require body source; reject whitespace-only addition (no force bypass); call `e.st.Append`.
- [ ] **Step 7: Run `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(append): add abyss append`.**

### Task B (worker `brief`): `abyss brief`

**Files:**
- Create: `internal/search/brief.go`, `internal/search/brief_test.go`
- Create: `internal/cli/brief_cmd.go`, `internal/cli/brief_cmd_test.go`

**Interfaces:**
- Produces in `internal/search`:
  `type Brief struct { Note store.Note; Summary string; Headings []string }`
  `func BriefNotes(notes []store.Note, query string, limit int) []Brief`
- Produces in cli: `func cmdBrief(args []string, stdout, stderr io.Writer) int`
- CLI tests call `cmdBrief` directly because dispatch is wired by lead.

- [ ] **Step 1: Search tests first**
  `internal/search/brief_test.go`: `TestBriefExtractsSummaryAndHeadings`
  (first blockquote outside fences, joined, capped 240 runes; ATX headings outside fences,
  fenced `#`/`>` ignored); `TestBriefNotesOrderAndLimit` (no query newest first,
  limit 20 default at CLI, `limit 0` all); `TestBriefNotesQueryRanking` (uses `search.Query`,
  tag filtering is already applied by caller's note slice).
- [ ] **Step 2: Run `go test ./internal/search -run TestBrief` (FAIL).**
- [ ] **Step 3: Implement** `internal/search/brief.go`. Helpers scan lines with fence
  toggle (` ``` ` / `~~~`), collect first contiguous blockquote block, strip leading
  `>` and one optional space, join with single spaces, truncate to 240 runes.
  Headings preserve trimmed line (`## Foo`). Selection: query non-empty → `Query`
  over all notes (`limit = len(notes)` then cap), else copy + sort Updated desc,
  Rel asc; cap when `limit > 0`.
- [ ] **Step 4: Run search tests (PASS).**
- [ ] **Step 5: CLI tests first** in `internal/cli/brief_cmd_test.go`: TSV columns
  `rel,title,tags,updated,summary,headings`; JSON fields and empty `[]`;
  `--tag` filter; query args select matching note; `--limit 0` all; `--tag` invalid
  or `--limit -1`/non-integer exit 2.
- [ ] **Step 6: Implement `cmdBrief`** in `internal/cli/brief_cmd.go`:
  parse value flag `tag`, `limit`, bool `json`, optional positional query tokens;
  canonicalize tag with `store.CanonicalTag`; list notes filtered by tag; call
  `search.BriefNotes(notes, strings.Join(p.pos," "), limit)` with default 20,
  `0` = all. Build TSV rows with `oneLine` and `formatTime`, JSON array of
  `{rel,title,tags,updated,summary,headings}` (`tags`/`headings` non-nil).
- [ ] **Step 7: Run `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(brief): add abyss brief`.**

### Task C (worker `changes`): `abyss changes`

**Files:**
- Create: `internal/gitx/changes.go`, `internal/gitx/changes_test.go`
- Create: `internal/cli/changes_cmd.go`, `internal/cli/changes_cmd_test.go`

**Interfaces:**
- Produces in `internal/gitx`:
  ```go
  type Change struct {
      Status, Rel, Commit string
      Date time.Time
      Subject string
  }
  func (r *Repo) Changes(since time.Time) ([]Change, error)
  ```
- Produces in cli: `func cmdChanges(args []string, stdout, stderr io.Writer) int`
  and `func parseSince(s string, now time.Time) (time.Time, error)` (unexported).
- CLI tests call `cmdChanges` directly because dispatch is wired by lead.

- [ ] **Step 1: Gitx tests first** in `internal/gitx/changes_test.go`: empty repo returns
  empty slice, no error; added/modified/deleted notes in `agent/`/`human/` appear with
  status A/M/D, short commit, date, subject, newest first; non-note path ignored;
  `since` after all commits returns empty. Use `GIT_COMMITTER_DATE` in test helpers if
  needed for ordering.
- [ ] **Step 2: Run `go test ./internal/gitx -run TestChanges` (FAIL).**
- [ ] **Step 3: Implement `Repo.Changes`** in `internal/gitx/changes.go`: if no HEAD
  (`rev-parse --verify --quiet HEAD` fails) return `nil, nil`; run git log with
  `--since=<RFC3339> --no-renames --name-status --format=...` using commit record
  separators; parse records; keep only path prefixes `human/` or `agent/` and `.md`;
  status = first status field, rel = path, commit = short hash, Date parsed from `%cI`,
  Subject from `%s`; return newest first.
- [ ] **Step 4: Run gitx tests (PASS).**
- [ ] **Step 5: CLI tests first** in `internal/cli/changes_cmd_test.go`:
  `parseSince` accepts RFC3339, `YYYY-MM-DD` (UTC midnight), `24h`, `7d`, `1w`;
  rejects empty/invalid/`0s`/negative. `cmdChanges` requires `--since`; text TSV
  `status,rel,commit,date,subject`; JSON array with `{status,rel,commit,date,subject}`
  and empty `[]`; invalid `--since` exit 2; missing HEAD empty output rc 0.
- [ ] **Step 6: Implement `cmdChanges`** in `internal/cli/changes_cmd.go`: parse value
  `since`, bool `json`, no positional args; `parseSince(v, nowFunc())`; open env;
  call `e.repo.Changes(since)`; text/JSON per spec. `date` formatted UTC RFC3339.
- [ ] **Step 7: Run `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(changes): add abyss changes`.**

### Task Lead (after three merges): wiring + docs + smoke

**Files:**
- Modify: `internal/cli/cli.go` (usageLine + switch cases),
  `internal/cli/help.go` (globalHelp + commandHelp), `README.md`,
  `internal/cli/SKILL.md`, maybe `PRD.md`
- Create: `internal/cli/agent_commands_test.go` (Run-level smoke + help presence)

- [ ] **Step 1:** Merge `orch/append`, `orch/brief`, `orch/changes` into integration/current checkout; fix compile conflicts.
- [ ] **Step 2:** Wire `append`, `brief`, `changes` in `Run`, `usageLine`, help map and global help; update README CLI block and SKILL.md agent workflow.
- [ ] **Step 3:** Add Run-level tests for the three commands and help; run full gate `gofmt -l .`, `go vet ./...`, `go test ./...`, `go build ./cmd/abyss`.
- [ ] **Step 4:** Run a real smoke in a temp clone (`abyss append`, `brief`, `changes`); sync only if user asks.
