package main

import (
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/closeagent"
)

// closeCutArgs is how many arguments _close-cut takes: <name>.
const closeCutArgs = 1

// The folders _close-cut reads, under the project and the board, and the end of a brief's or story's
// file name.
const (
	closeCutState   = ".swarm/state"
	closeCutBriefs  = ".swarm/briefs"
	closeCutStories = "stories"
	closeCutExt     = ".md"
)

// closeCutMapped is the stderr line for a cut that stands for one recorded name, as close_cut's was:
// the cut, then that name twice.
const closeCutMapped = "swarm: close: %s is herdr's cut of %s, the one recorded name under it, so %s is closed\n"

func init() {
	// bash's close_cut (bin/lib/lifecycle.sh) runs it.
	register("_close-cut", entry{needsFrame: true, run: closeCut})
}

// closeCut is the _close-cut entry, which close_cut runs as `binary_run _close-cut <name>`. It reads
// the project's tab records, briefs and stories (closeCutRecords) and prints closeagent.Cut's answer,
// one field a line: the name the close acts on, then the names a shared cut stands for,
// space-separated, an empty line when it is not shared. A cut that stands for one name says so on
// stderr. It exits 0, and 1 with a line on stderr when a folder's glob or stdout fails. With any other
// number of arguments it exits exitUsage. It writes nothing.
func closeCut(c *call) int {
	if len(c.args) != closeCutArgs {
		return c.die(exitUsage, "_close-cut takes <name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	rec, err := closeCutRecords(c)
	if err != nil {
		return c.die(1, "_close-cut: "+err.Error())
	}
	name := c.args[0]
	res := closeagent.Cut(name, rec)
	if res.Mapped {
		_, _ = fmt.Fprintf(c.stderr, closeCutMapped, name, res.Name, res.Name)
	}
	if _, err := io.WriteString(c.stdout, res.Name+"\n"+strings.Join(res.Shared, " ")+"\n"); err != nil {
		return c.die(1, "_close-cut: cannot write the name: "+err.Error())
	}
	return 0
}

// closeCutRecords reads what cut_names read: the text of each file in .swarm/state with no dot in its
// name, and the name of each .md entry in .swarm/briefs and the board's stories folder, without .md.
// A missing folder holds nothing. A tab record that cannot be read is skipped, as cut_names drops
// awk's error.
func closeCutRecords(c *call) (closeagent.Records, error) {
	var rec closeagent.Records
	state, err := c.store.Glob(c.frame.project+"/"+closeCutState, "*")
	if err != nil {
		return rec, fmt.Errorf("cannot list the tab records: %w", err)
	}
	for _, p := range state {
		if strings.Contains(path.Base(p), ".") || !c.store.IsFile(p) {
			continue
		}
		if data, err := c.store.ReadFile(p); err == nil {
			rec.Tabs = append(rec.Tabs, string(data))
		}
	}
	for _, d := range []string{c.frame.project + "/" + closeCutBriefs, c.frame.board + "/" + closeCutStories} {
		files, err := c.store.Glob(d, "*"+closeCutExt)
		if err != nil {
			return rec, fmt.Errorf("cannot list %s: %w", d, err)
		}
		for _, p := range files {
			rec.Files = append(rec.Files, strings.TrimSuffix(path.Base(p), closeCutExt))
		}
	}
	return rec, nil
}
