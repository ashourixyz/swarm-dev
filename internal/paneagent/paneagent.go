// Package paneagent says which agent a herdr pane is, by exact record: the one rule behind
// review_pane (bin/lib/merge.sh; the red scan and tell read it here) and the sender a note is headed with.
package paneagent

import (
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The roles of agents.tsv that Name answers for: a review agent's, and a conductor's as internal/conduct's
// Start records it.
const (
	Review  = "review"
	Conduct = "conduct"
)

// The full names each role's agents have, and a retired agent's name.
var (
	reviewName  = regexp.MustCompile(`^review-[a-z0-9-]+$`)
	conductName = regexp.MustCompile(`^conduct-[a-z0-9-]+$`)
	retiredName = regexp.MustCompile(`-done[0-9]*$`)
)

// tmpSuffix ends a tab record file still being written, which names no agent.
const tmpSuffix = ".tmp"

// Pane is the herdr pane ID and the project's records of it: State is the tab records' folder
// (STATE_DIR), AgentsLog is agents.tsv, Conductors reads whose a conductor's record is, and Cut is
// agent_name, the cut to the name herdr and agents.tsv hold.
type Pane struct {
	Store                iface.Store
	ID, State, AgentsLog string
	Conductors           agentnames.Conductors
	Cut                  func(name string) string
}

// Name is the full name of the agent running in the pane when it has role (Review or Conduct), else "":
// the pane's records name such an agent (Recorded), the newest agents.tsv line for its name has role,
// and herdr's agent in the pane holds the name. So a builder of a story slugged review-x or conduct-x,
// another project's pane and a record left stale give "". list gives herdr's agent list, nil when herdr
// gave none, and is read only once the records and the role agree.
func (p Pane) Name(role string, list func() []byte) string {
	full := p.Recorded(role)
	if full == "" {
		return ""
	}
	name := p.Cut(full)
	if Role(p.Store, p.AgentsLog, name) != role || !Holds(list(), p.ID, name) {
		return ""
	}
	return full
}

// Recorded is the one name every tab record of the pane gives, when it is a full name of role's agents
// and not a retired one (-done, -done<N>); else "". A conductor's record holds the word conductor, so
// its name is read from its tab's label.
func (p Pane) Recorded(role string) string {
	name := p.record()
	if name == "" || retiredName.MatchString(name) {
		return ""
	}
	form := reviewName
	if role == Conduct {
		form = conductName
		if name == agentnames.ConductorRecord {
			name = p.Conductors.InPane(p.Store, p.State, p.ID)
		}
	}
	if !form.MatchString(name) {
		return ""
	}
	return name
}

// record is the one name the tab records give the pane (lines of two words, the first the pane), "" for
// none or for two that differ.
func (p Pane) record() string {
	files, err := p.Store.Glob(p.State, "*")
	if err != nil || p.ID == "" {
		return ""
	}
	name := ""
	for _, f := range files {
		if strings.HasSuffix(f, tmpSuffix) || !p.Store.IsFile(f) {
			continue
		}
		data, err := p.Store.ReadFile(f)
		if err != nil {
			continue
		}
		for l := range strings.SplitSeq(string(data), "\n") {
			w := strings.Fields(l)
			if len(w) != 2 || w[0] != p.ID {
				continue
			}
			if name != "" && name != w[1] {
				return ""
			}
			name = w[1]
		}
	}
	return name
}

// Role is the role column of the newest line for the agent name in agents.tsv at log, "" with none.
func Role(st iface.Store, log, name string) string {
	data, err := st.ReadFile(log)
	if err != nil {
		return ""
	}
	role := ""
	for l := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(l, "\t"); len(f) >= 3 && f[2] == name {
			role = f[1]
		}
	}
	return role
}

// Holds reports whether herdr's agent list has an agent called name in pane. A list that cannot be read
// up to that agent has none.
func Holds(list []byte, pane, name string) bool {
	got, err := agentnames.Field(list, []string{pane}, agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return err == nil && got == pane && pane != ""
}
