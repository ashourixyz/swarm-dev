package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/project"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// releaseUpgradeArgs is how many arguments the entry takes (releaseUpgradeUsage names them).
const releaseUpgradeArgs = 18

// releaseUpgradeUsage names the entry's arguments, in order.
const releaseUpgradeUsage = "_release-upgrade takes <owner/repo> <merge commit> <version> <main-ci exit> <base> <checked> <upgrade> <exact> <release wait> <start wait> <poll> <plugin ID> <marketplace> <cached> <resume dir> <upgrade path> <stdin tty> <stderr tty>"

// releaseUpgradeGreen is ci_gate main's exit for CI on the base green: bin/lib/merge.sh's MAIN_CI_OK.
const releaseUpgradeGreen = "0"

// releaseUpgradeHost is the gh the confirmation reads through: in a process group of its own, which the
// end of a read's bound or the stop kills whole, as bash's within killed every gh it started.
var releaseUpgradeHost = gh.Host{Group: true}

func init() {
	register("_release-upgrade", entry{needsFrame: true, run: releaseUpgrade})
}

// releaseUpgrade is the _release-upgrade entry, which bash's release_upgrade (bin/lib/merge.sh) runs
// after merge --release: internal/release's Upgrade, which confirms the release, updates the plugin
// with claude and moves the running agents onto the new version. Its arguments are release_upgrade's
// seven, then RELEASE_EXACT, the release wait and upgrade start wait settings' raw values (empty when
// unset), the poll (already scaled), PLUGIN, MARKETPLACE, PLUGIN_CACHED, RESUME_DIR, upgrade_path's
// answer, and 1 or empty for [[ -t 0 ]] and [[ -t 2 ]]: bash asks whether stdin and stderr are a
// terminal, as no Go file here may make the ioctl that asks it (internal/layers' process-start check
// fails every raw syscall). stdin, stdout and stderr are merge's own, so the question whether to move
// the agents reads the terminal. A TERM, HUP or INT KILLs the group of the child then running (claude,
// build.sh, a gh read, herdr's list, a git read that finds an agent's project, or a project's upgrade)
// and the entry exits 128+N (refsStopped). Else it exits 0, whatever it
// did or did not do: each step it skips prints why. Another number of arguments exits exitUsage with
// one line on stderr.
func releaseUpgrade(c *call) int {
	if len(c.args) != releaseUpgradeArgs {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d argument(s)", releaseUpgradeUsage, len(c.args)))
	}
	return refsStopped(func(stop context.Context) int {
		// Upgrade's only error is the stop's cause, whose code refsStopped gives.
		_ = releaseUpgradeRun(c, stop, herdr.Runner{})
		return 0
	})
}

// releaseUpgradeRun runs Upgrade for c's arguments under stop, claude, build.sh and each upgrade
// through run.
func releaseUpgradeRun(c *call, stop context.Context, run iface.Plugin) error {
	a := c.args
	id, market, cached, upgradePath := a[11], a[12], a[13] != "", a[15]
	installed, why, _ := plugin.Installed(c.store, updateConfigDir()+updateInstalled, releaseUpgradeName(id), cached)
	// The git each agent's project is found with: grouped and cut by stop, so a signal ends it at once.
	repo := refsRepo(stop)
	d := release.Deps{
		Repo: repo, Host: releaseUpgradeHost, Store: c.store, Clock: clock.Real,
		Reads:      releaseReads{store: c.store, home: c.frame.home},
		ProjectDir: c.frame.project,
	}
	return d.Upgrade(stop, release.UpgradeIn{
		Repo: a[0], Merge: a[1], Version: a[2], Green: a[3] == releaseUpgradeGreen, Base: a[4], // outcome-scan: ok a is the entry's own argv from release_upgrade, no events.tsv row
		Checked: a[5] != "", Upgrade: a[6] != "",
		Exact: a[7], Wait: a[8], StartWait: a[9], Poll: a[10],
		// The poll is already scaled, so the real clock's Sleep, not Nap, which would scale it again.
		Sleep: releaseUpgradeSleep(stop, clock.Sleep),
		Home:  c.frame.home, Plugin: id, Marketplace: market, Cached: cached,
		InstalledID: installed, InstalledWhy: why,
		ConfigDir: os.Getenv(envClaudeConfig), UserHome: os.Getenv(envUserHome),
		Path: func(newBin string) string { return plugin.ReleasePath(c.store, upgradePath, newBin) },
		Agents: release.AgentsIn{
			Herdr: herdr.Runner{Group: true, Ctx: stop}, ResumeDir: a[14], // grouped, as within ran it
			Find: func(cwd string) (string, bool) { return project.Find(c.store, repo, cwd) },
		},
		Run:      run,
		Terminal: a[16] != "", ErrTerminal: a[17] != "",
		Stdin: c.stdin, Stdout: c.stdout, Stderr: c.stderr,
	})
}

// releaseUpgradeName is ${PLUGIN%@*}: the plugin ID up to its last @, the whole ID when it has none.
func releaseUpgradeName(id string) string {
	if i := strings.LastIndex(id, updateIDSep); i >= 0 {
		return id[:i]
	}
	return id
}

// releaseUpgradeSleep is sleep cut short by stop, as internal/merge's cigateSleep is: sleep runs in
// the background, and the returned sleep returns at whichever ends first, so a TERM, HUP or INT
// between the confirmation's polls ends the entry at once, not after the poll.
func releaseUpgradeSleep(stop context.Context, sleep func(time.Duration)) func(time.Duration) {
	return func(d time.Duration) {
		slept := make(chan struct{})
		go func() {
			sleep(d)
			close(slept)
		}()
		select {
		case <-slept:
		case <-stop.Done():
		}
	}
}
