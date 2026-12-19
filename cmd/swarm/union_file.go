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
	// scripts/select-tests.sh runs it as `swarm.sh _union-file <path>`.
	register("_union-file", entry{needsFrame: true, run: unionFile})
}

// unionFile is the _union-file entry, which scripts/select-tests.sh's gs_union runs as
// `swarm.sh _union-file <path>` for each file its merge of a sibling conflicts in. It prints nothing and
// exits 0 when <path> is one of listfile.Set's append-only list files, whose base conflict merge's Union
// may resolve by keeping both sides, and unionFileNo when it is not. The clash rule reads the same set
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
