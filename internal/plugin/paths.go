package plugin

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// latestURLForm is where a ref's plugin.json is published, the ref in place of %s.
const latestURLForm = "https://raw.githubusercontent.com/ashourixyz/swarm-dev/%s/.claude-plugin/plugin.json"

// The refs a marketplace follows: prerelease for preMarketplace, stable for any other.
const (
	preMarketplace = "swarm-dev-pre"
	preRef         = "prerelease"
	stableRef      = "stable"
)

// LatestURL is what bin/swarm.sh's LATEST_REF and LATEST_URL lines held, which the version entry
// (cmd/swarm/version.go) reads in their place: override when it is not empty, else
// plugin.json on the ref marketplace follows, prerelease for swarm-dev-pre and stable for any other (a
// checkout's swarm-dev included). override is the raw value of the variable the caller reads for it.
func LatestURL(marketplace, override string) string {
	if override != "" {
		return override
	}
	ref := stableRef
	if marketplace == preMarketplace {
		ref = preRef
	}
	return fmt.Sprintf(latestURLForm, ref)
}

// pathSep parts a PATH's entries.
const pathSep = ":"

// binDir is the folder under a plugin root that release_path puts first.
const binDir = "/bin"

// The files that make a PATH entry a plugin's gh-shim: an executable gh in it, and a plugin.json two
// folders up from it.
const (
	shimGh     = "/gh"
	shimPlugin = "/../../.claude-plugin/plugin.json"
)

// execBits are the mode bits of which test -x needs one.
const execBits = 0o111

// ReleasePath is bin/lib/merge.sh's release_path, rule for rule: the PATH a release's upgrade runs the
// new version with. upgradePath is upgrade_path's answer, which the caller passes: its first entry is
// <plugin root>/bin and its filter does not depend on the plugin root, so that entry gives way to the
// one release_path made with the root set to "${1%/bin}": newBin less one trailing /bin, then /bin. A
// plugin root with a colon in it, which no PATH can name, is the one case where the first entry is
// not upgradePath's up to its first colon.
//
// The line is read as `IFS=: read -r -a` reads it: up to its first LF, parted at each colon, with one
// empty entry at the end dropped. Each entry that is a plugin's gh-shim (an executable gh in it and a
// regular file at ../../.claude-plugin/plugin.json from it, its symlinks followed) is dropped, however
// it is spelled. The rest join with colons as the bash's out+="${out:+:}${d}" joins them, so an empty
// entry before any kept one is lost and a later one keeps its colon.
//
// test -x asks the os whether this user may run the file; here any of the mode's three execute bits
// counts, which differs only for a gh another user owns.
func ReleasePath(store iface.Store, upgradePath, newBin string) string {
	line := strings.TrimSuffix(newBin, binDir) + binDir
	if _, rest, found := strings.Cut(upgradePath, pathSep); found {
		line += pathSep + rest
	}
	line, _, _ = strings.Cut(line, "\n")
	dirs := strings.Split(line, pathSep)
	if dirs[len(dirs)-1] == "" {
		dirs = dirs[:len(dirs)-1]
	}
	out := ""
	for _, d := range dirs {
		if isShim(store, d) {
			continue
		}
		if out != "" {
			out += pathSep
		}
		out += d
	}
	return out
}

// isShim reports whether the PATH entry d is a plugin's gh-shim, as release_path's
// [[ -x "${d}/gh" && -f "${d}/../../.claude-plugin/plugin.json" ]]. The paths are joined as text, never
// cleaned, so .. climbs from where d's symlinks lead, as the os resolves it.
func isShim(store iface.Store, d string) bool {
	gh, err := store.Stat(d + shimGh)
	return err == nil && gh.Mode().Perm()&execBits != 0 && store.IsFile(d+shimPlugin)
}
