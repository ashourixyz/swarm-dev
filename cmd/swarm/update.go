package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// updateArgs is how many arguments update takes: <plugin ID> <marketplace> <cached> <wait>.
const updateArgs = 4

// updateWaitDefault is how long the new copy's swarm.sh version may take, which can build Go from
// source: bash's UPDATE_WAIT.
const updateWaitDefault = 300 * time.Second

// updateGrace is how long a stopped child's group has after its TERM before a KILL, as binary_within's
// BINARY_WITHIN_GRACE gives it (bin/lib/binary.sh).
const updateGrace = 3 * time.Second

// updateNoStart is the exit code of a claude that could not start, as bash's for a command not found.
const updateNoStart = 127

// updateInstalled is Claude Code's record of the installed plugins, under its config folder.
const updateInstalled = "/plugins/installed_plugins.json"

// updateClaudeDir is Claude Code's config folder under HOME, with no CLAUDE_CONFIG_DIR.
const updateClaudeDir = "/.claude"

// updateIDSep parts a plugin ID, <plugin>@<marketplace>.
const updateIDSep = "@"

// updateCopy is the script under a new copy's installPath that update runs as `version`.
const updateCopy = "/bin/swarm.sh"

func init() {
	// bin/swarm.sh's update arm runs it before any project is looked for, so there is no frame.
	register("update", entry{needsFrame: false, run: updateCmd})
}

// updateCmd is the update entry, which bin/swarm.sh's update arm runs, once this copy has its binary,
// as `<binary> update <plugin ID> <marketplace> <cached> <wait>`: PLUGIN, MARKETPLACE and PLUGIN_CACHED
// as plugin_id set them, and the raw value of the variable bin/swarm.sh reads for the wait. A TERM,
// HUP or INT stops the child that is running, claude's or the new copy's, its whole group, and update
// exits 128+N (refsStopped), as binary_within did. Any other number of arguments exits exitUsage with one line.
func updateCmd(c *call) int {
	if len(c.args) != updateArgs {
		return c.die(exitUsage, fmt.Sprintf("update takes <plugin ID> <marketplace> <cached> <wait>, and was given %d argument(s)", len(c.args)))
	}
	return refsStopped(func(stop context.Context) int { return updateRun(c, stop, herdr.Runner{}) })
}

// updateRun fetches the newest version of the plugin this copy is installed as: plugin.Installed for a
// copy outside the plugin cache, which with no one install prints a warning naming why and what to
// run, and exits 0; then claude plugin marketplace update, then claude plugin update, with no bound,
// either one's failure ending update with its code, as set -e did. Then it runs the copy Claude Code
// loads next (plugin.InstallPath), its swarm.sh version within the wait, which fetches or builds that
// copy's binary, its output shown. When that copy cannot be found, or its run fails or passes the wait,
// one line says why; update still exits 0, after the restart line.
func updateRun(c *call, stop context.Context, run iface.Plugin) int {
	id, market, cached, raw := c.args[0], c.args[1], c.args[2] != "", c.args[3]
	file := updateConfigDir() + updateInstalled
	name := id
	if i := strings.LastIndex(id, updateIDSep); i >= 0 {
		name = id[:i]
	}
	got, why, ok := plugin.Installed(c.store, file, name, cached)
	if !ok {
		_, _ = fmt.Fprintf(c.stdout, "warning: the plugin was not updated: %s\n", why)
		return 0
	}
	if got != "" {
		id = got
		_, market, _ = strings.Cut(got, updateIDSep)
	}
	for _, args := range [][]string{{"plugin", "marketplace", "update", market}, {"plugin", "update", id}} {
		r := run.Claude(stop, iface.StartCall{Args: args, Grace: updateGrace})
		if rc := updateExit(c, r); rc != 0 {
			return rc
		}
	}
	why = updateNewCopy(c, stop, run, file, id, updateWait(raw))
	if stop.Err() != nil {
		return 0 // refsStopped gives 128+N
	}
	if why != "" {
		_, _ = fmt.Fprintf(c.stdout, "The new version's binary was not fetched (%s): run swarm.sh version after the restart, which fetches it.\n", why)
	}
	_, _ = fmt.Fprintln(c.stdout, "Restart Claude Code to load the new version.")
	return 0
}

// updateNewCopy runs `bash <installPath>/bin/swarm.sh version` for id's user entry in file, stdin
// closed, within wait, its group TERMed then KILLed after updateGrace once wait or stop ends. It gives
// "" when that run exited 0, else why not.
func updateNewCopy(c *call, stop context.Context, run iface.Plugin, file, id string, wait time.Duration) string {
	path, ok := plugin.InstallPath(c.store, file, id)
	if !ok {
		return path
	}
	script := path + updateCopy
	if !c.store.IsFile(script) {
		return script + " does not exist"
	}
	ctx, cancel := context.WithTimeout(stop, wait)
	defer cancel()
	r := run.Script(ctx, iface.StartCall{Path: script, Args: []string{"version"}, Output: iface.OutputPass, Grace: updateGrace})
	switch {
	case r.Cut:
		return fmt.Sprintf("its swarm.sh version did not finish within %d s", int(wait/time.Second))
	case r.NoStart != nil:
		return fmt.Sprintf("its swarm.sh version exited %d", updateNoStart)
	case r.Signal != 0:
		return fmt.Sprintf("its swarm.sh version exited %d", refsSignalBase+r.Signal)
	case r.Exit != 0:
		return fmt.Sprintf("its swarm.sh version exited %d", r.Exit)
	}
	return ""
}

// updateExit is the code a claude run ends update with: 0 to go on, its exit code, 128+N for a signal
// N that killed it, as set -e had it, updateNoStart with a line for one that could not start, and 1 for
// a stop, whose code refsStopped gives in its place.
func updateExit(c *call, r iface.StartResult) int {
	switch {
	case r.Stop != nil || r.Cut:
		return 1
	case r.NoStart != nil:
		_, _ = fmt.Fprintf(c.stderr, "claude could not start: %v\n", r.NoStart)
		return updateNoStart
	case r.Signal != 0:
		return refsSignalBase + r.Signal
	}
	return r.Exit
}

// updateConfigDir is Claude Code's config folder: CLAUDE_CONFIG_DIR, or ~/.claude when that is unset
// or empty, as ${CLAUDE_CONFIG_DIR:-${HOME}/.claude}.
func updateConfigDir() string {
	if d := os.Getenv(envClaudeConfig); d != "" {
		return d
	}
	return os.Getenv(envUserHome) + updateClaudeDir
}

// updateWait is raw, the wait's value as bin/swarm.sh passes it, as seconds when it is a whole number above 0 with no
// leading 0 or sign, else updateWaitDefault.
// ponytail: a number past int32 also gives the default, where bash took it; only tests set it.
func updateWait(raw string) time.Duration {
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 || raw[0] < '1' || raw[0] > '9' {
		return updateWaitDefault
	}
	return time.Duration(n) * time.Second
}
