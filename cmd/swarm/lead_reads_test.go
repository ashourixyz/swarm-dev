package main

// These tests hand each _lead-reads func a stub runner, which records what it was asked and prints a
// canned answer, and check the parse and every refusal. One test runs the real arm (bin/swarm.sh's
// _lead-reads) on a fixture project, so the stubs' records are the ones bash prints.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// leadReadsStub is a runner that records the args and stdin of its one run, prints out and exits code.
type leadReadsStub struct {
	out   string
	code  int
	runs  int
	args  []string
	stdin string
}

// run is the stub's leadReadsRunner.
func (s *leadReadsStub) run(stdin io.Reader, stdout io.Writer, args ...string) int {
	s.runs++
	s.args = args
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		s.stdin = string(b)
	}
	_, _ = io.WriteString(stdout, s.out)
	return s.code
}

// If a func misparses a record, asks the arm with the wrong args or stdin, or drops an answer, this goes red.
func TestLeadReadsParse(t *testing.T) {
	s := &leadReadsStub{out: "hold\thttps://g/o/r/pull/8 .github/workflows/ci.yml\nhold\thttps://g/o/r/pull/9 dropped base lines: 2, first a.sh: x\n"}
	holds, err := leadReadsHolds(s.run)
	want := []leadReadsHeld{{"https://g/o/r/pull/8", ".github/workflows/ci.yml"}, {"https://g/o/r/pull/9", "dropped base lines: 2, first a.sh: x"}}
	if err != nil || !slices.Equal(holds, want) || !slices.Equal(s.args, []string{"holds"}) {
		t.Errorf("holds %+v, %v, args %q; want %+v", holds, err, s.args, want)
	}

	s = &leadReadsStub{out: "dropped-what\t0\ndropped-what\t1\n"}
	dw, err := leadReadsDroppedWhat(s.run, []string{"dropped base lines: 2", "a.sh"})
	if err != nil || !slices.Equal(dw, []bool{true, false}) || !slices.Equal(s.args, []string{"dropped-what", "dropped base lines: 2", "a.sh"}) {
		t.Errorf("dropped-what %v, %v, args %q", dw, err, s.args)
	}

	s = &leadReadsStub{out: "review-pass\ts1\th1\t0\nreview-pass\ts2\th2\t1\n"}
	rp, err := leadReadsReviewPass(s.run, []leadReadsPair{{"s1", "h1"}, {"s2", "h2"}})
	if err != nil || !slices.Equal(rp, []bool{true, false}) || !slices.Equal(s.args, []string{"review-pass", "s1", "h1", "s2", "h2"}) {
		t.Errorf("review-pass %v, %v, args %q", rp, err, s.args)
	}

	s = &leadReadsStub{out: "conductor\ts1\tconduct-e\nconductor\ts2\tconduct-backlog-p\n"}
	cs, err := leadReadsConductor(s.run, []string{"s1", "s2"})
	if err != nil || !slices.Equal(cs, []string{"conduct-e", "conduct-backlog-p"}) || !slices.Equal(s.args, []string{"conductor", "s1", "s2"}) {
		t.Errorf("conductor %q, %v, args %q", cs, err, s.args)
	}

	s = &leadReadsStub{out: "label-record\t/s/ce\t0\nlabel-record\t/s/ce-foo\t1\n"}
	lr, err := leadReadsLabelRecord(s.run, "ce", []string{"/s/ce", "/s/ce-foo"})
	if err != nil || !slices.Equal(lr, []bool{true, false}) || !slices.Equal(s.args, []string{"label-record", "ce", "/s/ce", "/s/ce-foo"}) {
		t.Errorf("label-record %v, %v, args %q", lr, err, s.args)
	}

	s = &leadReadsStub{out: "red-checks\ttest (failure)\nred-checks\t\n"}
	rc, err := leadReadsRedChecks(s.run, []string{"test (failure) https://u", ""})
	if err != nil || !slices.Equal(rc, []string{"test (failure)", ""}) || !slices.Equal(s.args, []string{"red-checks"}) || s.stdin != "test (failure) https://u\n\n" {
		t.Errorf("red-checks %q, %v, args %q, stdin %q", rc, err, s.args, s.stdin)
	}

	s = &leadReadsStub{out: "ci-data\txyz\n"}
	cd, err := leadReadsCIData(s.run, []string{"x\x01yz"})
	if err != nil || !slices.Equal(cd, []string{"xyz"}) || !slices.Equal(s.args, []string{"ci-data"}) || s.stdin != "x\x01yz\n" {
		t.Errorf("ci-data %q, %v, args %q, stdin %q", cd, err, s.args, s.stdin)
	}

	s = &leadReadsStub{out: "clear-red\t1\n"}
	n, err := leadReadsClearRed(s.run, "o/r main", "h", "green")
	if err != nil || n != 1 || !slices.Equal(s.args, []string{"clear-red", "o/r main", "h", "green"}) {
		t.Errorf("clear-red %d, %v, args %q", n, err, s.args)
	}
}

// If an agent kind misparses a record, asks the arm with the wrong args, or drops an answer, this goes red.
func TestLeadReadsAgentParse(t *testing.T) {
	s := &leadReadsStub{out: "claude-agents\t{\"a\": 1,\nclaude-agents\t\t\"b\": 2}\n"}
	ca, err := leadReadsClaudeAgents(s.run, 10)
	if err != nil || ca != "{\"a\": 1,\n\t\"b\": 2}" || !slices.Equal(s.args, []string{"claude-agents", "10"}) {
		t.Errorf("claude-agents %q, %v, args %q", ca, err, s.args)
	}

	s = &leadReadsStub{out: "process-info\tline one\nprocess-info\t\nprocess-info\tline three\n"}
	pi, err := leadReadsProcessInfo(s.run, "w1:p2", 7)
	if err != nil || pi != "line one\n\nline three" || !slices.Equal(s.args, []string{"process-info", "w1:p2", "7"}) {
		t.Errorf("process-info %q, %v, args %q", pi, err, s.args)
	}

	s = &leadReadsStub{out: "builder-model\ts1\topus\nbuilder-model\ts2\t\n"}
	bm, err := leadReadsBuilderModel(s.run, []string{"s1", "s2"})
	if err != nil || !slices.Equal(bm, []string{"opus", ""}) || !slices.Equal(s.args, []string{"builder-model", "s1", "s2"}) {
		t.Errorf("builder-model %q, %v, args %q", bm, err, s.args)
	}

	s = &leadReadsStub{out: "build-exists\ts1\t0\nbuild-exists\ts2\t1\n"}
	be, err := leadReadsBuildExists(s.run, "/r", []string{"s1", "s2"})
	if err != nil || !slices.Equal(be, []bool{true, false}) || !slices.Equal(s.args, []string{"build-exists", "/r", "s1", "s2"}) {
		t.Errorf("build-exists %v, %v, args %q", be, err, s.args)
	}

	s = &leadReadsStub{out: "upgrade\t- pid 42, log /l\n"}
	up, on, err := leadReadsUpgrade(s.run)
	if err != nil || !on || up != "- pid 42, log /l" || !slices.Equal(s.args, []string{"upgrade"}) {
		t.Errorf("upgrade %q, %v, %v, args %q", up, on, err, s.args)
	}
	s = &leadReadsStub{}
	if up, on, err := leadReadsUpgrade(s.run); err != nil || on || up != "" {
		t.Errorf("no upgrade: %q, %v, %v", up, on, err)
	}

	s = &leadReadsStub{out: "manual-slug\ta1\ts1\t0\nmanual-slug\ta2\t-\t0\nmanual-slug\ta3\t-\t1\n"}
	ms, err := leadReadsManualSlug(s.run, []string{"a1", "a2", "a3"})
	want := []leadReadsManual{{"s1", true}, {"", true}, {"", false}}
	if err != nil || !slices.Equal(ms, want) || !slices.Equal(s.args, []string{"manual-slug", "a1", "a2", "a3"}) {
		t.Errorf("manual-slug %+v, %v, args %q; want %+v", ms, err, s.args, want)
	}

	u1, u2 := "https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"
	s = &leadReadsStub{out: "pr-held\t" + u1 + "\t-\npr-held\t" + u2 + "\ts2 (costs: money)\n"}
	ph, err := leadReadsPRHeld(s.run, []string{u1, u2})
	if err != nil || !slices.Equal(ph, []string{"", "s2 (costs: money)"}) || !slices.Equal(s.args, []string{"pr-held", u1, u2}) {
		t.Errorf("pr-held %q, %v, args %q", ph, err, s.args)
	}
}

// If a list kind starts bash for no inputs, or sends a line holding a newline to the arm, this goes red.
func TestLeadReadsNoStart(t *testing.T) {
	s := &leadReadsStub{code: 1}
	if _, err := leadReadsDroppedWhat(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsReviewPass(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsConductor(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsLabelRecord(s.run, "ce", nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsRedChecks(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsBuilderModel(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsBuildExists(s.run, "/r", nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsManualSlug(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsPRHeld(s.run, nil); err != nil {
		t.Error(err)
	}
	if _, err := leadReadsCIData(s.run, []string{"a\nb"}); err == nil {
		t.Error("ci-data took a line holding a newline")
	}
	if s.runs != 0 {
		t.Errorf("%d runs; want none", s.runs)
	}
}

// If a func takes a failed or cut run, a short answer, another key, an answer for another input or a
// bad exit as an answer, this goes red.
func TestLeadReadsRefusals(t *testing.T) {
	fail := (&leadReadsStub{out: "hold\thttps://g/o/r/pull/8 a.sh\n", code: 1}).run
	cut := (&leadReadsStub{out: "clear-red\t0\n", code: bridgeCutExit}).run
	canned := func(out string) leadReadsRunner { return (&leadReadsStub{out: out}).run }
	pairs := []leadReadsPair{{"s1", "h1"}, {"s2", "h2"}}
	cases := map[string]error{
		"a failed holds":               leadReadsErr(leadReadsHolds(fail)),
		"a failed dropped-what":        leadReadsErr(leadReadsDroppedWhat(fail, []string{"x"})),
		"a failed review-pass":         leadReadsErr(leadReadsReviewPass(fail, pairs)),
		"a failed conductor":           leadReadsErr(leadReadsConductor(fail, []string{"s1"})),
		"a failed label-record":        leadReadsErr(leadReadsLabelRecord(fail, "ce", []string{"/s/ce"})),
		"a failed red-checks":          leadReadsErr(leadReadsRedChecks(fail, []string{"x"})),
		"a failed ci-data":             leadReadsErr(leadReadsCIData(fail, []string{"x"})),
		"a failed clear-red":           leadReadsErr(leadReadsClearRed(fail, "o/r main", "h", "w")),
		"holds with no what":           leadReadsErr(leadReadsHolds(canned("hold\thttps://g/o/r/pull/8\n"))),
		"a line with no tab":           leadReadsErr(leadReadsHolds(canned("hold https://g/o/r/pull/8 a.sh\n"))),
		"another kind's key":           leadReadsErr(leadReadsDroppedWhat(canned("review-pass\t0\n"), []string{"x"})),
		"one pair of two":              leadReadsErr(leadReadsReviewPass(canned("review-pass\ts1\th1\t0\n"), pairs)),
		"another pair's answer":        leadReadsErr(leadReadsReviewPass(canned("review-pass\ts1\th1\t0\nreview-pass\ts2\th9\t0\n"), pairs)),
		"an exit that is not 0 or 1":   leadReadsErr(leadReadsDroppedWhat(canned("dropped-what\t2\n"), []string{"x"})),
		"a conductor for another slug": leadReadsErr(leadReadsConductor(canned("conductor\ts2\tconduct-e\n"), []string{"s1"})),
		"a short label-record":         leadReadsErr(leadReadsLabelRecord(canned("label-record\t/s/ce\t0\n"), "ce", []string{"/s/ce", "/s/ce-2"})),
		"a short red-checks":           leadReadsErr(leadReadsRedChecks(canned("red-checks\tx\n"), []string{"x", "y"})),
		"a clear-red with no exit":     leadReadsErr(leadReadsClearRed(canned(""), "o/r main", "h", "w")),
		"a failed claude-agents":       leadReadsErr(leadReadsClaudeAgents(fail, 10)),
		"a failed process-info":        leadReadsErr(leadReadsProcessInfo(fail, "p", 10)),
		"a failed builder-model":       leadReadsErr(leadReadsBuilderModel(fail, []string{"s1"})),
		"a failed build-exists":        leadReadsErr(leadReadsBuildExists(fail, "/r", []string{"s1"})),
		"a failed upgrade":             leadReadsUpgradeErr(leadReadsUpgrade(fail)),
		"a failed manual-slug":         leadReadsErr(leadReadsManualSlug(fail, []string{"a1"})),
		"a failed pr-held":             leadReadsErr(leadReadsPRHeld(fail, []string{"u"})),
		"claude-agents, another key":   leadReadsErr(leadReadsClaudeAgents(canned("process-info\t{}\n"), 10)),
		"a short builder-model":        leadReadsErr(leadReadsBuilderModel(canned("builder-model\ts1\topus\n"), []string{"s1", "s2"})),
		"a build-exists exit of 2":     leadReadsErr(leadReadsBuildExists(canned("build-exists\ts1\t2\n"), "/r", []string{"s1"})),
		"two upgrades":                 leadReadsUpgradeErr(leadReadsUpgrade(canned("upgrade\t- pid 1, log a\nupgrade\t- pid 2, log b\n"))),
		"a manual-slug with no exit":   leadReadsErr(leadReadsManualSlug(canned("manual-slug\ta1\ts1\n"), []string{"a1"})),
		"a manual-slug for another":    leadReadsErr(leadReadsManualSlug(canned("manual-slug\ta2\t-\t1\n"), []string{"a1"})),
		"a manual-slug bad exit":       leadReadsErr(leadReadsManualSlug(canned("manual-slug\ta1\t-\t3\n"), []string{"a1"})),
		"a short pr-held":              leadReadsErr(leadReadsPRHeld(canned("pr-held\tu1\t-\n"), []string{"u1", "u2"})),
		"a pr-held with an empty why":  leadReadsErr(leadReadsPRHeld(canned("pr-held\tu1\t\n"), []string{"u1"})),
	}
	for name, err := range cases {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := leadReadsClearRed(cut, "o/r main", "h", "w"); !errors.Is(err, errLeadReadsCut) {
		t.Errorf("a cut run: %v; want errLeadReadsCut", err)
	}
}

// leadReadsErr is the error of a func's two results.
func leadReadsErr[T any](_ T, err error) error { return err }

// leadReadsUpgradeErr is the error of leadReadsUpgrade's three results.
func leadReadsUpgradeErr(_ string, _ bool, err error) error { return err }

// leadReadsArm is a runner that starts the real arm in fx's project.
func leadReadsArm(t *testing.T, fx nextArmsFx) leadReadsRunner {
	return func(stdin io.Reader, stdout io.Writer, args ...string) int {
		ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", append([]string{fx.swarm, "_lead-reads"}, args...)...)
		var errb bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = fx.proj, nextArmsEnv(fx), stdin, stdout, &errb
		err := cmd.Run()
		if errb.Len() > 0 {
			t.Logf("_lead-reads %q stderr:\n%s", args, errb.String())
		}
		var exitErr *exec.ExitError
		switch {
		case err == nil:
			return 0
		case errors.As(err, &exitErr):
			return exitErr.ExitCode()
		}
		t.Fatalf("_lead-reads %q: %v", args, err)
		return 1
	}
}

// If the arm's records drift from what the funcs parse, or review-pass answers fewer pairs than it is
// asked, this goes red.
func TestLeadReadsArm(t *testing.T) {
	fx := nextArmsSetup(t)
	head := strings.Repeat("1", 40)
	nextArmsWrite(t, fx.proj+"/.swarm/reviews/s1.md", "head: "+head+"\n\n## Findings\n\nnone\n")
	nextArmsWrite(t, fx.proj+"/docs/epics/e.md", "---\nstatus: active\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: review\nkind: code\nepic: e\n---\n")
	nextArmsWrite(t, fx.proj+"/.swarm/board-state/stories/s1", "protected: https://github.com/o/svc/pull/8 aaa 1000 a.sh\n")
	run := leadReadsArm(t, fx)
	if got, err := leadReadsHolds(run); err != nil || !slices.Equal(got, []leadReadsHeld{{"https://github.com/o/svc/pull/8", "a.sh"}}) {
		t.Errorf("holds %+v, %v", got, err)
	}
	if got, err := leadReadsReviewPass(run, []leadReadsPair{{"s1", head}, {"s1", strings.Repeat("2", 40)}}); err != nil || !slices.Equal(got, []bool{true, false}) {
		t.Errorf("review-pass %v, %v", got, err)
	}
	if got, err := leadReadsDroppedWhat(run, []string{"dropped base lines: 1, first a.sh: x", "a.sh"}); err != nil || !slices.Equal(got, []bool{true, false}) {
		t.Errorf("dropped-what %v, %v", got, err)
	}
	if got, err := leadReadsConductor(run, []string{"s1"}); err != nil || !slices.Equal(got, []string{"conduct-e"}) {
		t.Errorf("conductor %q, %v", got, err)
	}
	st := fx.proj + "/.swarm/state/"
	if got, err := leadReadsLabelRecord(run, "ce", []string{st + "ce-2", st + "ce-foo"}); err != nil || !slices.Equal(got, []bool{true, false}) {
		t.Errorf("label-record %v, %v", got, err)
	}
	if got, err := leadReadsRedChecks(run, []string{"test (failure) https://u; lint (cancelled) https://v"}); err != nil || !slices.Equal(got, []string{"test (failure); lint (cancelled)"}) {
		t.Errorf("red-checks %q, %v", got, err)
	}
	if got, err := leadReadsCIData(run, []string{"x\x01y\tz", ""}); err != nil || !slices.Equal(got, []string{"xyz", ""}) {
		t.Errorf("ci-data %q, %v", got, err)
	}
	if got, err := leadReadsClearRed(run, "o/svc main", head, "green"); err != nil || got != 0 {
		t.Errorf("clear-red with no red main %d, %v", got, err)
	}
}

// If the agent kinds' records drift from what the funcs parse, or a failed read reaches the Go as an
// empty answer, this goes red.
func TestLeadReadsAgentArm(t *testing.T) {
	fx := nextArmsSetup(t)
	nextArmsWrite(t, fx.root+"/bin/claude", "#!/bin/sh\n[ \"$*\" = \"agents --json\" ] && echo '{\"agents\": []}'\n")
	if err := os.Chmod(fx.root+"/bin/claude", 0o755); err != nil {
		t.Fatal(err)
	}
	u1, u2 := "https://github.com/o/svc/pull/1", "https://github.com/o/svc/pull/2"
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: ready\nkind: code\nprs: "+u1+"\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/s2.md", "---\nstatus: review\nkind: code\ncosts: money\nprs: "+u2+"\n---\n")
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tcode\ts1\tclaude\topus\thigh\tx\n2026-12-01\treview\treview-s1\tclaude\tsonnet\thigh\ty\n")
	run := leadReadsArm(t, fx)
	if got, err := leadReadsClaudeAgents(run, 5); err != nil || got != `{"agents": []}` {
		t.Errorf("claude-agents %q, %v", got, err)
	}
	if got, err := leadReadsProcessInfo(run, "w:p1", 5); err == nil {
		t.Errorf("a failed process-info read gave %q, not an error", got)
	}
	if got, err := leadReadsBuilderModel(run, []string{"s1", "s2"}); err != nil || !slices.Equal(got, []string{"opus", ""}) {
		t.Errorf("builder-model %q, %v", got, err)
	}
	if got, err := leadReadsBuildExists(run, fx.proj, []string{"s1"}); err != nil || !slices.Equal(got, []bool{false}) {
		t.Errorf("build-exists %v, %v", got, err)
	}
	if got, on, err := leadReadsUpgrade(run); err != nil || on || got != "" {
		t.Errorf("upgrade %q, %v, %v", got, on, err)
	}
	want := []leadReadsManual{{"s1", true}, {"", false}}
	if got, err := leadReadsManualSlug(run, []string{"s1", "review-s1"}); err != nil || !slices.Equal(got, want) {
		t.Errorf("manual-slug %+v, %v; want %+v", got, err, want)
	}
	got, err := leadReadsPRHeld(run, []string{u1, u2})
	if err != nil || len(got) != 2 || got[0] != "" || !strings.HasPrefix(got[1], "s2") {
		t.Errorf("pr-held %q, %v; want none for %s and a why naming s2 for %s", got, err, u1, u2)
	}
}
