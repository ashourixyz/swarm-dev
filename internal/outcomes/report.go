package outcomes

// report.go is swarm.sh outcomes [--since YYYY-MM-DD]: one TSV row per builder agent in agents.tsv,
// joining what the logs already hold, then the recurring block. internal/outcomesrows reads the rows,
// Meta adds each story's kind, risk, PRs and epic, and internal/outcomesjoin joins them with
// findings.tsv, events.tsv, the board's history and gh. outcomesjoin's Header names the columns,
// and its package says how each is worked out.
//
// A finding goes to the latest build on its PR that started on or before its day, so builds sharing
// a PR never count it twice. Each events.tsv line goes to one build: an escalation step to the
// escalate build whose cycle was open when it was logged (by event order), any other to the build
// that started last at or before it. A build with no session log starts at 00:00 local time on its
// agents.tsv day. A build's PR is the last of the slug's PRs its session log names, so each attempt
// keeps its own; with no log, the slug's PR when it has exactly one. agents.tsv cuts names at 32
// characters, so the slug is the session's worktree (its cwd's last part), read from close's copy of
// the session log once Claude Code deleted it.
//
// It writes nothing but .swarm/outcomes-prs.tsv (Meta's cache of a finished story's PRs) and the gh
// cache of finished GitHub records.

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outcomesjoin"
	"github.com/redscaresu/swarm-dev/internal/outcomesrows"
	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

// ReportUsage is outcomes' usage line.
const ReportUsage = "usage: swarm.sh outcomes [--since YYYY-MM-DD]"

// reportSinceFlag is the one flag outcomes takes.
const reportSinceFlag = "--since"

// reportNoSince is the since the rows read when there is none: every agents.tsv day is at or after it.
const reportNoSince = "0000-00-00"

// reportEscalateRole is the role whose model an escalate build runs on, which the rows pair with.
const reportEscalateRole = "escalate"

// The stops after the usage line, as bash's outcomes_report said them.
const (
	reportNoAgents   = "no agents recorded yet in "
	reportNoPolicy   = "outcomes: swarm.sh policy escalate could not be read (see above)"
	reportNoLogs     = "outcomes: reading the logs failed"
	reportJoinPrefix = "outcomes: "
	reportLinePrefix = "swarm: " // the start of each line Report itself writes to Stderr
	// reportRowsPrefix starts the line naming why the rows failed, as bash's _outcomes-rows run said it.
	reportRowsPrefix = "_outcomes-rows: "
)

// ReportIn is what Report reads. The paths and lists are bash's, as binary_run's frame hands them.
type ReportIn struct {
	Args  []string // the command's arguments
	Store iface.Store
	Repo  iface.Repo
	// Host gives the gh that runs in a folder, as `(cd <dir> && gh ...)` does; "" is the cwd.
	Host func(dir string) iface.CodeHost
	// Board, ProjectDir and ReposDir are bash's BOARD, PROJECT_DIR and REPOS_DIR.
	Board, ProjectDir, ReposDir string
	// The logs: agents.tsv, events.tsv, findings.tsv, Claude Code's projects folder and the folder
	// of session logs close keeps.
	AgentsLog, EventsLog, FindingsLog, ClaudeProjects, SessionsDir string
	// BuilderRoles and FindingReviewers are bash's BUILDER_ROLES and FINDING_REVIEWERS, space-separated.
	BuilderRoles, FindingReviewers string
	// Policy is the settings policy escalate reads.
	Policy policy.Settings
	// Backlog is the backlog conductor's name, read only once the rows are made.
	Backlog func() (string, error)
	// GHCache is bash's GH_CACHE: the gh cache's folder, and empty turns both caches off.
	GHCache string
	// Fresh is flow --no-cache's GH_FRESH: no cached line is read.
	Fresh bool
	// ReworkSince is SWARM_REWORK_SINCE, flow's --since: when set, it bounds rework's gh search in
	// place of outcomes' own --since.
	ReworkSince string
	// Loc is the local zone, where a build with no session log starts at 00:00 on its day.
	Loc    *time.Location
	Stderr io.Writer
	// Merged, when set, is MetaIn's Merged: it gets each story's merged PRs' lines, and a cache line
	// with no merged field is read from gh again.
	Merged func(slug, lines string)
}

// Report is outcomes: the header and one line per build (rows), then the recurring block after a
// blank line, or "" when no kind recurs (block). Its error is the run's stop, to print after
// "swarm: " with exit 1: the usage line for any arguments but none or `--since YYYY-MM-DD` (more
// after them are ignored, and an empty first one is none, as bash read them), no agents.tsv, policy
// escalate failing, the rows failing, a story on the board whose kind cannot be read, or the join
// failing. With the join's error, rows and block hold what it made before it failed, which bash
// printed before it stopped.
func Report(in ReportIn) (rows, block string, err error) {
	since, ok := reportSince(in.Args)
	if !ok {
		return "", "", errors.New(ReportUsage)
	}
	if !in.Store.IsFile(in.AgentsLog) {
		return "", "", errors.New(reportNoAgents + in.AgentsLog)
	}
	model, err := reportModel(in)
	if err != nil {
		return "", "", err
	}
	built, err := reportRows(in, model, since)
	if err != nil {
		return "", "", err
	}
	meta, err := Meta(built, reportMetaIn(in))
	if err != nil {
		return "", "", errors.New(reportJoinPrefix + err.Error())
	}
	backlog, err := in.Backlog()
	if err != nil {
		return "", "", errors.New(reportJoinPrefix + err.Error())
	}
	var out, rest bytes.Buffer
	j := reportJoin(in, built, meta, since)
	j.Backlog, j.Stdout, j.Block = backlog, &out, &rest
	if err := j.Run(outcomesjoin.Paths{Findings: in.FindingsLog, Board: in.Board, Events: in.EventsLog}); err != nil {
		return out.String(), rest.String(), errors.New(reportJoinPrefix + err.Error())
	}
	return out.String(), rest.String(), nil
}

// reportSince is the --since day, "" for none, and whether the arguments are outcomes' own:
// `[[ -z $1 || ( $1 == --since && $2 =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ) ]]`.
func reportSince(args []string) (string, bool) {
	if len(args) == 0 || args[0] == "" {
		return "", true
	}
	if args[0] != reportSinceFlag || len(args) < 2 || !reportDay(args[1]) {
		return "", false
	}
	return args[1], true
}

// reportDay reports whether s is four digits, a dash, two digits, a dash and two digits.
func reportDay(s string) bool {
	const layout = "0000-00-00"
	if len(s) != len(layout) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if layout[i] == '-' {
			if s[i] != '-' {
				return false
			}
		} else if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// reportModel is the escalate role's model, the second word of policy escalate's line, as
// `read -r _ esc _` took it. A policy that fails writes its line to Stderr first.
func reportModel(in ReportIn) (string, error) {
	line, err := policy.Line(reportEscalateRole, in.Policy)
	if err != nil {
		_, _ = io.WriteString(in.Stderr, reportLinePrefix+err.Error()+"\n")
		return "", errors.New(reportNoPolicy)
	}
	if f := strings.Fields(line); len(f) > 1 {
		return f[1], nil
	}
	return "", nil
}

// reportRows is the rows as text, a line each with no newline after the last, as $( ) left
// _outcomes-rows' output. A read that fails writes its error to Stderr first.
func reportRows(in ReportIn, model, since string) (string, error) {
	r := outcomesrows.Reader{
		Logs:  outcomesrows.Logs{Logs: report.Logs{Store: in.Store}},
		Rules: outcomesrows.Rules{EscalateModel: model, Loc: in.Loc},
	}
	if since == "" {
		since = reportNoSince
	}
	p := outcomesrows.Paths{Agents: in.AgentsLog, Events: in.EventsLog, Projects: in.ClaudeProjects, Archive: in.SessionsDir}
	rows, err := r.Rows(p, since, strings.Fields(in.BuilderRoles)) // outcome-scan: ok outcomes' arguments, not a row of events.tsv
	if err != nil {
		_, _ = io.WriteString(in.Stderr, reportLinePrefix+reportRowsPrefix+err.Error()+"\n")
		return "", errors.New(reportNoLogs)
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n"), nil
}

// reportMetaIn is Meta's input: each story read through storytext.Text, and gh run in its repo.
func reportMetaIn(in ReportIn) MetaIn {
	return MetaIn{
		Store: in.Store, Board: in.Board, ProjectDir: in.ProjectDir, ReposDir: in.ReposDir,
		Text: func(slug string) ([]byte, bool, bool) {
			text, got := storytext.Text(in.Store, in.Repo, in.Board, slug)
			return text, got == storytext.Found, got == storytext.Failed
		},
		Host: in.Host, Cache: in.GHCache != "", Fresh: in.Fresh, Stderr: in.Stderr, Merged: in.Merged,
	}
}

// reportJoin is the join over the rows and meta: rework's search bounded by ReworkSince, else since,
// the gh cache at GHCache, and the findings read with FindingReviewers.
func reportJoin(in ReportIn, rows, meta, since string) outcomesjoin.Join {
	if in.ReworkSince != "" {
		since = in.ReworkSince
	}
	dir := in.GHCache
	// FINDING_REVIEWERS is never empty, so the list always reads as set.
	reviewers := func(string) string { return in.FindingReviewers }
	return outcomesjoin.Join{
		Store: in.Store,
		Repo:  in.Repo,
		Rework: outcomesjoin.Rework{
			// Outcomes runs before flow makes its gh state file, so this GH shares no limit through one.
			GH:       &report.GH{Host: in.Host(""), Store: in.Store},
			Cache:    ghcache.Cache{Store: in.Store, Dir: &dir},
			Findings: report.Findings{Store: in.Store, Getenv: reviewers},
		},
		Meta: meta, Rows: rows, Since: since, Stderr: in.Stderr,
	}
}
