// Package leadlabel labels the herdr workspace the lead runs in, and its tab, and records it, as bash's
// lead_label did. The binary's main runs it before the lead's first command in a workspace
// (cmd/swarm/lead_rename.go, which holds the guards).
package leadlabel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/workspaces"
)

const (
	// Record is the file under LeadDir that holds "<workspace id>\t<its label, refused or kept>[\t<note>]"
	// a line.
	Record = "workspace"
	// labelLead starts a lead's workspace label, `swarm-lead<sep><project label>`.
	labelLead = "swarm-lead"
	// labelBacklog is the bare label an older swarm.sh gave the backlog conductor's workspace.
	labelBacklog = "backlog"

	labelKept       = "kept"        // the record of a workspace that keeps another's label
	labelRefused    = "refused"     // the record of a workspace rename herdr refused
	labelTabRefused = "tab refused" // the record's note for a tab rename herdr refused
)

// Deps is what Label needs: the store the record lives in, herdr, and where its warnings go.
type Deps struct {
	Store      iface.Store
	Workspaces iface.Workspaces
	Panes      iface.Panes
	Stderr     io.Writer
}

// Lead is the lead's place: Workspace and Tab are HERDR_WORKSPACE_ID and HERDR_TAB_ID (Tab may be
// empty); Project, Board and LeadDir are bash's PROJECT_DIR, BOARD and LEAD_DIR; Sep its WORKSPACE_SEP.
// Bound cuts each herdr list and the workspace rename; Deps.Panes carries the tab rename's own bound.
type Lead struct {
	Workspace, Tab               string
	Project, Board, LeadDir, Sep string
	Bound                        time.Duration
}

// Label labels the lead's workspace and tab `swarm-lead<sep><project label>` and records the workspace.
// With no workspace or pane list, or a list without the workspace (herdr busy or restarting), it records
// nothing, so the next command tries again. A label swarm.sh gave another workspace (labelTheirs) is
// kept, said once and recorded as kept. A rename herdr refuses is said once, naming the record to delete
// to try again, and recorded all the same. A call cut short (labelCut) is no answer from herdr: nothing is
// recorded or said, so the next command sends both renames again.
func Label(d Deps, l Lead) {
	list, err := workspaces.List(d.Workspaces, l.Project, l.Bound)
	if err != nil {
		return
	}
	cur, ok := labelFind(list, l.Workspace)
	if !ok {
		return
	}
	if theirs := labelTheirs(d.Store, l, cur); theirs != "" {
		_, _ = fmt.Fprintf(d.Stderr, "swarm: the lead runs in %s, a workspace swarm.sh labelled for %s, so it keeps that label\n", cur.Label, theirs)
		labelRecord(d.Store, l, list, labelKept)
		return
	}
	if rec, ok := labelRename(d, l, labelOwn(d.Store, l, list)); ok {
		labelRecord(d.Store, l, list, rec)
	}
}

// Recorded says whether the record under leadDir holds the workspace, as labelled, refused or kept: Label
// has nothing left to do there.
func Recorded(st iface.Store, leadDir, workspace string) bool {
	return slices.ContainsFunc(labelLines(st, Lead{LeadDir: leadDir}), func(line string) bool {
		id, _, _ := strings.Cut(line, "\t")
		return id == workspace
	})
}

// labelFind is the workspace with that id, and whether list has it.
func labelFind(list []workspaces.Workspace, id string) (workspaces.Workspace, bool) {
	for _, w := range list {
		if w.ID == id {
			return w, true
		}
	}
	return workspaces.Workspace{}, false
}

// labelTheirs says whose label cur has when it is not this lead's to change, or "". A label
// `<project><sep><label>`, or an older swarm.sh's bare backlog or <epic>, is a conductor's or its agents',
// so a lead opened in a conductor's workspace never takes it from the conductor. A `swarm-lead<sep><name>`
// is another project's lead's when its folder is in neither this project nor its board, so that lead's
// record stays true; with no folder known, it is taken as this lead's own.
func labelTheirs(st iface.Store, l Lead, cur workspaces.Workspace) string {
	if strings.HasPrefix(cur.Label, labelLead+l.Sep) {
		if cur.Cwd == "" || labelInProject(l, cur.Cwd) {
			return ""
		}
		return "another project's lead"
	}
	epic := cur.Label != "" && !strings.Contains(cur.Label, "/") && st.IsFile(path.Join(l.Board, "epics", cur.Label+".md"))
	if strings.Contains(cur.Label, l.Sep) || cur.Label == labelBacklog || epic {
		return "a conductor or its agents"
	}
	return ""
}

// labelInProject says whether dir is the project's folder or its board's, or under either.
func labelInProject(l Lead, dir string) bool {
	return dir == l.Project || strings.HasPrefix(dir, l.Project+"/") || dir == l.Board || strings.HasPrefix(dir, l.Board+"/")
}

// labelOwn is `swarm-lead<sep><project label>`, where another lead's `swarm-lead<sep><name>` workspace
// counts as another dir's `<name><sep>...` does, so the second lead of one dir name gets a label of its
// own. A lead workspace is this project's, not another lead's, when its folder is in the project or its
// board, or the record holds its id with the label it has now.
func labelOwn(st iface.Store, l Lead, list []workspaces.Workspace) string {
	prefix := labelLead + l.Sep
	recorded := map[string]string{}
	for _, line := range labelLines(st, l) {
		if f := strings.Split(line, "\t"); len(f) > 1 {
			recorded[f[0]] = f[1]
		}
	}
	others := make([]workspaces.Workspace, 0, len(list))
	for _, w := range list {
		name, lead := strings.CutPrefix(w.Label, prefix)
		if lead && w.ID != l.Workspace && recorded[w.ID] != w.Label && !labelInProject(l, w.Cwd) {
			// "-" is no project's folder, so ProjectLabel takes the workspace as another dir's.
			w.Label, w.Cwd = name+l.Sep+"lead", "-"
		}
		others = append(others, w)
	}
	return prefix + workspaces.ProjectLabel(others, l.Project, l.Sep)
}

// labelRename renames the workspace, then the tab when there is one, to label. It gives what to record
// for the workspace, and false when a call was cut short, which records nothing. A rename herdr
// refused is said on d.Stderr with the first line herdr gave.
func labelRename(d Deps, l Lead, label string) (string, bool) {
	call := d.Workspaces.WorkspaceRename(l.Workspace, label, l.Bound)
	if labelCut(call) {
		return "", false
	}
	rec, why := label, ""
	switch {
	case call.Err != nil:
		rec, why = labelRefused, fmt.Sprintf("herdr would not label the lead's workspace %s %s (%s)", l.Workspace, label, labelFirst(call))
	case l.Tab != "":
		call = d.Panes.TabRename(l.Tab, label)
		if labelCut(call) {
			return "", false
		}
		if call.Err != nil {
			rec += "\t" + labelTabRefused
			why = fmt.Sprintf("herdr labelled the lead's workspace %s but would not label its tab %s (%s)", label, l.Tab, labelFirst(call))
		}
	}
	if why != "" {
		_, _ = fmt.Fprintf(d.Stderr, "swarm: %s; swarm.sh will not try again in this workspace until you delete %s\n", why, labelPath(l))
	}
	return rec, true
}

// labelCut says whether the call was cut, at its bound or by a signal that ended the run's context.
func labelCut(call iface.HerdrCall) bool {
	return errors.Is(call.Err, context.DeadlineExceeded) || errors.Is(call.Err, context.Canceled)
}

// labelFirst is the first line herdr gave on stderr.
func labelFirst(call iface.HerdrCall) string {
	first, _, _ := strings.Cut(call.Stderr, "\n")
	return first
}

// labelPath is the record's path.
func labelPath(l Lead) string { return l.LeadDir + "/" + Record }

// labelLines is the record's lines, none when it is missing or cannot be read.
func labelLines(st iface.Store, l Lead) []string {
	data, err := st.ReadFile(labelPath(l))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// labelRecord writes the record whole and renames it into place, with rec for the lead's workspace last.
// It reads the record again just before, keeping only the workspaces list has, and a lead workspace only
// while it has the label recorded for it (a refused or kept one stays whatever its label): two first
// commands at once both label, and only writes that land at the same instant lose a line, whose
// workspace its next command labels again. A record that cannot be written costs only that, so as in
// bash it is not said.
func labelRecord(st iface.Store, l Lead, list []workspaces.Workspace, rec string) {
	if st.MkdirAll(l.LeadDir) != nil {
		return
	}
	var b strings.Builder
	for _, line := range labelLines(st, l) {
		f := append(strings.Split(line, "\t"), "")
		w, listed := labelFind(list, f[0])
		if f[0] != l.Workspace && listed && (!strings.HasPrefix(f[1], labelLead+l.Sep) || f[1] == w.Label) {
			b.WriteString(line + "\n")
		}
	}
	b.WriteString(l.Workspace + "\t" + rec + "\n")
	_ = st.WriteAtomic(labelPath(l), []byte(b.String()))
}
