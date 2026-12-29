// This file holds close_panes, close_epic, cut_live, own_pane, close_pane and shut_agent, once bash's:
// which of an agent's panes and tabs a close takes, and what it says.

package closepanes

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The exit codes the binary's close entries and bash's wrappers share, one copy.
const (
	// ExitClosed: what was asked closed, or there was nothing to close.
	ExitClosed = 0
	// ExitNoRecord: no tab record holds the pane (close_pane's return 1, which build.sh reads).
	ExitNoRecord = 1
	// ExitKept: the pane could not be closed, so it and its record are kept (CLOSE_PANE_KEPT).
	ExitKept = 3
	// ExitRefused: a long name's cut may be another agent's, so nothing closed (CLOSE_REFUSED).
	ExitRefused = 4
	// ExitDieKept: the close failed with a line (bash's die), and the pane is still open.
	ExitDieKept = 5
)

// conductPrefix starts a conductor's name, conduct-<epic>.
const conductPrefix = "conduct-"

// conductorRole is what a conductor's line in a tab record names in place of its name.
const conductorRole = "conductor"

// backlogLabel is the backlog conductor's tab label.
const backlogLabel = "backlog"

// briefExt ends a brief's and a story's file name.
const briefExt = ".md"

// cut_record's three answers: one recorded name under the cut, none, or two or more.
const (
	cutFound = iota
	cutNone
	cutMany
)

// Listing is what close_lists read of herdr once per close: the ids of its panes (CLOSE_PANES, none
// when it gave no list) and its agents (CLOSE_AGENTS), with AgentsOK false when it gave no agent list.
type Listing struct {
	Panes    []string
	Agents   []ListedAgent
	AgentsOK bool
}

// ListedAgent is one agent of herdr's list: its pane, and its name, - for none.
type ListedAgent struct {
	Pane, Name string
}

// PaneTarget is close_pane's arguments: the pane, the name it closes for, its tab record (found when
// empty) and alone, which closes the pane by itself even when it is its record's last.
type PaneTarget struct {
	Pane, Name, Record string
	Alone              bool
}

// Outcome is what a close leaves for its caller to read, in place of bash's globals. Kept is
// CLOSE_PANE_KEPT, Refused is CLOSE_REFUSED's text, Die is a die's line, without swarm.sh's prefix,
// for a close that failed with the pane still open, and NoRecord is close_pane's return 1. Missing is
// why ClosePanes had nothing to close (panesMissing), "" when it had: the exit stays ExitClosed, and only
// `swarm.sh close` prints it.
type Outcome struct {
	Kept     bool
	Refused  string
	Die      string
	NoRecord bool
	Missing  string
}

// Exit is the outcome's exit code, the strongest first.
func (o Outcome) Exit() int {
	switch {
	case o.Die != "":
		return ExitDieKept
	case o.Refused != "":
		return ExitRefused
	case o.Kept:
		return ExitKept
	case o.NoRecord:
		return ExitNoRecord
	}
	return ExitClosed
}

// PanesDeps is what the closers read and run. State is the tab records' folder (.swarm/state), Briefs
// .swarm/briefs, Stories the board's stories folder and Zdotdir .swarm/zdotdir. Max is AGENT_NAME_MAX
// and Backlog the backlog conductor's agent name (conductor_name backlog, empty when it has none).
// Out and Err take what bash printed on stdout and stderr. Role is the role agents.tsv last records for
// an agent name, as start records it cut to Max, "" for none, so a builder whose story's slug starts with conduct- is no conductor
// (closeagent.IsConductor). The other funcs are the rules of the files beside
// this one and of internal/panes, which the wiring fills.
type PanesDeps struct {
	Store                  iface.Store
	State, Briefs, Stories string
	Zdotdir, Backlog       string
	Max                    int
	Out, Err               io.Writer
	List                   func() Listing
	Names                  func() []string
	CloseTabs              func(label, pane string, all bool)
	CloseTab               func(record string, ids []string, pane string, all bool)
	TabIDs                 func(record string) ([]string, error)
	HasRecords             func(label string) bool
	LabelRecord            func(record, label string) bool
	RecordHas              func(record, pane string) bool
	RecordDrop             func(record, pane string) error
	PaneClose              func(pane string) Reply
	PaneClosed             func(pane, name, recorded string)
	Archive                func(name string)
	Role                   func(name string) string
}

// cut is name's agent name, as herdr holds it.
func (d PanesDeps) cut(name string) string { return agentnames.Cut(name, d.Max) }

// Shut is shut_agent: ClosePanes, with all passed on, then, unless the pane is kept, name's session
// archived and its ZDOTDIR (.swarm/zdotdir/<agent name>) removed. A kept pane keeps both: the agent may
// still use them, and under a cut name they may be another live agent's.
func (d PanesDeps) Shut(name string, all bool) Outcome {
	o := d.ClosePanes(name, all)
	if o.Kept {
		return o
	}
	d.Archive(name)
	if err := d.Store.RemoveAll(filepath.Join(d.Zdotdir, d.cut(name))); err != nil {
		_, _ = fmt.Fprintf(d.Err, "swarm: %v\n", err)
	}
	return o
}

// ClosePanes is close_panes: close name's pane, or its tab when that was the tab's last pane. A tab
// record line under exactly name is closed by ClosePane. Else herdr is read (List), and a conductor's
// epic found (CloseEpic). A name at least Max long that no record holds, nor its epic's, whose cut
// herdr lists on a pane of this project (CutLive), may be another's: nothing closes, and the outcome
// is Refused and Kept. Otherwise the epic's tabs and name's are closed, all passed on, with the own
// pane (OwnPane) aside, which then closes alone. A conductor (closeagent.IsConductor) whose own pane could not be closed, or
// could not be found with no agent list from herdr, dies with the pane kept. With no own pane and no tab
// record of name's or its epic's, the outcome is Missing.
func (d PanesDeps) ClosePanes(name string, all bool) Outcome {
	for _, rec := range d.records() {
		if pane := d.paneOf(rec, name); pane != "" {
			return d.ClosePane(PaneTarget{Pane: pane, Name: name, Record: rec}, all)
		}
	}
	l := d.List()
	conductor := closeagent.IsConductor(d.cut(name), d.Role(d.cut(name)))
	epic := ""
	if conductor {
		epic = d.CloseEpic(name)
	}
	if len(name) >= d.Max && !d.HasRecords(name) && (epic == "" || !d.HasRecords(epic)) {
		if live := d.CutLive(name, l); live != "" {
			why := fmt.Sprintf("close: nothing in .swarm/state is recorded as %s, and herdr lists %s, its first %d characters, on pane %s, which may be another agent's that shares the cut, so nothing was closed, counted, cleared or kept: close by the full recorded name, or, if that pane is %s's, close it by hand (herdr pane close <pane>) and close %s again", name, d.cut(name), d.Max, live, name, name)
			_, _ = fmt.Fprintf(d.Err, "swarm: %s\n", why)
			return Outcome{Kept: true, Refused: why}
		}
	}
	own := d.OwnPane(name, epic, l)
	missing := ""
	// A conductor with no epic is a cut of a recorded name, which CloseEpic tells from a mistyped one.
	if own == "" && !d.HasRecords(name) && (!conductor || epic != "" && !d.HasRecords(epic)) {
		missing = panesMissing(name, l.AgentsOK)
	}
	if epic != "" {
		d.CloseTabs(epic, own, all)
	}
	d.CloseTabs(name, own, all)
	if own != "" && d.ClosePane(PaneTarget{Pane: own, Name: name, Alone: true}, all).Kept {
		return Outcome{Kept: true, Die: fmt.Sprintf("close: %s's pane %s could not be closed, so it is still open", name, own)}
	}
	if own == "" && !l.AgentsOK && conductor {
		return Outcome{Kept: true, Die: fmt.Sprintf("close: herdr gave no agent list and no tab record names %s's pane, so it could not be found and is still open", name)}
	}
	return Outcome{Missing: missing}
}

// panesMissing is Missing's line for name; listed is whether herdr gave an agent list. Without one, a
// pane whose record does not name its agent may still be open.
func panesMissing(name string, listed bool) string {
	if !listed {
		return fmt.Sprintf("close: no record was found for %s and herdr gave no agent list, so nothing was closed and its pane may still be open; swarm.sh status lists the names", name)
	}
	return fmt.Sprintf("close: no pane or record was found for %s, so nothing was closed; swarm.sh status lists the names", name)
}

// CloseEpic is close_epic: the label of conductor's epic's tabs, or none. It is the name without
// conduct- when its brief is there or it is not Max long, so no cut, and backlog for the backlog
// conductor's name. Else it is read from the one recorded name under the cut (Names): the name without
// conduct- when none is, that name's epic when it is a conductor's (conduct-<epic> with its brief and
// no story of that name), and none otherwise. Two or more names under the cut give none, said on Err.
func (d PanesDeps) CloseEpic(conductor string) string {
	bare := strings.TrimPrefix(conductor, conductPrefix)
	if d.Store.IsFile(filepath.Join(d.Briefs, conductor+briefExt)) || len(conductor) != d.Max {
		return bare
	}
	if conductor == d.Backlog {
		return backlogLabel
	}
	full, rc := d.cutRecord(conductor)
	switch {
	case rc == cutNone:
		return bare
	case rc == cutFound && strings.HasPrefix(full, conductPrefix) &&
		d.Store.IsFile(filepath.Join(d.Briefs, full+briefExt)) && !d.Store.IsFile(filepath.Join(d.Stories, full+briefExt)):
		return strings.TrimPrefix(full, conductPrefix)
	case rc == cutMany:
		_, _ = fmt.Fprintf(d.Err, "swarm: close: %s is the cut of more than one recorded name, so no epic's tabs were closed: close by the conductor's full name (conduct-<epic>)\n", conductor)
	}
	return ""
}

// cutRecord is cut_record: the one recorded name (Names) whose agent name is cut, with cutFound, or
// none with cutNone when no name is, and cutMany when two or more are.
func (d PanesDeps) cutRecord(cut string) (string, int) {
	names := slices.Clone(d.Names())
	slices.Sort(names)
	var hits []string
	for _, n := range slices.Compact(names) {
		if n != "" && d.cut(n) == cut {
			hits = append(hits, n)
		}
	}
	switch len(hits) {
	case 0:
		return "", cutNone
	case 1:
		return hits[0], cutFound
	}
	return "", cutMany
}

// CutLive is cut_live: the panes of this project's tab records on which herdr lists an agent under
// name's agent name, comma-separated.
func (d PanesDeps) CutLive(name string, l Listing) string {
	ours := agentnames.OwnPanes(d.Store, d.State)
	var live []string
	for _, a := range l.Agents {
		if a.Name == d.cut(name) && a.Pane != "" && slices.Contains(ours, a.Pane) {
			live = append(live, a.Pane)
		}
	}
	return strings.Join(live, ", ")
}

// OwnPane is own_pane: the pane this project's agent name holds. With epic, it is the first line
// naming conductor in epic's tab records, its numbered overflow's or name's own, on a pane herdr lists
// when herdr gave a pane list. Else, for a name shorter than Max, it is the pane herdr lists name's
// agent on, when a tab record of this project has that pane: herdr holds a longer name only cut.
func (d PanesDeps) OwnPane(name, epic string, l Listing) string {
	if epic != "" {
		for _, rec := range d.ownRecords(name, epic) {
			if p := d.conductorPane(rec, l); p != "" {
				return p
			}
		}
	}
	if len(name) >= d.Max {
		return ""
	}
	i := slices.IndexFunc(l.Agents, func(a ListedAgent) bool { return a.Name == d.cut(name) })
	if i < 0 || l.Agents[i].Pane == "" || !slices.Contains(agentnames.OwnPanes(d.Store, d.State), l.Agents[i].Pane) {
		return ""
	}
	return l.Agents[i].Pane
}

// ownRecords is the records own_pane reads for a conductor: epic's, then its numbered overflow's in
// name order, then name's own, each a file and epic's by LabelRecord or name's own.
func (d PanesDeps) ownRecords(name, epic string) []string {
	paths := []string{filepath.Join(d.State, epic)}
	for _, rec := range d.records() {
		if strings.HasPrefix(filepath.Base(rec), epic+"-") {
			paths = append(paths, rec)
		}
	}
	paths = append(paths, filepath.Join(d.State, name))
	return slices.DeleteFunc(paths, func(p string) bool {
		return !d.Store.IsFile(p) || !d.LabelRecord(p, epic) && filepath.Base(p) != name
	})
}

// conductorPane is the pane of rec's first line whose rest is conductor, as `read -r p n` splits it,
// on a pane herdr lists when it gave a list.
func (d PanesDeps) conductorPane(rec string, l Listing) string {
	for _, line := range d.lines(rec) {
		p, n := panesRead(line)
		if n != conductorRole {
			continue
		}
		if len(l.Panes) == 0 || slices.Contains(l.Panes, p) {
			return p
		}
	}
	return ""
}

// ClosePane is close_pane: close t's pane and drop it from its tab record, found when t names none,
// or, when it is the record's last line and t is not Alone, close the record's tab (CloseTab, all
// passed on) when herdr has one of its label. With no record holding the pane it is NoRecord. A tab
// list that fails keeps the pane with its line, and a pane herdr did not close (PaneGone's Open) is
// kept with its record and said on Err. A pane closed, or gone from herdr, has its line dropped and
// its pane-closed line written under the name its record held.
func (d PanesDeps) ClosePane(t PaneTarget, all bool) Outcome {
	rec := t.Record
	if rec == "" {
		recs := d.records()
		i := slices.IndexFunc(recs, func(r string) bool { return d.RecordHas(r, t.Pane) })
		if i < 0 {
			return Outcome{NoRecord: true}
		}
		rec = recs[i]
	}
	if !t.Alone && d.lineCount(rec) <= 1 {
		ids, err := d.TabIDs(rec)
		if err != nil {
			_, _ = fmt.Fprintf(d.Out, "kept pane %s (%s) in tab %s: herdr could not list its workspace's tabs, so neither was checked nor closed\n", t.Name, t.Pane, filepath.Base(rec))
			return Outcome{Kept: true}
		}
		if len(ids) > 0 {
			d.CloseTab(rec, ids, t.Pane, all)
		}
	}
	if !d.Store.IsFile(rec) {
		return Outcome{}
	}
	recorded := d.recordedName(rec, t.Pane)
	shut := PaneGone(t.Pane, d.PaneClose(t.Pane))
	if shut == Open {
		_, _ = fmt.Fprintf(d.Err, "swarm: could not close pane %s (%s): it is still open, and its tab record keeps it\n", t.Name, t.Pane)
		return Outcome{Kept: true}
	}
	if err := d.RecordDrop(rec, t.Pane); err != nil {
		_, _ = fmt.Fprintf(d.Err, "swarm: %v\n", err)
	}
	d.PaneClosed(t.Pane, t.Name, recorded)
	if shut == Gone {
		_, _ = fmt.Fprintf(d.Out, "closed pane %s: herdr had no pane %s any more, so only its record went\n", t.Name, t.Pane)
	} else {
		_, _ = fmt.Fprintf(d.Out, "closed pane %s\n", t.Name)
	}
	return Outcome{}
}

// panesBlank is what awk's default field splitting cuts a line at.
const panesBlank = " \t"

// records is each tab record: each file in State whose name does not start with a dot, in name order,
// as "${STATE_DIR}"/* with its -f check gives them. A State it cannot list gives none.
func (d PanesDeps) records() []string {
	entries, err := d.Store.ReadDir(d.State)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		p := filepath.Join(d.State, e.Name())
		if !strings.HasPrefix(e.Name(), ".") && d.Store.IsFile(p) {
			out = append(out, p)
		}
	}
	return out
}

// lines is rec's lines, none when it cannot be read.
func (d PanesDeps) lines(rec string) []string {
	data, err := d.Store.ReadFile(rec)
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// lineCount is `wc -l < rec`: its newlines.
func (d PanesDeps) lineCount(rec string) int {
	data, _ := d.Store.ReadFile(rec)
	return strings.Count(string(data), "\n")
}

// paneOf is the pane of rec's first line of two fields or more whose second is name, as close_panes'
// awk reads it, or none.
func (d PanesDeps) paneOf(rec, name string) string {
	for _, line := range d.lines(rec) {
		if f := panesFields(line); len(f) > 1 && f[1] == name {
			return f[0]
		}
	}
	return ""
}

// recordedName is the name on rec's first line of exactly two fields for pane, or none.
func (d PanesDeps) recordedName(rec, pane string) string {
	for _, line := range d.lines(rec) {
		if f := panesFields(line); len(f) == 2 && f[0] == pane {
			return f[1]
		}
	}
	return ""
}

// panesFields is line split as awk's default field splitting does.
func panesFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(panesBlank, r) })
}

// panesRead is `read -r p n` of line: its first field, and the rest with the blanks at either end
// trimmed.
func panesRead(line string) (first, rest string) {
	line = strings.Trim(line, panesBlank)
	i := strings.IndexAny(line, panesBlank)
	if i < 0 {
		return line, ""
	}
	return line[:i], strings.Trim(line[i:], panesBlank)
}
