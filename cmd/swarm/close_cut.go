package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/closeagent"
)

// The folders closeCutRecords reads, under the project and the board, and the end of a brief's or story's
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

// closeCutRecords reads what cut_names read: the text of each file in .swarm/state with no dot in its
// name, and the name of each .md entry in .swarm/briefs and the board's stories folder, without .md.
// A missing folder holds nothing. A tab record that cannot be read is skipped, as cut_names drops
// awk's error. A folder that cannot be listed is said on stderr too, as the close's die does not say why.
func closeCutRecords(c *call) (rec closeagent.Records, err error) {
	defer func() {
		if err != nil {
			_, _ = fmt.Fprintln(c.stderr, "swarm: "+closeCommand+": "+err.Error())
		}
	}()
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
