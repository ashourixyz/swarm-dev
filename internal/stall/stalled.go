package stall

// This file holds the stall verdict a wait --stall ends on, rule for rule with bin/lib/agents.sh:
//   - AgentStalled is agent_stalled: whether a story's builder has shown no sign of life for
//     stall_minutes, and its line.
//   - Reads is stall_reads: the three reads agent_stalled makes once the rest looks stalled.
//   - Activity is wait_activity: those reads, when the agent made no progress during the wait.
//   - StalledState is stalled_state: the two lines a wait ends on when its agent stalled.
//
// cmd/swarm/stall_reads.go fills Stalled's funcs from the adapters, for its _stall-reads and _wait-activity
// entries and for the wait (cmd/swarm/wait.go), which asks AgentStalled and Activity in process.

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/testrun"
)

// stalledPRs is a story's PR URL in its prs field, as agent_stalled's grep -o finds it: leftmost-longest,
// as grep matches.
var stalledPRs = func() *regexp.Regexp {
	re := regexp.MustCompile(`https://github.com/[^] ,"]*/pull/[0-9]*`)
	re.Longest()
	return re
}()

// stalledEpoch is a sign Activity compares with the wait's start: decimal digits only, as wait_activity's
// ^[0-9]+$ has it.
var stalledEpoch = regexp.MustCompile(`^[0-9]+$`)

// stalledPRsCol is the column of a story row (story_rows) that holds the story's prs field.
const stalledPRsCol = 3

// stalledGHArgs are what follow `gh pr view <url>` in agent_stalled's read of a PR's last update.
var stalledGHArgs = []string{"--json", "updatedAt", "-q", ".updatedAt"}

// The words of the reads' line, in the order Reads prints them and Activity joins them.
const (
	stalledBg   = "bg"
	stalledTest = "test"
	stalledSign = "sign"
)

// stalledNone is Activity's word when none of the reads is on.
const stalledNone = "none"

// stalledReadsAllOff is the reads AgentStalled prints after its minutes: each read 0 to get there.
const stalledReadsAllOff = stalledBg + "=0 " + stalledTest + "=0 " + stalledSign + "=0"

// stalledStateLine is the first line of StalledState, around its minutes.
const (
	stalledStatePrefix = "stalled: working "
	stalledStateSuffix = " min with no commit, edit, own work in the session log or PR update"
)

// Stalled is what AgentStalled, Reads and Activity read. Each func is a read a caller fills from the
// adapters (wait-agent-stall-wire), under the bounds the bash gives each call.
type Stalled struct {
	Store  iface.Store       // reads Events
	Runner iface.AgentRunner // bgtasks' FileHeld and testrun's Processes
	Host   iface.CodeHost    // each PR's updatedAt
	Events string            // events.tsv, read fresh for each age
	// Stories are the story rows (story_rows): slug, agent name, status and prs.
	Stories      [][]string
	StallMinutes int           // stall_minutes
	GHBound      time.Duration // each gh call's bound (WAIT_GH_SECONDS)
	Now          func() time.Time
	// Session is the agent's session log lines (its agents.tsv session), nil with none.
	Session func(name string) []string
	// Newest is the agent's newest own work across its session log and its subagents' logs
	// (session_mtime), epoch seconds, and false with none.
	Newest func(name string) (int64, bool)
	// WorkTime is the story's worktree's last commit or edit (story_work_time), epoch seconds, or "".
	WorkTime func(slug string) string
	// ProcessInfo is herdr's process info for a pane (herdr pane process-info), or "" when it fails.
	ProcessInfo func(target string) string
	// SignHeld is sign_held: the builder's worktree holds work its signer cannot sign and its own age
	// (minutes, "" with no sign) is under the cap. Signing's verdict, the lock and its incidents are its own.
	SignHeld func(name, slug, age string) bool
}

// AgentStalled is agent_stalled: when name builds a story (StoryFor) and its age, counting since (the
// wait's start), its worktree's last commit or edit and its newest own work, is stall_minutes or more,
// it asks, in this order and only while the rest still looks stalled, whether pane target runs a test
// suite, whether its session waits on a background task, and each PR's updatedAt under GHBound. Last,
// with the builder's own age (since left out), whether its signer holds it. With none of them, it gives
// `<minutes> bg=0 test=0 sign=0` and true; otherwise "" and false.
func (s Stalled) AgentStalled(name, since, target string) (string, bool) {
	slug := StoryFor(name, s.Stories)
	if slug == "" {
		return "", false
	}
	ct, sl := s.WorkTime(slug), s.stalledNewest(name)
	if _, ok := s.stalledPast(slug, name, since, ct, sl); !ok {
		return "", false
	}
	if s.stalledTesting(target) || s.stalledBackground(name) {
		return "", false
	}
	signs := append([]string{ct, sl}, s.stalledUpdates(slug)...)
	age, ok := s.stalledPast(slug, name, append([]string{since}, signs...)...)
	if !ok {
		return "", false
	}
	// The builder's own age, with the wait's start left out: that start keeps age under the wait's
	// length, and a 60-minute wait would hold a builder quiet for a day.
	if s.SignHeld(name, slug, s.stalledAge(slug, name, signs...)) {
		return "", false
	}
	return age + " " + stalledReadsAllOff, true
}

// Reads is stall_reads: `bg=0|1 test=0|1 sign=0|1`, read fresh: name's session waits on a background
// task, pane target runs a test suite, and, only for an agent with a story, its signer holds its work at
// the builder's own age from its worktree and session log. No PR is asked, so no gh call.
func (s Stalled) Reads(name, target string) string {
	bg, test, sign := s.stalledBackground(name), s.stalledTesting(target), false
	if slug := StoryFor(name, s.Stories); slug != "" {
		sign = s.SignHeld(name, slug, s.stalledAge(slug, name, s.WorkTime(slug), s.stalledNewest(name)))
	}
	return stalledBg + "=" + stalledBit(bg) + " " + stalledTest + "=" + stalledBit(test) + " " + stalledSign + "=" + stalledBit(sign)
}

// Activity is wait_activity: "" when name made progress since since (epoch seconds, when the wait
// began; a sign in that same second counts), by its story's worktree or its newest own work. Otherwise
// `activity=` and the Reads that are 1, comma-joined, or none.
func (s Stalled) Activity(name, target string, since int64) string {
	ct := ""
	if slug := StoryFor(name, s.Stories); slug != "" {
		ct = s.WorkTime(slug)
	}
	for _, t := range []string{ct, s.stalledNewest(name)} {
		if !stalledEpoch.MatchString(t) {
			continue
		}
		if n, err := strconv.ParseInt(t, 10, 64); err != nil || n >= since {
			return "" // the wait's own second counts: a sign then is progress
		}
	}
	var on []string
	for r := range strings.FieldsSeq(s.Reads(name, target)) {
		if k, v, _ := strings.Cut(r, "="); v != "0" {
			on = append(on, k)
		}
	}
	if len(on) == 0 {
		return "activity=" + stalledNone
	}
	return "activity=" + strings.Join(on, ",")
}

// StalledState is stalled_state: the line `stalled: working <min> min ...` from AgentStalled's output,
// then, when it has them, its reads on a second line.
func StalledState(out string) string {
	minutes, reads, more := strings.Cut(out, " ")
	line := stalledStatePrefix + minutes + stalledStateSuffix
	if !more {
		return line
	}
	return line + "\n" + reads
}

// stalledAge is Age over events.tsv, read now, and signs: the minutes, or "" with no sign or one Age
// cannot count, as stall_py age prints nothing then.
func (s Stalled) stalledAge(slug, name string, signs ...string) string {
	age, ok, err := Age(LastSeen(s.Store, s.Events), slug, name, signs, s.Now())
	if err != nil || !ok {
		return ""
	}
	return age
}

// stalledPast is stalledAge and true when it is stall_minutes or more.
func (s Stalled) stalledPast(slug, name string, signs ...string) (string, bool) {
	age := s.stalledAge(slug, name, signs...)
	n, err := strconv.Atoi(age)
	return age, err == nil && n >= s.StallMinutes
}

// stalledNewest is Newest as session_mtime prints it: epoch seconds, or "" with none.
func (s Stalled) stalledNewest(name string) string {
	if t, ok := s.Newest(name); ok {
		return strconv.FormatInt(t, 10)
	}
	return ""
}

// stalledTesting is test_running: pane target runs a test suite, at any age.
func (s Stalled) stalledTesting(target string) bool {
	return testrun.Running(s.ProcessInfo(target), s.Runner)
}

// stalledBackground is bg_running: name's session waits on a background task whose process still runs,
// launched less than TestRunStalls times stall_minutes ago. A log it cannot read is none.
func (s Stalled) stalledBackground(name string) bool {
	tasks, err := bgtasks.Scan(s.Session(name))
	if err != nil {
		return false
	}
	now := float64(s.Now().UnixNano()) / float64(time.Second)
	running, err := tasks.Running(strconv.Itoa(s.StallMinutes), "", now, s.Runner)
	return err == nil && running
}

// stalledUpdates is each of slug's PRs' updatedAt, as gh prints it with its newlines cut; a read that
// fails or runs past GHBound gives what gh wrote, which is nothing.
func (s Stalled) stalledUpdates(slug string) []string {
	var out []string
	for _, url := range stalledPRsOf(slug, s.Stories) {
		ctx, cancel := context.WithTimeout(context.Background(), s.GHBound)
		res := s.Host.Run(ctx, append([]string{"pr", "view", url}, stalledGHArgs...)...)
		cancel()
		out = append(out, strings.TrimRight(string(res.Stdout), "\n"))
	}
	return out
}

// stalledPRsOf is the PR URLs in slug's prs field, in its first row.
func stalledPRsOf(slug string, stories [][]string) []string {
	for _, r := range stories {
		if r[storySlug] != slug {
			continue
		}
		if len(r) <= stalledPRsCol {
			return nil
		}
		return stalledPRs.FindAllString(r[stalledPRsCol], -1)
	}
	return nil
}

// stalledBit is a read as stall_reads words it.
func stalledBit(on bool) string {
	if on {
		return "1"
	}
	return "0"
}
