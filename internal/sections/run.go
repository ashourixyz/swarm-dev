package sections

import (
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// noSectionExit is the code a marker with no section fails with: the _section entry's usage exit,
// which a runner that ran the binary for that marker got back.
const noSectionExit = 2

// panicExit is the code a section that panics fails with: the code the Go runtime exits with on a
// panic nothing recovers, which a runner that ran the section through the _section entry got back.
const panicExit = 2

// NoSection is the line the _section entry fails with, after "swarm: ", for a name runner has no
// section for.
func NoSection(runner, name string) string {
	return "_section: the runner '" + runner + "' has no section '" + name + "'"
}

// Markers returns the names of runner's markers, the files and folders under
// <home>/bin/sections/<runner>/ whose names start with no dot, in name order. A missing folder has no
// markers.
func Markers(store iface.Store, home, runner string) ([]string, error) {
	paths, err := store.Glob(filepath.Join(home, "bin", "sections", runner), "*")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	slices.Sort(names)
	return names, nil
}

// Run runs runner's sections names, in the order given, as bin/lib/retro_report.py ran its Go
// sections. Each one prints under a `## <name>` line, with a blank line before every heading but the
// first, and runs with in, its Name set to the section's name, so every section gets the same context.
// A section that fails prints `error: <name>: exit <code>` after its own output, and the rest still
// run:
//   - a section that returns a code other than 0 fails with that code;
//   - a section that returns ExitReported printed its own error line through Fail, so it fails and Run
//     prints no line for it;
//   - a name with no section prints NoSection's line on stderr, as the _section entry does, and fails
//     with noSectionExit;
//   - a section that panics is recovered: it prints `panic: <value>`, a blank line and the goroutine's
//     stack on stderr, as the Go runtime prints a panic nothing recovers, and fails with panicExit.
//
// Run returns 1 when any section failed, else 0.
func Run(runner string, names []string, in Input) int {
	return runNames(runner, names, in, nil)
}

// runNames is Run, but when missing is not nil, a name with no section prints
// `error: <name>: <missing(name)>` in place of NoSection's line and its exit line.
func runNames(runner string, names []string, in Input, missing func(name string) string) int {
	failed := false
	for i, name := range names {
		head := "## " + name + "\n"
		if i > 0 {
			head = "\n" + head
		}
		_, _ = io.WriteString(in.Stdout, head)
		in.Name = name
		if _, ok := Lookup(runner, name); !ok && missing != nil {
			_, _ = fmt.Fprintf(in.Stdout, "error: %s: %s\n", name, missing(name))
			failed = true
			continue
		}
		switch code := runSection(runner, name, in); code {
		case 0:
		case ExitReported:
			failed = true
		default:
			_, _ = fmt.Fprintf(in.Stdout, "error: %s: exit %d\n", name, code)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

// runSection runs runner's section name with in and returns its code, as Run describes.
func runSection(runner, name string, in Input) (code int) {
	s, ok := Lookup(runner, name)
	if !ok {
		_, _ = fmt.Fprintln(in.Stderr, "swarm: "+NoSection(runner, name))
		return noSectionExit
	}
	defer func() {
		if p := recover(); p != nil {
			_, _ = fmt.Fprintf(in.Stderr, "panic: %v\n\n%s", p, debug.Stack())
			code = panicExit
		}
	}()
	return s.Run(in)
}
