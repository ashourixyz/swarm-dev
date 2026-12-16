package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/swarms"
)

// swarmsEntry is the entry's name: swarm.sh swarms, a read-only command, which bin/swarm.sh's
// dispatch runs in the binary through its marker bin/ported/swarms.
const swarmsEntry = "swarms"

// The lines swarms dies with, each after "swarms: ". swarmsCutMid and swarmsCutEnd go round the
// list's kind and the seconds that cut it: "herdr's pane list was cut after 30 s".
const (
	swarmsUsage  = "takes no arguments (swarm.sh swarms)"
	swarmsNoList = "herdr gave no "
	swarmsList   = " list"
	swarmsCutMid = " list was cut after "
	swarmsCutEnd = " s"
	swarmsCutOf  = "herdr's "
)

// swarmsSep is bash's WORKSPACE_SEP (bin/lib/build.sh), between a project's label and the rest of a
// workspace label, and swarmsRecord internal/nextpane's record (bash's LEAD_AGENTS_RECORD), the file under a
// project's .swarm/lead that names the lead agents' workspace.
const (
	swarmsSep    = " · "
	swarmsRecord = "agents-workspace"
)

// swarmsHome is the environment name a board_dir of ~ or ~/<path> starts from.
const swarmsHome = "HOME"

// swarmsHerdr is the three herdr lists swarms reads: iface.AgentRunner's, which herdr.Runner gives.
type swarmsHerdr interface {
	Workspaces(bound time.Duration) ([]byte, error)
	Panes(bound time.Duration) ([]byte, error)
	Agents(bound time.Duration) ([]byte, error)
}

func init() {
	register(swarmsEntry, entry{needsFrame: true, run: func(c *call) int {
		// Group: a cut list kills all herdr started, as bash's within did, so no child of a
		// wrapper herdr holds the read open past its bound or runs on after swarms.
		return swarmsRun(c, herdr.Runner{Group: true}, os.LookupEnv, clock.Real)
	}})
}

// swarmsRun is `swarm.sh swarms`: every swarm herdr runs on this machine, as internal/swarms prints
// it, and exit 0. It reads herdr's workspace, pane and agent lists in that order, each under
// REPORT_SECONDS (nextEnvSeconds' value, 30 by default, as reportwindow.Seconds reads it). It dies
// with exit 1, `swarms: <why>`: for any argument, a list herdr gave none of (`herdr gave no <kind>
// list`) or that its bound cut (`herdr's <kind> list was cut after N s`), which reads no later list,
// and for internal/swarms' error, such as a list that is not JSON. It writes nothing.
func swarmsRun(c *call, h swarmsHerdr, lookup lookupEnv, now func() time.Time) int {
	if len(c.args) != 0 {
		return c.die(1, swarmsEntry+": "+swarmsUsage)
	}
	seconds, _ := lookup(nextEnvSeconds)
	n := reportwindow.Seconds(seconds)
	bound := time.Duration(n) * time.Second
	reads := []struct {
		kind string
		read func(time.Duration) ([]byte, error)
	}{{"workspace", h.Workspaces}, {"pane", h.Panes}, {"agent", h.Agents}}
	lists := make([][]byte, len(reads))
	for i, r := range reads {
		out, why := swarmsRead(r.read, bound, now)
		switch why {
		case swarmsReadCut:
			return c.die(1, swarmsEntry+": "+swarmsCutOf+r.kind+swarmsCutMid+strconv.Itoa(n)+swarmsCutEnd)
		case swarmsReadFailed:
			return c.die(1, swarmsEntry+": "+swarmsNoList+r.kind+swarmsList)
		}
		lists[i] = out
	}
	home, _ := lookup(swarmsHome)
	text, err := swarms.Swarms(swarms.In{Store: c.store, Home: home, Sep: swarmsSep, Record: swarmsRecord,
		Hash: pathhash.PathHash, Workspaces: lists[0], Panes: lists[1], Agents: lists[2]})
	if err != nil {
		return c.die(1, err.Error())
	}
	_, _ = io.WriteString(c.stdout, text)
	return 0
}

// How one of swarms' reads ended.
const (
	swarmsReadOK = iota
	swarmsReadFailed
	swarmsReadCut
)

// swarmsRead is what read gave under bound, and how it ended. A read that failed is cut when its
// error wraps context.DeadlineExceeded, as the pane and workspace lists' do, or when bound had passed
// by the time it failed, as the agent list's kill leaves it, which wraps none.
func swarmsRead(read func(time.Duration) ([]byte, error), bound time.Duration, now func() time.Time) ([]byte, int) {
	start := now()
	out, err := read(bound)
	if err == nil {
		return out, swarmsReadOK
	}
	if errors.Is(err, context.DeadlineExceeded) || now().Sub(start) >= bound {
		return nil, swarmsReadCut
	}
	return nil, swarmsReadFailed
}
