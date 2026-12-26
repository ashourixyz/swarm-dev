package leadsession

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// sessiondirRefused is each folder under the plugins folder that holds a plugin copy, which no lead's
// session runs in: the marketplace clone is swarm-dev's own repo, whose board is no project of the lead's.
var sessiondirRefused = []string{"/cache/", "/marketplaces/"}

// Dirs is what a hook's session folder is found from. The caller (the wrapper in hooks/lead-session.sh,
// or _lead-stop) fills each from the hook's input and environment, so this package reads none of it.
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
