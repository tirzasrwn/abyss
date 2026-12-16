package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/search"
	"abyss/internal/store"
	"abyss/internal/vault"
	"abyss/internal/web"
)

const (
	searchMatchesPerNote = 10
	searchMaxNotes       = 100
)

// nowFunc is swappable in tests so templated note dates stay deterministic.
var nowFunc = time.Now

func cmdInit(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"remote", "username", "email", "clone"}, nil)
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "init takes no positional arguments")
	}
	remote, username, email := p.values["remote"], p.values["username"], p.values["email"]
	if remote == "" || username == "" || email == "" {
		return usage(stderr, "init requires --remote, --username and --email")
	}

	cfg, err := config.Load()
	if err != nil {
		return fail(stderr, err)
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:7777"
	}
	if cfg.Clone == "" {
		home, _ := os.UserHomeDir()
		cfg.Clone = filepath.Join(home, ".local", "share", "abyss")
	}
	if v := p.values["clone"]; v != "" {
		cfg.Clone = v
	}
	cfg.Remote, cfg.Username, cfg.Email = remote, username, email

	key, err := initKey(stdin)
	if err != nil {
		return fail(stderr, err)
	}
	if key == "" {
		key = cfg.APIKey
	}
	if key == "" {
		return fail(stderr, errors.New("init: API key required on stdin, in ABYSS_API_KEY, or in the config api_key field"))
	}
	cfg.APIKey = key
	if err := cfg.Validate(); err != nil {
		return fail(stderr, err)
	}

	// Save before any network call so askpass can read the key from the file.
	if err := config.Save(config.Path(), cfg); err != nil {
		return fail(stderr, err)
	}
	if err := config.EnsureAskpass(); err != nil {
		return fail(stderr, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	id := gitx.Ident{Name: username, Email: email}
	env := cfg.GitEnv()
	hasRefs, err := remoteHasRefs(ctx, remote, env)
	if err != nil {
		return fail(stderr, err)
	}
	if hasRefs {
		if err := gitx.CloneContext(ctx, cfg.Clone, remote, id, env); err != nil {
			return fail(stderr, err)
		}
		return 0
	}

	if err := gitx.Init(cfg.Clone, remote, id, env); err != nil {
		return fail(stderr, err)
	}
	repo, err := gitx.Open(cfg.Clone)
	if err != nil {
		return fail(stderr, err)
	}
	repo.Ident = id
	marker := filepath.Join(cfg.Clone, ".gitignore")
	if _, statErr := os.Stat(marker); errors.Is(statErr, os.ErrNotExist) {
		if err := os.WriteFile(marker, []byte("# abyss\n"), 0o644); err != nil {
			return fail(stderr, err)
		}
		if err := repo.Commit([]string{".gitignore"}, "abyss: init"); err != nil {
			return fail(stderr, err)
		}
	}
	syncCtx, syncCancel := context.WithTimeout(ctx, 60*time.Second)
	defer syncCancel()
	if err := repo.Sync(syncCtx, env); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func initKey(in io.Reader) (string, error) {
	if !isTerminal(in) {
		if in == nil {
			in = strings.NewReader("")
		}
		b, err := io.ReadAll(in)
		if err != nil {
			return "", err
		}
		if k := strings.TrimSpace(string(b)); k != "" {
			return k, nil
		}
	}
	return strings.TrimSpace(os.Getenv("ABYSS_API_KEY")), nil
}

func remoteHasRefs(parent context.Context, remote string, env []string) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-remote", remote)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("init: cannot reach remote: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)) != "", nil
}

func cmdNew(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag", "tags", "project", "title", "author", "file", "template", "link", "source"}, []string{"allow-human-write"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "new takes no positional arguments")
	}
	tags := tagsFromFlags(p)
	if len(tags) == 0 {
		return usage(stderr, "new requires at least one --tag")
	}
	for _, v := range p.lists["link"] {
		if strings.TrimSpace(v) == "" {
			return usage(stderr, "new: --link value cannot be empty")
		}
	}
	for _, v := range p.lists["source"] {
		if strings.TrimSpace(v) == "" {
			return usage(stderr, "new: --source value cannot be empty")
		}
	}
	warnProject(p, stderr)
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	templateProvided := len(p.lists["template"]) > 0
	var body []byte
	var now time.Time
	if templateProvided {
		title := strings.TrimSpace(p.values["title"])
		if title == "" {
			return usage(stderr, "new: --template requires --title")
		}
		if p.values["file"] != "" || !isTerminal(stdin) {
			return usage(stderr, "new: --template cannot be combined with --file or piped stdin")
		}
		now = nowFunc()
		body, err = store.RenderTemplate(p.values["template"], title, now)
		if err != nil {
			return usage(stderr, err.Error())
		}
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	if !templateProvided {
		body, err = readBody(p.values["file"], stdin)
		if err != nil {
			return fail(stderr, err)
		}
	}
	entries := append(append([]string(nil), p.lists["link"]...), p.lists["source"]...)
	body = appendLinksSection(body, entries)
	n, err := e.st.Create(store.CreateOpts{
		Tags:       tags,
		Title:      p.values["title"],
		Body:       body,
		Actor:      actor,
		AllowHuman: allow,
		Now:        now,
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, n.Rel)
	return 0
}

func cmdRead(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"lines", "section"}, []string{"body", "no-frontmatter"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "read needs exactly one ref")
	}
	bodyOnly := p.bools["body"] || p.bools["no-frontmatter"]
	hasLines := len(p.lists["lines"]) > 0
	hasSection := len(p.lists["section"]) > 0
	if hasLines && hasSection {
		return usage(stderr, "read: --lines and --section cannot be combined")
	}
	var lr lineRange
	if hasLines {
		lr, err = parseLineRange(p.values["lines"])
		if err != nil {
			return usage(stderr, err.Error())
		}
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	readRel, err := store.Resolve(e.repo.Dir, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	if data, err := os.ReadFile(filepath.Join(e.repo.Dir, filepath.FromSlash(readRel))); err == nil {
		for _, f := range lintFrontmatterFindings(readRel, data) {
			if f.Rule == "duplicate-frontmatter" {
				return fail(stderr, fmt.Errorf("read: duplicate frontmatter (%s); run abyss lint --fix to repair it", f.Message))
			}
		}
	}
	if !hasLines && !hasSection {
		if bodyOnly {
			note, err := e.st.ReadActor(store.Agent, p.pos[0])
			if err != nil {
				return fail(stderr, err)
			}
			if _, err := stdout.Write(note.Body); err != nil {
				return fail(stderr, err)
			}
			return 0
		}
		rel, err := store.Resolve(e.repo.Dir, p.pos[0])
		if err != nil {
			return fail(stderr, err)
		}
		data, err := os.ReadFile(filepath.Join(e.repo.Dir, filepath.FromSlash(rel)))
		if err != nil {
			return fail(stderr, err)
		}
		if _, err := stdout.Write(data); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	note, err := e.st.ReadActor(store.Agent, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	var data []byte
	if hasLines {
		data = sliceBodyLines(note.Body, lr)
	} else {
		data, err = readSection(note.Body, p.values["section"])
		if err != nil {
			return fail(stderr, err)
		}
	}
	if len(data) > 0 {
		if _, err := stdout.Write(data); err != nil {
			return fail(stderr, err)
		}
	}
	return 0
}

func cmdEdit(args []string, in io.Reader, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag", "tags", "project", "author", "file", "if-updated", "add-tag", "rm-tag", "section"}, []string{"allow-human-write", "force"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "edit needs exactly one ref")
	}
	section := ""
	hasSection := len(p.lists["section"]) > 0
	if hasSection {
		section = strings.TrimSpace(p.values["section"])
		if section == "" || strings.ContainsAny(section, "\r\n") {
			return usage(stderr, "edit: --section must be a non-empty single-line heading")
		}
	}
	warnProject(p, stderr)
	hasAdd := len(p.lists["add-tag"]) > 0
	hasRm := len(p.lists["rm-tag"]) > 0
	hasReplaceFlag := len(p.lists["tag"]) > 0 || len(p.lists["tags"]) > 0 || len(p.lists["project"]) > 0
	if hasReplaceFlag && (hasAdd || hasRm) {
		return usage(stderr, "edit: --tag/--tags cannot be combined with --add-tag or --rm-tag")
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "edit: --if-updated must be an RFC3339 timestamp")
		}
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	if p.values["file"] == "" && isTerminal(in) {
		return fail(stderr, errors.New("edit needs a body: pass --file PATH or pipe stdin"))
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	ref := p.pos[0]
	cur, err := e.st.ReadActor(actor, ref)
	if err != nil {
		return fail(stderr, err)
	}
	ifUpdated := loaded
	if ifUpdated.IsZero() {
		ifUpdated = cur.Updated
	}
	body, err := readBody(p.values["file"], in)
	if err != nil {
		return fail(stderr, err)
	}
	if hasLeadingFrontmatter(body) {
		return fail(stderr, errors.New("edit: refusing body with frontmatter; send only the body (use abyss read --body)"))
	}
	// A missing --file with an empty pipe used to wipe the note silently.
	if len(bytes.TrimSpace(body)) == 0 && !p.bools["force"] {
		return fail(stderr, errors.New("edit: refusing to write an empty body; pass --force to clear the note"))
	}
	var newSpan sectionSpan
	if hasSection {
		newBody, span, err := replaceSection(cur.Body, section, body)
		if err != nil {
			return fail(stderr, fmt.Errorf("edit: %v", err))
		}
		body = newBody
		newSpan = span
	}
	var tags []string
	switch {
	case hasAdd || hasRm:
		merged := append([]string(nil), cur.Tags...)
		merged = append(merged, splitTagList(p.lists["add-tag"])...)
		for _, raw := range splitTagList(p.lists["rm-tag"]) {
			want, err := store.CanonicalTag(raw)
			if err != nil {
				return fail(stderr, fmt.Errorf("edit: invalid tag %q", raw))
			}
			kept := merged[:0]
			for _, t := range merged {
				if t != want {
					kept = append(kept, t)
				}
			}
			merged = kept
		}
		canon, err := store.CanonicalTags(merged)
		if err != nil {
			return fail(stderr, err)
		}
		tags = canon
	default:
		if t := tagsFromFlags(p); len(t) > 0 {
			canon, err := store.CanonicalTags(t)
			if err != nil {
				return fail(stderr, err)
			}
			if strings.Join(canon, ",") != strings.Join(cur.Tags, ",") {
				fmt.Fprintf(stderr, "abyss: warning: --tag replaces note tags: %s -> %s\n", tagsLabel(cur.Tags), tagsLabel(canon))
			}
			tags = canon
		}
	}
	updated, err := e.st.Update(store.WriteOpts{
		Actor:      actor,
		AllowHuman: allow,
		IfUpdated:  ifUpdated,
		Force:      p.bools["force"],
		Tags:       tags,
	}, ref, body)
	if err != nil {
		return fail(stderr, err)
	}
	if hasSection {
		fmt.Fprintf(stdout, "%s\t%d-%d\n", updated.Rel, newSpan.Start+1, newSpan.End)
	}
	return 0
}

func cmdRm(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"author"}, []string{"allow-human-write"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "rm needs exactly one ref")
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	if err := e.st.Delete(store.WriteOpts{Actor: actor, AllowHuman: allow}, p.pos[0]); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func cmdLs(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag", "project", "author"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "ls takes no positional arguments")
	}
	warnProject(p, stderr)
	filter := store.Filter{Tag: canonicalOrRaw(firstNonEmpty(p.values["tag"], p.values["project"]))}
	if p.values["author"] != "" {
		actor, err := actorFlag(p)
		if err != nil {
			return usage(stderr, err.Error())
		}
		filter.Author = actor
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(filter)
	if err != nil {
		return fail(stderr, err)
	}
	if p.bools["json"] {
		out := make([]noteOut, 0, len(notes))
		for _, n := range notes {
			out = append(out, noteToOut(n))
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, n := range notes {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", n.Rel, oneLine(strings.Join(n.Tags, ",")), oneLine(n.Title))
	}
	return 0
}

func cmdTags(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "tags takes no positional arguments")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	tagCounts, err := e.st.Tags()
	if err != nil {
		return fail(stderr, err)
	}
	out := make([]tagOut, 0, len(tagCounts))
	for _, pc := range tagCounts {
		name := pc.Tag
		if name == "" {
			name = "(none)"
		}
		out = append(out, tagOut{Tag: name, Count: pc.Count})
	}
	if p.bools["json"] {
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, pc := range out {
		fmt.Fprintf(stdout, "%s\t%d\n", pc.Tag, pc.Count)
	}
	return 0
}

func cmdSearch(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"tag", "project", "limit"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) == 0 {
		return usage(stderr, "search needs a query")
	}
	warnProject(p, stderr)
	limit := 0
	if v := p.values["limit"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usage(stderr, "search: --limit must be a non-negative integer")
		}
		limit = n
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{Tag: canonicalOrRaw(firstNonEmpty(p.values["tag"], p.values["project"]))})
	if err != nil {
		return fail(stderr, err)
	}
	hits := search.Query(notes, strings.Join(p.pos, " "), limit)
	if p.bools["json"] {
		query := strings.Join(p.pos, " ")
		// Matches adds the per-line detail; Query still decides membership and
		// order, which keeps tab output and the JSON note list in step.
		perLine := make(map[string][]search.Match)
		for _, nh := range search.Matches(notes, query, searchMatchesPerNote, searchMaxNotes) {
			perLine[nh.Note.Rel] = nh.Matches
		}
		if err := writeJSON(stdout, searchToOut(query, hits, perLine)); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, h := range hits {
		fmt.Fprintf(stdout, "%s\t%d\t%s\n", h.Note.Rel, h.Score, oneLine(h.Snippet))
	}
	return 0
}

func cmdContext(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"limit"}, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "context needs exactly one tag")
	}
	limit := 0
	if v := p.values["limit"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usage(stderr, "context: --limit must be a non-negative integer")
		}
		limit = n
	}
	tag, err := store.CanonicalTag(p.pos[0])
	if err != nil {
		return usage(stderr, err.Error())
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	notes, err := e.st.List(store.Filter{})
	if err != nil {
		return fail(stderr, err)
	}
	contextNotes := search.Context(notes, tag, limit)
	if p.bools["json"] {
		out := make([]contextOut, 0, len(contextNotes))
		for _, n := range contextNotes {
			out = append(out, contextToOut(n))
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for i, n := range contextNotes {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		fmt.Fprintf(stdout, "## %s\n\n", n.Rel)
		if _, err := stdout.Write(n.Body); err != nil {
			return fail(stderr, err)
		}
		if len(n.Body) == 0 || n.Body[len(n.Body)-1] != '\n' {
			fmt.Fprintln(stdout)
		}
	}
	return 0
}

func cmdSync(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, nil, []string{"json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "sync takes no positional arguments")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := e.repo.Sync(ctx, e.cfg.GitEnv()); err != nil {
		var conflict *gitx.ConflictError
		if errors.As(err, &conflict) {
			if len(conflict.Files) > 0 {
				fmt.Fprintf(stderr, "abyss: sync conflict: %s\n", strings.Join(conflict.Files, ", "))
			} else {
				fmt.Fprintf(stderr, "abyss: sync conflict: %v\n", err)
			}
			return 1
		}
		return fail(stderr, err)
	}
	if p.bools["json"] {
		if err := writeJSON(stdout, map[string]bool{"synced": true}); err != nil {
			return fail(stderr, err)
		}
	}
	return 0
}

func cmdServe(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"addr"}, nil)
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "serve takes no positional arguments")
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	cfg := e.cfg
	if addr := p.values["addr"]; addr != "" {
		cfg.Addr = addr
	}
	syncFn := func(ctx context.Context) error { return e.repo.Sync(ctx, cfg.GitEnv()) }
	srv := web.New(cfg, e.st, e.repo, syncFn)
	srv.Vault = vault.Open(e.cfg.Clone, e.repo)
	srv.PinsPath = web.DefaultPinsPath()
	if err := srv.Run(context.Background()); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func cmdSkill(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"install"}, nil)
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 0 {
		return usage(stderr, "skill takes no positional arguments")
	}
	path := p.values["install"]
	if path == "" {
		if _, err := io.WriteString(stdout, SkillDoc()); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail(stderr, err)
	}
	if err := os.WriteFile(path, []byte(SkillDoc()), 0o644); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func cmdAskpass(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "abyss: %v\n", err)
		return 1
	}
	prompt := strings.ToLower(args[0])
	var value string
	switch {
	case strings.Contains(prompt, "username"):
		value = cfg.Username
	case strings.Contains(prompt, "password"):
		value = cfg.APIKey
	default:
		return 1
	}
	if value == "" {
		return 1
	}
	fmt.Fprintln(stdout, value)
	return 0
}

func canonicalOrRaw(tag string) string {
	if tag == "" {
		return ""
	}
	if canonical, err := store.CanonicalTag(tag); err == nil {
		return canonical
	}
	return tag
}

// tagsFromFlags collects repeated --tag, --tags a,b and the deprecated
// --project as tags.
func tagsFromFlags(p *parsed) []string {
	tags := append([]string(nil), p.lists["tag"]...)
	for _, part := range strings.Split(p.values["tags"], ",") {
		if v := strings.TrimSpace(part); v != "" {
			tags = append(tags, v)
		}
	}
	if v := strings.TrimSpace(p.values["project"]); v != "" {
		tags = append(tags, v)
	}
	return tags
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type tagMergeOut struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	DryRun  bool     `json:"dry_run"`
	Notes   []string `json:"notes"`
	Changed int      `json:"changed"`
}

// cmdTag edits only the tags of a note; the body is untouched.
func cmdTag(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "merge" {
		return cmdTagMerge(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "suggest" {
		return cmdTagSuggest(args[1:], stdout, stderr)
	}
	p, err := parseArgs(args, []string{"set", "add", "rm", "author", "if-updated"}, []string{"allow-human-write", "json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "tag needs exactly one ref")
	}
	if len(p.lists["set"]) == 0 && len(p.lists["add"]) == 0 && len(p.lists["rm"]) == 0 {
		return usage(stderr, "tag needs --set a,b, --add x or --rm y")
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "tag: --if-updated must be an RFC3339 timestamp")
		}
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	note, err := e.st.ReadActor(actor, p.pos[0])
	if err != nil {
		return fail(stderr, err)
	}

	tags := append([]string{}, note.Tags...)
	split := func(vals []string) []string {
		var out []string
		for _, v := range vals {
			for _, part := range strings.Split(v, ",") {
				if t := strings.TrimSpace(part); t != "" {
					out = append(out, t)
				}
			}
		}
		return out
	}
	if len(p.lists["set"]) > 0 {
		tags = split(p.lists["set"])
	}
	tags = append(tags, split(p.lists["add"])...)
	for _, raw := range split(p.lists["rm"]) {
		want, err := store.CanonicalTag(raw)
		if err != nil {
			return fail(stderr, fmt.Errorf("tag: invalid tag %q", raw))
		}
		kept := tags[:0]
		for _, t := range tags {
			if t != want {
				kept = append(kept, t)
			}
		}
		tags = kept
	}
	canon, err := store.CanonicalTags(tags)
	if err != nil {
		return fail(stderr, err)
	}

	updated, err := e.st.Update(store.WriteOpts{
		Actor: actor, AllowHuman: allow, IfUpdated: loaded, Tags: canon,
	}, note.Rel, note.Body)
	if err != nil {
		return fail(stderr, err)
	}
	if p.bools["json"] {
		if err := writeJSON(stdout, map[string]any{"rel": updated.Rel, "tags": updated.Tags}); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	fmt.Fprintln(stdout, strings.Join(updated.Tags, ","))
	return 0
}

func cmdTagMerge(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"author"}, []string{"allow-human-write", "dry-run", "json"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 2 {
		return usage(stderr, "tag merge needs <old> and <new>")
	}
	actor, err := actorFlag(p)
	if err != nil {
		return usage(stderr, err.Error())
	}
	allow := p.bools["allow-human-write"]
	if err := requireHumanFlag(actor, allow); err != nil {
		return fail(stderr, err)
	}
	oldTag, err := store.CanonicalTag(p.pos[0])
	if err != nil {
		return usage(stderr, fmt.Sprintf("tag merge: invalid old tag %q", p.pos[0]))
	}
	newTag, err := store.CanonicalTag(p.pos[1])
	if err != nil {
		return usage(stderr, fmt.Sprintf("tag merge: invalid new tag %q", p.pos[1]))
	}
	if oldTag == newTag {
		return usage(stderr, fmt.Sprintf("tag merge: %q and %q are the same tag", p.pos[0], p.pos[1]))
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	dryRun := p.bools["dry-run"]
	notes, err := e.st.MergeTag(oldTag, newTag, store.WriteOpts{
		Actor: actor, AllowHuman: allow, DryRun: dryRun,
	})
	if err != nil {
		return fail(stderr, err)
	}
	if notes == nil {
		notes = []string{}
	}
	if p.bools["json"] {
		out := tagMergeOut{From: oldTag, To: newTag, DryRun: dryRun, Notes: notes, Changed: len(notes)}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, rel := range notes {
		fmt.Fprintln(stdout, rel)
	}
	if dryRun {
		fmt.Fprintf(stdout, "would change %d note(s)\n", len(notes))
	} else {
		fmt.Fprintf(stdout, "merged %s -> %s: %d note(s)\n", oldTag, newTag, len(notes))
	}
	return 0
}
