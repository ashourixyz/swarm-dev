// Package workspaces finds a project's herdr workspaces, as bash's herdr_workspaces, project_label and
// epic_workspace did (bin/lib/build.sh). The binary's _herdr-workspaces, _project-label and
// _epic-workspace entries run it for those bash functions, which have no bash caller left; the conduct
// entry (cmd/swarm/conduct.go) calls EpicWorkspace in process, internal/nextpane calls it for a lead
// start's workspace, and internal/leadlabel calls List and ProjectLabel for the lead's label. The project's path hash is internal/pathhash's.
package workspaces

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// worktreeEnd ends the folder that holds a repo's story worktrees: <repo>-wt/<slug>.
const worktreeEnd = "-wt"

// Workspace is one line of herdr_workspaces: a workspace's id, its label, its folder (the first pane
// List does not skip, or "") and whether any pane List does not skip is outside the project.
type Workspace struct {
	ID, Label, Cwd string
	Others         bool
}

// Line is w as herdr_workspaces printed it, "<id>\t<label>\t<cwd>\t<0|1>", with no newline.
func (w Workspace) Line() string {
	others := 0
	if w.Others {
		others = 1
	}
	return fmt.Sprintf("%s\t%s\t%s\t%d", w.ID, w.Label, w.Cwd, others)
}

// ParseLines reads lines as awk -F'\t' read herdr_workspaces' lines: a field a line lacks is "", and
// the fourth field is others when it is "1".
func ParseLines(text string) []Workspace {
	var out []Workspace
	for line := range strings.SplitSeq(text, "\n") {
		f := append(strings.Split(line, "\t"), "", "", "", "")
		out = append(out, Workspace{ID: f[0], Label: f[1], Cwd: f[2], Others: f[3] == "1"})
	}
	return out
}

// List is herdr's workspaces in its workspace list's order, each with its folder: the cwd of its first
// pane in herdr's pane list, trailing slashes cut. A pane in a story worktree of dir (<dir>-wt/<slug>)
// counts as at dir; one in any other story worktree is skipped, since its path does not say whose it
// is; a pane with no cwd is skipped too. The pane list is read only when herdr has a workspace. The
// error is for a list herdr gave none of, or one that is not the JSON herdr gives: with no
// result.workspaces or result.panes too, as bash's Python failed on the missing key.
func List(h iface.Workspaces, dir string, bound time.Duration) ([]Workspace, error) {
	wsOut, err := h.WorkspaceList(bound)
	if err != nil {
		return nil, err
	}
	var ws struct {
		Result struct {
			Workspaces *[]struct {
				ID    *string `json:"workspace_id"`
				Label *string `json:"label"`
			} `json:"workspaces"`
		} `json:"result"`
	}
	wsErr := json.Unmarshal(wsOut, &ws)
	if wsErr == nil && ws.Result.Workspaces == nil {
		wsErr = errors.New("no result.workspaces")
	}
	panesOut := []byte(`{"result":{"panes":[]}}`)
	// herdr_workspaces read the panes unless the count read 0, so a bad list still read them.
	if wsErr != nil || len(*ws.Result.Workspaces) != 0 {
		if panesOut, err = h.PaneList(bound); err != nil {
			return nil, err
		}
	}
	cwd, others, err := listPanes(panesOut, dir)
	if err != nil {
		return nil, err
	}
	if wsErr != nil {
		return nil, fmt.Errorf("herdr's workspace list: %w", wsErr)
	}
	out := make([]Workspace, 0, len(*ws.Result.Workspaces))
	for _, w := range *ws.Result.Workspaces {
		if w.ID == nil {
			return nil, errors.New("herdr's workspace list has a workspace with no workspace_id")
		}
		out = append(out, Workspace{ID: *w.ID, Label: listText(w.Label), Cwd: cwd[*w.ID], Others: others[*w.ID]})
	}
	return out, nil
}

// listPanes is each workspace's folder and whether it has a pane outside dir, from herdr's pane list.
func listPanes(out []byte, dir string) (map[string]string, map[string]bool, error) {
	var panes struct {
		Result struct {
			Panes *[]struct {
				Workspace *string `json:"workspace_id"`
				Pane      *string `json:"pane_id"`
				Cwd       *string `json:"cwd"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &panes); err != nil {
		return nil, nil, fmt.Errorf("herdr's pane list: %w", err)
	}
	if panes.Result.Panes == nil {
		return nil, nil, errors.New("herdr's pane list: no result.panes")
	}
	cwd, others := map[string]string{}, map[string]bool{}
	for _, p := range *panes.Result.Panes {
		d := strings.TrimRight(listText(p.Cwd), "/")
		parent := listDirname(d)
		if parent == dir+worktreeEnd {
			d = dir
		} else if d != dir && strings.HasSuffix(parent, worktreeEnd) {
			continue
		}
		if d == "" {
			continue
		}
		w := listText(p.Workspace)
		if w == "" {
			w, _, _ = strings.Cut(listText(p.Pane), ":")
		}
		if _, ok := cwd[w]; !ok {
			cwd[w] = d
		}
		if d != dir {
			others[w] = true
		}
	}
	return cwd, others, nil
}

// listText is s, or "" for a field herdr left out or gave as null.
func listText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// listDirname is Python's os.path.dirname of p: all before its last slash, trailing slashes cut
// unless that leaves nothing, and "" for a p with no slash.
func listDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if t := strings.TrimRight(head, "/"); t != "" {
		return t
	}
	return head
}

// ProjectLabel is dir's part of its workspace labels: dir's name, with -<path hash> after it only when
// list has a workspace labelled `<that name><sep>...` whose folder is known and is another dir (/a/app's
// is app, then /b/app's is app-<hash>).
func ProjectLabel(list []Workspace, dir, sep string) string {
	base := path.Base(dir)
	for _, w := range list {
		if strings.HasPrefix(w.Label, base+sep) && w.Cwd != "" && w.Cwd != dir {
			return base + "-" + pathhash.PathHash(dir)
		}
	}
	return base
}

// EpicWorkspace is "<id>\t<workspace label>\t<placeholder tab>" for dir's workspace for label, created
// as `<ProjectLabel><sep><label>` if there is none, and with a placeholder tab only when created. It
// is found by label and folder, so never another project's: under either form of ProjectLabel, since
// /b/app's turns back to app once /a/app has no workspace, or under the bare label an older swarm.sh
// gave it, and then only with no other project's pane in it. herdrErr is what herdr's create printed
// on stderr, which bash left to reach the user, and the cut when the bound cut the create short. The
// error is the line to print: herdr gave no list, or no new workspace.
func EpicWorkspace(h iface.Workspaces, dir, sep, label string, bound time.Duration) (line, herdrErr string, err error) {
	list, err := List(h, dir, bound)
	if err != nil {
		return "", "", fmt.Errorf("conduct: herdr gave no workspace or pane list, so the workspace for %s could not be found", label)
	}
	base := path.Base(dir)
	own := ProjectLabel(list, dir, sep) + sep + label
	for _, want := range []string{own, base + sep + label, base + "-" + pathhash.PathHash(dir) + sep + label, label} {
		for _, w := range list {
			if w.Label == want && w.Cwd == dir && (w.Label != label || !w.Others) {
				return w.ID + "\t" + want + "\t\n", "", nil
			}
		}
	}
	call := h.WorkspaceCreate(own, dir, bound)
	herdrErr = call.Stderr
	if errors.Is(call.Err, context.DeadlineExceeded) {
		herdrErr += call.Err.Error() + "\n"
	}
	var made struct {
		Result struct {
			Workspace struct {
				ID *string `json:"workspace_id"`
			} `json:"workspace"`
			Tab struct {
				ID *string `json:"tab_id"`
			} `json:"tab"`
		} `json:"result"`
	}
	// bash's json read both ids or neither, and took a workspace with no id as none made.
	err = json.Unmarshal([]byte(call.Stdout), &made)
	ws, tab := made.Result.Workspace.ID, made.Result.Tab.ID
	if err != nil || ws == nil || tab == nil || *ws == "" {
		return "", herdrErr, fmt.Errorf("conduct: herdr could not create the workspace %s", own)
	}
	return *ws + "\t" + own + "\t" + *tab + "\n", herdrErr, nil
}
