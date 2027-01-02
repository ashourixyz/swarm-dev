package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// eventsCommandLog is events.tsv in project, and its text; "" when there is none.
func eventsCommandLog(t *testing.T, project string) string {
	t.Helper()
	data, err := os.ReadFile(project + "/.swarm/events.tsv")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// If a logged command failed because its events.tsv line could not be written, a full disk or a read-only
// .swarm would stop every command that changes state: this goes red. The command does its work, exits as it
// did, and the log keeps the lines it had.
func TestEventsCommandUnwritableLog(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a file whatever its mode")
	}
	project := t.TempDir()
	log := project + "/.swarm/events.tsv"
	const was = "2026-12-01T00:00:00Z\tfinish\ts0\t-\tok\n"
	nextArmsWrite(t, log, was)
	for path, mode := range map[string]os.FileMode{log: 0o444, project + "/.swarm": 0o555} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(project+"/.swarm", 0o755) }) // else TempDir's own cleanup says so
	for _, want := range []int{0, 3} {
		var stdout, stderr bytes.Buffer
		c := &call{stdout: &stdout, stderr: &stderr, store: store.Files{}, dispatched: true,
			frame: frame{home: t.TempDir(), project: project, board: project + "/docs", eventsLog: log}}
		table := map[string]entry{"finish": {run: func(c *call) int { _, _ = c.stdout.Write([]byte("done\n")); return want }}}
		code := run(table, []string{"finish", "s1"}, c)
		if code != want || stdout.String() != "done\n" || stderr.String() != "" {
			t.Errorf("a command that exits %d: code %d, stdout %q, stderr %q; want its own code and output alone", want, code, stdout.String(), stderr.String())
		}
	}
	if got := eventsCommandLog(t, project); got != was {
		t.Errorf("events.tsv = %q, want it as it was, %q", got, was)
	}
}

// If a command that changes state (story, say) were declared read-only, in readOnly or by a file in
// bin/readonly/, its runs would leave no line, and one that only reads (grants, say) would add a line a run
// if it lost its place there: this goes red. A new user command that is logged goes in this list. The _
// helpers are not in it.
func TestEventsCommandLogsEachWriter(t *testing.T) {
	want := strings.Fields(`agent board-pr close codex-review conduct dialog drop finish handover hold init
		intervene log-finding merge outside-check plan-unasked reconcile request reset restart review review-agent step-up story
		tell tidy unblock update upgrade version`)
	readOnly := readOnlyNames(store.Files{}, readOnlyHome)
	var got []string
	for name, e := range entries {
		if !e.fixture && !strings.HasPrefix(name, "_") && !slices.Contains(readOnly, name) {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the user commands that are not read-only are %q, want %q", got, want)
	}
}

// If the Event storyDeps hands Build stopped writing to events.tsv, an escalate build would start with no
// escalate line, and the step-ups would miss from the training data: this goes red. Build's own rule for
// when it calls Event is TestBuildEscalate's (internal/story).
func TestEventsCommandStoryEscalates(t *testing.T) {
	project := t.TempDir()
	t.Setenv("HERDR_PANE_ID", "w:me")
	c := &call{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, store: store.Files{},
		frame: readFrame(append(frameStoryHandoff(""), envProject+"="+project, envHome+"="+project))}
	d, err := storyDeps(c, "x1", nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Event("escalate", "ok (attempt 3)")
	got := eventsCommandLog(t, project)
	if at, rest, _ := strings.Cut(got, "\t"); at == "" || rest != "escalate\tx1\tw:me\tok (attempt 3)\n" {
		t.Errorf("events.tsv = %q, want one line: a time, escalate, x1, w:me, ok (attempt 3)", got)
	}
}

// If the review entry read the round, the head file or the log of another story or project, or its events
// went nowhere, a round a builder answered with declines alone would log as a pass: this goes red. Which
// round that is, and the lines written for it, are TestDeclineOnlyRoundRecorded's and TestMark's
// (internal/review).
func TestEventsCommandReviewDeclineOnly(t *testing.T) {
	const moved = "2222222222222222222222222222222222222222"
	for _, tc := range []struct{ name, head, want string }{
		{"the head the findings were on", reviewHandoverHead, "decline-only|s1|ok (round 1) ~~ round=1 verdict=decline-only\n" +
			"review-finished|s1|ok ~~ round=1 verdict=decline-only head=" + reviewHandoverHead},
		{"a head past it", moved, "review-finished|s1|ok ~~ round=2 verdict=pass head=" + reviewHandoverHead},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reviewHandoverStubs(t, "echo '"+strings.Replace(reviewThreadsTestPage, `"Bot"`, `"User"`, 1)+"'")
			c, out, errs := reviewTestCall(t, "done")
			reviewTestWrite(t, c.frame.eventsLog, "2026-12-01T00:00:00Z\treview-agent\ts1\tw:1\tok\n2026-12-01T00:01:00Z\ttell:findings\ts1\tw:1\tok\n")
			reviewTestWrite(t, c.frame.project+"/.swarm/reviews/s1.head", tc.head+"\n")
			c.args = []string{"s1", "--head", reviewHandoverHead, reviewTestURL}
			if code := reviewCmd(c); code != 0 {
				t.Fatalf("review exited %d, stdout %q, stderr %q", code, out.String(), errs.String())
			}
			lines := mainLoggedLines(t, c.frame.project)
			if got := strings.Join(lines[2:], "\n"); got != tc.want {
				t.Errorf("review logged %q; want %q", got, tc.want)
			}
		})
	}
}
