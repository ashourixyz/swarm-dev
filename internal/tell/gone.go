// This file holds tell_gone (bin/lib/agents.sh): the final refusal of a tell to an agent with no pane,
// or whose session has ended, naming where the lead finds its exit. It also holds ToLead, which gives the
// lead the text of a note refused because its conductor will never read it.

package tell

import (
	"path/filepath"
	"strings"
)

// The roles gone reads in agents.tsv, and its columns (date, role, name, ...).
const (
	goneConduct = "conduct"
	goneReview  = "review"
	goneRoleCol = 1
	goneNameCol = 2
)

// The where texts, by role.
const (
	goneWhereConduct = "swarm.sh next starts a new conductor, or its no conductor started: line says why not"
	goneWhereReview  = "swarm.sh wait --lead's no-review: line names its exit"
	goneWhereBuilder = "swarm.sh wait --lead's no-agent: line names its exit"
	goneWhereOther   = "it is no story's builder, review agent or conductor, so no swarm.sh line names its exit: " +
		"start it again with the command that started it, or tell the user"
)

// Gone is tell_gone: `could not reach <name>: <why>`, final, naming where the lead finds the agent's
// exit by its role: its last agents.tsv line's, else its name's (conduct-, review-). A builder is a
// name the board holds a story for. With pane, still open, it says to read and close it first, and
// logs state=gone; without, state=none.
func Gone(d Deps, name, why, pane string) Result {
	where := goneWhere(d, name)
	state := "state=none"
	if pane != "" {
		where = "its pane " + pane + " is still open: read it (herdr agent read " + name + ") and close it; after that, " + where
		state = "state=gone"
	}
	return Result{Die: "could not reach " + name + ": " + why + "; this refusal is final, so do not tell it again: " + where,
		Fields: []string{state}}
}

// ToLead is res, the refusal of the note in file to the conductor name, once HandNote has handed the note
// to the lead: the refusal then names the file the lead has it in. When it could not, the refusal says why
// and that the sender still has the text.
func ToLead(d Deps, res Result, name, file, why string) Result {
	path, err := d.HandNote(name, file, why)
	if err != nil {
		res.Die += "; the note could not be handed to the lead (" + err.Error() + "), so only you have its text, in " + file
		return res
	}
	res.Die += "; the lead has the note's text, in " + path + ", so do not send it again"
	return res
}

// goneWhere is where the lead finds name's exit, by its role.
func goneWhere(d Deps, name string) string {
	switch goneRole(d, name) {
	case goneConduct:
		return goneWhereConduct
	case goneReview:
		return goneWhereReview
	}
	if d.Store.IsFile(filepath.Join(d.Board, "stories", name+".md")) {
		return goneWhereBuilder
	}
	return goneWhereOther
}

// goneRole is the role on name's last agents.tsv line, else conduct or review by its name, else "".
func goneRole(d Deps, name string) string {
	role := ""
	if data, err := d.Store.ReadFile(d.AgentsLog); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if f := strings.Split(l, "\t"); len(f) > goneNameCol && f[goneNameCol] == name {
				role = f[goneRoleCol]
			}
		}
	}
	if role != "" {
		return role
	}
	switch {
	case strings.HasPrefix(name, "conduct-"):
		return goneConduct
	case strings.HasPrefix(name, "review-"):
		return goneReview
	}
	return ""
}
