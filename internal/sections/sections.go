// Package sections holds the report sections written in Go, by runner: flow's runner, the binary's
// _flow-sections entry, runs each one through Run, by RunFlow, and retro's, the binary's
// _retro-sections entry, runs each one through Run too. The binary's _section entry
// (cmd/swarm/section.go) runs one section alone. Each section registers from an init in its own file, so a new section is a
// new file and edits no shared line. Each one but a fixture has a marker, an empty file
// bin/sections/<runner>/<name>, which tells the runner the section is Go without starting anything.
package sections

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ExitReported is the exit code of a section that printed its own error line through Fail: for it,
// Run fails the run and adds no "exit <code>" line of its own, as flow's Python runner,
// bin/lib/flow_report.py, did for its EXIT_REPORTED. Nothing else in the binary
// exits with it, but the flow fixture given the epic exit-100.
const ExitReported = 100

// Input is what one run of a section gets: its name, the arguments its runner passes after the name,
// the runner's environment, read through Getenv, the streams it writes to, the code host it calls gh
// through, the store it reads files through and the repo it runs git through. A section reaches gh,
// files and git only through these, and the time only through internal/clock. A section calls gh
// through Host with a bound on each call, as report.GH's Call does.
type Input struct {
	Name           string
	Args           []string
	Getenv         func(string) string
	Stdout, Stderr io.Writer
	Host           iface.CodeHost
	Store          iface.Store
	Repo           iface.Repo
}

// Fail ends a section that failed: it writes "error: <Name>: <msg>" and a newline to Stdout, the line
// flow prints under the heading of a .py section that raises, and returns ExitReported for the section
// to exit with. retro's sections never call it, so retro's output has no such line.
func (in Input) Fail(msg string) int {
	_, _ = fmt.Fprintf(in.Stdout, "error: %s: %s\n", in.Name, msg)
	return ExitReported
}

// Section is one section of a runner.
type Section struct {
	Fixture bool            // for the tests only, so no marker under bin/sections/ names it
	Run     func(Input) int // the section's exit code, as a .py section's sys.exit code
}

// table holds every section, by runner, then by name. Register fills it.
var table = map[string]map[string]Section{}

// Register adds s to runner's sections as name. It panics when runner already holds name: two files
// that claim one name would leave the section to whichever init ran last, so the binary refuses to
// start.
func Register(runner, name string, s Section) {
	if table[runner] == nil {
		table[runner] = map[string]Section{}
	}
	if _, held := table[runner][name]; held {
		panic("sections: two sections register the name " + name + " for the runner " + runner)
	}
	table[runner][name] = s
}

// Lookup returns runner's section name, and whether it has one.
func Lookup(runner, name string) (Section, bool) {
	s, ok := table[runner][name]
	return s, ok
}

// Runners returns the runners that hold a section, in name order.
func Runners() []string {
	return slices.Sorted(maps.Keys(table))
}

// Of returns a copy of runner's sections, by name.
func Of(runner string) map[string]Section {
	return maps.Clone(table[runner])
}
