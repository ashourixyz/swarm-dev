package stall

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The values these tests expect are what bin/lib/agents.sh's agent_stalled, stall_reads,
// wait_activity and stalled_state gave on the same inputs, their reads stubbed to log each call:
// the clock at epoch 10000, stall_minutes 30, the wait begun at 7600 (40 minutes before).

const (
	stalledTestNow   = 10000
	stalledTestSince = "7600"
	stalledTestPR    = "https://github.com/o/r/pull/7"
)

// stalledTestRunner answers testrun's ps read with a test run under pane shell 100, when test is
// set, and bgtasks' FileHeld with a file still held.
type stalledTestRunner struct {
	iface.AgentRunner
	test bool
}

func (r stalledTestRunner) Processes(string, time.Duration) (string, error) {
	cmd := "sleep 100"
	if r.test {
		cmd = "make test"
	}
	return "  100     1    01:00:00 -zsh\n  300   100       05:00 " + cmd + "\n", nil
}

func (stalledTestRunner) FileHeld(string, time.Duration) (bool, error) { return true, nil }

// stalledTestHost answers each gh call with upd, and logs it.
type stalledTestHost struct {
	upd string
	log *[]string
}

func (h stalledTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.log = append(*h.log, "gh "+args[2])
	return iface.GhResult{Stdout: []byte(h.upd + "\n")}
}

// stalledTestCase is one set of reads: the story the agent builds ("" for none), its worktree's
// time, its newest own work (0 for none), a test run, a background task, a PR's updatedAt and the
// signer's verdict.
type stalledTestCase struct {
	slug, ct string
	sl       int64
	test, bg bool
	upd      string
	signHeld bool
	log      []string // each read in the order it was asked: test, bg, gh <url>, sign <age>
}

// stalledTestLaunch is a session log with one background task launched at the clock's time.
var stalledTestLaunch = []string{
	`{"type":"assistant","timestamp":"1970-01-01T02:46:40Z","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"sleep 100","run_in_background":true}}]}}`,
	`{"type":"user","timestamp":"1970-01-01T02:46:40Z","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"Command running in background with ID: t1"}]},"toolUseResult":{"backgroundTaskId":"t1"}}`,
}

func (c *stalledTestCase) stalled() Stalled {
	var stories [][]string
	if c.slug != "" {
		stories = [][]string{{c.slug, "b", "building", "[" + stalledTestPR + "]"}}
	}
	return Stalled{
		Store:        fileStore{path: "/e.tsv"},
		Runner:       stalledTestRunner{test: c.test},
		Host:         stalledTestHost{upd: c.upd, log: &c.log},
		Events:       "/e.tsv",
		Stories:      stories,
		StallMinutes: 30,
		GHBound:      time.Second,
		Now:          func() time.Time { return time.Unix(stalledTestNow, 0) },
		Session: func(string) []string {
			c.log = append(c.log, "bg")
			if c.bg {
				return stalledTestLaunch
			}
			return nil
		},
		Newest:   func(string) (int64, bool) { return c.sl, c.sl != 0 },
		WorkTime: func(string) string { return c.ct },
		ProcessInfo: func(target string) string {
			c.log = append(c.log, "test")
			return `{"result":{"process_info":{"shell_pid":100}}}`
		},
		SignHeld: func(_, _, age string) bool {
			c.log = append(c.log, "sign "+age)
			return c.signHeld
		},
	}
}

// If the PR read moves before the test-run or background read, gh is asked for a busy builder and
// the testrun and bgtask rows go red; if the wait's start is kept in SignHeld's age, it reads 40, not
// 100, and the held and stalled rows go red.
func TestStalledAgentStalled(t *testing.T) {
	for name, tc := range map[string]struct {
		c    stalledTestCase
		line string
		log  []string
	}{
		"no story":                  {c: stalledTestCase{}},
		"an age under stall":        {c: stalledTestCase{slug: "s1", ct: "9000"}},
		"a test run":                {c: stalledTestCase{slug: "s1", test: true}, log: []string{"test"}},
		"a background task":         {c: stalledTestCase{slug: "s1", bg: true}, log: []string{"test", "bg"}},
		"a PR updated since":        {c: stalledTestCase{slug: "s1", upd: "9500"}, log: []string{"test", "bg", "gh " + stalledTestPR}},
		"held on a blocked signer":  {c: stalledTestCase{slug: "s1", ct: "4000", upd: "1000", signHeld: true}, log: []string{"test", "bg", "gh " + stalledTestPR, "sign 100"}},
		"stalled, with its line":    {c: stalledTestCase{slug: "s1", ct: "4000", upd: "1000"}, line: "40 bg=0 test=0 sign=0", log: []string{"test", "bg", "gh " + stalledTestPR, "sign 100"}},
		"an ISO updatedAt, stalled": {c: stalledTestCase{slug: "s1", upd: "1970-01-01T01:00:00Z"}, line: "40 bg=0 test=0 sign=0", log: []string{"test", "bg", "gh " + stalledTestPR, "sign 106"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := tc.c
			line, ok := c.stalled().AgentStalled("b", stalledTestSince, "p")
			if line != tc.line || ok != (tc.line != "") || !slices.Equal(c.log, tc.log) {
				t.Errorf("AgentStalled: %q, %v, asked %q; want %q, asked %q", line, ok, c.log, tc.line, tc.log)
			}
		})
	}
}

// If Reads asks the PRs, drops the sign read's story check or reads a read off, a row goes red.
func TestStalledReads(t *testing.T) {
	for name, tc := range map[string]struct {
		c    stalledTestCase
		line string
		log  []string
	}{
		"each read on":        {c: stalledTestCase{slug: "s1", ct: "4000", test: true, bg: true, signHeld: true}, line: "bg=1 test=1 sign=1", log: []string{"bg", "test", "sign 100"}},
		"none":                {c: stalledTestCase{slug: "s1"}, line: "bg=0 test=0 sign=0", log: []string{"bg", "test", "sign "}},
		"no story, no signer": {c: stalledTestCase{signHeld: true}, line: "bg=0 test=0 sign=0", log: []string{"bg", "test"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := tc.c
			if line := c.stalled().Reads("b", "p"); line != tc.line || !slices.Equal(c.log, tc.log) {
				t.Errorf("Reads: %q, asked %q; want %q, asked %q", line, c.log, tc.line, tc.log)
			}
		})
	}
}

// If Activity stops counting a sign in the wait's own second as progress, the own-second row prints
// activity=none and goes red.
func TestStalledActivity(t *testing.T) {
	since, _ := strconv.ParseInt(stalledTestSince, 10, 64)
	for name, tc := range map[string]struct {
		c    stalledTestCase
		line string
	}{
		"a commit in the wait's own second": {c: stalledTestCase{slug: "s1", ct: stalledTestSince}},
		"a session line during the wait":    {c: stalledTestCase{slug: "s1", ct: "7599", sl: since + 5}},
		"nothing":                           {c: stalledTestCase{slug: "s1", ct: "7599"}, line: "activity=none"},
		"nothing, with reads on":            {c: stalledTestCase{slug: "s1", ct: "7599", bg: true, signHeld: true}, line: "activity=bg,sign"},
		"a sign that is no number":          {c: stalledTestCase{slug: "s1", ct: "x"}, line: "activity=none"},
	} {
		t.Run(name, func(t *testing.T) {
			c := tc.c
			if line := c.stalled().Activity("b", "p", since); line != tc.line {
				t.Errorf("Activity: %q, want %q", line, tc.line)
			}
		})
	}
}

func TestStalledState(t *testing.T) {
	const line = "stalled: working 40 min with no commit, edit, own work in the session log or PR update"
	for out, want := range map[string]string{"40 bg=0 test=0 sign=0": line + "\nbg=0 test=0 sign=0", "40": line} {
		if got := StalledState(out); got != want {
			t.Errorf("StalledState(%q): %q, want %q", out, got, want)
		}
	}
}

// A prs field gives each URL grep -o finds in it, longest first, and a story with none gives none.
func TestStalledPRsOf(t *testing.T) {
	rows := [][]string{
		{"a", "b", "s", `["https://github.com/o/r/pull/7", https://github.com/o/r/pull/8]`},
		{"c", "d", "s"},
	}
	for slug, want := range map[string][]string{"a": {"https://github.com/o/r/pull/7", "https://github.com/o/r/pull/8"}, "c": nil, "z": nil} {
		if got := stalledPRsOf(slug, rows); !slices.Equal(got, want) {
			t.Errorf("stalledPRsOf(%q): %q, want %q", slug, got, want)
		}
	}
}
