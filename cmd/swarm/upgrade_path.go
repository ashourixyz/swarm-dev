package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/upgradeflags"
)

// upgradePathExecBits are the mode bits of which bash's [[ -x ]] needs one.
const upgradePathExecBits = 0o111

func init() {
	// bin/lib/lifecycle.sh's upgrade_path runs it. merge's release upgrade (merge_tail.go) works the same
	// PATH out in process.
	register("_upgrade-path", entry{run: upgradePath})
}

// upgradePath is the _upgrade-path entry, `_upgrade-path <home>`: it prints upgradePathFrom <home>, and
// exits 0. It takes <home> from its argument alone, never SWARMDEV_HOME, the copy that runs. It writes no
// file; for any other number of arguments it exits exitUsage with one line.
func upgradePath(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_upgrade-path takes <home>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if _, err := c.stdout.Write([]byte(upgradePathFrom(c, c.args[0]) + "\n")); err != nil {
		return 1
	}
	return 0
}

// upgradePathFrom is upgradeflags.Path over the run's PATH, the gh shim's folder first in it (mainGhEnv),
// and home, the plugin root whose bin goes first.
func upgradePathFrom(c *call, home string) string {
	return upgradeflags.Path(c.frame.env["PATH"], home, upgradeflags.Files{
		Executable: func(p string) bool {
			fi, err := c.store.Stat(p)
			return err == nil && fi.Mode().Perm()&upgradePathExecBits != 0
		},
		Regular: c.store.IsFile,
	})
}
