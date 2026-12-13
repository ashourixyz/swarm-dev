package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// pathHashArgs is how many arguments _path-hash takes: <dir>.
const pathHashArgs = 1

func init() {
	// bash's path_hash (bin/lib/build.sh) runs it, for project_label, epic_workspace and conductor_name.
	// It needs no frame: it reads nothing but its argument.
	register("_path-hash", entry{run: pathHash})
}

// pathHash is the _path-hash entry, which bash runs as `binary_run _path-hash <dir>`. It prints
// pathhash.PathHash of <dir>, six hex digits, with no newline after them, as bash's printf '%06x' printed
// them, and exits 0. <dir> is taken as given, an empty one too, and need not exist. It reads and writes
// no file. With any other number of arguments, or when stdout fails to take the digits, it exits
// exitUsage with one line on stderr.
func pathHash(c *call) int {
	if len(c.args) != pathHashArgs {
		return c.die(exitUsage, "_path-hash takes <dir>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if _, err := io.WriteString(c.stdout, pathhash.PathHash(c.args[0])); err != nil {
		return c.die(exitUsage, "_path-hash cannot write the hash: "+err.Error())
	}
	return 0
}
