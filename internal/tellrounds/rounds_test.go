package tellrounds

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// roundsTestTails is the fixture: tests/fixtures/events/v0.29.1-sample.tsv, then the rows
// tests/events_tail_agents_test.sh adds to it, then rows for each kind of findings tell findings_told
// tells apart (zztold), a slug with no build start (zznostart) and one stepped up (zzstepped).
const roundsTestTails = "testdata/tails.tsv"

// roundsTestNameMax is bash's AGENT_NAME_MAX.
const roundsTestNameMax = 32

// roundsTestTold is bash's findings_told <target> over roundsTestTails for each target it gives a
// count above 0, plain and with ` ~~ k=v` on every row alike; every other target is 0. Recorded with
// the slug's build start read by the binary's _build-started, as findings_told reads it (the PR
// quotes the script).
var roundsTestTold = map[string]int{
	"zzau": 1, "zzcl": 1, "zzep": 1, "zzlogin-told": 1, "zznostart": 2, "zzother": 1, "zzr": 1,
	"zzstepped": 1, "zztold": 4,
}

// roundsTestEqual fails t when got is not want, naming the check by format and args.
func roundsTestEqual(t *testing.T, want, got any, format string, args ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: got %#v, want %#v", fmt.Sprintf(format, args...), got, want)
	}
}

// roundsTestMust stops t on err.
func roundsTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// roundsTestNoFile fails t when path exists.
func roundsTestNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: want no file, stat says %v", path, err)
	}
}

// roundsTestEvents writes roundsTestTails to a temp events.tsv with tail on every row and returns
// Deps over it, with BuildStarted read through internal/eventreads as tell-wire fills it.
func roundsTestEvents(t *testing.T, tail string) Deps {
	t.Helper()
	data, err := os.ReadFile(roundsTestTails)
	roundsTestMust(t, err)
	var b strings.Builder
	for l := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		b.WriteString(l + tail + "\n")
	}
	path := filepath.Join(t.TempDir(), "events.tsv")
	roundsTestMust(t, os.WriteFile(path, []byte(b.String()), 0o600))
	st := store.Files{}
	return Deps{Store: st, Events: path, BuildStarted: func(slug string) string {
		return eventreads.BuildStarted(st, path, slug, agentnames.Cut(slug, roundsTestNameMax))
	}}
}

// roundsTestTargets is every target (column 3) in roundsTestTails.
func roundsTestTargets(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(roundsTestTails)
	roundsTestMust(t, err)
	seen := map[string]bool{}
	var out []string
	for l := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		if c := roundsCol(strings.Split(l, "\t"), 2); !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// TestFindingsToldTails: every target's count is bash's, plain and with a ` ~~ ` tail on every row.
// zztold's 4 are an ok findings tell, an ok bare tell, and two herdr sent (one with its other try's
// reply unread), after its build start; not one before it, one whose reply could not be read with none
// sent, one herdr sent nothing, a nudge or a queued one.
func TestFindingsToldTails(t *testing.T) {
	targets := roundsTestTargets(t)
	if len(targets) <= len(roundsTestTold) {
		t.Fatalf("%d targets, no more than the %d counted", len(targets), len(roundsTestTold))
	}
	for _, tail := range []string{"", events.Sep + "k=v"} {
		d := roundsTestEvents(t, tail)
		for _, target := range targets {
			roundsTestEqual(t, roundsTestTold[target], d.FindingsTold(target, ""), "findings_told %q, tail %q", target, tail)
		}
	}
}

// TestFindingsToldSince: an explicit since counts from that time, the line at it too, as bash
// recorded; "" counts from the build start, the escalate line for zzstepped.
func TestFindingsToldSince(t *testing.T) {
	d := roundsTestEvents(t, events.Sep+"round=2")
	roundsTestEqual(t, 2, d.FindingsTold("zztold", "2026-10-29T03:00:04Z"), "FindingsTold")
	roundsTestEqual(t, 0, d.FindingsTold("zztold", "2026-10-29T03:00:10Z"), "FindingsTold")
	roundsTestEqual(t, 1, d.FindingsTold("zzstepped", ""), "FindingsTold")
	roundsTestEqual(t, 2, d.FindingsTold("zzstepped", "2026-10-29T03:00:14Z"), "FindingsTold")
}

// TestFindingsToldNoFile counts 0, as awk's failure gives with `|| echo 0`.
func TestFindingsToldNoFile(t *testing.T) {
	d := Deps{Store: store.Files{}, Events: filepath.Join(t.TempDir(), "none.tsv"), BuildStarted: func(string) string { return "" }}
	roundsTestEqual(t, 0, d.FindingsTold("zztold", ""), "FindingsTold")
}

func TestRoundFields(t *testing.T) {
	roundsTestEqual(t, []string(nil), RoundFields(""), "RoundFields of no round")
	roundsTestEqual(t, []string{"round=3", "verdict=findings"}, RoundFields("3"), "RoundFields")
}

// roundsTestRules is Rules that answers as told and records each call, in order.
type roundsTestRules struct {
	round      string
	top        bool
	since      string
	hold       Hold
	holdDie    string
	step       int
	goal       error
	calls      []string
	holdRounds []int
}

func (r *roundsTestRules) ReviewRound(string) string {
	r.calls = append(r.calls, "review_round")
	return r.round
}

func (r *roundsTestRules) TopRung(string) bool {
	r.calls = append(r.calls, "top_rung")
	return r.top
}

func (r *roundsTestRules) TopRungSince(string) string {
	r.calls = append(r.calls, "top_rung_since")
	return r.since
}

func (r *roundsTestRules) TopRungHold(slug, findings string, round int) (Hold, string) {
	r.calls = append(r.calls, "top_rung_hold "+slug+" "+findings)
	r.holdRounds = append(r.holdRounds, round)
	return r.hold, r.holdDie
}

func (r *roundsTestRules) LadderStep(slug, trigger, findings string) int {
	r.calls = append(r.calls, "ladder_step "+slug+" "+trigger+" "+findings)
	return r.step
}

func (r *roundsTestRules) FindingsGoal(slug, since, goalFile, from string) error {
	r.calls = append(r.calls, "findings_goal "+slug+" "+since+" "+goalFile+" "+from)
	return r.goal
}

// roundsTestGates is Deps over the fixture for zztold (4 told since its build start, 2 since
// 03:00:04Z) with rules and the ladder on: step up at the 3rd told, hold at the 3rd since the top rung.
func roundsTestGates(t *testing.T, rules *roundsTestRules) Deps {
	t.Helper()
	d := roundsTestEvents(t, "")
	d.Rules, d.Ladder, d.StepUpFindings, d.TopRungFindings = rules, "sonnet,opus", 5, 3
	return d
}

const (
	roundsTestHeld = "tell: zztold-agent was not told: these were findings round 3 on or above the ladder's top rung, so zztold is held for the lead (held_for: top-rung, kind: lead) with them in its block; its builder and PR are kept"
	roundsTestStep = "tell: zztold-agent was not told: these were findings round 5 of its build, so it was stepped up, with them in its handover brief; wait on it, and do not tell it again"
	roundsTestPart = "tell: zztold-agent was not told: its step-up failed partway, after its builder was closed; wait --lead tells the lead, so leave it alone"
	roundsTestBusy = "tell: zztold-agent was not told: another step-up or a restart of it is running; wait on it, then tell it"
	roundsTestLock = "tell: zztold was not told: a step-up, restart or hold of it is running; wait on it, then tell it"
	roundsTestEsc  = "tell: zztold was not told: it is held for the lead already (escalated_from:); the lead decides it"
)

// TestGatesTopRung: on the top rung with 2 told since TopRungSince, this tell is round 3, the
// TopRungFindings-th, and is held; with 2 since a later time it is round 1 and goes on. A hold that
// died on the step-up lock or an existing escalated_from stops the tell with its die's line; a
// refused one goes on to the step-up gate, which, with 4 told, below StepUpFindings - 1, runs nothing.
func TestGatesTopRung(t *testing.T) {
	cases := []struct {
		name, since string
		hold        Hold
		holdDie     string
		want        Gate
		calls       []string
	}{
		{"held", "2026-10-29T03:00:04Z", Held, "", Gate{Round: "2", Stop: true, Die: roundsTestHeld},
			[]string{"review_round", "top_rung", "top_rung_since", "top_rung_hold zztold f.md"}},
		{"died on the step-up lock", "2026-10-29T03:00:04Z", HoldDied, roundsTestLock, Gate{Round: "2", Stop: true, Die: roundsTestLock},
			[]string{"review_round", "top_rung", "top_rung_since", "top_rung_hold zztold f.md"}},
		{"died on escalated_from", "2026-10-29T03:00:04Z", HoldDied, roundsTestEsc, Gate{Round: "2", Stop: true, Die: roundsTestEsc},
			[]string{"review_round", "top_rung", "top_rung_since", "top_rung_hold zztold f.md"}},
		{"died with no line", "2026-10-29T03:00:04Z", HoldDied, "", Gate{Round: "2", Stop: true},
			[]string{"review_round", "top_rung", "top_rung_since", "top_rung_hold zztold f.md"}},
		{"refused", "2026-10-29T03:00:04Z", NotHeld, "", Gate{Round: "2"},
			[]string{"review_round", "top_rung", "top_rung_since", "top_rung_hold zztold f.md"}},
		{"round 1 of the rung", "2026-10-29T03:00:10Z", Held, "", Gate{Round: "2"},
			[]string{"review_round", "top_rung", "top_rung_since"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &roundsTestRules{round: "2", top: true, since: c.since, hold: c.hold, holdDie: c.holdDie, step: 1}
			d := roundsTestGates(t, r)
			d.StepUpFindings = 6
			roundsTestEqual(t, c.want, d.Gates("zztold", "zztold-agent", "findings", "f.md"), "%s: Gates", c.name)
			roundsTestEqual(t, c.calls, r.calls, "%s: calls", c.name)
			if len(r.holdRounds) > 0 {
				roundsTestEqual(t, []int{3}, r.holdRounds, "%s: hold rounds", c.name)
			}
		})
	}
}

// TestGatesTopRungBelow: one told short of TopRungFindings - 1 since the rung, no hold runs.
func TestGatesTopRungBelow(t *testing.T) {
	r := &roundsTestRules{round: "2", top: true, since: "2026-10-29T03:00:04Z", hold: Held, step: 1}
	d := roundsTestGates(t, r)
	d.TopRungFindings, d.StepUpFindings = 4, 6
	roundsTestEqual(t, Gate{Round: "2"}, d.Gates("zztold", "zztold-agent", "findings", "f.md"), "Gates")
	roundsTestEqual(t, []string{"review_round", "top_rung", "top_rung_since"}, r.calls, "calls")
}

// TestGatesStepUp: off the top rung, with 4 told and StepUpFindings 5, LadderStep runs with
// findings-5 and the file. Its 0 stops the tell with the round fields, 4 and 5 stop it with their own
// lines and no fields, and any other code goes on.
func TestGatesStepUp(t *testing.T) {
	cases := []struct {
		code int
		want Gate
	}{
		{0, Gate{Round: "3", Stop: true, Die: roundsTestStep, Fields: []string{"round=3", "verdict=findings"}}},
		{roundsPartway, Gate{Round: "3", Stop: true, Die: roundsTestPart}},
		{roundsBusy, Gate{Round: "3", Stop: true, Die: roundsTestBusy}},
		{1, Gate{Round: "3"}},
		{2, Gate{Round: "3"}},
		{3, Gate{Round: "3"}},
	}
	for _, c := range cases {
		r := &roundsTestRules{round: "3", step: c.code}
		d := roundsTestGates(t, r)
		roundsTestEqual(t, c.want, d.Gates("zztold", "zztold-agent", "findings", "f.md"), "ladder_step %d", c.code)
		roundsTestEqual(t, []string{"review_round", "top_rung", "ladder_step zztold findings-5 f.md"}, r.calls, "ladder_step %d", c.code)
	}
}

// TestGatesStepUpBelow: 4 told is one short of StepUpFindings 6 - 1, so no step runs.
func TestGatesStepUpBelow(t *testing.T) {
	r := &roundsTestRules{round: "3"}
	d := roundsTestGates(t, r)
	d.StepUpFindings = 6
	roundsTestEqual(t, Gate{Round: "3"}, d.Gates("zztold", "zztold-agent", "findings", "f.md"), "Gates")
	roundsTestEqual(t, []string{"review_round", "top_rung"}, r.calls, "calls")
}

// TestGatesLadderOff: with escalate_ladder empty only the round is read, however many were told and
// whatever the rules would answer: no ladder rule runs.
func TestGatesLadderOff(t *testing.T) {
	r := &roundsTestRules{round: "4", top: true, hold: Held}
	d := roundsTestGates(t, r)
	d.Ladder, d.TopRungFindings, d.StepUpFindings = "", 1, 1
	roundsTestEqual(t, Gate{Round: "4"}, d.Gates("zztold", "zztold-agent", "findings", "f.md"), "Gates")
	roundsTestEqual(t, []string{"review_round"}, r.calls, "calls")
}

// TestGatesOtherKind: a nudge, resume or note runs no rule and has no round.
func TestGatesOtherKind(t *testing.T) {
	for _, kind := range []string{"nudge", "resume", "note"} {
		r := &roundsTestRules{round: "4", top: true, hold: Held}
		d := roundsTestGates(t, r)
		d.TopRungFindings, d.StepUpFindings = 1, 1
		roundsTestEqual(t, Gate{}, d.Gates("zztold", "zztold-agent", kind, "f.md"), "%s", kind)
		roundsTestEqual(t, []string(nil), r.calls, "%s", kind)
	}
}

// roundsTestNow is the time the goal step reads: 1766000000.1234567 as python3's time.time() prints it.
var roundsTestNow = time.Unix(1766000000, 123456789)

// roundsTestGoal is Deps for the goal step in a temp project, its events.tsv the Appender's.
func roundsTestGoal(t *testing.T, rules *roundsTestRules) (Deps, string) {
	t.Helper()
	t.Setenv("SWARM_FORBID_PROJECT", "")
	t.Setenv("HERDR_PANE_ID", "%3")
	dir := t.TempDir()
	return Deps{Rules: rules, Log: events.New(store.Files{}, dir, t.TempDir(), &bytes.Buffer{}),
		Now: func() time.Time { return roundsTestNow }}, filepath.Join(dir, events.LogFile)
}

// TestGoalFails: the findings went, then the goal failed: the ok line is written once, with round=
// and verdict=findings, and the goal's error comes back for main's line. since is read before the
// delivery, in python3's form.
func TestGoalFails(t *testing.T) {
	r := &roundsTestRules{goal: errors.New("zztold: the goal was refused")}
	d, log := roundsTestGoal(t, r)
	err := d.Goal(GoalStep{Slug: "zztold", Round: "2", File: "m.goal", From: "review", Deliver: func() error {
		r.calls = append(r.calls, "deliver")
		return nil
	}})
	roundsTestEqual(t, "zztold: the goal was refused", fmt.Sprint(err), "Goal")
	roundsTestEqual(t, []string{"deliver", "findings_goal zztold 1766000000.1234567 m.goal review"}, r.calls, "calls")
	got, err := os.ReadFile(log)
	roundsTestMust(t, err)
	roundsTestEqual(t, "2025-12-17T19:33:20Z\ttell:findings\tzztold\t%3\tok ~~ round=2 verdict=findings\n", string(got), "events.tsv")
}

// TestGoalSent: a goal that went writes no line.
func TestGoalSent(t *testing.T) {
	r := &roundsTestRules{}
	d, log := roundsTestGoal(t, r)
	roundsTestMust(t, d.Goal(GoalStep{Slug: "zztold", Round: "2", File: "m.goal", From: "conductor", Deliver: func() error { return nil }}))
	roundsTestEqual(t, []string{"findings_goal zztold 1766000000.1234567 m.goal conductor"}, r.calls, "calls")
	roundsTestNoFile(t, log)
}

// TestGoalNotDelivered: a delivery that failed sends no goal and writes no line.
func TestGoalNotDelivered(t *testing.T) {
	r := &roundsTestRules{}
	d, log := roundsTestGoal(t, r)
	err := d.Goal(GoalStep{Slug: "zztold", Round: "2", File: "m.goal", From: "review", Deliver: func() error { return errors.New("not sent") }})
	roundsTestEqual(t, "not sent", fmt.Sprint(err), "Goal")
	roundsTestEqual(t, []string(nil), r.calls, "calls")
	roundsTestNoFile(t, log)
}

// TestSince: what python3 printed for each time (repr of the nanoseconds over 1e9, or of the whole
// seconds when there is no fraction, as time.time() makes it).
func TestSince(t *testing.T) {
	for ns, want := range map[int64]string{
		1766000000000000000: "1766000000.0",
		1766000000123456789: "1766000000.1234567",
		1766000000500000000: "1766000000.5",
		1766000000000000001: "1766000000.0",
		1700000000100000000: "1700000000.1",
		1766012345678901234: "1766012345.6789012",
	} {
		roundsTestEqual(t, want, roundsSince(time.Unix(0, ns)), "%d", ns)
	}
}
