package main

import (
	"context"
	"io"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// readerReleaseConfirmForm is the form's name.
const readerReleaseConfirmForm = "release-confirmed"

// readerReleaseConfirmArgs is how many arguments the form takes after the release head: <owner/repo>
// <merge commit> <version> <base> <exact> <wait> <poll>.
const readerReleaseConfirmArgs = 7

// readerReleaseConfirmBuild is scripts/build.sh's path under the plugin's home, as bash joined it.
const readerReleaseConfirmBuild = "/scripts/build.sh"

// readerReleaseConfirmList is build.sh's flag that prints the release contract.
const readerReleaseConfirmList = "--list"

// readerReleaseConfirmHost is the gh the form reads through: in a process group of its own, which the
// end of a read's bound or the stop kills whole, as bash's within killed every gh release_confirmed
// started and all it ran (the gh shim's real gh).
var readerReleaseConfirmHost = gh.Host{Group: true}

func init() {
	registerReader(readerReleaseConfirmForm, readerForm{run: readerReleaseConfirm})
}

// readerReleaseConfirm is `_reader release-confirmed <release head> <owner/repo> <merge commit>
// <version> <base> <exact> <wait> <poll> -- <excludes>`, which bash's release_confirmed
// (bin/lib/merge.sh) runs through release_reader: release.Deps.Confirmed, with Files read from `bash
// <home>/scripts/build.sh --list` (its stdout alone, stderr dropped, no deadline, as bash's had none).
// <exact> is RELEASE_EXACT, empty off a merge queue; <wait> is the release wait setting's raw value,
// empty when unset; <poll> is the seconds between polls, already scaled. A TERM, HUP or INT stops the
// polls, each gh read's group and build.sh's group, and the form exits 128+N. It prints nothing and exits 0
// when the release is confirmed. Else it prints `failed: <unmet>`, one of the five kinds
// release_upgrade reads (release.Unmet's String), and exits 1; a wait or poll that is not a number of
// seconds says so on stderr first. It writes nothing. A release head that does not read, or another
// number of arguments, exits exitUsage with one line on stderr and nothing on stdout.
func readerReleaseConfirm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerReleaseConfirmForm+": "+err.Error())
	}
	if len(args) != readerReleaseConfirmArgs {
		return c.die(exitUsage, "_reader "+readerReleaseConfirmForm+" takes <owner/repo> <merge commit> <version> <base> <exact> <wait> <poll> after the release head, and was given "+readerNonfixArgs(args))
	}
	d.Host = readerReleaseConfirmHost
	return refsStopped(func(stop context.Context) int {
		return readerReleaseConfirmRun(c, d, herdr.Runner{}, stop, args)
	})
}

// readerReleaseConfirmRun runs Confirmed for args under stop, build.sh through run, and prints its
// answer as readerReleaseConfirm says.
func readerReleaseConfirmRun(c *call, d release.Deps, run iface.Plugin, stop context.Context, args []string) int {
	build := c.frame.home + readerReleaseConfirmBuild
	in := release.ConfirmIn{
		Repo: args[0], Merge: args[1], Version: args[2], Base: args[3], Exact: args[4], Wait: args[5], Poll: args[6], // outcome-scan: ok args is the form's own argv from release_reader, no events.tsv row
		// The poll is already scaled, so the real clock's Sleep, not Nap, which would scale it again.
		Sleep: readerReleaseConfirmSleep(stop, clock.Sleep),
		Build: build,
		List: func() (string, bool) {
			r := run.Script(stop, iface.StartCall{Path: build, Args: []string{readerReleaseConfirmList}, Output: iface.OutputStdout})
			return string(r.Output), r.Exit == 0
		},
		Stop: stop,
	}
	unmet, ok, err := d.Confirmed(in)
	if ok {
		return 0
	}
	if err != nil {
		_, _ = io.WriteString(c.stderr, "swarm: _reader "+readerReleaseConfirmForm+": "+err.Error()+"\n")
	}
	return readerNonfixPrint(c, readerReleaseConfirmForm, []string{readerStageFailed + unmet.String()}, false)
}

// readerReleaseConfirmSleep is sleep cut short by stop, as internal/merge's cigateSleep is: sleep runs
// in the background, and the returned sleep returns at whichever ends first, so a TERM, HUP or INT
// between polls ends the form at once, not after the poll.
func readerReleaseConfirmSleep(stop context.Context, sleep func(time.Duration)) func(time.Duration) {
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
