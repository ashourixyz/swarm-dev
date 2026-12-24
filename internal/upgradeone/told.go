package upgradeone

import (
	"regexp"
	"strings"
	"time"
)

// Result is what Restart did with the agent, as upgrade_restart's exits and marks say it.
type Result int

// The results Restart gives.
const (
	// Moved is a restart that ended with the agent told its new path, or started fresh (exit 0).
	Moved Result = iota
	// Left is a restart that failed: the agent stays on its old version, for Restart's why (exit 1).
	Left
	// Busy is an agent still busy at the end of the wait, left as it is for a later round (exit 2).
	Busy
	// Closing is an agent whose session was gone by One's idle check, which the round skips as closed.
	Closing
)

// toldThen is what Told tells an agent to do once it has its new path, when the caller gives nothing.
const toldThen = "If you were waiting on the conductor, end your turn; otherwise carry on where you stopped."

// toldFailed is upgrade_restart's why when the die line gave none.
const toldFailed = "its restart failed"

// toldCut is upgrade_restart's sed: the ", left on <version>" (or "; on", ", on") that ends a die line.
var toldCut = regexp.MustCompile(`[,;] (left )?on [^ ]+$`)

// Restart is upgrade_restart: the agent's env: names (Env) first, before anything is sent, then One,
// then Told unless One started it fresh. A failure is Left with the die line's why, cut as bash's sed cut
// it, then the hint once its claude may have exited; Busy and Closing leave nothing to say.
func (d Deps) Restart(a Agent, version string, end time.Time, then string) (Result, string) {
	d.Hint(a.Name, "")
	names, err := d.Env(a.Name, a.Role)
	if err != nil {
		r := &oneRun{Deps: d, a: a}
		return Left, toldWhy(a.Name, r.oneLeft(err.Error()+", left on "+d.Version(a.Name)), "")
	}
	o := d.One(a, names, version, end)
	switch {
	case o.Busy:
		return Busy, ""
	case o.Closing:
		return Closing, ""
	case o.Why != "":
		return Left, toldWhy(a.Name, o.Why, o.Hint)
	case o.Fresh:
		return Moved, ""
	}
	if why := d.Told(a, version, then); why != "" {
		return Left, toldWhy(a.Name, why, "")
	}
	return Moved, ""
}

// toldWhy is upgrade_restart's why for die line why: its "<name>: " cut, its ending cut (toldCut), then
// "; <hint>" when there is a hint.
func toldWhy(name, why, hint string) string {
	w := strings.TrimPrefix(why, name+": ")
	if w == "" {
		w = toldFailed
	}
	if loc := toldCut.FindStringIndex(w); loc != nil {
		w = w[:loc[0]]
	}
	if hint != "" {
		w += "; " + hint
	}
	return w
}

// Told is upgrade_told: tell a restarted agent this version's swarm.sh path (Deliver), that the restart
// stopped its background commands, then then (toldThen when empty). Only once the prompt went is it on
// version: the moved line "<name>: <old> -> <version>" (Moved), then the version under VersionsDir
// through the Store. It gives the die line, "" once told.
func (d Deps) Told(a Agent, version, then string) string {
	if then == "" {
		then = toldThen
	}
	text := "swarm.sh upgrade restarted you on swarm-dev " + version + ". Its swarm.sh is " + d.Home + "/bin/swarm.sh: use that path wherever your brief names another. " +
		"The restart stopped any background command, subagent or monitor you had running (a wait-pr, a codex-review, a watch): start again any you still need. " + then
	if err := d.Deliver(a.Name, a.Pane, text); err != nil {
		d.oneSay(err.Error())
		return (&oneRun{Deps: d, a: a}).oneLeft("restarted on " + version + ", but was not told the new swarm.sh path")
	}
	d.Moved(a.Name, a.Name+": "+d.Version(a.Name)+" -> "+version)
	if d.Store.MkdirAll(d.VersionsDir) == nil {
		_ = d.Store.WriteLine(d.VersionsDir+"/"+a.Name, version) // bash's || true: the move stands without it
	}
	return ""
}
