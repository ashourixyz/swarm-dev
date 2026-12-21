package main

// review_brief.go is the _review-brief entry, the review agent's brief (internal/brief's ReviewBrief),
// which bash's review_brief (bin/lib/build.sh) runs in one binary_run line for review_agent, and the
// tests run as `swarm.sh _review-brief`.

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/stacked"
)

// reviewBriefEntry is the entry's name.
const reviewBriefEntry = "_review-brief"

// How many arguments _review-brief takes: <slug> <PR URL> <base> <findings file> <head>, then [round].
const (
	reviewBriefMinArgs = 5
	reviewBriefMaxArgs = 6
)

// reviewBriefRound is the round a run with no round, or an empty one, reviews, as the bash arm's ${6:-1}.
const reviewBriefRound = 1

// reviewBriefSecondsPerMinute turns MERGE_CI_SECONDS into the whole minutes the brief quotes.
const reviewBriefSecondsPerMinute = 60

// The settings the brief reads beyond brief.ReviewSettings', by their config keys.
const (
	reviewBriefMergeKey   = "merge"
	reviewBriefLadderKey  = "escalate_ladder"
	reviewBriefMinutesKey = "codex_minutes"
)

func init() {
	register(reviewBriefEntry, entry{needsFrame: true, run: reviewBriefCmd})
}

// reviewBriefCmd is `_review-brief <slug> <PR URL> <base> <findings file> <head> [round]`: the review
// agent's brief on stdout, and on stderr what it went on without (a story or an events.tsv it could not
// read, a missing rules.md); it exits 0. It writes nothing. An empty argument, other than five or six, a
// round that is no whole number, a frame field that is missing or no whole number, or a codex_minutes
// that is none while codex is off for builders, exits exitUsage with one line. A conductor that
// _story-conductor cannot name exits as that entry did, after its line, and prints no brief.
func reviewBriefCmd(c *call) int {
	in, code, msg := reviewBriefInput(c)
	if code != 0 {
		return c.die(code, msg)
	}
	if in.Conductor, code = reviewBriefConductor(c, in.Slug); code != 0 {
		return c.dieQuiet(code, reviewBriefEntry+": could not name the conductor of "+in.Slug)
	}
	in.Parents = reviewBriefParents(c, in.Slug)
	text, warn := brief.ReviewBrief(in)
	// The brief is the run's whole answer; a stream that fails to take it cannot be told so, as bash's
	// cat went on too.
	_, _ = fmt.Fprint(c.stderr, warn)
	_, _ = fmt.Fprint(c.stdout, text)
	return 0
}

// reviewBriefInput reads the arguments, the settings and the frame's fields once: the brief's input
// but its conductor and parents, or the exit code and line to die with.
func reviewBriefInput(c *call) (brief.ReviewBriefIn, int, string) {
	var in brief.ReviewBriefIn
	a := c.args
	usage := reviewBriefEntry + " takes <slug> <PR URL> <base> <findings file> <head> [round], and was given " + strconv.Quote(strings.Join(a, " "))
	if len(a) < reviewBriefMinArgs || len(a) > reviewBriefMaxArgs || slices.Contains(a[:reviewBriefMinArgs], "") {
		return in, exitUsage, usage
	}
	in.Slug, in.PR, in.Base, in.Findings, in.Head, in.Round = a[0], a[1], a[2], a[3], a[4], reviewBriefRound // outcome-scan: ok the entry's own arguments, not events.tsv's
	if len(a) == reviewBriefMaxArgs && a[5] != "" {
		n, err := strconv.Atoi(a[5])
		if err != nil {
			return in, exitUsage, reviewBriefEntry + ": the round is " + strconv.Quote(a[5]) + ", not a whole number"
		}
		in.Round = n
	}
	f := c.frame
	capRound, err := f.capRound()
	if err == nil {
		in.CIMinutes, err = f.mergeCISeconds()
	}
	if err == nil {
		in.BaseRounds, err = f.mergeBaseRounds()
	}
	if err == nil {
		in.ProjectBrief, err = f.projectBrief()
	}
	if err != nil {
		return in, exitUsage, reviewBriefEntry + ": " + err.Error()
	}
	in.CIMinutes /= reviewBriefSecondsPerMinute
	in.Frame = brief.Input{CapRound: capRound, FindingsLog: f.findingsLog, Store: c.store, Home: f.home, Project: f.project, Board: f.board, Setting: f.setting}
	in.Gates = brief.ReviewSettings(in.Frame)
	mins := f.setting(reviewBriefMinutesKey)
	// Only the bot gate quotes codex_minutes, as only bash's _review-gate bot read it.
	if in.Gates.CodexMinutes, err = strconv.Atoi(mins); err != nil && in.Gates.CodexOff() {
		return in, exitUsage, reviewBriefEntry + ": codex_minutes is not a whole number: " + strconv.Quote(mins)
	}
	in.Merge, in.Ladder = f.setting(reviewBriefMergeKey), f.setting(reviewBriefLadderKey)
	return in, 0, ""
}

// reviewBriefConductor runs the _story-conductor entry for slug in this process, as review_brief's
// `cond="$(story_conductor <slug>)"` ran it: the name it printed, and its exit code. What it says goes
// on stderr as it comes. It runs with no die or fields file, as a binary_run inside $( ) got none.
func reviewBriefConductor(c *call, slug string) (string, int) {
	var out bytes.Buffer
	sub := *c
	sub.args, sub.stdin, sub.stdout = []string{slug}, nil, &out
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	code := storyConductorCmd(&sub)
	return strings.TrimRight(out.String(), "\n"), code
}

// reviewBriefParents is the story's stacked parents (internal/stacked's Parents, on), as
// review_stack_note read them, "" for none. An events.tsv that is there but cannot be read gives "" and
// _stacked-parents' line on stderr, as bash's $( ) left the note out after that line.
func reviewBriefParents(c *call, slug string) string {
	rows, err := stackedParentsRows(c)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+stackedParentsEntry+": reading "+c.frame.eventsLog+": "+err.Error())
		return ""
	}
	return stacked.Parents(rows, slug, stacked.ParentsOn)
}
