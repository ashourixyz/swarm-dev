// Package leadsession tells the lead's session from any other, as bash's lead_project did. The lead's
// workspace label (cmd/swarm/lead_rename.go), an agent start's pane (internal/nextpane's LeadStarts),
// lead-stop.sh's _lead-stop and user-caught-reminder.sh's _user-caught-reminder call it in-process.
package leadsession

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// leadsessionConfig is the file, under a folder, that makes the folder a swarm project's root.
const leadsessionConfig = "/.claude/swarm/config"

// PluginHooks is the file, under the plugin root, that a caller which acts only for the lead looks for
// first: every plugin copy with hooks/ has it, and a copy of bin/ alone (a test's stand-in plugin) has
// none, so no lead.
const PluginHooks = "/hooks/hooks.json"

// leadsessionGitBound is how long the worktree read's git may run. It reads two paths and answers in
// milliseconds; the bound only keeps a hung git from holding a hook until Claude Code kills it.
const leadsessionGitBound = 10 * time.Second

// Session is what the lead is told apart by. The caller fills Agent, GhCaller and Project from the
// environment, so this package reads none of it.
type Session struct {
	Dir      string // the folder the session runs in: SessionDir's, or the caller's cwd
	Agent    string // a Claude agent's name (a Claude agent and a `claude -p` it runs have one); empty in the lead's
	GhCaller string // the agent a gh call is charged to (every agent has one); empty in the lead's
	Project  string // the project setting, used as given; empty to walk up from Dir
}

// Project returns the swarm project whose lead's session runs in s.Dir, and true; or "" and false when
// the session is no lead's:
//   - an agent's: Agent or GhCaller set;
//   - in a linked worktree: git's --git-dir is not its --git-common-dir, so the user's own worktree
//     sessions are not the lead either. A git that fails says nothing, as in bash; one that outruns
//     leadsessionGitBound counts as a worktree, so a hung git never makes a session the lead;
//   - in no project: Project as given, else the nearest folder at or above Dir (resolved as cd and
//     pwd -P resolve it) with .claude/swarm/config, must hold that file.
func Project(repo iface.Repo, store iface.Store, s Session) (string, bool) {
	project, _ := leadsessionProject(repo, store, s)
	return project, project != ""
}

// leadsessionProject is Project's answer, "" for none, and whether the session was refused (an agent's,
// or in a linked worktree) rather than in no project.
func leadsessionProject(repo iface.Repo, store iface.Store, s Session) (project string, refused bool) {
	if s.Agent != "" || s.GhCaller != "" || leadsessionWorktree(repo, s.Dir) {
		return "", true
	}
	project = s.Project
	if project == "" {
		dir, err := store.RealPath(s.Dir)
		if err != nil {
			return "", false
		}
		project = leadsessionNearest(store, dir)
	}
	if !store.IsFile(project + leadsessionConfig) {
		return "", false
	}
	return project, false
}

// leadsessionWorktree reports whether dir is in a linked worktree, or git did not answer in time. It
// compares the first line of rev-parse's answer with the rest, as bash's ${dirs%%$'\n'*} and
// ${dirs#*$'\n'} did, its trailing newlines dropped as $( ) drops them.
func leadsessionWorktree(repo iface.Repo, dir string) bool {
	res, err := repo.Run(iface.GitCall{Dir: dir, Bound: leadsessionGitBound,
		Args: []string{"rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir"}})
	if res.TimedOut {
		return true
	}
	if err != nil || res.Code != 0 {
		return false
	}
	out := strings.TrimRight(res.Stdout, "\n")
	gitDir, common, two := strings.Cut(out, "\n")
	return two && gitDir != common
}

// leadsessionNearest walks up from dir, an absolute physical path, to the first folder holding
// .claude/swarm/config, and returns it; with none it returns the top, /, which the caller checks too.
func leadsessionNearest(store iface.Store, dir string) string {
	for !store.IsFile(dir + leadsessionConfig) {
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return dir
}
