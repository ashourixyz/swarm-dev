package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/upgradeflags"
)

// upgradePathExecBits are the mode bits of which bash's [[ -x ]] needs one.
const upgradePathExecBits = 0o111

func init() {
	// No bash runs it yet: upg-switch points bin/lib/lifecycle.sh's upgrade_path at it.
	register("_upgrade-path", entry{run: upgradePath})
}

// upgradePath is the _upgrade-path entry, `_upgrade-path <home>`: it prints upgradeflags.Path over the
// call's PATH and <home>, the plugin root whose bin goes first, and exits 0. It takes <home> from its
// argument alone, never SWARMDEV_HOME, the copy that runs. It writes no file; for any other number of
// arguments it exits exitUsage with one line.
func upgradePath(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_upgrade-path takes <home>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	files := upgradeflags.Files{
		Executable: func(p string) bool {
			fi, err := c.store.Stat(p)
			return err == nil && fi.Mode().Perm()&upgradePathExecBits != 0
		},
		Regular: c.store.IsFile,
	}
	if _, err := c.stdout.Write([]byte(upgradeflags.Path(c.frame.env["PATH"], c.args[0], files) + "\n")); err != nil {
		return 1
	}
	return 0
}
