// Package project finds the swarm project a folder is in, as bin/swarm.sh's find_project finds it.
package project

import (
	"path"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/retro"
)

// findConfig is the file, under a folder, that makes the folder a swarm project's root.
const findConfig = "/.claude/swarm/config"

// Find is find_project (bin/swarm.sh) with the project setting empty, run as agent_projects
// (bin/lib/merge.sh) runs it on an agent's cwd: `[[ -d dir ]] && cd dir`, then the walk. dir is
// resolved as cd and pwd -P resolve it (store.RealPath), so a missing dir, an empty one or a file has
// no answer. From there the walk goes up to the first folder that holds .claude/swarm/config, short
// of /, and answers retro.MainCheckout of that folder, or the folder itself when git cannot give one.
// With no such folder it answers retro.MainCheckout of the resolved dir, and has no answer when git
// cannot give one. It runs no git of its own.
func Find(store iface.Store, repo iface.Repo, dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	d, err := store.RealPath(dir)
	if err != nil {
		return "", false
	}
	for at := d; at != "/"; at = path.Dir(at) {
		if !store.IsFile(at + findConfig) {
			continue
		}
		if main, err := retro.MainCheckout(repo, at); err == nil {
			return main, true
		}
		return at, true
	}
	main, err := retro.MainCheckout(repo, d)
	return main, err == nil
}
