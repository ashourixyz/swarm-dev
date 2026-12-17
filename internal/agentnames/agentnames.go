// This file holds own_panes, list_field and name_clash (bin/lib/agents.sh, bin/lib/build.sh): which
// herdr panes this project opened, a field of one of its agents in herdr's agent list, and whether a
// start's cut name is already held by another agent of the project.

package agentnames

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/handover"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The keys Field reads in an agent of herdr's list, and the fields a caller asks for.
const (
	nameKey     = "name"
	FieldPane   = "pane_id"
	FieldStatus = "agent_status"
)

// unknownStatus is what Field gives for an agent whose FieldStatus is missing or falsy.
const unknownStatus = "unknown"

// recordFile is the pattern of the tab record files in the state folder: every name with no dot first,
// as bash's "${STATE_DIR}"/* gives them.
const recordFile = "*"

// recordWords is how many words a tab record line has when it names its pane's agent: "<pane> <name>".
const recordWords = 2

// OwnPanes is own_panes: the pane of each tab record line in each regular file (a symlink to one is
// read) in the folder state, in name order, repeats kept. A line counts when handover.PaneRecord
// matches it, so a codex brief, a watch-seen file or a .tmp file names no pane. A file it cannot read
// names none, and a missing state gives none, as own_panes always succeeded.
// own_panes' awk took a line with leading blanks that PaneRecord refuses; next_pane writes none.
// The order is the byte order of the names, where bash's glob sorts by the locale.
func OwnPanes(st iface.Store, state string) []string {
	paths, err := st.Glob(state, recordFile)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range paths {
		if !st.IsFile(p) {
			continue
		}
		data, err := st.ReadFile(p)
		if err != nil {
			continue
		}
		out = append(out, handover.RecordPanes(data)...)
	}
	return out
}

// Query is what list_field asks of herdr's agent list: Field of the agent called Name, in one of the
// project's own panes, or in any pane with Any.
type Query struct {
	Name, Field string
	Any         bool
}

// Field is list_field's read of herdr's agent list, list as `herdr agent list` prints it, with own the
// project's panes (OwnPanes):
//
//	next((a.get(field) or ('unknown' if field=='agent_status' else '') for a in d['result']['agents']
//	  if a.get('name')==name and (any or a.get('pane_id') in own)), '')
//
// The value is Python's str() of the field. It is "" when no agent matches, and when the field is
// missing or falsy, but for FieldStatus, which is then "unknown". The error is for a list the
// expression raised on (panes.Agents' cases, and an agent that is no object, before the match) and for
// a string value that is not UTF-8, which Python's print refused: bash printed nothing for either.
func Field(list []byte, own []string, q Query) (string, error) {
	entries, err := panes.Agents(list)
	if err != nil {
		return "", err
	}
	ours := map[string]bool{}
	for _, p := range own {
		ours[p] = true
	}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return "", errors.New("herdr's agent list holds an agent that is no object")
		}
		if !q.matches(a, ours) {
			continue
		}
		return fieldValue(a, q.Field)
	}
	return "", nil
}

// matches is list_field's test of agent a: its name is q.Name, and its pane is one of ours or q.Any is
// set. Only a string equals a string, so a name or pane id that is a number never matches.
func (q Query) matches(a pyjson.Object, ours map[string]bool) bool {
	if n, _ := a.Get(nameKey); n != q.Name {
		return false
	}
	if q.Any {
		return true
	}
	p, _ := a.Get(FieldPane)
	s, ok := p.(string)
	return ok && ours[s]
}

// fieldValue is a.get(field) or its default, as Field gives it.
func fieldValue(a pyjson.Object, field string) (string, error) {
	v, _ := a.Get(field)
	if !panes.Truthy(v) {
		if field == FieldStatus {
			return unknownStatus, nil
		}
		return "", nil
	}
	if s, ok := v.(string); ok && !utf8.ValidString(s) {
		return "", errors.New("herdr's agent list holds a " + field + " that is not UTF-8")
	}
	return panes.Str(v), nil
}

// RecordName is record_name (bin/swarm.sh): the name the tab records give pane, or "". The records are
// every regular file in state, in name order, read as one text, as `cat "${STATE_DIR}"/*` hands it to
// awk; the first line of two blank-separated words whose first is pane gives its second.
func RecordName(st iface.Store, state, pane string) string {
	paths, err := st.Glob(state, recordFile)
	if err != nil {
		return ""
	}
	var all strings.Builder
	for _, p := range paths {
		if !st.IsFile(p) {
			continue
		}
		if data, err := st.ReadFile(p); err == nil {
			all.Write(data)
		}
	}
	for line := range strings.SplitSeq(all.String(), "\n") {
		w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(w) == recordWords && w[0] == pane {
			return w[1]
		}
	}
	return ""
}

// Start is the start name_clash checks: Command names it in the refusal, Name is the agent's name
// before agent_name cuts it, PaneName the full name its tab record will hold ("" for Name), and Max
// AGENT_NAME_MAX, herdr's limit on an agent name.
type Start struct {
	Command, Name, PaneName string
	Max                     int
}

// NameClash is name_clash: the refusal line when another of this project's agents runs under s.Name's
// cut name, holder its full name as pane_name_of read it (Holder), and "" when the start may go on.
// It goes on when no agent of this project holds the name, when the holder's full name is s's own,
// and when neither s.Name nor the holder's name is past s.Max bytes, since then nothing was cut and
// free_agent_name decides.
func NameClash(s Start, holder string) string {
	full := s.PaneName
	if full == "" {
		full = s.Name
	}
	if holder == "" || holder == full {
		return ""
	}
	if len(s.Name) <= s.Max && len(holder) <= s.Max {
		return ""
	}
	limit := strconv.Itoa(s.Max)
	return s.Command + ": " + full + " would run as " + Cut(s.Name, s.Max) + ", its first " + limit +
		" characters (herdr's limit on an agent name), and " + holder + " already runs under that name; " +
		"nothing was started: herdr cannot tell the two apart, so " + full + " cannot start while " + holder +
		" runs. Close " + holder + " once it is done, or give one of them a name that differs within its first " +
		limit + " characters"
}

// Holder is pane_name_of: the full name the tab records in state give the pane of this project's agent
// called name, with list herdr's agent list as read, or "" when no such agent is listed or list cannot
// be read. A conductor's record holds the word conductor, so its full name is read from its tab's
// label (c.Full).
func Holder(st iface.Store, state string, list []byte, name string, c Conductors) string {
	pane, err := Field(list, OwnPanes(st, state), Query{Name: name, Field: FieldPane})
	if err != nil || pane == "" {
		return ""
	}
	full := RecordName(st, state, pane)
	if full != ConductorRecord {
		return full
	}
	if label := conductorLabel(st, state, pane); label != "" {
		return c.Full(st, label)
	}
	return full
}
