// Package tellrounds is tell_agent's findings rounds (bin/lib/agents.sh, until tell-switch), rule for
// rule: which findings tells count as rounds (findings_told), the fields the tell's line keeps when a tell
// counts as one (tell_round_fields), the ladder's two gates on a findings tell, the top-rung hold and
// the step-up, in tell_agent's order, and its goal step. The binary's tell entry (cmd/swarm/tell.go)
// fills Deps, its Rules through tell-arms' swarm.sh arms (_review-round, which the binary's
// internal/review gives, _top-rung, _ladder-step and _findings-goal), its TopRungHold through
// internal/leadblock's Hold, in-process, and its TopRungSince and BuildStarted through internal/eventreads.
package tellrounds

import (
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The ladder step's exit codes (bin/lib/lifecycle.sh STEP_UP_PARTWAY and STEP_UP_BUSY).
const (
	roundsPartway = 4
	roundsBusy    = 5
)

const (
	// roundsFindings is the kind of tell the gates and the goal step are for.
	roundsFindings = "findings"
	// roundsTell and roundsTellFindings are the commands of the lines findings_told counts: a bare tell,
	// from logs before kinds, and a findings tell.
	roundsTell         = "tell"
	roundsTellFindings = "tell:findings"
	// roundsOK is the outcome of a tell that went.
	roundsOK = "ok"
	// roundsHerdrSent is in the outcome of a tell herdr sent but deliver_prompt did not see taken up.
	roundsHerdrSent = "herdr sent it the brief"
	// roundsTrigger starts the step-up's trigger, before STEP_UP_FINDINGS.
	roundsTrigger = "findings-"
)

// Hold is how the top-rung hold (internal/leadblock's Hold, bash's top_rung_hold) ended.
type Hold int

const (
	// Held is its 0: the story is held for the lead, with the findings in its block.
	Held Hold = iota
	// NotHeld is a refusal it said on stderr: nothing was held, and the findings go as usual.
	NotHeld
	// HoldDied is its die: a step-up, restart or hold of the story holds its lock, the story is held
	// already (escalated_from:), or the hold failed after its lead block was written. The tell is not
	// sent, whatever its text.
	HoldDied
)

// Rules are the ladder's rules a findings tell runs, each one bash function (bin/lib/lifecycle.sh
// and build.sh) that tell-arms gives a one-call arm.
type Rules interface {
	// ReviewRound is review_round <slug>: the review round a findings tell ends.
	ReviewRound(slug string) string
	// TopRung is _top-rung <slug>'s exit 0 (ladder.TopRung): its builder is on or above the ladder's top rung.
	TopRung(slug string) bool
	// TopRungSince is top_rung_since <slug> (internal/eventreads): when top-rung rounds count from.
	TopRungSince(slug string) string
	// TopRungHold is the top-rung hold of <slug> on findings round <round>: how it ended, and its die's line when
	// it died.
	TopRungHold(slug, findings string, round int) (Hold, string)
	// LadderStep is ladder_step <slug> <trigger> <findings>'s exit code.
	LadderStep(slug, trigger, findings string) int
	// FindingsGoal is findings_goal <slug> <since> <goal-file> <from>: nil when it sent the goal, else
	// its die's line.
	FindingsGoal(slug, since, goalFile, from string) error
}

// Deps is every read and write the rounds make.
type Deps struct {
	Store  iface.Store
	Events string // EVENTS_LOG's path
	// BuildStarted is build_started <slug>: when its build started, "" with none.
	BuildStarted func(slug string) string
	Rules        Rules
	// Ladder is the escalate_ladder setting; "" turns the ladder off.
	Ladder string
	// StepUpFindings is STEP_UP_FINDINGS (step_up_findings), TopRungFindings TOP_RUNG_FINDINGS
	// (top_rung_rounds).
	StepUpFindings, TopRungFindings int
	// Log is record_event's appender, and Now the time it and the goal step read.
	Log *events.Appender
	Now func() time.Time
}

// FindingsTold is findings_told <slug> [since]: how many findings tells slug has had since since, or
// since its build started (BuildStarted) when since is "". A line counts when its time is since or
// later, as strings compare (awk's >=), its command is roundsTell or roundsTellFindings, and its
// outcome, read without its tail, is roundsOK or holds roundsHerdrSent. One herdr never sent does not
// count, nor one whose reply "could not be read" with none sent: whether it went out is unknown. An
// events file that cannot be read counts 0.
func (d Deps) FindingsTold(slug, since string) int {
	if since == "" {
		since = d.BuildStarted(slug)
	}
	data, err := d.Store.ReadFile(d.Events)
	if err != nil {
		return 0
	}
	n := 0
	for l := range strings.SplitSeq(string(data), "\n") {
		r := strings.Split(l, "\t")
		if roundsCol(r, 2) != slug || r[0] < since {
			continue
		}
		if c := roundsCol(r, 1); c != roundsTell && c != roundsTellFindings {
			continue
		}
		if o := eventsoutcome.Outcome(r); o == roundsOK || strings.Contains(o, roundsHerdrSent) {
			n++
		}
	}
	return n
}

// roundsCol is row's column i, "" past its end, as awk's $(i+1) is.
func roundsCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// RoundFields is tell_round_fields: round=<round> and verdict=findings for the tell's line when round is
// set, none when it is "".
func RoundFields(round string) []string {
	if round == "" {
		return nil
	}
	return []string{"round=" + round, "verdict=findings"}
}

// Gate is how the gates end for one tell.
type Gate struct {
	// Round is TELL_ROUND: ReviewRound's for a findings tell, read before the tell counts; "" for any
	// other kind.
	Round string
	// Stop says the tell is not sent: it dies with Die, and the tell's line keeps Fields.
	Stop   bool
	Die    string
	Fields []string
}

// Gates is tell_agent's gates on a tell of kind to slug's agent name, with the findings file, in
// its order. ReviewRound is read first. On or above the top rung, the TopRungFindings-th findings
// tell since TopRungSince is held for the lead (TopRungHold): held, or a hold that died, stops the
// tell; a refusal goes on. Then, with StepUpFindings - 1 told since the build started, LadderStep
// runs: its 0 stops the tell with RoundFields, its partway and busy codes stop it, any other goes on.
func (d Deps) Gates(slug, name, kind, findings string) Gate {
	if kind != roundsFindings {
		return Gate{}
	}
	g := Gate{Round: d.Rules.ReviewRound(slug)}
	// With escalate_ladder empty no ladder rule runs: _top-rung and ladder_step return 1 at once
	// (cmd/swarm/top_rung.go, bin/lib/lifecycle.sh), so neither gate stops the tell.
	if d.Ladder == "" {
		return g
	}
	if die, stop := d.roundsTopRung(slug, name, findings); stop {
		g.Stop, g.Die = true, die
		return g
	}
	if d.FindingsTold(slug, "") < d.StepUpFindings-1 {
		return g
	}
	n := strconv.Itoa(d.StepUpFindings)
	switch d.Rules.LadderStep(slug, roundsTrigger+n, findings) {
	case 0:
		g.Stop, g.Fields = true, RoundFields(g.Round)
		g.Die = "tell: " + name + " was not told: these were findings round " + n + " of its build, so it was stepped up, with them in its handover brief; wait on it, and do not tell it again"
	case roundsPartway:
		g.Stop = true
		g.Die = "tell: " + name + " was not told: its step-up failed partway, after its builder was closed; wait --lead tells the lead, so leave it alone"
	case roundsBusy:
		g.Stop = true
		g.Die = "tell: " + name + " was not told: another step-up or a restart of it is running; wait on it, then tell it"
	}
	return g
}

// roundsTopRung is the top-rung gate: its die and true when it stops the tell.
func (d Deps) roundsTopRung(slug, name, findings string) (string, bool) {
	if !d.Rules.TopRung(slug) {
		return "", false
	}
	n := d.FindingsTold(slug, d.Rules.TopRungSince(slug)) + 1
	if n < d.TopRungFindings {
		return "", false
	}
	switch h, die := d.Rules.TopRungHold(slug, findings, n); h {
	case Held:
		return "tell: " + name + " was not told: these were findings round " + strconv.Itoa(n) + " on or above the ladder's top rung, so " + slug + " is held for the lead (held_for: top-rung, kind: lead) with them in its block; its builder and PR are kept", true
	case HoldDied:
		return die, true
	}
	return "", false
}

// GoalStep is what the goal step is given.
type GoalStep struct {
	Slug, Round string
	// File is the goal file findings_goal writes, and From who sent the tell (review or conductor).
	File, From string
	// Deliver sends the findings.
	Deliver func() error
}

// Goal is tell_agent's goal step, for a findings tell with goal on: since is read to the sub-second
// (an earlier tell's goal may share the second), then the findings go, then FindingsGoal sends the
// goal. The findings reached the builder once Deliver returns nil, so when the goal fails the
// delivery is logged as an ok tell with round= and verdict=findings (outcomes and the stall rule
// count only ok ones), before the tell's line for the failure, which the caller writes. That line goes in
// as record_event's does: an append that fails is let go.
func (d Deps) Goal(s GoalStep) error {
	since := roundsSince(d.Now())
	if err := s.Deliver(); err != nil {
		return err
	}
	err := d.Rules.FindingsGoal(s.Slug, since, s.File, s.From)
	if err != nil {
		_ = d.Log.Append(d.Now(), roundsTellFindings, s.Slug, roundsOK, "round="+s.Round, "verdict=findings")
	}
	return err
}

// roundsSince is python3's print(time.time()) at now: the seconds since the epoch as Python's float
// holds them (the whole seconds when now has no fraction, else the nanoseconds over 1e9), in the
// shortest form that reads back as that float, with .0 when it is whole.
func roundsSince(now time.Time) string {
	ns := now.UnixNano()
	f := float64(ns) / 1e9
	if ns%int64(time.Second) == 0 {
		f = float64(ns / int64(time.Second))
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}
