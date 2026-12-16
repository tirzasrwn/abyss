package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

const globalHelp = `abyss — markdown notes in a git repo, shared by a human and an agent.

Usage: abyss <command> [flags]
       abyss --version

Commands:
  init         configure the repo, remote and API key
  new          create a note (prints its repo path)
  read         print a note as stored, or a body section/line slice
  outline      list headings with body line numbers
  edit         replace a note body
  append       add text to the end of a note body
  tag          change a note's tags, or merge tags (tag merge)
  rm           delete a note (git-tracked only)
  ls           list notes
  tags         list tags with note counts (alias: projects)
  lint         audit notes for hygiene problems
  search       fuzzy search over every note
  context      full notes for one tag
  brief        compact index: tags, summary, headings per note
  changes      notes changed since a timestamp or duration
  history      commits touching one note, newest first
  show         unified diff for one note at a commit
  restore      restore a note's older version as a new commit
  tasks        extract markdown checkboxes across notes
  backlinks    notes whose body references a note's rel
  related      notes related by shared tags or terms
  sync         pull --rebase, then push
  serve        run the local web UI
  skill        print or install the agent skill
  askpass      credential helper for git (internal)

Common flags: --json (machine output), --tag (repeatable), --author agent|human,
--allow-human-write (agent touching human/), --config via $ABYSS_CONFIG.

Examples:
  abyss new --tag abyss --title "Cache notes" --file -
  abyss new --tag laporan --title "Laporan X" --template laporan
  abyss edit agent/2026/12/x.md --file body.md
  abyss append agent/2026/12/x.md --file - < section.md
  abyss tag agent/2026/12/x.md --add infra --rm draft
  abyss tag merge draft published --dry-run
  abyss search cache --json
  abyss brief --tag abyss --limit 10
  abyss changes --since 24h --json
  abyss outline agent/2026/12/x.md
  abyss read agent/2026/12/x.md --section "Detail"
  abyss tasks --open --json
  abyss backlinks agent/2026/12/x.md
  abyss context abyss
  abyss related agent/2026/12/x.md --limit 5
  abyss serve
`

var commandHelp = map[string]string{
	"init": `abyss init --remote URL --username U --email E [--clone PATH]

Reads the API key from stdin, $ABYSS_API_KEY, or an existing config api_key.
Clones the remote, or initialises and pushes when the remote is empty.`,
	"new": `abyss new --tag a [--tag b] [--tags a,b] --title "T" [--file -] [--template NAME] [--author agent|human]

Creates a note under agent/ (or human/ with --allow-human-write) and prints the
repo-relative path. Never opens an editor; supply the body with --file or stdin.
With --template NAME and --title, no body input is needed (and --file or piped
stdin is rejected). Templates: insiden, laporan, cheatsheet, brd.`,
	"read": `abyss read <ref> [--lines A-B | --section "Heading"]

Prints the raw file (frontmatter included). <ref> is a repo path or any unique
suffix. --lines slices 1-based body lines (frontmatter excluded), clamping B;
--section prints that heading through before the next same-or-higher heading.`,
	"outline": `abyss outline <ref> [--json]

Lists ATX headings outside fenced code blocks with 1-based body line numbers,
level, and text. TSV rows: line<TAB>level<TAB>text; --json is an array of
{"level","text","line"}.`,
	"edit": `abyss edit <ref> [--file -] [--tag ...] [--if-updated RFC3339] [--force]

Replaces the body. Without --if-updated only the read/write window inside the
command is guarded; pass the updated value the agent read to catch real staleness.`,
	"append": `abyss append <ref> [--file -] [--if-updated RFC3339] [--force] [--author agent|human] [--allow-human-write]

Appends text to the existing body without rewriting it, inserting a blank line
separator when needed. Rejects an empty addition; --force only bypasses stale checks.`,
	"tag": `abyss tag <ref> [--set a,b] [--add x]... [--rm y]... [--json]
       abyss tag merge <old> <new> [--dry-run] [--json] [--author agent|human] [--allow-human-write]

Changes tags only; the body is untouched. At least one of --set/--add/--rm is required.
tag merge replaces <old> with <new> across human/ and agent/ in one commit; --dry-run previews.`,
	"rm": `abyss rm <ref> [--allow-human-write]

Deletes a note only when git tracks it, so history keeps a copy.`,
	"ls": `abyss ls [--tag T] [--author agent|human] [--json]

Prints rel<TAB>tags<TAB>title; --json is an array.`,
	"tags": `abyss tags [--json]

Prints tag<TAB>count. "projects" still works with a deprecation warning.`,
	"lint": `abyss lint [--json]

Audits notes for missing tags/H1, duplicate titles, single-use or too many tags,
broken relative links, and mermaid hazards. Exits 1 when findings exist.`,
	"search": `abyss search <terms...> [--tag T] [--limit N] [--json]

Tab rows: rel<TAB>score<TAB>snippet. --json returns
{"query":...,"notes":[{"rel","title","tags","matches":[...]}]}.`,
	"context": `abyss context <tag> [--limit N] [--json]

Markdown sections ("## rel" + body), newest first; --json adds the metadata.`,
	"brief": `abyss brief [--tag T] [--limit N] [--json] [query...]

Compact index for agents: one TSV row per note with rel, title, tags, updated,
first blockquote summary, and headings. Default limit 20; --limit 0 returns all.
With query words, ranks with fuzzy search; --json returns an array of
{"rel","title","tags","updated","summary","headings"}.`,
	"changes": `abyss changes --since <RFC3339|YYYY-MM-DD|duration> [--json]

Lists note changes since the cutoff, newest commit first. Durations accept Go
units plus d (24h) and w (7d), relative to now. TSV rows:
status<TAB>rel<TAB>commit<TAB>date<TAB>subject; --json is an array of
{"status","rel","commit","date","subject"}.`,
	"history": `abyss history <ref> [--limit N] [--json]

Lists commits touching <ref>, newest first. TSV rows:
short<TAB>date<TAB>author<TAB>subject; --json is an array of
{"hash","short","author","date","subject"}. --limit 0 returns all.`,
	"show": `abyss show <ref> <rev> [--json]

Prints the unified diff for <rev> restricted to <ref>. --json returns
{"rel","rev","diff"}. <rev> is a 4-40 hex commit hash or prefix.`,
	"restore": `abyss restore <ref> <rev> [--if-updated RFC3339] [--force] [--author agent|human] [--allow-human-write]

Restores <ref>'s body, tags and title from <rev> as a new commit; history is
never rewritten. Same actor and stale guards as edit.`,
	"tasks": `abyss tasks [--tag T] [--open | --done] [--json]

Extracts Markdown checkbox lines (-, *, + with [ ] / [x]) outside fenced code
blocks across notes. Default lists all; --open or --done filters state. TSV
rows: state<TAB>rel<TAB>line<TAB>text; --json is an array of
{"state","rel","line","text"}.`,
	"backlinks": `abyss backlinks <ref> [--json]

Lists other notes whose body contains <ref>'s repo path verbatim, sorted by rel.
TSV rows: rel<TAB>tags<TAB>title; --json is an array of {"rel","title","tags"}.`,
	"related": `abyss related <ref> [--limit N] [--json]

Finds notes sharing tags or title/body terms with <ref>. Default limit is 5;
--limit 0 returns all. Tab rows: rel<TAB>score<TAB>reason. --json is an array of
{"rel","title","tags","score","shared_tags","shared_terms"}.`,
	"sync": `abyss sync

Refuses a dirty worktree, pulls --rebase, pushes, retries once, and reports a
conflict instead of guessing.`,
	"serve": `abyss serve [--addr 127.0.0.1:7777]

Runs the local web UI and the 10-minute auto-sync timer. Loopback only.`,
	"skill": `abyss skill [--install PATH]

Prints the embedded SKILL.md, or writes it to PATH (0644, parents created).`,
	"askpass": `abyss askpass <prompt>

Internal: answers git's username/password prompt from the config.`,
}

func helpCommand() []string {
	names := make([]string, 0, len(commandHelp))
	for name := range commandHelp {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// printHelp writes global help, or one command's help when named. Unknown names
// fall back to global help and report an error.
func printHelp(w io.Writer, command string) bool {
	if command == "" {
		fmt.Fprint(w, globalHelp)
		return true
	}
	text, ok := commandHelp[command]
	if !ok {
		fmt.Fprint(w, globalHelp)
		return false
	}
	fmt.Fprintln(w, strings.TrimSpace(text))
	return true
}

func isHelpFlag(a string) bool { return a == "-h" || a == "--help" }
