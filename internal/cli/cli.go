package cli

import (
	"fmt"
	"io"
)

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: abyss <init|new|read|edit|rm|ls|projects|search|context|sync|serve|skill|askpass>")
		return 2
	}
	fmt.Fprintf(stderr, "abyss: %s: not implemented\n", args[0])
	return 1
}
