// This file holds builder_state (bin/lib/board.sh): whether this project's builder for a story is open
// in herdr.

package agentnames

import (
	"errors"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// BuilderState's answers.
const (
	BuilderOpen    = "open"
	BuilderNone    = "none"
	BuilderUnknown = "unknown"
)

// Builder is what BuilderState reads: InHerdr is HERDR_ENV == 1; List reads herdr's agent list once;
// State is the folder of the tab records (OwnPanes); Name is the builder's name, cut as agent_name
// cuts it.
type Builder struct {
	InHerdr bool
	List    func() ([]byte, error)
	State   string
	Name    string
}

// BuilderState is builder_state: BuilderOpen when an agent of herdr's list is called b.Name and sits in
// one of this project's panes (OwnPanes of b.State), BuilderNone when none is, and BuilderUnknown when
// the list cannot be read or bash's Python raised on it, with name b.Name and own those panes:
//
//	'open' if any(a.get('name') == name and a.get('pane_id') in own for a in d['result']['agents'])
//	  else 'none'
//
// any() stops at the first match, so an agent that is no object raises only when no agent before it
// matched. Outside herdr (b.InHerdr false) it is BuilderNone, and b.List is never called.
func BuilderState(st iface.Store, b Builder) string {
	if !b.InHerdr {
		return BuilderNone
	}
	list, err := b.List()
	if err != nil {
		return BuilderUnknown
	}
	open, err := builderListed(list, OwnPanes(st, b.State), b.Name)
	if err != nil {
		return BuilderUnknown
	}
	if open {
		return BuilderOpen
	}
	return BuilderNone
}

// builderListed is the any() of BuilderState over list, with own this project's panes.
func builderListed(list []byte, own []string, name string) (bool, error) {
	entries, err := panes.Agents(list)
	if err != nil {
		return false, err
	}
	ours := map[string]bool{}
	for _, p := range own {
		ours[p] = true
	}
	q := Query{Name: name, Field: FieldPane}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return false, errors.New("herdr's agent list holds an agent that is no object")
		}
		if q.matches(a, ours) {
			return true, nil
		}
	}
	return false, nil
}
