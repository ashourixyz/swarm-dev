package main

// These tests hand each _lead-reads func a stub runner, which records what it was asked and prints a
// canned answer, and check the parse and every refusal. One test runs the real arm (bin/swarm.sh's
// _lead-reads) on a fixture project, so the stubs' records are the ones bash prints.

import (
	"bytes"
	"context"
	"errors"
	"io"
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
