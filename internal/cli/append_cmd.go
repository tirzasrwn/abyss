package cli

import (
	"bytes"
	"errors"
	"io"
	"time"

	"abyss/internal/store"
)

func cmdAppend(args []string, in io.Reader, stdout, stderr io.Writer) int {
	p, err := parseArgs(args, []string{"author", "file", "if-updated"}, []string{"allow-human-write", "force"})
	if err != nil {
		return usage(stderr, err.Error())
	}
	if len(p.pos) != 1 {
		return usage(stderr, "append needs exactly one ref")
	}
	var loaded time.Time
	if v := p.values["if-updated"]; v != "" {
		loaded, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return usage(stderr, "append: --if-updated must be an RFC3339 timestamp")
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
		return fail(stderr, errors.New("append needs a body: pass --file PATH or pipe stdin"))
	}
	e, err := openEnv()
	if err != nil {
		return fail(stderr, err)
	}
	ref := p.pos[0]
	ifUpdated := loaded
	if ifUpdated.IsZero() {
		cur, err := e.st.ReadActor(actor, ref)
		if err != nil {
			return fail(stderr, err)
		}
		ifUpdated = cur.Updated
	}
	body, err := readBody(p.values["file"], in)
	if err != nil {
		return fail(stderr, err)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return fail(stderr, errors.New("append: addition is empty"))
	}
	if _, err := e.st.Append(store.WriteOpts{
		Actor:      actor,
		AllowHuman: allow,
		IfUpdated:  ifUpdated,
		Force:      p.bools["force"],
	}, ref, body); err != nil {
		return fail(stderr, err)
	}
	return 0
}
