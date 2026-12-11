package flow

// flow.go is swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]:
// the project's numbers, one section per marker bin/sections/flow/<name> in name order, each under
// `## <name>`, through sections.RunFlow. Each section's file under internal/sections says what it
// counts. Before the sections run, Report builds what they read: outcomes' rows (outcomes.Report, run
// in this process), the calling session as lead when run inside herdr, and Context's arguments and
// environment.
//
// flow writes nothing but its gh calls' lines in .swarm/gh-calls.tsv (bin/gh-shim's log), the gh
// cache of finished GitHub records (--no-cache reads none of them from the cache, and writes what gh
// answers over them), outcomes' .swarm/outcomes-prs.tsv, the PR heads merge_ins fetches, the trees and
// blobs its git merge-tree writes into each repo, and the gh state file, which it removes again.
// SWARM_FLOW_SECTIONS (section names, space-separated) runs those alone, as the tests do.

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outcomes"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// Usage is flow's usage line, the stop for every bad flag or date.
const Usage = "usage: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]"

// The flags flow takes.
const (
	flowSinceFlag   = "--since"
	flowUntilFlag   = "--until"
	flowEpicFlag    = "--epic"
	flowNoCacheFlag = "--no-cache"
)

// The window when a bound is not given: every date is at or after flowNoSince, and at or before
// flowNoUntil.
const (
	flowNoSince = "0000-00-00"
	flowNoUntil = "9999-12-30"
)

// flowFreshOn is SWARM_GH_FRESH's value under --no-cache; off, it is empty.
const flowFreshOn = "1"

// The environment Report reads.
const (
	flowEnvHerdr    = "HERDR_ENV"           // 1 inside a herdr pane
	flowEnvHerdrOn  = "1"                   // HERDR_ENV's value there
	flowEnvPane     = "HERDR_PANE_ID"       // the pane the lead's session runs in
	flowEnvSections = "SWARM_FLOW_SECTIONS" // the sections to run, in place of every marker's
	flowEnvFeatures = "SWARM_FEATURES"      // the features file, when not the project's docs/features.tsv
	flowEnvTmp      = "TMPDIR"              // where the gh state file is made
)

// flowTmpDefault is the folder the gh state file goes in when TMPDIR is unset or empty, as mktemp's.
const flowTmpDefault = "/tmp"

// flowSectionSeps are the characters SWARM_FLOW_SECTIONS' names are split on: bash's default IFS,
// which split the names when they were an unquoted word. A comma is part of a name.
const flowSectionSeps = " \t\n"

// The stops after the usage line.
const (
	flowStop      = "flow: " // the start of every other stop
	flowNoMarkers = flowStop + "cannot list flow's markers: "
	flowNoState   = flowStop + "cannot make the gh state file under "
)

// flowMaxYear is the last year a date's next day may fall in, Python's date.max.year.
const flowMaxYear = 9999

// ReportIn is what Report reads. The paths and lists are bash's, as binary_run's frame hands them.
type ReportIn struct {
	Args []string // the command's arguments
	// Outcomes is the outcomes run flow makes for its rows, but for its Args, ReworkSince and Fresh,
	// which Report sets: no arguments, flow's --since and --no-cache.
	Outcomes outcomes.ReportIn
	// Home is the plugin root, whose bin/sections/flow/ holds the markers.
	Home string
	// The frame's paths and lists: the project, the board, repos_dir, the three logs, Claude Code's
	// projects folder, the session copies close keeps, the builder roles and the rest of the lists
	// the sections read, space-separated as bash's.
	Project, Board, ReposDir                string
	Agents, Events, Findings                string
	Projects, Archive, Roles                string
	AgentKinds, NoAgentStarts, AgentNameMax string
	FindingReviewers, GHCache               string
	// The settings goal, stall_minutes and escalate_ladder.
	Goal, StallMinutes, Ladder string
	// Backlog is the backlog conductor's name, read once the rows are made.
	Backlog func() (string, error)
	// Own is the lead's own Claude Code folder: Projects joined with its name for Project.
	Own string
	// Text is a story's text by its slug, "" when it has none (storytext.Text).
	Text func(slug string) string
	// RepoDir is the folder of a story's repo by its repo: name, or why there is none (base.RepoDir).
	RepoDir func(name string) (string, error)
	// HerdrAgents runs herdr's agent list, for the lead's session.
	HerdrAgents func() ([]byte, error)
	// StateName is the gh state file's name under TMPDIR, one no other run on the machine takes.
	StateName string
	// Getenv reads the environment, and Setenv sets it for the sections, which read some of it
	// through the process (the gh cache's SWARM_GH_CACHE and SWARM_GH_FRESH).
	Getenv func(string) string
	Setenv func(key, value string) error
	// What the sections run with.
	Stdout, Stderr io.Writer
	Host           iface.CodeHost
	Store          iface.Store
	Repo           iface.Repo
}

// flowFlags are flow's flags as given; since and until are "" when not given.
type flowFlags struct {
	since, until, epic string
	fresh              bool
}

// Report is swarm.sh flow. It returns the run's exit code, sections.RunFlow's (1 when a section
// failed, else 0), or an error that stops the run before any section: the usage line for a bad flag
// or date, outcomes' own stop, no backlog conductor's name, markers that cannot be listed, or a gh
// state file that cannot be made. Each stop is to print after "swarm: " with exit 1.
//
// The rows are outcomes' rows and recurring block, its trailing newlines cut, when agents.tsv is a
// file, else none. The lead is herdr's session for HERDR_PANE_ID when HERDR_ENV is 1. The sections
// are SWARM_FLOW_SECTIONS' names, or every marker's. Before they run, Report makes the gh state file,
// empty, under TMPDIR and sets each value of Context's environment; it removes the file when the run
// ends, failed or not.
func Report(in ReportIn) (int, error) {
	fl, ok := flowParse(in.Args)
	if !ok {
		return 0, errors.New(Usage)
	}
	fresh := ""
	if fl.fresh {
		fresh = flowFreshOn
	}
	// outcomes' gh cache reads SWARM_GH_FRESH from the process, as bash set it on outcomes' run.
	if err := in.Setenv(contextEnvGHFresh, fresh); err != nil {
		return 0, errors.New(flowStop + err.Error())
	}
	rows := ""
	if in.Store.IsFile(in.Agents) {
		o := in.Outcomes
		o.Args, o.ReworkSince, o.Fresh = nil, fl.since, fl.fresh
		r, block, err := outcomes.Report(o)
		if err != nil {
			return 0, err
		}
		rows = strings.TrimRight(r+block, "\n")
	}
	lead := flowLead(in)
	backlog, err := in.Backlog()
	if err != nil {
		return 0, errors.New(flowStop + err.Error())
	}
	names, err := sections.FlowNames(in.Store, in.Home, strings.FieldsFunc(in.Getenv(flowEnvSections), flowSectionSep))
	if err != nil {
		return 0, errors.New(flowNoMarkers + err.Error())
	}
	dir := in.Getenv(flowEnvTmp)
	if dir == "" {
		dir = flowTmpDefault
	}
	state := dir + "/" + in.StateName
	if err := in.Store.CreateExclusive(state, nil); err != nil {
		return 0, errors.New(flowNoState + dir + ": " + err.Error())
	}
	// Removed whatever the run does, as bash's rm -f after the runner: a failed remove changes nothing.
	defer func() { _ = in.Store.Remove(state) }()
	args, env := Context(Given{
		Rows: rows, Since: flowOr(fl.since, flowNoSince), Until: flowOr(fl.until, flowNoUntil), Epic: fl.epic,
		Lead: lead, Agents: in.Agents, Events: in.Events, Findings: in.Findings,
		Features: in.Getenv(flowEnvFeatures), Project: in.Project, Roles: in.Roles,
		Projects: in.Projects, Archive: in.Archive, Own: in.Own,
		Board: in.Board, BacklogConductor: backlog, ReposDir: in.ReposDir, Ladder: in.Ladder,
		AgentKinds: in.AgentKinds, NoAgentStarts: in.NoAgentStarts, AgentNameMax: in.AgentNameMax,
		FindingReviewers: in.FindingReviewers, GHCache: in.GHCache, GHFresh: fresh,
		Goal: in.Goal, StallMinutes: in.StallMinutes, GHState: state,
		Text: in.Text, RepoDir: in.RepoDir,
	})
	for _, f := range env {
		if err := in.Setenv(f.Key, f.Value); err != nil {
			return 0, errors.New(flowStop + err.Error())
		}
	}
	return sections.RunFlow(names, sections.Input{Args: args, Getenv: in.Getenv, Stdout: in.Stdout,
		Stderr: in.Stderr, Host: in.Host, Store: in.Store, Repo: in.Repo}), nil
}

// flowParse reads flow's flags: --since and --until each take a YYYY-MM-DD that is a real date with
// a day after it, --epic takes a slug, and --no-cache stands alone. A flag given twice keeps its last
// value. Anything else, a flag with no value among them, is not ok.
func flowParse(args []string) (flowFlags, bool) {
	var fl flowFlags
	for i := 0; i < len(args); i++ {
		a, next := args[i], ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case a == flowNoCacheFlag:
			fl.fresh = true
			continue
		case a == flowSinceFlag && flowDateShaped(next):
			fl.since = next
		case a == flowUntilFlag && flowDateShaped(next):
			fl.until = next
		case a == flowEpicFlag && contextSlugShaped(next):
			fl.epic = next
		default:
			return flowFlags{}, false
		}
		i++
	}
	return fl, (fl.since == "" || flowDate(fl.since)) && (fl.until == "" || flowDate(fl.until))
}

// flowDateShaped reports whether s matches ^[0-9]{4}-[0-9]{2}-[0-9]{2}$, in ASCII.
func flowDateShaped(s string) bool {
	const shape = "0000-00-00"
	if len(s) != len(shape) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if shape[i] == '-' && s[i] != '-' || shape[i] != '-' && (s[i] < '0' || s[i] > '9') {
			return false
		}
	}
	return true
}

// flowDate reports whether a date-shaped s is a real date with a day after it, as Python's
// date.fromisoformat(s) + timedelta(days=1) took it: year 1 to 9999, a month and a day it has, and
// not 9999-12-31. time.Date moves 2026-02-30 on to March, so the date is compared back.
func flowDate(s string) bool {
	y, _ := strconv.Atoi(s[0:4])
	m, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:10])
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return y >= 1 && t.Year() == y && int(t.Month()) == m && t.Day() == d && t.AddDate(0, 0, 1).Year() <= flowMaxYear
}

// flowLead is the lead's session: herdr's session for HERDR_PANE_ID when HERDR_ENV is 1, as
// panes.SessionForPane finds it. A herdr that fails, or a list with no session for the pane, is none.
func flowLead(in ReportIn) string {
	if in.Getenv(flowEnvHerdr) != flowEnvHerdrOn {
		return ""
	}
	list, err := in.HerdrAgents()
	if err != nil {
		return ""
	}
	id, found, err := panes.SessionForPane(list, in.Getenv(flowEnvPane))
	if err != nil || !found {
		return ""
	}
	return id
}

// flowSectionSep reports whether r splits SWARM_FLOW_SECTIONS' names.
func flowSectionSep(r rune) bool { return strings.ContainsRune(flowSectionSeps, r) }

// flowOr is v, or def when v is "".
func flowOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
