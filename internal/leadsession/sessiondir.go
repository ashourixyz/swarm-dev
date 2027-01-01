package leadsession

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// sessiondirRefused is each folder under the plugins folder that holds a plugin copy, which no lead's
// session runs in: the marketplace clone is swarm-dev's own repo, whose board is no project of the lead's.
var sessiondirRefused = []string{"/cache/", "/marketplaces/"}

// Dirs is what a hook's session folder is found from. The caller (_lead-stop or
// _user-caught-reminder) fills each from the hook's input and environment, so this package reads none of it.
type Dirs struct {
	Cwd        string // the hook input's cwd, the shell's folder, which moves when the lead cd's elsewhere
	ProjectDir string // the folder the session started in, which Claude Code sets for each hook; may be empty
	ConfigDir  string // Claude Code's config folder, as set; empty for <Home>/.claude
	Home       string // the user's home folder
}

// SessionDir returns the folder a hook looks for the lead from, its physical path as cd and pwd -P give
// it, and true; or "" and false. The folder is d.ProjectDir when it names a folder, else d.Cwd. It fails
// when that folder is missing, or is in a plugin copy: under <config>/plugins/cache/ or
// plugins/marketplaces/, with <config> d.ConfigDir, else d.Home/.claude, compared physically. A plugins
// folder that is missing or no folder refuses nothing, as in bash.
func SessionDir(store iface.Store, d Dirs) (string, bool) {
	dir := d.ProjectDir
	if info, err := store.Stat(dir); dir == "" || err != nil || !info.IsDir() {
		dir = d.Cwd
	}
	real, err := store.RealPath(dir)
	if err != nil {
		return "", false
	}
	config := d.ConfigDir
	if config == "" {
		config = d.Home + "/.claude"
	}
	plugins, err := store.RealPath(config + "/plugins")
	if err != nil {
		return real, true
	}
	for _, sub := range sessiondirRefused {
		if strings.HasPrefix(real+"/", plugins+sub) {
			return "", false
		}
	}
	return real, true
}

// SessionProject returns the project whose lead's session a hook runs in, and true; or "" and false. It is
// Project's from SessionDir's folder, whatever s.Dir holds. When that folder is in no project, as for a
// session started above its project, it is Project's from d.Cwd, and only when leads says this session
// leads it: a folder can hold several projects, and a second session there is not the lead. A folder that
// is refused (a plugin copy, a linked worktree, an agent's session) is refused for good: d.Cwd is not tried.
func SessionProject(repo iface.Repo, store iface.Store, d Dirs, s Session, leads func(project string) bool) (string, bool) {
	start, ok := SessionDir(store, d)
	if !ok {
		return "", false
	}
	s.Dir = start
	project, refused := leadsessionProject(repo, store, s)
	if project != "" || refused {
		return project, project != ""
	}
	d.ProjectDir = ""
	cwd, ok := SessionDir(store, d)
	if !ok || cwd == start {
		return "", false
	}
	s.Dir = cwd
	project, ok = Project(repo, store, s)
	if !ok || !leads(project) {
		return "", false
	}
	return project, true
}
