package leadlines

import (
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The lines Holds asks about, by what starts them and what they hold.
const (
	holdsNoAgent  = "no-agent: "
	holdsNoReview = "no-review: "
	holdsStarted  = " (started "
	holdsExit     = ", exit: "
	holdsIdle     = "idle: "
	holdsNoBuild  = " is ready with no build, "
	holdsReview   = "review-"
	holdsNameKey  = "name"
)

// holdsKind is which agent a line says is missing.
type holdsKind int

const (
	holdsAny      holdsKind = iota // no agent: the line stands
	holdsBuilder                   // no-agent: the builder or its review agent
	holdsReviewer                  // no-review: the review agent
	holdsIdler                     // idle: ... is ready with no build: the builder
)

// Holds is line_holds (bin/lib/lifecycle.sh) for one poll: it makes at most one second read of
// herdr's agent list, on the first line it is asked about that names a missing agent, and keeps what
// that read gave for the poll's other lines. Make a new one for each poll.
type Holds struct {
	AgentsOK bool                                      // the poll's first list read worked (LEAD_AGENTS_OK)
	Herdr    bool                                      // the run is inside herdr (HERDR_ENV=1)
	Agents   func(bound time.Duration) ([]byte, error) // herdr agent list, cut at bound
	Wait     time.Duration                             // the bound lead_agents reads herdr within
	Own      func() []string                           // this project's panes (own_panes)
	NameMax  int                                       // AGENT_NAME_MAX

	read bool            // the second read was made (LEAD_RECHECK_READ)
	ok   bool            // it worked (LEAD_RECHECK_OK)
	live map[string]bool // the names of the agents in own panes it listed (LEAD_RECHECK_LIVE)
}

// Keep is false when line says an agent is missing and the second read lists that agent in one of
// this project's panes, each name mapped by Name as its producer maps it: the builder or review-<slug>
// for `no-agent: <slug>`, review-<slug> for `no-review: <slug>`, the builder for `idle: <slug> is
// ready with no build, `. It is true for any other line, for a no-review: line whose note says
// `(started ` (this poll started that review agent), and when no second read is made (the poll's
// first read failed, or the run is outside herdr) or it fails, is cut short or gives a list that does
// not parse.
func (h *Holds) Keep(line string) bool {
	kind := holdsKindOf(line)
	if kind == holdsAny || !h.AgentsOK {
		return true
	}
	if !h.read {
		h.read = true
		h.live, h.ok = h.reread()
	}
	if !h.ok {
		return true
	}
	slug := Slug(line)
	name, rname := Name(slug, h.NameMax), Name(holdsReview+slug, h.NameMax)
	switch kind {
	case holdsBuilder:
		return !h.live[name] && !h.live[rname]
	case holdsReviewer:
		return !h.live[rname]
	}
	return !h.live[name]
}

// holdsKindOf is which agent line says is missing, as line_holds' case reads it.
func holdsKindOf(line string) holdsKind {
	if rest, ok := strings.CutPrefix(line, holdsNoReview); ok {
		if _, after, started := strings.Cut(rest, holdsStarted); started && strings.Contains(after, holdsExit) {
			return holdsAny
		}
		return holdsReviewer
	}
	if strings.HasPrefix(line, holdsNoAgent) {
		return holdsBuilder
	}
	if rest, ok := strings.CutPrefix(line, holdsIdle); ok && strings.Contains(rest, holdsNoBuild) {
		return holdsIdler
	}
	return holdsAny
}

// reread is the second read: the names of the agents herdr lists in this project's panes, as
// '\n'.join(a.get('name') or ” for a in d['result']['agents'] if a.get('pane_id') in own) gave them
// one to a line, and false when it is not made or fails.
func (h *Holds) reread() (map[string]bool, bool) {
	if !h.Herdr {
		return nil, false
	}
	list, err := h.Agents(h.Wait)
	if err != nil {
		return nil, false
	}
	agents, err := panes.Agents(list)
	if err != nil {
		return nil, false
	}
	own := h.Own()
	var names []string
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			return nil, false // an entry with no .get
		}
		if !holdsOwn(a, own) {
			continue
		}
		v, _ := a.Get(holdsNameKey)
		if !panes.Truthy(v) {
			names = append(names, "")
			continue
		}
		s, ok := v.(string)
		if !ok {
			return nil, false // join takes only strings
		}
		names = append(names, s)
	}
	live := map[string]bool{}
	for n := range strings.SplitSeq(strings.Join(names, "\n"), "\n") {
		live[n] = true
	}
	return live, true
}

// holdsOwn is a.get('pane_id') in own: a string pane that own names.
func holdsOwn(a pyjson.Object, own []string) bool {
	p, _ := a.Get(wantedPaneKey)
	s, ok := p.(string)
	return ok && slices.Contains(own, s)
}
