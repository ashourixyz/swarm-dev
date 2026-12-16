package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// versionArgs is how many arguments version takes: <plugin root> <marketplace> <latest-url>.
const versionArgs = 3

// versionLookupBound is how long the newer-version lookup has, the curl --max-time 5 it replaces.
const versionLookupBound = 5 * time.Second

// versionPluginJSON is the plugin root's plugin.json, which names the installed version.
const versionPluginJSON = ".claude-plugin/plugin.json"

// versionWarning is the block version prints when a newer version is published: the latest, then
// the installed version.
const versionWarning = `WARNING: swarm-dev %s is out; this is %s. To update, run:
  swarm.sh update
then restart Claude Code so the new version is loaded.
`

// versionWriteFailed is version's exit code when the WARNING cannot be written, the bash's failed cat's
// under set -e.
const versionWriteFailed = 1

func init() {
	// bin/swarm.sh's version arm runs it before any project is looked for, so there is no frame.
	register("version", entry{needsFrame: false, run: versionCmd})
}

// versionCmd is the version entry, which bin/swarm.sh's version arm runs, once it has printed the
// version line and has the binary, as `<binary> version <plugin root> <marketplace> <latest-url>`,
// <latest-url> the raw value of the variable bin/swarm.sh reads for it, empty when unset. It reads the
// installed version from the root's plugin.json (plugin.Version) and the published one from
// plugin.LatestURL, within versionLookupBound, and prints the WARNING block when plugin.Newer says the
// published one is above it. A lookup that fails, is cut at
// the bound, or gives no version prints nothing and exits 0, as offline; a WARNING it cannot write exits
// versionWriteFailed. Any other number of arguments exits exitUsage with one line.
func versionCmd(c *call) int {
	if len(c.args) != versionArgs {
		return c.die(exitUsage, fmt.Sprintf("version takes <plugin root> <marketplace> <latest-url>, and was given %d argument(s)", len(c.args)))
	}
	b, err := c.store.ReadFile(filepath.Join(c.args[0], versionPluginJSON))
	if err != nil {
		return 0
	}
	have, ok := plugin.Version(b)
	if !ok {
		return 0
	}
	ctx, cancel := context.WithTimeout(c.readCtx(), versionLookupBound)
	defer cancel()
	body, err := herdr.Runner{}.Fetch(ctx, plugin.LatestURL(c.args[1], c.args[2]))
	if err != nil {
		return 0
	}
	latest, ok := plugin.Version(body)
	if !ok || !plugin.Newer(have, latest) {
		return 0
	}
	if _, err := fmt.Fprintf(c.stdout, versionWarning, latest, have); err != nil {
		return versionWriteFailed
	}
	return 0
}
