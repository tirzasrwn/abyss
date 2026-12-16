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
  tag          change a note's tags, merge tags, or suggest tags (tag suggest)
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
  task         toggle one markdown checkbox by body line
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
  abyss task agent/2026/12/x.md --line 6 --done
  abyss backlinks agent/2026/12/x.md
  abyss context abyss
  abyss related agent/2026/12/x.md --limit 5
  abyss serve
`

var commandHelp = map[string]string{
	"init": `abyss init --remote URL --username U --email E [--clone PATH]

Reads the API key from stdin, $ABYSS_API_KEY, or an existing config api_key.
Clones the remote, or initialises and pushes when the remote is empty.`,
	"new": `abyss new --tag a [--tag b] [--tags a,b] --title "T" [--file -] [--template NAME] [--link URL]... [--source REF]... [--author agent|human]

Creates a note under agent/ (or human/ with --allow-human-write) and prints the
repo-relative path. Never opens an editor; supply the body with --file or stdin.
With --template NAME and --title, no body input is needed (and --file or piped
stdin is rejected). Templates: insiden, laporan, cheatsheet, brd.
Repeatable --link and --source append a trailing "## Lihat juga" section with one
"- <value>" bullet each, links first then sources; empty values are rejected.`,
	"read": `abyss read <ref> [--body | --no-frontmatter] [--lines A-B | --section "Heading"]

Prints the raw file (frontmatter included). <ref> is a repo path or any unique
suffix. --body (alias --no-frontmatter) prints the note body only, without YAML
frontmatter. --lines slices 1-based body lines (frontmatter excluded), clamping
B; --section prints that heading through before the next same-or-higher heading.
With --lines or --section, --body is harmless: both already print body only.`,
	"outline": `abyss outline <ref> [--json]

Lists ATX headings outside fenced code blocks with 1-based body line numbers,
level, and text. TSV rows: line<TAB>level<TAB>text; --json is an array of
{"level","text","line"}.`,
	"edit": `abyss edit <ref> [--section "Judul"] [--file -] [--tag ... | --add-tag T... --rm-tag T...] [--if-updated RFC3339] [--force]

Replaces the body. Without --if-updated only the read/write window inside the
command is guarded; pass the updated value the agent read to catch real staleness.
The body must not start with a frontmatter block (leading --- after optional
blank lines/BOM); horizontal rules later in the body are fine. --tag replaces
the whole tag list and prints a warning on stderr when tags change; --add-tag
and --rm-tag modify existing tags and cannot be combined with --tag/--tags.
With --section "Judul", replaces only that uniquely named section through
before the next same-or-higher heading; if the input does not start with a
heading, the original heading is prepended. Prints rel<TAB>start-end for the
changed section. Use "abyss read <ref> --body" to get a body safe to pass back here.`,
	"append": `abyss append <ref> [--file -] [--section "Judul"] [--link VALUE]... [--source VALUE]... [--if-updated RFC3339] [--force] [--author agent|human] [--allow-human-write]

Appends text to the existing body without rewriting it, inserting a blank line
separator when needed. --section puts the addition under a new "## Judul" heading,
rejects a heading title that already exists (use abyss edit --section to update),
and prints rel<TAB>start-end for the changed section. Repeatable --link/--source
values add bullets under a "## Lihat juga" section in supplied order, merged into
a trailing "## Lihat juga" section when present. Rejects an empty addition;
--force only bypasses stale checks.`,
	"tag": `abyss tag <ref> [--set a,b] [--add x]... [--rm y]... [--json]
       abyss tag merge <old> <new> [--dry-run] [--json] [--author agent|human] [--allow-human-write]
       abyss tag suggest <ref> [--limit N] [--json]
       abyss tag suggest --title "T" [--text "B" | --body "B"] [--limit N] [--json]

Changes tags only; the body is untouched. At least one of --set/--add/--rm is required.
tag merge replaces <old> with <new> across human/ and agent/ in one commit; --dry-run previews.
tag suggest ranks existing tags from the note (or --title plus --text/--body) by shared
terms and tag frequency, excluding tags already on the note. Default limit 5; --limit 0
returns all. TSV rows: tag<TAB>score<TAB>count<TAB>single-use|-; --json is an array of
{"tag","score","count","single_use"}.`,
	"rm": `abyss rm <ref> [--allow-human-write]

Deletes a note only when git tracks it, so history keeps a copy.`,
	"ls": `abyss ls [--tag T] [--author agent|human] [--json]

Prints rel<TAB>tags<TAB>title; --json is an array.`,
	"tags": `abyss tags [--json]

Prints tag<TAB>count. "projects" still works with a deprecation warning.`,
	"lint": `abyss lint [--json] [--fix [--allow-human-write]]

Audits notes for frontmatter problems (unclosed, malformed, or duplicate blocks),
missing tags/H1, duplicate titles, single-use or too many tags, broken relative
links, and mermaid hazards. --json returns {"findings":[{rel,rule,message}],"count":N}.
--fix commits mechanical repairs in one commit: prepends "# <title>" from
frontmatter when H1 is missing and drops a second duplicate frontmatter block;
manual rules remain reported. Human/ notes need --allow-human-write. Exits 1
when remaining findings exist.`,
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
	"task": `abyss task <ref> --line N (--done | --open) [--if-updated RFC3339] [--force] [--author agent|human] [--allow-human-write]

Toggles one Markdown checkbox on 1-based body line N (same numbering as
abyss tasks), preserving indentation, bullet marker, and the rest of the line.
The line must be a checkbox outside fenced code blocks; already in the requested
state is a no-op without a commit. Writes through the store with the usual
stale guard and human/ protection.`,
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
