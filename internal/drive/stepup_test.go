package drive

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The events.tsv lines oj-go-join's step-up left on 2026-12-08, as the log holds them.
const (
	ojFailed  = "2026-12-08T06:37:14Z\tstep-up:failed\toj-go-join\tw8E:p2\tok (start failed) ~~ version=0.40.0"
	ojRestart = "2026-12-08T13:55:48Z\trestart\toj-go-join\tw55:p1\trestart: oj-go-join has a step-up waiting to start ~~ version=0.40.0"
	ojRung    = "2026-12-08T13:56:50Z\tescalate\toj-go-join\tw55:p1\tok (ci-red-2: opus -> fable) ~~ version=0.40.0"
	ojResumed = "2026-12-08T13:56:50Z\tstep-up:resume\toj-go-join\tw55:p1\tok ~~ version=0.40.0"
)

// ojLine is stalls' line for oj-go-join's failed step-up.
const ojLine = "idle: oj-go-join's step-up failed to start, for 7h18m, exit: swarm.sh step-up --resume oj-go-join"

// stepUpRows is events.tsv's lines, each split at its tabs.
func stepUpRows(lines ...string) [][]string {
	var rows [][]string
	for _, l := range lines {
		rows = append(rows, strings.Split(l, "\t"))
	}
	return rows
}

// stepUpStarted is the drive's started line for a resume of slug at at.
func stepUpStarted(at, slug string) string {
	return at + "\tdrive\tstep-up\t-\tstarted ~~ on=" + slug
}

// If StepUpLogs missed a step-up:failed line, the drive would never resume it; if it kept it once a
// rung started, it would resume a story that has its builder; if a refused resume ended the run or a
// failed one restarted it, the tries would reset and the drive would resume for ever; if it stopped
// counting the drive's started lines, or counted another story's, the cap would not hold. Each goes red.
func TestStepUpLogs(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	logs := StepUpLogs(stepUpRows(ojFailed, ojRestart))
	if l := logs["oj-go-join"]; !l.Failed || !l.Since.Equal(at("2026-12-08T06:37:14Z")) || l.Tries != 0 {
		t.Errorf("after the failure: %+v, want failed since 06:37:14 with no tries", l)
	}
	refused := "2026-12-08T07:00:00Z\tstep-up:resume\toj-go-join\tw55:p1\tstep-up --resume: another step-up of oj-go-join is running"
	again := "2026-12-08T07:10:00Z\tstep-up:failed\toj-go-join\tw55:p1\tok (start failed)"
	rows := stepUpRows(ojFailed, stepUpStarted("2026-12-08T06:50:00Z", "oj-go-join"), refused, stepUpStarted("2026-12-08T07:05:00Z", "oj-go-join"),
		again, stepUpStarted("2026-12-08T07:20:00Z", "other"))
	l := StepUpLogs(rows)["oj-go-join"]
	if !l.Failed || l.Tries != 2 || !l.Since.Equal(at("2026-12-08T06:37:14Z")) || !l.Last.Equal(at("2026-12-08T07:10:00Z")) {
		t.Errorf("after two resumes: %+v, want failed since 06:37:14, last at 07:10:00, two tries", l)
	}
	if l, ok := StepUpLogs(stepUpRows(ojFailed, ojRestart, ojRung, ojResumed))["oj-go-join"]; ok {
		t.Errorf("after the rung started: %+v, want no failed step-up", l)
	}
	if l, ok := StepUpLogs(stepUpRows(ojFailed, ojRung))["oj-go-join"]; ok {
		t.Errorf("after an ok escalate line: %+v, want no failed step-up", l)
	}
	if l, ok := StepUpLogs(stepUpRows(stepUpStarted("2026-12-08T06:00:00Z", "fresh")))["fresh"]; ok {
		t.Errorf("a started line with no failure gives %+v, want nothing", l)
	}
}

// If Running trusted a live pid on a marker written before the last failure, a pid taken by another
// process would hide the failed step-up for good; if it ignored a live resume that rewrote the marker,
// the drive would start a second one beside it. Either goes red.
func TestStepUpRunning(t *testing.T) {
	last := time.Date(2026, 12, 8, 6, 37, 14, 0, time.UTC)
	l := StepUpLog{Failed: true, Since: last, Last: last}
	for _, c := range []struct {
		name    string
		alive   bool
		written time.Time
		want    bool
	}{
		{"a resume that rewrote the marker", true, last.Add(time.Minute), true},
		{"the same second", true, last.Add(500 * time.Millisecond), true},
		{"a pid taken since", true, last.Add(-time.Second), false},
		{"a dead resume", false, last.Add(time.Minute), false},
	} {
		if got := l.Running(c.alive, c.written); got != c.want {
			t.Errorf("%s: Running = %v, want %v", c.name, got, c.want)
		}
	}
	for text, want := range map[string]int{"ci-red-2 opus fable code\npid 4242\nclosed\n": 4242, "stalled a b c\n": 0, "pid x\n": 0} {
		if got := MarkerPid(text); got != want {
			t.Errorf("MarkerPid(%q) = %d, want %d", text, got, want)
		}
	}
}

// If the drive resumed more than one failed step-up a tick, resumed one past MaxResumes, stopped with
// no need line, resumed under load or a kind: lead story, or read a line whose two slugs disagree, the
// tick goes red.
func TestPlanResumesAFailedStepUp(t *testing.T) {
	other := "idle: b-story's step-up failed to start, for 20m, exit: swarm.sh step-up --resume b-story"
	rows := []string{ojFailed}
	in := Inputs{Now: t0, Last: Times{Tidy: t0}, TidyMinutes: 30, Stalls: []string{ojLine, other,
		"idle: x's step-up failed to start, for 20m, exit: swarm.sh step-up --resume y"}}
	for tick := 1; tick <= MaxResumes; tick++ {
		in.Resumes = stepUpTries(rows)
		acts, needs := Plan(in)
		sameLines(t, "tick actions", commands(acts), []string{"swarm.sh step-up --resume oj-go-join"})
		sameLines(t, "tick needs", needs, nil)
		rows = append(rows, stepUpStarted(fmt.Sprintf("2026-12-08T07:%02d:00Z", tick), "oj-go-join"))
	}
	in.Resumes = stepUpTries(rows)
	acts, needs := Plan(in)
	sameLines(t, "after three tries", commands(acts), []string{"swarm.sh step-up --resume b-story"})
	sameLines(t, "after three tries", needs, []string{"step-up: oj-go-join's step-up failed to start, and the drive's 3 resumes " +
		"did not start it, exit: swarm.sh step-up --resume oj-go-join once the cause is fixed"})
	in.Resumes, in.OverLoad = nil, true
	acts, needs = Plan(in)
	sameLines(t, "under load", commands(acts), nil)
	sameLines(t, "under load", needs, []string{"load: over max_load, so oj-go-join's failed step-up is not resumed",
		"load: over max_load, so b-story's failed step-up is not resumed"})
	in.OverLoad, in.Lead = false, []LeadItem{{Slug: "oj-go-join", Status: "blocked"}, {Slug: "b-story", Status: "blocked"}}
	if acts, needs = Plan(in); len(acts) != 0 || len(needs) != 0 {
		t.Errorf("kind: lead stories: Plan acts %q and needs %q, want neither", commands(acts), needs)
	}
}

// stepUpTries is the tries StepUpLogs reads off lines, by slug.
func stepUpTries(lines []string) map[string]int {
	out := map[string]int{}
	for slug, l := range StepUpLogs(stepUpRows(lines...)) {
		out[slug] = l.Tries
	}
	return out
}
