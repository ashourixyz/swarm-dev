package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// stackTextUsage starts the line a run with the wrong arguments dies with.
const stackTextUsage = "_stack-text takes rule alone, push <base>, or restack <child> <parent> <parent PR URL> <child PR URL> <base>"

// The forms, and how many arguments restack takes after its name.
const (
	stackTextRule        = "rule"
	stackTextPush        = "push"
	stackTextRestack     = "restack"
	stackTextRestackArgs = 5
)

func init() {
	// story_brief (bin/lib/build.sh) prints the rule and the push line from it. Reconcile's restack
	// (internal/restack) takes the nudge from internal/stacktext in process, and the review brief's pass
	// step (internal/brief's Handoff) and the conductor brief's clash and stacked rules the push line.
	register("_stack-text", entry{run: stackText})
}

// stackText is the _stack-text entry, which bash runs as `binary_run _stack-text <form> ...`.
//
//	rule                                            stacktext.ParentRule and a newline
//	push <base>                                     stacktext.BaseMergePush for <base> and a newline
//	restack <child> <parent> <parent PR> <child PR> <base>  stacktext.Restack's nudge
//
// It reads no file and writes none. Any other arguments die with exitUsage.
func stackText(c *call) int {
	switch {
	case len(c.args) == 1 && c.args[0] == stackTextRule:
		return stackTextPrint(c, stacktext.ParentRule()+"\n")
	case len(c.args) == 2 && c.args[0] == stackTextPush:
		return stackTextPrint(c, stacktext.BaseMergePush(c.args[1])+"\n")
	case len(c.args) == 1+stackTextRestackArgs && c.args[0] == stackTextRestack:
		a := c.args[1:]
		return stackTextPrint(c, stacktext.Restack(stacktext.Nudge{
			Child: a[0], Parent: a[1], ParentPR: a[2], ChildPR: a[3],
			Base: a[4], // outcome-scan: ok restack's fifth argument, the base; it reads no file's columns
		}))
	case len(c.args) == 0:
		return c.die(exitUsage, stackTextUsage+", and was given no arguments")
	}
	return c.die(exitUsage, stackTextUsage+", not '"+c.args[0]+"' with "+strconv.Itoa(len(c.args)-1)+" more argument(s)")
}

// stackTextPrint prints text and exits 0, or dies with exitUsage when stdout cannot take it, so bash
// never writes a cut nudge or brief line.
func stackTextPrint(c *call, text string) int {
	if _, err := io.WriteString(c.stdout, text); err != nil {
		return c.die(exitUsage, "_stack-text: cannot print: "+err.Error())
	}
	return 0
}
