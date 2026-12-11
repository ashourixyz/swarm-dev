package release

import (
	"strconv"
	"strings"
)

const (
	// dueOriginHEAD is the local ref that names origin's default branch.
	dueOriginHEAD = "refs/remotes/origin/HEAD"
	// dueOrigin starts a remote-tracking branch's short name, and the base's ref.
	dueOrigin = "origin/"
	// duePluginJSON is plugin.json's path from the repo root, read on the base.
	duePluginJSON = ".claude-plugin/plugin.json"
	// dueTagRef starts the tag's full ref name.
	dueTagRef = "refs/tags/"
	// dueRoot is the pathspec of the whole repo, ahead of the excludes.
	dueRoot = "."
)

// ReleaseDue is what bash's release_due (bin/lib/board.sh) gave, which next_step reads before it asks
// ReleaseStage: "<n> v<version> <base>" when all of these hold, and "" otherwise:
//   - the local origin/HEAD names origin/<base>;
//   - origin/<base> has .claude-plugin/plugin.json, and Reads.PluginVersion finds its version;
//   - the tag v<version> is here and is an ancestor of origin/<base>;
//   - n, the commits in v<version>..origin/<base> that change a path past Deps.Excludes (a file
//     outside the board), is not 0.
//
// It reads local refs only: reconcile has just pulled. Each git call runs through Deps.Git, so a call
// that fails, or is cut at gitBound, gives "", as bash's `|| return 0` gave nothing.
func (d Deps) ReleaseDue() string {
	ref, ok := d.dueGit("symbolic-ref", "--short", dueOriginHEAD)
	if !ok {
		return ""
	}
	base := strings.TrimPrefix(ref, dueOrigin)
	tip := dueOrigin + base
	plugin, ok := d.dueGit("show", tip+":"+duePluginJSON)
	if !ok {
		return ""
	}
	version, ok := d.Reads.PluginVersion([]byte(plugin))
	if !ok {
		return ""
	}
	if _, ok := d.dueGit("merge-base", "--is-ancestor", dueTagRef+stagePrefix+version, tip); !ok {
		return ""
	}
	args := append([]string{"rev-list", "--count", stagePrefix + version + ".." + tip, "--", dueRoot}, d.Excludes...)
	count, ok := d.dueGit(args...)
	if !ok {
		return ""
	}
	if n, err := strconv.ParseInt(count, 10, 64); err != nil || n == 0 {
		return ""
	}
	return count + " " + stagePrefix + version + " " + base
}

// dueGit is a git call as a command substitution reads it: its stdout with the trailing newlines off,
// and ok only when git answered and exited 0.
func (d Deps) dueGit(args ...string) (string, bool) {
	r, ok := d.Git(args...)
	if !ok || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}
