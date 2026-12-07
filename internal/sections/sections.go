// Package sections holds the report sections written in Go, by runner: flow's runner,
// bin/lib/flow_report.py, runs each one as it runs a flow_<name>.py, and retro's,
// bin/lib/retro_report.py, as it runs a retro_<name>.py, through the binary's _section entry
// (cmd/swarm/section.go). Each section registers from an init in its own file, so a new section is a
// new file and edits no shared line. Each one but a fixture has a marker, an empty file
// bin/sections/<runner>/<name>, which tells the runner the section is Go without starting anything.
package sections

import (
	"io"
	"maps"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Input is what one run of a section gets: the arguments its runner passes after the section's name,
// the runner's environment, read through Getenv, the streams it writes to, the code host it calls gh
// through, the store it reads files through and the repo it runs git through. A section reaches gh,
// files and git only through these, and the time only through internal/clock.
type Input struct {
	Args           []string
	Getenv         func(string) string
	Stdout, Stderr io.Writer
	Host           iface.CodeHost
	Store          iface.Store
	Repo           iface.Repo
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
