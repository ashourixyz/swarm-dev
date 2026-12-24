package upgradeflags

import "strings"

// Files is the two file checks Path makes, so the package touches no file.
type Files struct {
	// Executable is bash's [[ -x <path> ]].
	Executable func(path string) bool
	// Regular is bash's [[ -f <path> ]].
	Regular func(path string) bool
}

// Path is upgrade_path over path (a PATH) and home, the plugin root of the copy that runs: home's bin
// first, then each entry of path but an empty one and another plugin root's bin (a folder with an
// executable swarm.sh beside ../.claude-plugin/plugin.json, an older version's). The caller passes
// home; Path never reads it from SWARM_HOME. As bash's read does, it reads path up to its first newline.
func Path(path, home string, f Files) string {
	path, _, _ = strings.Cut(path, "\n")
	out := home + "/bin"
	for _, d := range strings.Split(path, ":") {
		if d == "" || f.Executable(d+"/swarm.sh") && f.Regular(d+"/../.claude-plugin/plugin.json") {
			continue
		}
		out += ":" + d
	}
	return out
}
