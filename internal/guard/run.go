package guard

// run.go is the hook's main() (hooks/merge-guard.sh): the guard's verdict on one hook call, from the
// call's read to what a refusal's events.tsv line holds. The wiring reads the call, the session and
// the plugin's version, and writes the line.

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The exits Run answers with, as the hook's wrapper reads them.
const (
	RunPass        = 0 // the call goes ahead
	RunRefused     = 2 // the call is refused, and Claude Code shows the model the message
	RunCannotJudge = 3 // the guard cannot judge the call, and the wrapper refuses it by its words
)

// runCannot starts the line of a RunCannotJudge.
const runCannot = "merge-guard: cannot judge: "

// runFailed is the hook's line for a call that says merge when the check failed, the class in its %s.
const runFailed = "merge-guard: the check failed (%s), so a call that says merge is refused"

// runNoClass is the class the check-failed line names for an error that carries no Python class: the
// base class every one the Python catches has.
const runNoClass = "Exception"

// runBoardConfig is the file that makes a folder a board, as agent_board reads it.
const runBoardConfig = ".claude/swarm/config"

// runFieldKey is what a key of the hook's FIELD is made of.
const runFieldKey = "abcdefghijklmnopqrstuvwxyz_"

// RunDeps is what Run reads beyond the call, which the wiring fills from the process.
type RunDeps struct {
	Repo     iface.Repo
	Store    iface.Store
	Env      func(string) (string, bool) // the session's environment, as os.LookupEnv reads it
	UserHome func(string) (string, bool) // a user's home folder by name, the current user's for ""; false for no such user
	Agent    string                      // the agent's name, as its session names it; "" in the lead's session
	Board    string                      // the board that started the agent, as its session names it; "" when unset
	Version  string                      // the plugin's version as version_field reads it, before FIELD
	// StopNumbers and StackRefusal pass to Call as they are.
	StopNumbers  []int
	StackRefusal func(project, branch string, words []string) (string, error)
}

// RunVerdict is Run's answer. Outcome, LogDir, Tail and Version are set only for a rule's refusal,
// which the wiring logs as an incident line.
type RunVerdict struct {
	Code    int      // RunPass, RunRefused or RunCannotJudge
	Message string   // the text for stderr, "" for a pass
	Outcome string   // the line's outcome: <kind>: <form>
	LogDir  string   // the folder whose events.tsv takes the line; "" when record would write none
	Tail    []string // AgentFields' slug= and role=, each FIELD takes
	Version string   // the version, when FIELD takes version=<it>; "" for none
}

// runRefusal is a rule's refusal: Blocked, or Unsafe.
type runRefusal interface {
	error
	Kind() string
	Form() string
}

// Run is main(), in its order. readErr is ReadCall's error, or guardInput's before it: it refuses only
// a call that says merge, with the check-failed line naming its PyClass. Then the project, looked up
// from read's cwd made physical and then from its main checkout, and when that finds none, from each
// folder a cd of the call moves to (runProject); the cwd is an absolute path, as the wiring puts a
// relative one under the folder it runs in. Outside every project, an agent's
// call whose Board is an absolute path holding runBoardConfig is read through that board made
// physical, with StoriesOnly set (agent_board). Outside one otherwise, or for a command that is no
// string, it passes, even a call that says merge.
//
// Then Ready: a list that lacks a required rule cannot judge. Then each fail-closed rule, under
// StoriesOnly only one that sets it, and then each fail-open rule, in rules' order. A fail-closed rule's
// Blocked or Unsafe refuses, and any other error ends the run as readErr does. A fail-open rule's Unsafe
// refuses, and any other error, Blocked among them, passes the call, as main()'s catch around guard does.
// A git cut short by gitBound, anywhere from the lookup on, cannot judge.
//
// A refusal's line goes to the project's main checkout, else the project, with AgentFields and the
// version each kept only when FIELD takes it, as record writes it.
func Run(read CallRead, readErr error, saysMerge bool, rules []Rule, deps RunDeps) RunVerdict {
	if readErr != nil {
		return runError(readErr, saysMerge)
	}
	cwd := checkoutReal(deps.Store, read.Cwd)
	project, err := runProject(read, deps, cwd)
	if err != nil {
		return runError(err, saysMerge)
	}
	storiesOnly := project == ""
	if storiesOnly {
		project = runBoard(deps)
	}
	if project == "" || !read.IsCode {
		return RunVerdict{}
	}
	if err := Ready(rules); err != nil {
		return runCannotJudge(err)
	}
	mainCheckout, err := checkoutMainCheckout(deps.Repo, deps.Store, project)
	if errors.Is(err, ErrGitBound) {
		return runCannotJudge(err)
	}
	mainCheckout = cmp.Or(mainCheckout, project)
	logDir := mainCheckout
	if err != nil {
		logDir = "" // record's main_checkout raised, and its catch writes no line
	}
	c := Call{
		Code: read.Code, Cwd: cwd, Project: project, MainCheckout: mainCheckout, Agent: deps.Agent != "",
		Env: deps.Env, UserHome: deps.UserHome, Repo: deps.Repo, Store: deps.Store, Board: deps.Board,
		StoriesOnly: storiesOnly, StopNumbers: deps.StopNumbers, StackRefusal: deps.StackRefusal,
	}
	v := runRules(c, rules, saysMerge)
	if v.Outcome != "" && logDir != "" {
		v.LogDir = logDir
		v.Tail = runKept(AgentFields(deps.Store, logDir, deps.Agent))
		if runField("version=" + deps.Version) {
			v.Version = deps.Version
		}
	}
	return v
}

// runProject is the project the call runs in: the one cwd is in, else the first a cd of the call moves
// it into, as the lose-work walk reads its cds, so a cd into a project's main checkout counts as being
// there; "" for none.
func runProject(read CallRead, deps RunDeps, cwd string) (string, error) {
	project, err := checkoutProject(deps.Repo, deps.Store, cwd)
	if err != nil || project != "" || !read.IsCode {
		return project, err
	}
	call := Call{Code: read.Code, Cwd: cwd, Env: deps.Env, UserHome: deps.UserHome, Store: deps.Store}
	for _, d := range lossrulesReached(call) {
		if project, err = checkoutProject(deps.Repo, deps.Store, d); err != nil || project != "" {
			return project, err
		}
	}
	return "", nil
}

// runRules runs the fail-closed rules, under StoriesOnly only those that set it, then the fail-open
// ones, and gives the answer of the first that ends the run, or a pass.
func runRules(c Call, rules []Rule, saysMerge bool) RunVerdict {
	for _, closed := range []bool{true, false} {
		for _, r := range rules {
			if r.FailClosed != closed || (closed && c.StoriesOnly && !r.StoriesOnly) {
				continue
			}
			if v, done := runChecked(r.Check(c), closed, saysMerge); done {
				return v
			}
		}
	}
	return RunVerdict{}
}

// runChecked is the answer to one rule's err, and whether it ends the run.
func runChecked(err error, closed, saysMerge bool) (RunVerdict, bool) {
	if err == nil {
		return RunVerdict{}, false
	}
	if errors.Is(err, ErrGitBound) {
		return runCannotJudge(err), true
	}
	var unsafe *Unsafe
	if errors.As(err, &unsafe) {
		return runRefused(unsafe), true
	}
	var blocked *Blocked
	if closed && errors.As(err, &blocked) {
		return runRefused(blocked), true
	}
	if closed {
		return runError(err, saysMerge), true
	}
	return RunVerdict{}, true
}

// runRefused is the answer to a rule's refusal r: its message, and the outcome its line logs.
func runRefused(r runRefusal) RunVerdict {
	return RunVerdict{Code: RunRefused, Message: r.Error(), Outcome: r.Kind() + ": " + r.Form()}
}

// runError is main()'s catch-all: a git cut short cannot judge, a call that says merge is refused with
// the line naming err's class, and any other call passes.
func runError(err error, saysMerge bool) RunVerdict {
	if errors.Is(err, ErrGitBound) {
		return runCannotJudge(err)
	}
	if !saysMerge {
		return RunVerdict{}
	}
	class := runNoClass
	var classed interface{ PyClass() string }
	if errors.As(err, &classed) {
		class = classed.PyClass()
	}
	return RunVerdict{Code: RunRefused, Message: fmt.Sprintf(runFailed, class)}
}

// runCannotJudge is the answer when the guard cannot judge, its line naming why.
func runCannotJudge(err error) RunVerdict {
	return RunVerdict{Code: RunCannotJudge, Message: runCannot + err.Error()}
}

// runBoard is agent_board: deps.Board made physical, for an agent's call, when it is an absolute path
// and runBoardConfig under it is a file, its symlinks followed; "" otherwise.
func runBoard(deps RunDeps) string {
	if deps.Agent == "" || !path.IsAbs(deps.Board) {
		return ""
	}
	info, err := deps.Store.Stat(checkoutJoin(deps.Board, runBoardConfig))
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return checkoutReal(deps.Store, deps.Board)
}

// runKept is fields less each that FIELD does not take.
func runKept(fields []string) []string {
	var kept []string
	for _, f := range fields {
		if runField(f) {
			kept = append(kept, f)
		}
	}
	return kept
}

// runField is the hook's FIELD.fullmatch: a key of a-z and _, then =, then a value of one or more
// characters, none of them space as Python's \S reads it (PySpace).
func runField(f string) bool {
	key, value, ok := strings.Cut(f, "=")
	return ok && key != "" && strings.Trim(key, runFieldKey) == "" && value != "" && !strings.ContainsFunc(value, PySpace)
}
