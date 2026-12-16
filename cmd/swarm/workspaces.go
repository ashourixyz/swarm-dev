package main

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/workspaces"
)

// workspacesStdin is _project-label's <seconds> word for lines read from stdin in place of herdr's.
const workspacesStdin = "-"

func init() {
	// bash's herdr_workspaces, project_label and epic_workspace (bin/lib/build.sh) run them with no
	// frame, each handing over PROJECT_DIR, WORKSPACE_SEP and WORKSPACE_WAIT as arguments.
	// No Group: herdr stays in the caller's process group, as conduct's herdr was under bash, so a
	// Ctrl-C or a TERM to the group reaches it. A cut kills herdr alone, where lead_rename's and
	// next_pane's within killed a group of its own: a child herdr leaves outlives the cut.
	h := herdr.Runner{}
	register("_herdr-workspaces", entry{run: func(c *call) int { return workspacesList(c, h) }})
	register("_project-label", entry{run: func(c *call) int { return workspacesLabel(c, h) }})
	register("_epic-workspace", entry{run: func(c *call) int { return workspacesEpic(c, h) }})
}

// workspacesList is _herdr-workspaces <dir> <seconds>: workspaces.List's lines, one a line, each herdr
// list cut at <seconds> (workspacesBound), and exit 0. With no list, or a list that is not herdr's JSON, it prints
// nothing and exits 1. Wrong arguments die with exitUsage.
func workspacesList(c *call, h iface.Workspaces) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, fmt.Sprintf("_herdr-workspaces takes <dir> <seconds>, and was given %d arguments", len(c.args)))
	}
	bound, ok := workspacesBound(c.args[1])
	if !ok {
		return c.die(exitUsage, "_herdr-workspaces: <seconds> must be a number of seconds, not "+strconv.Quote(c.args[1]))
	}
	list, err := workspaces.List(h, c.args[0], bound)
	if err != nil {
		return 1
	}
	var b strings.Builder
	for _, w := range list {
		b.WriteString(w.Line() + "\n")
	}
	return workspacesWrite(c, b.String())
}

// workspacesLabel is _project-label <dir> <sep> <seconds>|-: workspaces.ProjectLabel over herdr's list,
// each herdr list cut at <seconds>, or over the lines on stdin for -, with no newline, and exit 0. With
// no list from herdr it prints nothing and exits 1. Wrong arguments die with exitUsage.
func workspacesLabel(c *call, h iface.Workspaces) int {
	if len(c.args) != 3 {
		return c.die(exitUsage, fmt.Sprintf("_project-label takes <dir> <sep> <seconds>|-, and was given %d arguments", len(c.args)))
	}
	dir, sep := c.args[0], c.args[1]
	var list []workspaces.Workspace
	if c.args[2] == workspacesStdin {
		in, err := io.ReadAll(c.stdin)
		if err != nil {
			return 1
		}
		list = workspaces.ParseLines(string(in))
	} else {
		bound, ok := workspacesBound(c.args[2])
		if !ok {
			return c.die(exitUsage, "_project-label: <seconds> must be a number of seconds or -, not "+strconv.Quote(c.args[2]))
		}
		var err error
		if list, err = workspaces.List(h, dir, bound); err != nil {
			return 1
		}
	}
	return workspacesWrite(c, workspaces.ProjectLabel(list, dir, sep))
}

// workspacesEpic is _epic-workspace <dir> <sep> <seconds> <label>: workspaces.EpicWorkspace's line, each
// herdr call cut at <seconds>, and exit 0. herdr's create's stderr, and its cut, go on stderr. When it
// finds and makes none, it prints why on stdout, as bash's epic_workspace did for its callers' die, and
// exits 1. Wrong arguments die with exitUsage.
func workspacesEpic(c *call, h iface.Workspaces) int {
	if len(c.args) != 4 {
		return c.die(exitUsage, fmt.Sprintf("_epic-workspace takes <dir> <sep> <seconds> <label>, and was given %d arguments", len(c.args)))
	}
	bound, ok := workspacesBound(c.args[2])
	if !ok {
		return c.die(exitUsage, "_epic-workspace: <seconds> must be a number of seconds, not "+strconv.Quote(c.args[2]))
	}
	line, herdrErr, err := workspaces.EpicWorkspace(h, c.args[0], c.args[1], c.args[3], bound)
	_, _ = io.WriteString(c.stderr, herdrErr)
	if err != nil {
		_ = workspacesWrite(c, err.Error()+"\n")
		return 1
	}
	return workspacesWrite(c, line)
}

// workspacesFloor is the least bound, as bash's within took any bound under 1 s as 1 s, and
// workspacesMost the most, past which a bound would overflow a time.Duration.
const (
	workspacesFloor = 1
	workspacesMost  = 1e6
)

// workspacesBound is <seconds>, a number as within took it, as a bound of at least a second, and false
// for one that is no finite number.
func workspacesBound(s string) (time.Duration, bool) {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	n = min(max(n, workspacesFloor), workspacesMost)
	return time.Duration(n * float64(time.Second)), true
}

// workspacesWrite writes s to stdout and gives 0, or 1 when stdout fails to take it.
func workspacesWrite(c *call, s string) int {
	if _, err := io.WriteString(c.stdout, s); err != nil {
		return 1
	}
	return 0
}
