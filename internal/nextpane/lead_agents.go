package nextpane

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
	"github.com/redscaresu/swarm-dev/internal/workspaces"
)

// Label is the label after `<project><sep>` of the workspace the lead's own agents open in. conduct
// refuses an epic of that name, or of that parent: (internal/conduct's Start).
const Label = "lead-agents"

const (
	// record is the file under LeadDir that holds the workspace's "<id>\t<label>", LEAD_AGENTS_RECORD.
	record = "agents-workspace"
	// herdrWait bounds each herdr call that finds, makes or reads the workspace, LEAD_AGENTS_HERDR_WAIT.
	// iface.Panes' calls carry the same bound.
	herdrWait = 5 * time.Second
	// lockWait is how long a start waits for the record's lock, LEAD_AGENTS_LOCK_WAIT: the three bounded
	// herdr calls of the start holding it, and some.
	lockWait = 20 * time.Second
	// lockStale is the age past which a lock a killed start left is cleared, as find -mmin +1 did.
	lockStale = time.Minute
	// leadHook is the hook, under the plugin root, that tells the lead's session apart: a copy of bin/
	// alone (a test's stand-in plugin) has none, so no lead.
	leadHook = "/hooks/lead-session.sh"
)

// LeadEnv is what LeadStarts reads, from the command's environment: HERDR_ENV, HERDR_SOCKET_PATH, the
// plugin root (SWARM_HOME), the cwd, and the agent's SWARM_AGENT, SWARM_GH_CALLER and SWARM_PROJECT.
type LeadEnv struct {
	HerdrEnv, Socket, Home, Cwd string
	Agent, GhCaller, Project    string
}

// LeadStarts says whether the lead's own session asks for the pane inside herdr, as bash's
// lead_starts_pane did: HERDR_ENV is 1, HERDR_SOCKET_PATH is a socket, the plugin has its lead hook,
// and leadsession.Project finds the session the lead's (lead_caller).
func LeadStarts(repo iface.Repo, st iface.Store, e LeadEnv) bool {
	if e.HerdrEnv != "1" || e.Socket == "" {
		return false
	}
	info, err := st.Stat(e.Socket)
	if err != nil || info.Mode()&fs.ModeSocket == 0 || !st.IsFile(e.Home+leadHook) {
		return false
	}
	_, ok := leadsession.Project(repo, st, leadsession.Session{
		Dir: e.Cwd, Agent: e.Agent, GhCaller: e.GhCaller, Project: e.Project})
	return ok
}

// leadWorkspace is the workspace a lead start opens in, the new workspace's placeholder tab, and
// whether to keep that tab. It is the lead-agents workspace (agentsWorkspace), else ws with the reason
// on stderr. For a pane outside the project (projectPane) the workspace's first pane must be at the
// project, so its folder stays the project's: the placeholder, relabelled lead-agents and kept; one
// already first; or, in a workspace with no pane List reads, one made at the project. When that read
// fails, the first pane is outside the project, or herdr will not make that pane, the pane opens in
// r.HerdrWorkspace instead, with the reason on stderr.
func leadWorkspace(d Deps, r Request, ws string) (string, string, bool) {
	id, placeholder, err := agentsWorkspace(d, r)
	if err != nil {
		_, _ = fmt.Fprintf(d.Stderr, "swarm: %s; the agent opens in this workspace instead\n", err)
		return ws, "", false
	}
	if projectPane(r.Project, r.Cwd) {
		return id, placeholder, false
	}
	if placeholder != "" {
		d.Panes.TabRename(placeholder, Label)
		return id, placeholder, true
	}
	dir, err := workspaceDir(d.Workspaces, r.Project, id)
	var why string
	switch {
	case err != nil:
		why = "herdr gave no workspace or pane list, so the lead-agents workspace's first pane could not be read ahead of this one, outside the project"
	case dir != "" && dir != r.Project:
		why = fmt.Sprintf("the lead-agents workspace's first pane is at %s, outside the project, and a pane made at %s would go after it", dir, r.Project)
	case dir == "":
		if _, call := d.Panes.TabCreate(id, r.Project, Label); call.Err != nil {
			why = fmt.Sprintf("herdr would not open a pane at %s in the lead-agents workspace ahead of this one, outside the project", r.Project)
		}
	}
	if why != "" {
		_, _ = fmt.Fprintf(d.Stderr, "swarm: %s; the agent opens in this workspace instead\n", why)
		return r.HerdrWorkspace, "", false
	}
	return id, "", true
}

// agentsWorkspace is the lead-agents workspace's id and its placeholder tab (empty unless just made),
// found under the record's lock (dirlock, stale after a minute), so of two first starts at once the
// second finds the first's record rather than making a workspace of its own. The error is the reason
// to print: the lock not had in time, or lookup's.
func agentsWorkspace(d Deps, r Request) (string, string, error) {
	rec := r.LeadDir + "/" + record
	lock := rec + ".lock"
	held := fmt.Errorf("another agent start has held the lead-agents workspace record (%s) for %d s", lock, int(lockWait/time.Second))
	if d.Store.MkdirAll(r.LeadDir) != nil {
		return "", "", held
	}
	if dirlock.Take(dirlock.Deps{Store: d.Store, Now: d.Now, Sleep: d.Sleep},
		dirlock.Lock{Path: lock, Wait: lockWait, StaleAfter: lockStale}) != nil {
		return "", "", held
	}
	defer func() { _ = dirlock.Release(d.Store, lock) }()
	return lookup(d, r, rec)
}

// lookup is the workspace rec holds while herdr still lists it under the label recorded with it (one
// relabelled, or an id herdr gave again, is dropped), else EpicWorkspace's `<project><sep>lead-agents`,
// found or made, which it records. The record keeps the workspace once its panes are all in other repos'
// worktrees, whose paths do not say whose they are, where a conductor's would be made again. The error
// is EpicWorkspace's, less the conductor's prefix; herdr's own create errors go to stderr.
func lookup(d Deps, r Request, rec string) (string, string, error) {
	if id, label := readRecord(d.Store, rec); id != "" && label != "" {
		if list, err := workspaces.List(d.Workspaces, r.Project, herdrWait); err == nil {
			for _, w := range list {
				if w.ID == id {
					if w.Label == label {
						return id, "", nil
					}
					break
				}
			}
		}
	}
	line, herdrErr, err := workspaces.EpicWorkspace(d.Workspaces, r.Project, r.Sep, Label, herdrWait)
	_, _ = fmt.Fprint(d.Stderr, herdrErr)
	if err != nil {
		return "", "", errors.New(strings.TrimPrefix(err.Error(), "conduct: "))
	}
	f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
	if d.Store.MkdirAll(r.LeadDir) == nil {
		_ = d.Store.WriteFile(rec, []byte(f[0]+"\t"+f[1]+"\n"))
	}
	return f[0], f[2], nil
}

// readRecord is the id and label on rec's first line, as IFS=$'\t' read -r id label read them, or two
// empty strings when there is none.
func readRecord(st iface.Store, rec string) (string, string) {
	data, err := st.ReadFile(rec)
	if err != nil {
		return "", ""
	}
	first, _, _ := strings.Cut(string(data), "\n")
	id, label, _ := strings.Cut(strings.Trim(first, "\t"), "\t")
	return id, strings.TrimLeft(label, "\t")
}

// projectPane says whether a pane at dir marks its workspace as the project's, as List reads it: the
// project dir, or a story worktree of it (<project>-wt/<slug>).
func projectPane(project, dir string) bool {
	dir = strings.TrimSuffix(dir, "/")
	return dir == project || path.Dir(strings.TrimRight(dir, "/")) == project+"-wt"
}

// workspaceDir is workspace ws's folder as List reads it, or "" with no such workspace or folder. The
// error is List's: herdr gave no list.
func workspaceDir(h iface.Workspaces, project, ws string) (string, error) {
	list, err := workspaces.List(h, project, herdrWait)
	if err != nil {
		return "", err
	}
	for _, w := range list {
		if w.ID == ws {
			return w.Cwd, nil
		}
	}
	return "", nil
}
