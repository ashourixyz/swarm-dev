// This file holds tab_conductor, as a close and name_clash need it: the full name of the
// conductor whose tab record line holds the word conductor in place of its name.

package agentnames

import (
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ConductorRecord is the name internal/conduct's Start records for its pane in a tab record, in place of its own.
const ConductorRecord = "conductor"

// conductorPrefix starts an epic's conductor's full name: conduct-<epic>.
const conductorPrefix = "conduct-"

// Conductors tells whose a conductor line is: Board is the board folder, whose epics/<label>.md says a
// numbered tab label (<label>-<n>) is an epic's own, and Backlog is the backlog conductor's name
// (conductor_name backlog), which labels its tab.
type Conductors struct {
	Board, Backlog string
}

// Full is the full name of the conductor whose tab is label, as internal/conduct's Start named it before
// agent_name cut it: Backlog for the backlog's tab or its numbered overflow, else conduct-<epic>, where
// epic is label or, for a numbered overflow no epic file is named for, label without its number.
func (c Conductors) Full(st iface.Store, label string) string {
	base, numbered := conductorOverflow(label)
	if c.Backlog != "" && (label == c.Backlog || numbered && base == c.Backlog) {
		return c.Backlog
	}
	if numbered && !st.IsFile(c.Board+"/epics/"+label+".md") {
		label = base
	}
	return conductorPrefix + label
}

// InPane is the full name of the conductor whose tab record, under state, is the line "<pane> conductor",
// by that tab's label (Full), or "" when pane has no such record.
func (c Conductors) InPane(st iface.Store, state, pane string) string {
	label := conductorLabel(st, state, pane)
	if label == "" {
		return ""
	}
	return c.Full(st, label)
}

// conductorOverflow is label without a trailing -<digits>, and whether it had one: bash's -[0-9]+$ and
// ${l%-*}.
func conductorOverflow(label string) (string, bool) {
	i := strings.LastIndexByte(label, '-')
	if i < 0 || i == len(label)-1 {
		return label, false
	}
	if strings.Trim(label[i+1:], "0123456789") != "" {
		return label, false
	}
	return label[:i], true
}

// conductorLabel is the label (the file's name) of the first tab record under state, in name order,
// with the line "<pane> conductor", or "" when none has it.
func conductorLabel(st iface.Store, state, pane string) string {
	paths, err := st.Glob(state, recordFile)
	if err != nil {
		return ""
	}
	for _, p := range paths {
		if !st.IsFile(p) {
			continue
		}
		data, err := st.ReadFile(p)
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
			if len(w) == recordWords && w[0] == pane && w[1] == ConductorRecord {
				return filepath.Base(p)
			}
		}
	}
	return ""
}
