package main

import (
	"errors"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/upgradeclosed"
)

// upgradeClosedArgs is how many arguments _upgrade-closed takes: <agents.tsv> <resume-dir>
// <state-dir> <list> <herdr-list> <claude-list> <want> <lead-pane> <backlog-conductor>.
const upgradeClosedArgs = 9

// upgradeClosedUnread is _upgrade-closed's exit code when <claude-list> is no JSON list: it skipped no
// agent for a gone session, and still printed the agents missing from herdr.
const upgradeClosedUnread = 3

// upgradeClosedNone is the <claude-list> bash passes when its read of `claude agents --json` failed
// or ran past its deadline.
const upgradeClosedNone = "-"

func init() {
	// bash's upgrade_skip_closed (bin/lib/lifecycle.sh) runs it in place of its read of each agent.
	register("_upgrade-closed", entry{needsFrame: true, run: upgradeClosed})
}

// upgradeClosed is the _upgrade-closed entry, which bash's upgrade_skip_closed runs as `binary_run
// _upgrade-closed <agents.tsv> <resume-dir> <state-dir> <list> <herdr-list> <claude-list> <want>
// <lead-pane> <backlog-conductor>`. The lists are files that hold the run's list and herdr's and Claude
// Code's lists as bash read them; <claude-list> is - when that read failed. It prints one line for
// each agent upgradeclosed.Check finds closed, in its order: name, role, pane and the session the
// closed marker records, tab-separated. It writes no file and exits 0; upgradeClosedUnread when
// <claude-list> is no JSON list, after the lines it has; 1 with one line when a file it needs cannot
// be read; exitUsage with one line for any other number of arguments.
func upgradeClosed(c *call) int {
	if len(c.args) != upgradeClosedArgs {
		return c.die(exitUsage, "_upgrade-closed takes <agents.tsv> <resume-dir> <state-dir> <list> <herdr-list> "+
			"<claude-list> <want> <lead-pane> <backlog-conductor>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	in := upgradeclosed.Input{}
	for i, f := range []*string{&in.AgentsLog, &in.ResumeDir, &in.StateDir, &in.List, &in.Herdr, &in.Claude,
		&in.Want, &in.LeadPane, &in.Backlog} {
		*f = c.args[i] // in the order the usage line names them
	}
	if in.Claude == upgradeClosedNone {
		in.Claude = ""
	}
	closed, err := upgradeclosed.Check(c.store, in)
	if err != nil && !errors.Is(err, upgradeclosed.ErrNoList) {
		return c.die(1, "_upgrade-closed: "+err.Error())
	}
	var b strings.Builder
	for _, x := range closed {
		b.WriteString(x.Name + "\t" + x.Role + "\t" + x.Pane + "\t" + x.Session + "\n")
	}
	if _, werr := c.stdout.Write([]byte(b.String())); werr != nil {
		return 1
	}
	if err != nil {
		return upgradeClosedUnread
	}
	return 0
}
