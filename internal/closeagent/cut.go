// Package closeagent holds the rules swarm.sh close follows to choose what it closes.
package closeagent

import (
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// CutLen is how many characters herdr, wait and status keep of a long agent name: bash's
// AGENT_NAME_MAX. A name this long may be a cut.
const CutLen = report.AgentNameMax

// cutConductPrefix starts a conductor's name, conduct-<epic>, and the slug of a builder that may look
// like one.
const cutConductPrefix = "conduct-"

// cutConductorRole is what a conductor's line in a tab record names in place of its name.
const cutConductorRole = "conductor"

// cutPaneID is a tab record's pane id, as cut_names' awk matches the line's first field.
var cutPaneID = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)

// cutFieldSep is what awk's default field splitting cuts a line at: runs of spaces and tabs.
const cutFieldSep = " \t"

// Records is what close_cut reads of a project. Tabs is the text of each tab record: each file in
// .swarm/state that is a file and has no dot in its name. Files is the name of each .md file in
// .swarm/briefs and in the board's stories folder, without .md.
type Records struct {
	Tabs  []string
	Files []string
}

// Result is what a close acts on. Name is the name to close: as given, or the one recorded name its
// cut stands for, and then Mapped is true. Shared is the recorded names a cut stands for when there
// are two or more, sorted, and then Name is as given and the close is refused.
type Result struct {
	Name   string
	Mapped bool
	Shared []string
}

// Names is bin/swarm.sh's cut_names, sorted with each name once, as `sort -u` gives them in the C
// locale: the second field of each tab record line with two fields whose first is a pane id and whose
// second is not conductor, then each of Files that holds no dot and no *. The * is the glob bash
// leaves as it is when it matches no file. An empty name is none.
func Names(r Records) []string {
	var names []string
	for _, t := range r.Tabs {
		for _, line := range strings.Split(t, "\n") {
			f := cutFields(line)
			if len(f) == 2 && cutPaneID.MatchString(f[0]) && f[1] != cutConductorRole {
				names = append(names, f[1])
			}
		}
	}
	for _, n := range r.Files {
		if !strings.ContainsAny(n, ".*") {
			names = append(names, n)
		}
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == "" })
	slices.Sort(names)
	return slices.Compact(names)
}

// Cut is bin/lib/lifecycle.sh's close_cut over r: the name a close acts on, and the names a cut
// shares.
// A name that is not CutLen long is no cut, and neither is a name Names holds: either is the name as
// given. Otherwise it is a cut of each recorded name whose agent name (agentnames.Cut) it is. With one
// such name it stands for that name, Mapped. With two or more it stands for none, and Shared lists
// them. With none it is the name as given.
// A cut that starts with conduct- may be a conductor's, which close_epic maps to its epic, and whose
// tab record names its pane conductor, never its name. Such a cut is mapped or shared as above only
// when a tab record has a line of two fields whose second is one of the names under it: a builder
// whose slug starts with conduct-. Otherwise it is the name as given, left to close_epic.
// bash counts the name's characters and Go its bytes, but a name they count differently holds a
// byte past ASCII, which no agent name does, so it is the name as given either way.
func Cut(name string, r Records) Result {
	res := Result{Name: name}
	if len(name) != CutLen {
		return res
	}
	var hits []string
	for _, n := range Names(r) {
		if n == name {
			return res // a recorded name in its own right: a full name, as given
		}
		if agentnames.Cut(n, CutLen) == name {
			hits = append(hits, n)
		}
	}
	if strings.HasPrefix(name, cutConductPrefix) && !cutOnPaneLine(r.Tabs, hits) {
		return res
	}
	switch {
	case len(hits) == 1:
		res.Name, res.Mapped = hits[0], true
	case len(hits) > 1:
		res.Shared = hits
	}
	return res
}

// cutOnPaneLine reports whether a line of a tab record in tabs has two fields, the second one of
// names, as close_cut's awk reads each record for a builder's own pane line.
func cutOnPaneLine(tabs, names []string) bool {
	for _, t := range tabs {
		for _, line := range strings.Split(t, "\n") {
			if f := cutFields(line); len(f) == 2 && slices.Contains(names, f[1]) {
				return true
			}
		}
	}
	return false
}

// cutFields is line split as awk's default field splitting does: at runs of spaces and tabs, with
// none at either end.
func cutFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(cutFieldSep, r) })
}
