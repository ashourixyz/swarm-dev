package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/listfile"
)

// unionFileArgs is how many arguments _union-file takes: <path>.
const unionFileArgs = 1

// unionFileNo is _union-file's exit code for a path that is no list file.
const unionFileNo = 1

func init() {
	// bash's union_file (bin/lib/merge.sh) runs it in place of the case statement it held.
	register("_union-file", entry{needsFrame: true, run: unionFile})
}

// unionFile is the _union-file entry, which bash's union_file (bin/lib/merge.sh) runs as
// `binary_run _union-file <path>` for each file a base merge conflicts in. It prints nothing and exits
// 0 when <path> is one of listfile.Set's append-only list files, whose conflict base_union may resolve
// by keeping both sides, and unionFileNo when it is not. The clash rule reads the same set
// (touchesrows.Overlap). With any other number of arguments it exits exitUsage with one line.
func unionFile(c *call) int {
	if len(c.args) != unionFileArgs {
		return c.die(exitUsage, "_union-file takes <path>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if listfile.Is(c.args[0]) {
		return 0
	}
	return unionFileNo
}
