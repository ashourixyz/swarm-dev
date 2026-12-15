package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadqueue"
)

// leadBottleneckArgs is how many arguments _lead-bottleneck takes:
// <step> <idle> <agents> <projects> <caller>.
const leadBottleneckArgs = 5

// exitLeadBottleneck is _lead-bottleneck's exit when a file it needs cannot be read. It is not 1,
// which binary_run gives when there is no binary, so bash can tell the two apart.
const exitLeadBottleneck = 2

// How much of each file the entry reads, from its end: events.tsv's newest lines, and the lead's
// session log's newest entries. An older line counts as no activity, so a cut file can only hide
// the line, never show it wrongly.
const (
	leadEventsTail = 2 << 20
	leadLogTail    = 4 << 20
)

// leadSessionID is the form of a session id the entry looks a log up by, so an id from herdr is never
// read as a glob pattern or a path.
var leadSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func init() {
	// bash's status_report (bin/lib/merge.sh) and next_report (bin/lib/board.sh) run it through lead_bottleneck.
	register("_lead-bottleneck", entry{needsFrame: true, run: leadBottleneck})
}

// leadBottleneck is the _lead-bottleneck entry, `_lead-bottleneck <step> <idle> <agents> <projects> <caller>`:
// next's step, all its lines (so a wait's also: retro or also: release line too), the idle: lines printed with it, herdr's agent list, Claude Code's
// projects folder, and the pane that ran next or status ("" when an agent ran it), with own_panes'
// ids as ownPanes (panes_env.go) reads them. It prints leadqueue.Bottleneck's line, or
// nothing, and exits 0. It reads the tail of the project's .swarm/events.tsv and of the lead's session
// log (the one herdr names for the lead's pane), and writes nothing. A missing events.tsv or log reads
// as empty. Any other read that fails exits exitLeadBottleneck with one line, and a wrong number of
// arguments exits exitUsage.
func leadBottleneck(c *call) int {
	if len(c.args) != leadBottleneckArgs {
		return c.die(exitUsage, "_lead-bottleneck takes <step> <idle> <agents> <projects> <caller>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	own, _ := ownPanes(os.LookupEnv)
	line, err := c.leadBottleneckLine(leadBottleneckIn{
		step: c.args[0], idle: c.args[1], agents: c.args[2], projects: c.args[3], caller: c.args[4], own: own, // outcome-scan: ok the fifth argument is the caller's pane, not a field of events.tsv
	})
	if err != nil {
		return c.die(exitLeadBottleneck, "_lead-bottleneck: "+err.Error())
	}
	if line != "" {
		if _, err := c.stdout.Write([]byte(line + "\n")); err != nil {
			return c.die(exitLeadBottleneck, "_lead-bottleneck: writing the line: "+err.Error())
		}
	}
	return 0
}

// leadBottleneckIn is what the check reads beside the project's files: the entry's five arguments and
// own_panes' ids.
type leadBottleneckIn struct {
	step, idle, agents, projects, caller string
	own                                  map[string]bool
}

// leadBottleneckLine is leadqueue.Bottleneck's line for in, or "", read as the entry reads it, which
// next runs in-process: a read that fails is the error.
func (c *call) leadBottleneckLine(in leadBottleneckIn) (string, error) {
	events, err := leadTail(c.store, filepath.Join(c.frame.project, ".swarm", "events.tsv"), leadEventsTail)
	if err != nil {
		return "", err
	}
	var log []string
	sid := leadqueue.LeadSession([]byte(in.agents), leadqueue.LeadPane(events, in.caller))
	if leadSessionID.MatchString(sid) && in.projects != "" {
		paths, _ := c.store.Glob(in.projects, "*/"+sid+".jsonl") // loose-match: ok sid matched leadSessionID, so it holds no glob character
		if len(paths) > 0 {
			text, err := leadTail(c.store, paths[0], leadLogTail)
			if err != nil {
				return "", err
			}
			log = strings.Split(text, "\n")
		}
	}
	return leadqueue.Bottleneck(leadqueue.BottleneckInput{
		Events: events, Agents: []byte(in.agents), Own: in.own, Log: log, Caller: in.caller,
		Step: in.step, Idle: strings.Split(in.idle, "\n"), Now: clock.Real(),
	}), nil
}

// leadTail is the last n bytes of path as text, less its first line when the file is longer than n,
// as that line may be cut. A missing file is "".
func leadTail(st iface.Store, path string, n int64) (string, error) {
	b, size, err := st.ReadTail(path, n)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	text := string(b)
	if size > int64(len(b)) {
		_, text, _ = strings.Cut(text, "\n")
	}
	return text, nil
}
