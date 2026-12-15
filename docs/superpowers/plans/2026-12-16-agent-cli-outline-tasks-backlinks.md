# Agent CLI trio 2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `abyss outline` + sliced `read`, `abyss tasks`, and `abyss backlinks` in three parallel worker worktrees, then wire dispatch/help/docs in the lead checkout.

**Architecture:** New files per feature; only the outline worker extends existing `cmdRead` in `internal/cli/commands.go`. Lead owns `cli.go`, `help.go`, `README.md`, `internal/cli/SKILL.md`, and Run-level tests.

**Tech Stack:** Go 1.27.4, stdlib, existing goldmark/yaml deps; `go test ./...`.

**Spec:** `docs/superpowers/specs/2026-12-16-agent-cli-outline-tasks-backlinks-design.md`

## Global Constraints

- Workers do not touch `internal/cli/cli.go`, `internal/cli/help.go`, `README.md`, `internal/cli/SKILL.md`, `PRD.md` (except outline worker may modify `internal/cli/commands.go` only for `cmdRead` slicing).
- TDD, `gofmt -l .`, `go vet ./...`, `go test ./...`, clean worktree, commit on `orch/<slug>`, never push.
- Reports under `~/.herdr/worktrees/abyss/.tasks/<slug>.report.md`, outside worktree.

## Review Focus

- Outline/read must ignore headings inside fenced code, use 1-based body lines consistently, and leave plain `read` byte-exact.
- `--section` stops at next heading of same-or-higher level; `--lines` clamps B and handles A past EOF; both flags together rc2.
- Tasks must ignore checkboxes in fences and support `-`/`*`/`+` with `[ ]`/`[x]`/`[X]`; `--open`+`--done` rc2; JSON empty `[]`.
- Backlinks exclude self, match exact rel in body, sorted by rel; missing ref rc1; JSON empty `[]`.

---

### Task A (worker `outline`): `abyss outline` + read slices

**Files:**
- Create: `internal/search/outline.go`, `internal/search/outline_test.go`
- Create: `internal/cli/outline_cmd.go`, `internal/cli/outline_cmd_test.go`, `internal/cli/read_slice.go`, `internal/cli/read_slice_test.go`
- Modify: `internal/cli/commands.go` (only `cmdRead`)
- Do not touch any other existing file.

**Interfaces:**
- `func Outline(body []byte) []Heading` with `Heading{Level int; Text string; Line int}`; reuse `fenceState` in `internal/search/brief.go`.
- `func cmdOutline(args []string, stdout, stderr io.Writer) int`
- `parseLineRange`, `readSection` helpers in `internal/cli/read_slice.go`.

- [ ] Step 1: Write failing `internal/search/outline_test.go` tests for ATX headings, levels, text extraction, fenced code ignored, body line numbers (e.g. heading on line 3 -> `Line: 3`).
- [ ] Step 2: Implement and pass `Outline`.
- [ ] Step 3: Write failing CLI tests direct `cmdOutline` (TSV `line,level,text`, JSON array/empty `[]`, missing ref rc1, extra args rc2) and `read` slice tests via direct `cmdRead` or `Run` for existing dispatch: raw read unchanged, `--lines`, clamp, A past EOF, invalid range rc2, `--section` case-insensitive, includes heading through before next same/higher heading, not found rc1, both flags rc2.
- [ ] Step 4: Implement `cmdOutline`, `read_slice.go`, extend `cmdRead` in `commands.go`.
- [ ] Step 5: `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(outline): add outline and read slices`.

### Task B (worker `tasks`): `abyss tasks`

**Files:**
- Create: `internal/search/tasks.go`, `internal/search/tasks_test.go`
- Create: `internal/cli/tasks_cmd.go`, `internal/cli/tasks_cmd_test.go`
- Do not modify any existing file.

**Interfaces:**
- `type Task struct { Note store.Note; Line int; Done bool; Text string }`
- `func Tasks(notes []store.Note) []Task`
- `func cmdTasks(args []string, stdout, stderr io.Writer) int`

- [ ] Step 1: Write failing search tests for `Tasks`: open/done/x/X, `-`/`*`/`+`, indentation, text trimming, fence ignored, note order + line numbers.
- [ ] Step 2: Implement `internal/search/tasks.go` using `fenceState` from `brief.go`.
- [ ] Step 3: Write failing CLI tests direct `cmdTasks`: default all, `--open`, `--done`, both rc2, `--tag` canonical filter/invalid rc2, TSV `state,rel,line,text`, JSON shape/empty `[]`, extra args rc2.
- [ ] Step 4: Implement `cmdTasks`.
- [ ] Step 5: `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(tasks): add abyss tasks`.

### Task C (worker `backlinks`): `abyss backlinks`

**Files:**
- Create: `internal/search/backlinks.go`, `internal/search/backlinks_test.go`
- Create: `internal/cli/backlinks_cmd.go`, `internal/cli/backlinks_cmd_test.go`
- Do not modify any existing file.

**Interfaces:**
- `func Backlinks(notes []store.Note, target store.Note) []store.Note`
- `func cmdBacklinks(args []string, stdout, stderr io.Writer) int`

- [ ] Step 1: Write failing search tests: self excluded, exact rel substring in body matches, sorted by rel, no matches empty.
- [ ] Step 2: Implement `internal/search/backlinks.go`.
- [ ] Step 3: Write failing CLI tests direct `cmdBacklinks`: TSV `rel,tags,title`, JSON `{rel,title,tags}` non-nil/empty `[]`, missing ref rc1, extra args rc2.
- [ ] Step 4: Implement `cmdBacklinks`.
- [ ] Step 5: `gofmt -l .`, `go vet ./...`, `go test ./...`; commit `hro(backlinks): add abyss backlinks`.

### Task Lead (after merges): wiring + docs + smoke

**Files:**
- Modify: `internal/cli/cli.go`, `internal/cli/help.go`, `README.md`, `internal/cli/SKILL.md`
- Create/update: Run-level tests in `internal/cli/agent_commands_test.go`

- [ ] Merge all three branches into `master`; run gate.
- [ ] Wire `outline`, `tasks`, `backlinks` cases + usageLine; add help entries/global help; update README and SKILL.md workflow.
- [ ] Add Run-level smoke/help tests; run `gofmt -l .`, `go vet ./...`, `go test ./...`, `go build ./cmd/abyss`.
- [ ] Real smoke in temp clone; install binary/skill only after user request (this task user asked implementation; previous install pattern applies if user says install).
