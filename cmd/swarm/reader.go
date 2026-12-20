package main

import (
	"slices"
	"strings"
)

// readerForm is one form of the _reader entry. run gets the call with c.args holding the arguments
// after the form's name, and checks them itself.
type readerForm struct {
	run func(c *call) int
}

// readerForms is _reader's table, by form name. registerReader fills it, each form from an init in
// its own file (reader_<form>.go), so a form adds a file and edits no shared line.
var readerForms = map[string]readerForm{}

// registerReader adds f to readerForms as name. It panics when the table already holds name, as
// register does for an entry, so the binary refuses to start.
func registerReader(name string, f readerForm) {
	if _, held := readerForms[name]; held {
		panic("swarm: two _reader forms register the name " + name)
	}
	readerForms[name] = f
}

func init() {
	// bash runs `binary_run _reader <form> ...` where a reader moved to Go. Each form's file names
	// the bash function that runs it.
	register("_reader", entry{needsFrame: true, run: reader})
}

// reader is the _reader entry: `_reader <form> [args]` runs the form readerForms holds under that
// name, which reads and prints. It writes nothing but what merge's epic guard reads through
// epic-unticketed and stage-gate (the PR's file list, in the file the form is handed, and the base
// it fetches into the project, as merge_read did) and what the patch gate's forms keep (its answer
// in the gh cache, release-fixes' .swarm/origin-repo and .swarm/release-memo, and the release forms'
// .swarm/origin-tags, origin's tags kept for 300 s).
// port-unlisted fetches a PR's head and base into refs of its own, and drops them.
// release-check, release-moved and release-parent also fetch origin's base into the project, as fetch_branch did.
// With no form, or one the table lacks, it exits exitUsage with one line naming the forms.
func reader(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, "_reader takes a form ("+readerFormNames()+"), and was given none")
	}
	f, ok := readerForms[c.args[0]]
	if !ok {
		return c.die(exitUsage, "_reader has no form '"+c.args[0]+"' (forms: "+readerFormNames()+")")
	}
	c.args = c.args[1:]
	return f.run(c)
}

// readerFormNames is readerForms' names, sorted and comma-separated.
func readerFormNames() string {
	names := make([]string, 0, len(readerForms))
	for n := range readerForms {
		names = append(names, n)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}
