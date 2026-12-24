// Package agentslog reads agents.tsv as a list of records: the newest line of each agent name. It is
// the one copy of the awk in bash's upgrade_list and upgrade_story (bin/lib/lifecycle.sh), which
// internal/upgradeclosed and the port-upgrade epic's other readers share. A missing or unreadable
// file is no records: callers pass the text they read, or "".
package agentslog

import "strings"

// The shape of agents.tsv's lines that the awk reads, counted from 0.
const (
	fields    = 7
	roleField = 1
	nameField = 2
	kindField = 3
)

// Record is one agent's newest 7-field line: its name and the role and kind that line holds.
type Record struct {
	Name, Role, Kind string
}

// Newest is awk -F'\t' 'NF == 7 { r[$3] = $2; k[$3] = $4; if (!($3 in o)) o[$3] = n++ }' over text:
// only lines of exactly 7 tab fields count; each name's role and kind come from its last such line,
// and the names stay in the order each was first seen. A last line with no newline is read; an empty
// line is not (NF is 0).
func Newest(text string) []Record {
	var out []Record
	at := map[string]int{}
	for _, l := range strings.Split(text, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != fields {
			continue
		}
		r := Record{Name: f[nameField], Role: f[roleField], Kind: f[kindField]}
		if i, ok := at[r.Name]; ok {
			out[i] = r
			continue
		}
		at[r.Name] = len(out)
		out = append(out, r)
	}
	return out
}

// Has reports whether text has any 7-field line for name.
func Has(text, name string) bool {
	for _, r := range Newest(text) {
		if r.Name == name {
			return true
		}
	}
	return false
}
