// Package nextpane opens a fresh shell pane for an agent in a herdr tab with room, as bash's next_pane and
// prune_dead_panes did (bin/lib/agents.sh): in the caller's workspace, the lead-agents workspace for an
// agent the lead starts (lead_agents.go), or the pane's own. The binary's _next-pane entry
// (cmd/swarm/next_pane.go) runs it for bash's next_pane, which start_agent and the _pane hook call, and
// for restart's resumed start, which runs the entry in process (cmd/swarm/restart.go).
package nextpane

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pruneWait bounds prune's herdr pane list. bash's had none; this is its WORKSPACE_WAIT, 30 s.
const pruneWait = 30 * time.Second

// Deps is what NextPane needs: the store the tab records live in, herdr's panes and workspaces, the
// clock the lead-agents lock waits on, and where its warnings and herdr's own errors go.
type Deps struct {
	Store      iface.Store
	Panes      iface.Panes
	Workspaces iface.Workspaces
	Now        func() time.Time
	Sleep      func(time.Duration)
	Stderr     io.Writer
}

// Request is one pane to open. Project, StateDir, LeadDir and Sep are bash's PROJECT_DIR, STATE_DIR,
// LEAD_DIR and WORKSPACE_SEP; PerTab its PANES_PER_TAB; PaneWorkspace its PANE_WORKSPACE (the caller's
// workspace, or empty); HerdrWorkspace the HERDR_WORKSPACE_ID the command runs in. Lead says the lead's
// own session asks for the pane inside herdr (LeadStarts). Tab, Cwd and Name are next_pane's arguments.
type Request struct {
	Project, StateDir, LeadDir, Sep string
	PerTab                          int
	PaneWorkspace, HerdrWorkspace   string
	Lead                            bool
	Tab, Cwd, Name                  string
}

// NextPane opens a pane in tab Tab, or Tab-2, Tab-3 ... once a tab is full, and records it, with Name
// after it, in that tab's record under StateDir, and returns it. A tab's record is pruned of the panes
// herdr no longer has first. A tab whose first recorded pane is in another workspace (<workspace>:<pane>)
// has no room. A tab with room gets a new tab (its first pane) or a split, 2x2: the 2nd splits the first
// right, the 3rd the first down, the 4th the second down. The workspace is PaneWorkspace, else the
// lead-agents workspace for a lead start (leadWorkspace), else HerdrWorkspace. A new lead-agents
// workspace's placeholder tab is closed once the pane is open or refused, unless leadWorkspace keeps it.
// herdr's errors on the tab create or split go to d.Stderr. The error is the die line: no pane opened.
func NextPane(d Deps, r Request) (string, error) {
	ws := r.PaneWorkspace
	if ws == "" {
		ws = r.HerdrWorkspace
	}
	var placeholder string
	var keep bool
	if r.PaneWorkspace == "" && r.Lead {
		ws, placeholder, keep = leadWorkspace(d, r, ws)
	}
	if err := d.Store.MkdirAll(r.StateDir); err != nil {
		return "", fmt.Errorf("could not make %s: %w", r.StateDir, err)
	}
	for n := 1; ; n++ {
		label := r.Tab
		if n > 1 {
			label += "-" + strconv.Itoa(n)
		}
		state := r.StateDir + "/" + label
		panes := records(d, state)
		if len(panes) >= r.PerTab || (ws != "" && len(panes) > 0 && otherWorkspace(panes[0], ws)) {
			continue
		}
		pane := open(d, ws, r.Cwd, label, panes)
		if placeholder != "" && !keep {
			d.Panes.TabClose(placeholder)
		}
		if pane == "" {
			return "", fmt.Errorf("herdr could not open a pane in tab %s", label)
		}
		if r.Name != "" {
			d.Panes.PaneRename(pane, r.Name)
		}
		line := pane
		if r.Name != "" {
			line += " " + r.Name
		}
		if err := d.Store.AppendLine(state, line); err != nil {
			return "", fmt.Errorf("could not record pane %s in %s: %w", pane, state, err)
		}
		return pane, nil
	}
}

// otherWorkspace says whether the recorded pane is <workspace>:<pane> in a workspace that is not ws.
func otherWorkspace(pane, ws string) bool {
	w, _, ok := strings.Cut(pane, ":")
	return ok && w != ws
}

// open makes the tab's next pane after the ones recorded and returns it, or "" when herdr made none.
func open(d Deps, ws, cwd, label string, panes []string) string {
	var pane string
	var call iface.HerdrCall
	switch len(panes) {
	case 0:
		pane, call = d.Panes.TabCreate(ws, cwd, label)
	case 1:
		pane, call = d.Panes.PaneSplit(panes[0], "right", cwd)
	case 2:
		pane, call = d.Panes.PaneSplit(panes[0], "down", cwd)
	case 3:
		pane, call = d.Panes.PaneSplit(panes[1], "down", cwd)
	default:
		return ""
	}
	_, _ = io.WriteString(d.Stderr, call.Stderr)
	return pane
}

// records prunes state (PruneDeadPanes) and gives the first word of each of its lines that has one, as
// next_pane counted and read them. A record that is not there has none.
func records(d Deps, state string) []string {
	if !d.Store.IsFile(state) {
		return nil
	}
	PruneDeadPanes(d.Store, d.Workspaces, state)
	data, err := d.Store.ReadFile(state)
	if err != nil {
		return nil
	}
	var panes []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			panes = append(panes, f[0])
		}
	}
	return panes
}

// PruneDeadPanes drops the lines of the tab record state whose pane herdr no longer lists (one closed
// by hand), so the next split targets a live pane, as awk's index(" <live> ", " " $1 " ") kept them.
// It leaves state alone when herdr gives no pane list, or one with a pane that has no id.
func PruneDeadPanes(st iface.Store, h iface.Workspaces, state string) {
	out, err := h.PaneList(pruneWait)
	if err != nil {
		return
	}
	ids, err := paneIDs(out)
	if err != nil {
		return
	}
	data, err := st.ReadFile(state)
	if err != nil {
		return
	}
	live := " " + strings.Join(ids, " ") + " "
	var kept strings.Builder
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		first := ""
		if f := strings.Fields(line); len(f) > 0 {
			first = f[0]
		}
		if strings.Contains(live, " "+first+" ") {
			kept.WriteString(strings.TrimSuffix(line, "\n") + "\n")
		}
	}
	_ = st.WriteAtomic(state, []byte(kept.String()))
}

// paneIDs is each pane's pane_id in herdr's pane list, in order.
func paneIDs(out []byte) ([]string, error) {
	var list struct {
		Result struct {
			Panes *[]struct {
				ID *string `json:"pane_id"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	if list.Result.Panes == nil {
		return nil, errors.New("no result.panes")
	}
	ids := make([]string, 0, len(*list.Result.Panes))
	for _, p := range *list.Result.Panes {
		if p.ID == nil {
			return nil, errors.New("a pane with no pane_id")
		}
		ids = append(ids, *p.ID)
	}
	return ids, nil
}
