package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/store"
)

const usageLine = "usage: abyss <init|new|read|outline|edit|append|rm|tag|ls|tags|lint|search|context|brief|changes|history|show|restore|tasks|task|backlinks|related|sync|serve|skill|askpass>"

// stdin is swappable in tests so --file - and TTY detection can be exercised
// without a terminal. A nil reader means "a TTY with nothing to read".
var stdin io.Reader = os.Stdin

// env is an opened configuration plus repository and store.
type env struct {
	cfg  config.Config
	repo *gitx.Repo
	st   *store.Store
}

func openEnv() (*env, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if cfg.Clone == "" {
		return nil, errors.New("abyss: clone path is empty; run abyss init")
	}
	if err := config.EnsureAskpass(); err != nil {
		return nil, err
	}
	repo, err := gitx.Open(cfg.Clone)
	if err != nil {
		return nil, err
	}
	repo.Ident = gitx.Ident{Name: cfg.Username, Email: cfg.Email}
	st, err := store.Open(cfg.Clone, repo)
	if err != nil {
		return nil, err
	}
	return &env{cfg: cfg, repo: repo, st: st}, nil
}

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printHelp(stderr, "")
		return 2
	}
	if isHelpFlag(args[0]) {
		printHelp(stdout, "")
		return 0
	}
	if args[0] == "--version" || args[0] == "-version" {
		fmt.Fprintf(stdout, "abyss %s\n", Version)
		return 0
	}
	if args[0] == "help" {
		if len(args) > 1 {
			if !printHelp(stdout, args[1]) {
				return 2
			}
			return 0
		}
		printHelp(stdout, "")
		return 0
	}
	cmd, rest := args[0], args[1:]
	for _, a := range rest {
		if isHelpFlag(a) {
			if !printHelp(stdout, cmd) {
				return 2
			}
			return 0
		}
	}
	switch cmd {
	case "init":
		return cmdInit(rest, stdout, stderr)
	case "new":
		return cmdNew(rest, stdout, stderr)
	case "read":
		return cmdRead(rest, stdout, stderr)
	case "outline":
		return cmdOutline(rest, stdout, stderr)
	case "edit":
		return cmdEdit(rest, stdin, stdout, stderr)
	case "append":
		return cmdAppend(rest, stdin, stdout, stderr)
	case "rm":
		return cmdRm(rest, stdout, stderr)
	case "tag":
		return cmdTag(rest, stdout, stderr)
	case "ls":
		return cmdLs(rest, stdout, stderr)
	case "projects", "tags":
		if cmd == "projects" {
			fmt.Fprintln(stderr, "abyss: projects is deprecated, use tags")
		}
		return cmdTags(rest, stdout, stderr)
	case "lint":
		return cmdLint(rest, stdout, stderr)
	case "search":
		return cmdSearch(rest, stdout, stderr)
	case "context":
		return cmdContext(rest, stdout, stderr)
	case "brief":
		return cmdBrief(rest, stdout, stderr)
	case "changes":
		return cmdChanges(rest, stdout, stderr)
	case "history":
		return cmdHistory(rest, stdout, stderr)
	case "show":
		return cmdShow(rest, stdout, stderr)
	case "restore":
		return cmdRestore(rest, stdout, stderr)
	case "tasks":
		return cmdTasks(rest, stdout, stderr)
	case "task":
		return cmdTask(rest, stdout, stderr)
	case "backlinks":
		return cmdBacklinks(rest, stdout, stderr)
	case "related":
		return cmdRelated(rest, stdout, stderr)
	case "sync":
		return cmdSync(rest, stdout, stderr)
	case "serve":
		return cmdServe(rest, stdout, stderr)
	case "skill":
		return cmdSkill(rest, stdout, stderr)
	case "askpass":
		return cmdAskpass(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "abyss: unknown command %q\n\n", cmd)
		printHelp(stderr, "")
		return 2
	}
}

func usage(w io.Writer, msg string) int {
	if msg != "" {
		fmt.Fprintf(w, "abyss: %s\n", msg)
	}
	fmt.Fprintln(w, usageLine)
	return 2
}

func fail(w io.Writer, err error) int {
	fmt.Fprintf(w, "abyss: %v\n", err)
	return 1
}

// warnProject reports the deprecated single-project flag while the CLI keeps
// accepting it as one tag.
func warnProject(p *parsed, stderr io.Writer) {
	if strings.TrimSpace(p.values["project"]) != "" {
		fmt.Fprintln(stderr, "abyss: --project is deprecated, use --tag")
	}
}

// parsed is the result of a flag surface that accepts flags anywhere relative
// to positional arguments, unlike the stdlib flag package.
type parsed struct {
	values map[string]string
	lists  map[string][]string
	bools  map[string]bool
	pos    []string
}

func parseArgs(args, valueFlags, boolFlags []string) (*parsed, error) {
	values := make(map[string]bool, len(valueFlags))
	for _, f := range valueFlags {
		values[f] = true
	}
	switches := make(map[string]bool, len(boolFlags))
	for _, f := range boolFlags {
		switches[f] = true
	}
	p := &parsed{values: map[string]string{}, lists: map[string][]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			if strings.HasPrefix(arg, "-") && arg != "-" {
				return nil, fmt.Errorf("unknown flag %q", arg)
			}
			p.pos = append(p.pos, arg)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		switch {
		case switches[name]:
			p.bools[name] = true
		case values[name]:
			if !hasVal {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("--%s needs a value", name)
				}
				i++
				val = args[i]
			}
			p.values[name] = val
			p.lists[name] = append(p.lists[name], val)
		default:
			return nil, fmt.Errorf("unknown flag %q", arg)
		}
	}
	return p, nil
}

// isTerminal reports whether a reader is an interactive terminal. The test
// seam treats nil as a TTY and any non-file reader as a pipe.
func isTerminal(r io.Reader) bool {
	if r == nil {
		return true
	}
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// readBody reads a note body from a file, stdin with --file -, or stdin when
// it is not a TTY. No source yields (nil, nil) so "new" can create an empty
// note; callers that require a body check that themselves.
func readBody(file string, in io.Reader) ([]byte, error) {
	switch file {
	case "-":
		if in == nil {
			return nil, errors.New("stdin is not available")
		}
		return io.ReadAll(in)
	case "":
		if isTerminal(in) {
			return nil, nil
		}
		return io.ReadAll(in)
	default:
		return os.ReadFile(file)
	}
}

func actorFlag(p *parsed) (store.Actor, error) {
	switch p.values["author"] {
	case "", "agent":
		return store.Agent, nil
	case "human":
		return store.Human, nil
	default:
		return "", fmt.Errorf("invalid --author %q: want agent or human", p.values["author"])
	}
}

// requireHumanFlag keeps the CLI matrix explicit: acting as the human needs
// the same opt-in flag as writing into human/ as the agent.
func requireHumanFlag(a store.Actor, allow bool) error {
	if a == store.Human && !allow {
		return errors.New("refusing to act as human: pass --allow-human-write")
	}
	return nil
}
