package panes

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The tab-record writers and checks close runs, rule for rule from bin/lib/lifecycle.sh's
// record_has, record_drop, record_kept, label_record, has_records and tab_ids. A record is the
// PANE_RECORD file next_pane writes: one "<pane> <name>" line for each pane in the tab, named for
// the tab's label, under .swarm/state. Nothing runs them yet.

// writeOverflow is what follows a label in its numbered overflow's record name: <label>-<n>.
const writeOverflow = "-"

// writeTabKeys are the keys tab_ids reads in herdr's tab list.
const (
	writeTabs    = "tabs"
	writeTabID   = "tab_id"
	writeResult  = "result"
	writeTabsSep = ":"
)

// RecordHas is record_has: whether the record has a line for pane, a line of one or two words whose
// first is pane, as awk's NF <= 2 && $1 == p reads it. A record it cannot read has none.
func RecordHas(st iface.Store, record, pane string) bool {
	data, err := st.ReadFile(record)
	if err != nil {
		return false
	}
	for _, line := range writeLines(data) {
		if writeLineIs(line, pane) {
			return true
		}
	}
	return false
}

// RecordDrop is record_drop: it drops pane's lines (as RecordHas reads them) from the record,
// through record.tmp renamed over it, and removes the record once nothing is left. The error is a
// read, write, rename or remove that failed; a failed write or rename removes record.tmp again.
func RecordDrop(st iface.Store, record, pane string) error {
	data, err := st.ReadFile(record)
	if err != nil {
		return fmt.Errorf("panes: read %s: %w", record, err)
	}
	var kept strings.Builder
	for _, line := range writeLines(data) {
		if !writeLineIs(line, pane) {
			kept.WriteString(line + "\n")
		}
	}
	if kept.Len() == 0 {
		return st.Remove(record)
	}
	tmp := record + tmpSuffix
	if err := st.WriteFile(tmp, []byte(kept.String())); err != nil {
		return errors.Join(fmt.Errorf("panes: write %s: %w", tmp, err), st.Remove(tmp))
	}
	if err := st.Rename(tmp, record); err != nil {
		return errors.Join(fmt.Errorf("panes: rename %s: %w", tmp, err), st.Remove(tmp))
	}
	return nil
}

// Kept is the pane RecordKept puts in a record: the record's path, the pane, the name its line
// gives it and the agent herdr names in it, "" for none.
type Kept struct {
	Record, Pane, Name, Agent string
}

// RecordKept is record_kept: it puts the pane close kept open in its record, so the kept tab stays
// recorded, and reports whether the record has it then. A record that has it already is left as it
// is. Otherwise the pane's line is dropped from every other record in state (a regular file, no
// .tmp), and "<pane> <name>" is appended. A pane in no other record is recorded only when its agent
// is this project's: a line of agentsLog (agents.tsv) whose third tab field is the agent. Else it
// is left unrecorded: a user's own session, another project's agent or one with no name. The error
// is a record or the agents log that could not be listed or written, which records nothing more.
func RecordKept(st iface.Store, state, agentsLog string, k Kept) (bool, error) {
	if RecordHas(st, k.Record, k.Pane) {
		return true, nil
	}
	paths, err := st.Glob(state, "*")
	if err != nil {
		return false, fmt.Errorf("panes: list %s: %w", state, err)
	}
	ours := false
	for _, s := range paths {
		if filepath.Clean(s) == filepath.Clean(k.Record) || strings.HasSuffix(s, tmpSuffix) || !st.IsFile(s) || !RecordHas(st, s, k.Pane) {
			continue
		}
		ours = true
		if err := RecordDrop(st, s, k.Pane); err != nil {
			return false, err
		}
	}
	if !ours && !writeStarted(st, agentsLog, k.Agent) {
		return false, nil
	}
	if err := st.AppendLine(k.Record, k.Pane+" "+k.Name); err != nil {
		return false, fmt.Errorf("panes: append to %s: %w", k.Record, err)
	}
	return true, nil
}

// writeStarted is record_kept's check that agent is this project's: a line of agentsLog, a regular
// file, whose third tab-separated field is agent. An empty agent, or a log it cannot read, is no one's.
func writeStarted(st iface.Store, agentsLog, agent string) bool {
	if agent == "" || !st.IsFile(agentsLog) {
		return false
	}
	data, err := st.ReadFile(agentsLog)
	if err != nil {
		return false
	}
	for _, line := range writeLines(data) {
		if f := strings.Split(line, "\t"); len(f) > 2 && f[2] == agent {
			return true
		}
	}
	return false
}

// LabelRecord is label_record: whether the record at path, in the folder state, is label's own
// record or its numbered overflow's (<label>-2 ...), never a longer label's: epic ce-foo's, or story
// backlog-x's, is not ce's or the backlog's.
func LabelRecord(state, record, label string) bool {
	rest, ok := strings.CutPrefix(record, state+"/"+label)
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	n, ok := strings.CutPrefix(rest, writeOverflow)
	return ok && n != "" && strings.Trim(n, "0123456789") == ""
}

// HasRecords is has_records: whether state holds a record, a regular file, that is label's own or
// its numbered overflow's, as LabelRecord tells them.
func HasRecords(st iface.Store, state, label string) bool {
	own := state + "/" + label
	if st.IsFile(own) {
		return true
	}
	entries, err := st.ReadDir(state)
	if err != nil {
		return false
	}
	for _, e := range entries {
		// ponytail: a label is a slug or an agent name, never a path, so its overflow is only looked for in state itself.
		s := state + "/" + e.Name()
		if strings.HasPrefix(e.Name(), label+writeOverflow) && st.IsFile(s) && LabelRecord(state, s, label) {
			return true
		}
	}
	return false
}

// TabIDs is tab_ids: the ids of the herdr tabs labelled as the record is named (two tabs can carry
// one label: a run that reopened it), in herdr's order. The workspace is the record's first line up
// to its first colon: the first pane's, "<workspace>:<pane>", as a conductor's tab may be in its
// HLD's workspace. A first line that gives none takes workspace, HERDR_WORKSPACE_ID, as given. The
// error is a record that cannot be read, a herdr that cannot list the tabs, or a list tab_ids'
// Python would raise on, never a list of no ids.
func TabIDs(st iface.Store, tabs iface.Tabs, record, workspace string) ([]string, error) {
	data, err := st.ReadFile(record)
	if err != nil {
		return nil, fmt.Errorf("panes: read %s: %w", record, err)
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if ws, _, _ := strings.Cut(first, writeTabsSep); ws != "" {
		workspace = ws
	}
	out, err := tabs.TabList(workspace)
	if err != nil {
		return nil, fmt.Errorf("panes: herdr could not list workspace %s's tabs: %w", workspace, err)
	}
	return writeTabIDs(out, record[strings.LastIndex(record, "/")+1:])
}

// errWriteTabs is a tab list tab_ids' Python would raise on.
var errWriteTabs = errors.New("panes: herdr's tab list is not the list tab_ids reads")

// writeTabIDs is tab_ids' Python over herdr's tab list out: each tab's tab_id whose label is label.
// Like it, it fails on a list that is no JSON, lacks result.tabs, holds a tab that is no object, or
// has a tab of that label with no tab_id or one that is no string.
func writeTabIDs(out []byte, label string) ([]string, error) {
	v, err := pyjson.Decode(out)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errWriteTabs, err)
	}
	for _, k := range []string{writeResult, writeTabs} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return nil, errWriteTabs
		}
		if v, ok = o.Get(k); !ok {
			return nil, errWriteTabs
		}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, writeEmpty(v)
	}
	ids := []string{}
	for _, t := range list {
		o, ok := t.(pyjson.Object)
		if !ok {
			return nil, errWriteTabs
		}
		if l, _ := o.Get(labelKey); l != label {
			continue
		}
		id, _ := o.Get(writeTabID)
		s, ok := id.(string)
		if !ok {
			return nil, errWriteTabs
		}
		ids = append(ids, s)
	}
	return ids, nil
}

// writeEmpty is tab_ids' Python over a result.tabs that is no list: an empty object or string has
// nothing to iterate, so no ids and no error; anything else raises.
func writeEmpty(v any) error {
	switch x := v.(type) {
	case pyjson.Object:
		if len(x) == 0 {
			return nil
		}
	case string:
		if x == "" {
			return nil
		}
	}
	return errWriteTabs
}

// writeLines is a file's lines as awk reads them: cut at each \n, with no last empty line for a
// file that ends in one.
func writeLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// writeLineIs is awk's NF <= 2 && $1 == p over one line: its words, cut at runs of spaces and tabs
// as awk's default field split cuts them, are at most two, and the first is pane.
func writeLineIs(line, pane string) bool {
	f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	first := ""
	if len(f) > 0 {
		first = f[0]
	}
	return len(f) <= 2 && first == pane
}
