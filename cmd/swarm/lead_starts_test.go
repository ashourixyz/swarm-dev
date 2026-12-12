package main

// These tests hand each _lead-starts func a stub runner (lead_reads_test.go's leadReadsStub), which
// records what it was asked and prints a canned answer, and check the parse and every refusal. One test
// runs the real arm (bin/swarm.sh's _lead-starts) on a fixture project, on cases that start nothing, so
// the stubs' records are the ones bash prints.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// leadStartsResumed is the exit lead_sleep_exit gives agent a for a stop already resumed.
const leadStartsResumed = "none, wait --lead resumed it (swarm.sh tell a resume <file>)"

// If a func misparses a record, or asks the arm with the wrong args, this goes red.
func TestLeadStartsParse(t *testing.T) {
	s := &leadReadsStub{out: "review-restart\t0\n"}
	started, err := leadStartsReviewRestart(s.run, "s1", "https://g/o/r/pull/8", 2)
	if err != nil || !started || !slices.Equal(s.args, []string{"review-restart", "s1", "https://g/o/r/pull/8", "2"}) {
		t.Errorf("review-restart %v, %v, args %q; want started", started, err, s.args)
	}
	s = &leadReadsStub{out: "review-restart\t1\n"}
	if started, err := leadStartsReviewRestart(s.run, "s1", "u", 3); err != nil || started {
		t.Errorf("review-restart %v, %v; want not started", started, err)
	}

	s = &leadReadsStub{out: "sleep-exit\t0\t" + leadStartsResumed + "\n"}
	q := leadStartsSleep{Agent: "a", Stop: "1700", Read: "/r/@1", Pane: "w:p8", LastKind: "sleep", Kind: "sleep"}
	isNew, exit, err := leadStartsSleepExit(s.run, q)
	if err != nil || isNew || exit != leadStartsResumed || !slices.Equal(s.args, []string{"sleep-exit", "a", "1700", "/r/@1", "w:p8", "0", "sleep", "sleep"}) {
		t.Errorf("sleep-exit %v, %q, %v, args %q", isNew, exit, err, s.args)
	}
	s = &leadReadsStub{out: "sleep-exit\t1\tswarm.sh tell a resume <file>, which wait --lead could not start\n"}
	q.New, q.LastKind, q.Kind = true, "-", "outage"
	isNew, exit, err = leadStartsSleepExit(s.run, q)
	if err != nil || !isNew || exit != "swarm.sh tell a resume <file>, which wait --lead could not start" || s.args[5] != "1" || s.args[7] != "outage" {
		t.Errorf("a new outage stop %v, %q, %v, args %q", isNew, exit, err, s.args)
	}
}

// If a func takes a failed or cut run, no record, two records, another kind's record or a bad answer
// as an answer, or starts bash for a kind it does not resume, this goes red.
func TestLeadStartsRefusals(t *testing.T) {
	canned := func(out string) leadReadsRunner { return (&leadReadsStub{out: out}).run }
	sleep := leadStartsSleep{Agent: "a", Stop: "1", Pane: "w:p", LastKind: "sleep", Kind: "sleep"}
	sleepErr := func(run leadReadsRunner) error { _, _, err := leadStartsSleepExit(run, sleep); return err }
	cases := map[string]error{
		"a failed review-restart":       leadReadsErr(leadStartsReviewRestart((&leadReadsStub{out: "review-restart\t0\n", code: 1}).run, "s", "u", 1)),
		"a failed sleep-exit":           sleepErr((&leadReadsStub{out: "sleep-exit\t0\tnone\n", code: 1}).run),
		"no record":                     leadReadsErr(leadStartsReviewRestart(canned(""), "s", "u", 1)),
		"a record with no newline":      leadReadsErr(leadStartsReviewRestart(canned("review-restart\t0"), "s", "u", 1)),
		"two records":                   leadReadsErr(leadStartsReviewRestart(canned("review-restart\t0\nreview-restart\t0\n"), "s", "u", 1)),
		"another kind's record":         leadReadsErr(leadStartsReviewRestart(canned("sleep-exit\t0\n"), "s", "u", 1)),
		"a line with no tab":            leadReadsErr(leadStartsReviewRestart(canned("review-restart 0\n"), "s", "u", 1)),
		"an exit that is not 0 or 1":    leadReadsErr(leadStartsReviewRestart(canned("review-restart\t2\n"), "s", "u", 1)),
		"a sleep-exit with no exit":     sleepErr(canned("sleep-exit\t0\n")),
		"a sleep-exit with empty exit":  sleepErr(canned("sleep-exit\t0\t\n")),
		"a new flag that is not 0 or 1": sleepErr(canned("sleep-exit\tyes\tnone\n")),
	}
	for name, err := range cases {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	cut := (&leadReadsStub{out: "review-restart\t0\n", code: bridgeCutExit}).run
	if _, err := leadStartsReviewRestart(cut, "s", "u", 1); !errors.Is(err, errLeadStartsCut) {
		t.Errorf("a cut run: %v; want errLeadStartsCut", err)
	}
	s := &leadReadsStub{out: "sleep-exit\t0\tnone\n"}
	other := sleep
	other.Kind = "prompt"
	if _, _, err := leadStartsSleepExit(s.run, other); err == nil || s.runs != 0 {
		t.Errorf("a prompt stop: %v, %d runs; want an error and no run", err, s.runs)
	}
}

// leadStartsArmRunner is a runner that starts the real _lead-starts arm in fx's project.
func leadStartsArmRunner(t *testing.T, fx nextArmsFx) leadReadsRunner {
	return func(stdin io.Reader, stdout io.Writer, args ...string) int {
		ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", append([]string{fx.swarm, "_lead-starts"}, args...)...)
		var errb bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = fx.proj, nextArmsEnv(fx), stdin, stdout, &errb
		err := cmd.Run()
		if errb.Len() > 0 {
			t.Logf("_lead-starts %q stderr:\n%s", args, errb.String())
		}
		var exitErr *exec.ExitError
		switch {
		case err == nil:
			return 0
		case errors.As(err, &exitErr):
			return exitErr.ExitCode()
		}
		t.Fatalf("_lead-starts %q: %v", args, err)
		return 1
	}
}

// If the arm's records drift from what the funcs parse, or it takes a wrong count of arguments, this
// goes red. Neither case starts anything: no review start is on record to restart, and the resume on
// record for the stop is a live pid's (this test's own).
func TestLeadStartsArm(t *testing.T) {
	fx := nextArmsSetup(t)
	run := leadStartsArmRunner(t, fx)
	if started, err := leadStartsReviewRestart(run, "s1", "https://github.com/o/svc/pull/8", 2); err != nil || started {
		t.Errorf("review-restart with no start on record %v, %v; want not started", started, err)
	}
	if _, err := os.Stat(filepath.Join(fx.proj, ".swarm", "lead", "review-s1.restart.pid")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("review-restart left a restart pid: %v", err)
	}
	nextArmsWrite(t, filepath.Join(fx.proj, ".swarm", "lead", "resume", "a.pid"), strconv.Itoa(os.Getpid())+" 1700\n")
	// A read that shows no stop has no sum, which is no sign of a new stop (same_sleep).
	nextArmsWrite(t, filepath.Join(fx.root, "read"), "⏺ Running the tests.\n")
	q := leadStartsSleep{Agent: "a", Stop: "1700", Read: filepath.Join(fx.root, "read"), Pane: "w:p8", LastKind: "sleep", Kind: "sleep"}
	if isNew, exit, err := leadStartsSleepExit(run, q); err != nil || isNew || exit != leadStartsResumed {
		t.Errorf("sleep-exit for a resumed stop %v, %q, %v; want not new, %q", isNew, exit, err, leadStartsResumed)
	}
	if _, err := leadStartsRecord(run, leadStartsSleepExitKind, "a"); err == nil {
		t.Error("sleep-exit with one argument: no error")
	}
}
