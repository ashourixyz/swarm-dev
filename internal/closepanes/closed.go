package closepanes

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// The command and outcome of the pane-closed line, for the caller's events append.
const (
	ClosedCommand = "pane-closed"
	ClosedOutcome = "ok"
)

// closedNone is the target, and the recorded name, that stands for none.
const closedNone = "-"

// The columns of a RETIRED_LOG line: the pane, the name retire_agent gave it, and the one it held before.
const (
	closedPaneCol = 0
	closedNewCol  = 1
	closedOldCol  = 2
)

// ClosedPane is the pane pane_closed writes a line for: Pane and Name (its agent's name, "" for none),
// Recorded the name its tab record held ("" for none), and Slug the caller's slug, if it has one.
// Label is the tab record's label, which close_tab gives for a Recorded conductor line: its name is
// then that tab's conductor's (tab_conductor), in place of Name.
type ClosedPane struct {
	Pane, Name, Recorded, Slug, Label string
}

// ClosedLine is the pane-closed line's target and its key=value fields, for the caller to append
// through internal/events as ClosedCommand with ClosedOutcome.
type ClosedLine struct {
	Target string
	Fields []string
}

// ClosedDeps is what PaneClosed reads: Fields reads the slug and role, Conductors names a conductor's
// tab, and Retired is RETIRED_LOG.
type ClosedDeps struct {
	Fields     agentnames.FieldsDeps
	Conductors agentnames.Conductors
	Retired    string
}

// PaneClosed is pane_closed <pane> <name> [recorded] [slug], which bash runs as _pane-closed. The fields are
// pane=<pane> and agentnames' Fields, read from Recorded, which is whole: a retired one (<name>-done<N>)
// reads the name it held before, on RETIRED_LOG's exact pane and name, and is whole only when found
// there. With no record, or a recorded conductor, they are read from Name, as Fields reads it.
func (d ClosedDeps) PaneClosed(p ClosedPane) ClosedLine {
	if p.Recorded == agentnames.ConductorRecord && p.Label != "" {
		p.Name = agentnames.Cut(d.Conductors.Full(d.Fields.Store, p.Label), d.Fields.Max)
	}
	who, whole := p.Recorded, false
	if who == closedNone || who == agentnames.ConductorRecord {
		who = ""
	}
	if closedDone(who) {
		if old := d.closedOld(p.Pane, who); old != "" {
			who, whole = old, true
		}
	} else if who != "" {
		whole = true
	}
	if who == "" {
		who = p.Name
	}
	line := ClosedLine{Target: p.Name, Fields: []string{"pane=" + p.Pane}}
	if line.Target == "" {
		line.Target = closedNone
	}
	// As bash's read -a splits agent_fields' line: on blanks and newlines only.
	line.Fields = append(line.Fields, strings.FieldsFunc(d.Fields.Fields(who, p.Slug, whole), func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n'
	})...)
	return line
}

// closedDone reports whether name ends in -done<N>, retire_agent's suffix.
func closedDone(name string) bool {
	i := strings.LastIndex(name, "-done")
	return i >= 0 && strings.Trim(name[i+len("-done"):], "0123456789") == ""
}

// closedOld is the name RETIRED_LOG's last line for pane and name gives, or "" when none does or the
// log cannot be read.
func (d ClosedDeps) closedOld(pane, name string) string {
	data, err := d.Fields.Store.ReadFile(d.Retired)
	if err != nil {
		return ""
	}
	old := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) <= closedNewCol || cols[closedPaneCol] != pane || cols[closedNewCol] != name {
			continue
		}
		// As awk's $3, a line with no old name gives "", over any line before it.
		old = ""
		if len(cols) > closedOldCol {
			old = cols[closedOldCol]
		}
	}
	return old
}
