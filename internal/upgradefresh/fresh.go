// Package upgradefresh is swarm.sh upgrade's fresh start of a builder with no session to resume
// (bin/lib/lifecycle.sh): upgrade_story, the restart check upgrade_one runs before its first ctrl+c, and
// upgrade_fresh. Nothing runs it yet: upg-one-go's One calls it, and upg-wire fills its funcs.
package upgradefresh

import (
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentslog"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The marks End sets and clears in the run's record, as bash's files in UPGRADE_DIR are named, per
// agent name: freshrun- (its fresh start has not finished, so upgrade_left leaves it whatever version
// restart recorded), fresh- (it started fresh, so upgrade_restart sends it no Told) and the hint- value
// (how to start it by hand, which upgrade_one kept before its first ctrl+c). They are internal/upgrade's
// RecordMarkFreshRun, RecordMarkFresh and RecordKeepHint.
const (
	FreshMarkRun   = "freshrun"
	FreshMarkFresh = "fresh"
	FreshKeepHint  = "hint"
)

// freshDie is what die puts before its line, which the check's last line loses as bash's
// ${why#swarm: } cuts it.
const freshDie = "swarm: "

// freshCloseBound bounds herdr's pane close, which bash gave no bound, as internal/resumestart's does.
const freshCloseBound = 10 * time.Second

// FreshRecord is the run's record as fresh.go marks it: internal/upgrade's *Record.
type FreshRecord interface {
	// Mark is `: > <mark>-<name>`, Unmark its `rm -f`, which drops a kept value (the hint) too.
	Mark(mark, name string)
	Unmark(mark, name string)
	// Moved is upgrade_moved: the run is done with name, moved, line its summary line.
	Moved(name, line string)
}

// Fresh is what Story, Check and End read and run. Err takes what bash printed on stderr.
type Fresh struct {
	Record FreshRecord
	Err    io.Writer
	// Store writes the version file under VersionsDir (VERSIONS_DIR).
	Store       iface.Store
	VersionsDir string
	// BuilderRoles is BUILDER_ROLES.
	BuilderRoles []string
	// Agents is agents.tsv's text, "" when it cannot be read.
	Agents func() string
	// Rows is the round's table of the board's stories (upgraderound.Rows), as the run holds it.
	Rows func() []upgraderound.Row
	// Version is agent_version: the version name last started on, "unknown" when not known.
	Version func(name string) string
	// RestartCheck is restart_build <slug> check: internal/restart's Check, in process, its error the
	// die line without "swarm: ". What it says on stderr and stdout goes nowhere, as bash's
	// `2>&1 >/dev/null` kept all of it in why and printed none.
	RestartCheck func(slug string) error
	// PaneClose is herdr pane close <pane>, killed once bound passes (herdr.Runner's).
	PaneClose func(pane string, bound time.Duration) (stdout, stderr string, err error)
	// Restart runs `swarm.sh restart <slug>` with PATH path and SWARM_PROJECT the project, stdin closed,
	// and gives its stdout and stderr as one text, as bash's "$(... 2>&1)" read them; its error is a
	// child that failed. Bash gave it no bound: the run's halt context, which the wiring starts it
	// under, is its only one, and a stop then leaves freshrun- set for upgrade_stopped's upgrade_left.
	Restart func(path, slug string) (string, error)
}

// FreshStart is upgrade_fresh's arguments: the agent's name and pane, its story's slug, the PATH its
// new builder gets (upgrade_path) and the version it moves to.
type FreshStart struct {
	Name, Pane, Slug, Path, Version string
}

// Story is upgrade_story <name>: the slug of the one story on the board whose builder name is, when
// agents.tsv's newest 7-field line for name has one of BuilderRoles; false for any other agent, and
// when two rows of the table have name as their builder (agent_name keeps 32 characters, so two slugs
// can cut to one name), as which story it builds is not known.
func (f Fresh) Story(name string) (string, bool) {
	if !slices.Contains(f.BuilderRoles, freshRole(f.Agents(), name)) {
		return "", false
	}
	slug, n := "", 0
	for _, r := range f.Rows() {
		if r.Builder == name {
			slug, n = r.Slug, n+1
		}
	}
	return slug, n == 1
}

// freshRole is the role of agents.tsv's newest 7-field line for name, "" for none.
func freshRole(agents, name string) string {
	for _, r := range agentslog.Newest(agents) {
		if r.Name == name {
			return r.Role
		}
	}
	return ""
}

// Check is upgrade_one's restart check for slug, before it stops a builder with no session: nil when
// restart would start it fresh, else the refusal's why, as bash cut it from the check's stderr: the
// last line of the die line, less a leading "swarm: ".
func (f Fresh) Check(slug string) error {
	err := f.RestartCheck(slug)
	if err == nil {
		return nil
	}
	why := strings.TrimRight(freshDie+err.Error(), "\n") // "$( )" drops the line ends after the last
	return errors.New(strings.TrimPrefix(freshLast(why), freshDie))
}

// End is upgrade_fresh, once s.Name's claude has exited: close its pane, then start a fresh builder
// for s.Slug with Restart, which builds its handover brief. Its error is the die line without
// "swarm: "; nil means upgrade_one's EXIT hint is done with too, as bash's `trap - EXIT`.
func (f Fresh) End(s FreshStart) error {
	old := f.Version(s.Name)
	if _, _, err := f.PaneClose(s.Pane, freshCloseBound); err != nil {
		return errors.New(s.Name + ": its claude exited, but pane " + s.Pane +
			" could not be closed for a fresh start: close it, then run swarm.sh restart " + s.Slug)
	}
	// restart records the new version as soon as its builder starts, before its brief is in: freshrun-
	// keeps upgrade_left from reading that record until restart has succeeded, whether restart fails or
	// the run is stopped meanwhile.
	f.Record.Mark(FreshMarkRun, s.Name)
	out, err := f.Restart(s.Path, s.Slug)
	out = strings.TrimRight(out, "\n")
	if out != "" {
		_, _ = io.WriteString(f.Err, out+"\n") // as bash's printf to stderr, whose failure it ignored
	}
	if err != nil {
		return errors.New(s.Name + ": swarm.sh restart " + s.Slug + " did not start it fresh (" + freshLast(out) + "), left on " + old)
	}
	f.Record.Unmark(FreshKeepHint, s.Name)
	f.Record.Unmark(FreshMarkRun, s.Name)
	f.Record.Mark(FreshMarkFresh, s.Name)
	f.Record.Moved(s.Name, s.Name+": "+old+" -> "+s.Version+", started fresh from a handover brief: no session to resume")
	if f.Store.MkdirAll(f.VersionsDir) == nil { // as bash's `{ mkdir -p && echo > ; } || true`
		_ = f.Store.WriteLine(f.VersionsDir+"/"+s.Name, s.Version)
	}
	return nil
}

// freshLast is text's last line, as bash's ${text##*$'\n'} gives it.
func freshLast(text string) string {
	return text[strings.LastIndex(text, "\n")+1:]
}
