// Package ghenv gives the variables that send every gh call of a run through bin/gh-shim, which logs it
// for flow's gh_calls section, and the CI gate's workflow-file cache folder. cmd/swarm's main sets them
// before the entry runs, so every gh, agent and nested swarm.sh the run starts gets them.
package ghenv

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// API is the variable that holds the project's gh_api setting for the gh shim (cmd/ghshim/shim), which picks
// a read's form by it. Unset is graphql.
const API = "SWARM_GH_API"

const (
	pathVar = "PATH"
	// workflowCacheVar names the folder internal/merge/wfcache.go keeps the CI gate's workflow files in.
	workflowCacheVar = "SWARM_WORKFLOW_CACHE"
)

// Vars gives each variable to set for a run of command, with home the plugin's root, project the
// frame's project and api its gh_api setting. lookup reads the run's environment, as os.LookupEnv does. With no project it gives
// none: version, update and an entry a hook runs directly have no project whose log a call belongs in.
//
//   - PATH: home's gh-shim first, not just present, as a folder with a gh before it would take calls past
//     the shim. Any other copy of it is dropped, and every other entry keeps its order.
//   - agentenv.SwarmGhLog: the project's .swarm/gh-calls.tsv.
//   - API: api, over one already set, which another project's run or an older setting may have left.
//   - agentenv.SwarmGhVia: the one already set, unless empty, so what a command runs through another
//     swarm.sh counts as the command that caused it. Otherwise `swarm.sh <command>`, command cut to a-z and -.
//   - workflowCacheVar: the one already set, an empty one too, which turns the cache off. Otherwise the
//     project's .swarm/workflow-cache.
func Vars(home, project, command, api string, lookup func(string) (string, bool)) map[string]string {
	if project == "" {
		return nil
	}
	path, _ := lookup(pathVar)
	via, _ := lookup(agentenv.SwarmGhVia)
	if via == "" {
		via = "swarm.sh " + strings.Map(viaRune, command)
	}
	cache, ok := lookup(workflowCacheVar)
	if !ok {
		cache = project + "/.swarm/workflow-cache"
	}
	return map[string]string{
		pathVar:             shimFirst(home+"/bin/gh-shim", path),
		agentenv.SwarmGhLog: project + "/.swarm/gh-calls.tsv",
		agentenv.SwarmGhVia: via,
		API:                 api,
		workflowCacheVar:    cache,
	}
}

// shimFirst is path with shim first and any other copy of it dropped. An empty path gives shim alone:
// a trailing colon would add the cwd to PATH.
func shimFirst(shim, path string) string {
	rest := strings.Join(slices.DeleteFunc(strings.Split(path, ":"), func(d string) bool { return d == shim }), ":")
	if rest == "" {
		return shim
	}
	return shim + ":" + rest
}

// viaRune keeps a-z and -, and drops every other character.
func viaRune(r rune) rune {
	if r == '-' || (r >= 'a' && r <= 'z') {
		return r
	}
	return -1
}
