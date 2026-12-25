package main

import (
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/guard"
)

// guardUsage starts the line a run with the wrong arguments dies with.
const guardUsage = "_guard takes merge or other, then the plugin root"

// The words the first argument takes: whether the call says merge, as the hook's fast path decides.
const (
	guardSaysMerge = "merge"
	guardSaysOther = "other"
)

// guardArgs is how many arguments _guard takes.
const guardArgs = 2

// guardWrongArgs is the exit for the wrong arguments: neither a pass nor an answer the hook's wrapper
// reads, so it refuses by the call's words.
const guardWrongArgs = 1

// guardStdinClass is the class the check-failed line names when stdin cannot be read, as json.load's
// read raises it.
const guardStdinClass = "OSError"

// guardPanicked starts the line of a panic the entry recovers.
const guardPanicked = "merge-guard: cannot judge: the guard panicked: "

// guardIncident is the command an events.tsv line of a refusal names, as record writes it.
const guardIncident = "incident"

func init() {
	// hooks/merge-guard.sh runs it with no frame on every Bash and Monitor call, the hook's call on stdin.
	register("_guard", entry{run: func(c *call) int { return guardEntry(c, guard.Rules()) }})
}

// guardEntry is the _guard entry: _guard merge|other <plugin root>, the hook's call on stdin. It reads
// stdin whole through guardInput and guard.ReadCall, and answers with guard.Run's code over rules, its
// message on stderr: RunPass, RunRefused or RunCannotJudge. The agent's name is SWARM_AGENT and its board
// SWARM_PROJECT, both read through agentenv's constants, and the version is guardVersion's under the
// plugin root. A rule's refusal appends its incident line through guardRecord. The wrong arguments
// exit guardWrongArgs with one line, and a panic anywhere RunCannotJudge with one line, never Go's own
// exit 2, which the wrapper would read as a refusal of its own.
func guardEntry(c *call, rules []guard.Rule) (code int) {
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintln(c.stderr, guardPanicked+strings.Join(strings.Fields(fmt.Sprint(r)), " "))
			code = guard.RunCannotJudge
		}
	}()
	if len(c.args) != guardArgs || (c.args[0] != guardSaysMerge && c.args[0] != guardSaysOther) {
		return c.die(guardWrongArgs, guardUsage+", and was given "+fmt.Sprintf("%q", c.args))
	}
	read, err := guardRead(c)
	v := guard.Run(read, err, c.args[0] == guardSaysMerge, rules, guard.RunDeps{
		Repo: git.Repo{}, Store: c.store, Env: os.LookupEnv, UserHome: guardUserHome,
		Agent: os.Getenv(agentenv.SwarmAgent), Board: os.Getenv(agentenv.SwarmProject),
		Version: guardVersion(c.store, c.args[1]), StopNumbers: signalsStopNumbers,
		StackRefusal: func(project, branch string, words []string) (string, error) {
			return stackAllowRefusal(c, project, branch, words)
		},
	})
	if v.Message != "" {
		_, _ = fmt.Fprintln(c.stderr, v.Message)
	}
	guardRecord(c, v)
	return v.Code
}

// guardRead is the hook's call from stdin, read whole, or the error the check-failed line names. A
// call with no cwd is in the folder the binary runs in, made physical, as os.getcwd gives it, and a
// relative cwd is under that folder, as os.path.realpath reads it.
func guardRead(c *call) (guard.CallRead, error) {
	data, err := io.ReadAll(c.stdin)
	if err != nil {
		return guard.CallRead{}, &guard.CallError{Class: guardStdinClass, Detail: "cannot read the call: " + err.Error()}
	}
	v, err := guardInput(data)
	if err != nil {
		return guard.CallRead{}, err
	}
	// The store's read, as the layer check keeps the os call that reads the folder out of wiring.
	getwd := func() (string, error) { return c.store.RealPath(".") }
	read, err := guard.ReadCall(v, getwd)
	if err != nil || filepath.IsAbs(read.Cwd) {
		return read, err
	}
	dir, err := getwd()
	if err != nil {
		return guard.CallRead{}, &guard.CallError{Class: guard.CallFileNotFoundError, Detail: "cannot read the folder the hook runs in: " + err.Error()}
	}
	// Not cleaned: Run makes it physical one part at a time, so a .. after a symlink goes up from where
	// it leads.
	read.Cwd = dir + "/" + read.Cwd
	return read, nil
}

// guardRecord appends v's incident line, when it has one, through events.NewVersioned, which writes
// the five fields and leaves out the checkout the tests run from. A failed append changes no verdict:
// its error and its left-out warnings are dropped, as record's catch drops them.
func guardRecord(c *call, v guard.RunVerdict) {
	if v.Outcome == "" || v.LogDir == "" {
		return
	}
	_ = events.NewVersioned(c.store, v.LogDir, v.Version, io.Discard).Append(clock.Real(), guardIncident, "", v.Outcome, v.Tail...)
}

// guardUserHome is the home folder of the user name names, the current user's for "", and false for
// a user os/user does not know.
func guardUserHome(name string) (string, bool) {
	var u *user.User
	var err error
	if name == "" {
		u, err = user.Current()
	} else {
		u, err = user.Lookup(name)
	}
	if err != nil {
		return "", false
	}
	return u.HomeDir, true
}
