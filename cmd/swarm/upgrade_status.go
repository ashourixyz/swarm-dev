package main

import (
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// upgradeStatusPid is bash's UPGRADE_PID under the project: the running upgrade's pid file.
const upgradeStatusPid = ".swarm/upgrade.pid"

// upgradeStatusLog cuts the version from the log's name, as `${h##*/upgrade-}` then `${v%.log}` do.
const (
	upgradeStatusLogStart = "/upgrade-"
	upgradeStatusLogEnd   = ".log"
)

// upgradeStatusAny is the holder's scope for an upgrade of every agent.
const upgradeStatusAny = "-"

// upgradeStatusUnknown is agent_version's word for an agent with no recorded version.
const upgradeStatusUnknown = "unknown"

// upgradeStatusLeadPane names the lead's pane, which upgrade_list leaves out, as bash's HERDR_PANE_ID.
const upgradeStatusLeadPane = "HERDR_PANE_ID"

// upgradeStatusStdin is the argument that has the entry read herdr's agent list from stdin.
const upgradeStatusStdin = "-"

func init() {
	// bash's upgrade_status (bin/lib/lifecycle.sh) runs it, for status's _next-reads status-agents arm.
	register("_upgrade-status", entry{needsFrame: true, run: upgradeStatus})
}

// upgradeStatus is the _upgrade-status entry, the second part of bash's upgrade_status: while an
// upgrade runs here (pidlock.UpgradeHolder over the project's upgrade.pid), an empty line,
// `Upgrade[ of <scope>] running (pid <pid>, log <log>)` and `  still on an old version:` with each
// agent in its scope (upgrade.Want) that upgrade.List reads as old against the version in the log's
// name, or ` none`. With no upgrade running, or a ps read of it that fails, it prints nothing. With the argument `-`, herdr's agent
// list is its stdin, the one its caller holds (bash's upgrade_status pipes the _next-reads arm's, as
// upgrade_list read it); with none it is read within UPGRADE_READ_MS. A read that fails or is cut off,
// or an empty stdin, gives no agents, so the line says none, as upgrade_list gives no lines then. It
// writes nothing and exits 0; 1 with one line when the frame lacks the state or versions folder;
// exitUsage with one line when given any other argument.
func upgradeStatus(c *call) int {
	fromStdin := len(c.args) == 1 && c.args[0] == upgradeStatusStdin
	if len(c.args) != 0 && !fromStdin {
		return c.die(exitUsage, "_upgrade-status takes no arguments or -, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(1, err.Error())
	}
	versions, err := c.frame.versionsDir()
	if err != nil {
		return c.die(1, err.Error())
	}
	h, _ := pidlock.UpgradeHolder(pidLockReads(c), path.Join(c.frame.project, upgradeStatusPid))
	if h == "" {
		return 0
	}
	scope, rest, _ := strings.Cut(h, " ")
	if scope == upgradeStatusAny {
		scope = ""
	}
	l := upgrade.List{ListDeps: upgrade.ListDeps{
		Agents:   func() string { return upgradeStatusRead(c, c.frame.agentsLog) },
		OwnPanes: func() []string { return agentnames.OwnPanes(c.store, state) },
		LeadPane: c.frame.env[upgradeStatusLeadPane],
		Version:  func(name string) string { return upgradeStatusVersion(c, versions, name) },
	}}
	herdrList, err := upgradeStatusHerdr(c, fromStdin)
	if err != nil || len(herdrList) == 0 {
		herdrList = nil // upgrade_list reads no panes from a failed read
	}
	var b strings.Builder
	b.WriteString("\nUpgrade")
	if scope != "" {
		b.WriteString(" of " + scope)
	}
	b.WriteString(" running (" + rest + ")\n  still on an old version:")
	old := ""
	for _, x := range l.List(upgradeStatusWant(c, scope), upgradeStatusLogVersion(h), herdrList) {
		if x.Old {
			old += " " + x.Name
		}
	}
	if old == "" {
		old = " none"
	}
	b.WriteString(old + "\n")
	_, _ = c.stdout.Write([]byte(b.String())) // status reads the lines, not the exit
	return 0
}

// upgradeStatusHerdr is herdr's agent list: stdin's, or read within UPGRADE_READ_MS.
func upgradeStatusHerdr(c *call, fromStdin bool) ([]byte, error) {
	if fromStdin {
		return io.ReadAll(c.stdin)
	}
	return herdr.Runner{Ctx: c.readCtx()}.Agents(upgradeStatusBound(c))
}

// upgradeStatusLogVersion is the running upgrade's version, from its log's name in the holder line h.
func upgradeStatusLogVersion(h string) string {
	if i := strings.LastIndex(h, upgradeStatusLogStart); i >= 0 {
		h = h[i+len(upgradeStatusLogStart):]
	}
	return strings.TrimSuffix(h, upgradeStatusLogEnd)
}

// upgradeStatusWant is upgrade_want <scope>: "" (every agent) for no scope, else its conductor and
// each board story's builder and review agent whose epic matches. A story whose epic cannot be read
// counts as having none, as `$(fm ...)` gives an empty one.
func upgradeStatusWant(c *call, scope string) string {
	if scope == "" {
		return ""
	}
	items, _ := c.store.Glob(c.frame.board+"/"+upgradeRoundStoriesDir, upgradeRoundStoryGlob)
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	var stories []upgraderound.Story
	for _, item := range items {
		if path.Base(item) == upgradeRoundReadme {
			continue
		}
		epic, _, _ := r.FM(item, upgradeRoundEpicKey)
		stories = append(stories, upgraderound.Story{Slug: strings.TrimSuffix(path.Base(item), upgradeRoundStoryExt),
			Epic: strings.TrimRight(string(epic), "\n")})
	}
	return upgrade.Want(scope, conductor.Name(c.frame.project, scope), stories)
}

// upgradeStatusVersion is agent_version <name>: the version recorded for name, its line ends cut, or
// unknown for none.
func upgradeStatusVersion(c *call, versions, name string) string {
	v := strings.TrimRight(upgradeStatusRead(c, path.Join(versions, name)), "\n")
	if v == "" {
		return upgradeStatusUnknown
	}
	return v
}

// upgradeStatusRead is file's text, "" when it cannot be read.
func upgradeStatusRead(c *call, file string) string {
	data, err := c.store.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(data)
}

// upgradeStatusBound is UPGRADE_READ_MS as a duration (upgrade_env.go reads it).
func upgradeStatusBound(c *call) time.Duration {
	return time.Duration(upgradeEnvRead(c.frame.env).readMs) * time.Millisecond
}
