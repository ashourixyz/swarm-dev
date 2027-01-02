package cmdevent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	cmdeventTestPR = "https://github.com/o/r/pull/9"
	// cmdeventTestFull is a recorded name past herdr's 32 characters, and cmdeventTestCut its cut.
	cmdeventTestFull = "port-frame-events-and-signals-in-go"
	cmdeventTestCut  = "port-frame-events-and-signals-in"
	cmdeventTestDie  = "close: the names recorded under " + cmdeventTestCut + " could not be read"
)

// cmdeventTestStart is when every test's command starts.
var cmdeventTestStart = time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

// cmdeventTestDeps is Deps over a temp project: story s1 on review round 3, story heldone held by its
// front matter and statehold by its state file alone, the names recorded given, and events after the
// three lines that make the round.
func cmdeventTestDeps(t *testing.T, recorded []string, events ...string) Deps {
	t.Helper()
	dir := t.TempDir()
	write := func(rel string, lines ...string) {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/stories/s1.md", "---", "status: ready", "held_for:", "---")
	write("docs/stories/heldone.md", "---", "status: ready", "held_for: top-rung", "---")
	write("docs/stories/statehold.md", "---", "status: ready", "---")
	write(".swarm/board-state/stories/statehold", "held_for: top-rung")
	write("events.tsv", append([]string{
		"2026-12-26T10:00:00Z\tstory\ts1\t-\tok",
		"2026-12-26T11:00:00Z\ttell:findings\ts1\t-\tok",
		"2026-12-26T12:00:00Z\ttell:findings\ts1\t-\tok",
	}, events...)...)
	return Deps{
		Items:   frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(dir, "docs"), ProjectDir: dir},
		Events:  filepath.Join(dir, "events.tsv"),
		Records: func() (closeagent.Records, error) { return closeagent.Records{Files: recorded}, nil },
		Now:     func() time.Time { return cmdeventTestStart },
	}
}

// cmdeventTestBegin is Start, which must not fail.
func cmdeventTestBegin(t *testing.T, d Deps, name string, args ...string) Event {
	t.Helper()
	e, err := Start(d, name, args)
	if err != nil {
		t.Fatalf("Start(%s %q): %v", name, args, err)
	}
	return e
}

// cmdeventTestShow is a line as command|target|outcome|fields, or none.
func cmdeventTestShow(l Line, logged bool) string {
	if !logged {
		return "none"
	}
	return strings.Join([]string{l.Command, l.Target, l.Outcome, strings.Join(l.Fields, " ")}, "|")
}

func TestLogged(t *testing.T) {
	worker := []string{"HOME=/h", "SWARM_UPGRADE_WORKER=1"}
	for _, c := range []struct {
		why, name string
		args      []string
		readOnly  bool
		environ   []string
		want      bool
	}{
		{"no command", "", nil, false, nil, false},
		{"a read-only command", "status", nil, true, nil, false},
		{"a command", "story", []string{"s1"}, false, nil, true},
		{"tidy alone", "tidy", nil, false, nil, false},
		{"tidy --board", "tidy", []string{"--board"}, false, nil, false},
		{"tidy --yes", "tidy", []string{"--yes"}, false, nil, true},
		{"tidy with --yes second", "tidy", []string{"--board", "--yes"}, false, nil, false},
		{"upgrade's starter", "upgrade", []string{"e1"}, false, nil, false},
		{"upgrade with the worker variable at 0", "upgrade", []string{"e1"}, false, []string{"SWARM_UPGRADE_WORKER=0"}, false},
		{"upgrade's worker", "upgrade", []string{"e1"}, false, worker, true},
		{"upgrade --foreground", "upgrade", []string{"e1", "--foreground"}, false, nil, true},
		{"upgrade with a longer flag", "upgrade", []string{"--foregrounds"}, false, nil, false},
	} {
		if got := Logged(c.name, c.args, c.readOnly, c.environ); got != c.want {
			t.Errorf("%s: Logged is %v, want %v", c.why, got, c.want)
		}
	}
}

// TestStart has each arm's command, target, ok outcome and fields as bash main's own case gave them for
// the same arguments. The agent name with é is as its tr gives it in the C locale, a dash
// a byte. A target of + or ! is main's, for a command that logs its lines itself.
func TestStart(t *testing.T) {
	d := cmdeventTestDeps(t, []string{cmdeventTestFull, "s1"})
	two := cmdeventTestPR + " " + cmdeventTestPR + "0"
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"agent", []string{"t", "N1 x", "/p"}, "agent|n1-x|ok|"},
		{"agent", []string{"t"}, "agent||ok|"},
		{"agent", []string{"t", "Café Frame Events And The Signals In Go"}, "agent|caf---frame-events-and-the-signa|ok|"},
		{"log-finding", []string{"k", cmdeventTestPR, "a", "line"}, "log-finding|k " + cmdeventTestPR + "|ok|"},
		{"log-finding", nil, "log-finding||ok|"},
		{"log-finding", []string{"k"}, "log-finding|k|ok|"},
		{"log-finding", []string{"--declined", "nit", "--because", "the reason", "--reviewer", "codex", "k", cmdeventTestPR, "t"}, "log-finding:declined|k " + cmdeventTestPR + "|ok|"},
		{"log-finding", []string{"--filed", "k", cmdeventTestPR, "t"}, "log-finding:filed|k " + cmdeventTestPR + "|ok|"},
		{"log-finding", []string{"--stale", "fixed since", "k", cmdeventTestPR, "t"}, "log-finding:stale|k " + cmdeventTestPR + "|ok|"},
		{"reconcile", nil, "reconcile|+|ok|"},
		{"unblock", nil, "unblock|+|ok|"},
		{"merge", []string{cmdeventTestPR}, "merge|!|ok|"},
		{"intervene", []string{"lead-hand", "other", "x"}, "intervene|!|ok|"},
		{"hold", []string{"s1", "x"}, "hold|!|ok|"},
		{"tidy", []string{"--yes"}, "tidy|-|ok|"},
		{"request", []string{"add", "--standing", "f.md"}, "request|-|ok|"},
		{"request", []string{"the user's words"}, "request|-|ok|"},
		{"request", nil, "request|-|ok|"},
		{"tell", []string{"s1", "findings", "f.md"}, "tell:findings|s1|ok|"},
		{"tell", []string{"s1", "nudge", "f.md"}, "tell:nudge|s1|ok|"},
		{"tell", []string{"s1", "resume", "f.md"}, "tell:resume|s1|ok|"},
		{"tell", []string{"s1", "note", "f.md"}, "tell:note|s1|ok|"},
		{"tell", []string{"s1"}, "tell|s1|ok|"},
		{"tell", []string{"s1", "bogus", "f.md"}, "tell|s1|ok|"},
		{"tell", []string{"s1", "/tmp/f.md"}, "tell|s1|ok|"},
		{"close", nil, "close||ok|"},
		{"close", []string{"s1"}, "close|s1|ok|"},
		{"close", []string{"s1", "bound"}, "close:bound|s1|ok|"},
		{"close", []string{"s1", "--drop"}, "close|s1|ok|"},
		{"upgrade", []string{"--foreground", "e1"}, "upgrade|e1|ok|"},
		{"upgrade", []string{"e1", "--foreground"}, "upgrade|e1|ok|"},
		{"upgrade", []string{"--foreground"}, "upgrade||ok|"},
		{"reset", []string{"s1", "re-scoped", "to the parser"}, "reset|s1|ok (re-scoped to the parser)|"},
		{"reset", []string{"heldone", "why"}, "reset:held|heldone|ok (why)|"},
		{"reset", []string{"statehold", "why"}, "reset:held|statehold|ok (why)|"},
		{"reset", []string{"gone", "why"}, "reset|gone|ok (why)|"},
		{"reset", []string{"../stories/heldone", "why"}, "reset|../stories/heldone|ok (why)|"},
		{"drop", []string{"heldone", "failed on Fable"}, "drop|heldone|ok (failed on Fable)|"},
		{"dialog", []string{"y1", "accepted"}, "dialog|y1|ok (accepted)|"},
		{"dialog", []string{"y1"}, "dialog|y1|ok ()|"},
		{"review", []string{"s1", cmdeventTestPR, cmdeventTestPR + "0"}, "review|s1|ok (" + two + ")|"},
		{"review", []string{"s1", "--head", "abc", cmdeventTestPR, cmdeventTestPR + "0"}, "review|s1|ok (" + two + ")|"},
		{"board-pr", []string{"start", "b1"}, "board-pr:start|b1|ok|"},
		{"board-pr", []string{"open", "b1", "f"}, "board-pr:open|b1|ok|"},
		{"board-pr", []string{"done", "b1"}, "board-pr:done|b1|ok|"},
		{"board-pr", []string{"bogus", "b1"}, "board-pr|b1|ok|"},
		{"story", []string{"s1"}, "story|s1|ok|"},
		{"story", []string{"--strict", "s1"}, "story|s1|ok|"},
		{"step-up", []string{"s1", "stall"}, "step-up|s1|ok|"},
		{"step-up", []string{"--resume", "s1"}, "step-up:resume|s1|ok|"},
		{"review-agent", []string{"s1", cmdeventTestPR}, "review-agent|s1|ok|round=3"},
		{"review-agent", []string{"--next", "s1"}, "review-agent:next|s1|ok (round 3)|round=3"},
		{"review-agent", []string{"--recheck", "s1"}, "review-agent:recheck|s1|ok|"},
		{"finish", []string{"s1"}, "finish|s1|ok|"},
		{"conduct", nil, "conduct||ok|"},
	} {
		e := cmdeventTestBegin(t, d, c.name, c.args...)
		got := cmdeventTestShow(Line{Command: e.Command, Target: e.target, Outcome: e.ok, Fields: e.fields}, true)
		if got != c.want {
			t.Errorf("%s %q:\n got  %s\n want %s", c.name, c.args, got, c.want)
		}
		if !slices.Equal(e.Args, c.args) {
			t.Errorf("%s %q: the entry gets %q", c.name, c.args, e.Args)
		}
	}
}

func TestStartCloseCut(t *testing.T) {
	for _, c := range []struct {
		why      string
		recorded []string
		want     string
	}{
		{"a cut one recorded name has", []string{cmdeventTestFull, "s1"}, cmdeventTestFull},
		{"a cut two names share", []string{cmdeventTestFull, cmdeventTestCut + "-py"}, cmdeventTestCut},
		{"a cut no name has", []string{"s1"}, cmdeventTestCut},
	} {
		args := []string{cmdeventTestCut, "stalled", "--drop"}
		e := cmdeventTestBegin(t, cmdeventTestDeps(t, c.recorded), "close", args...)
		if e.Command != "close:stalled" || e.target != c.want {
			t.Errorf("%s: %s %s, want close:stalled %s", c.why, e.Command, e.target, c.want)
		}
		if want := []string{c.want, "stalled", "--drop"}; !slices.Equal(e.Args, want) {
			t.Errorf("%s: the entry gets %q, want %q", c.why, e.Args, want)
		}
		if args[0] != cmdeventTestCut {
			t.Errorf("%s: Start changed its caller's arguments to %q", c.why, args)
		}
	}
}

func TestStartCloseRecordsUnread(t *testing.T) {
	d := cmdeventTestDeps(t, nil)
	d.Records = func() (closeagent.Records, error) { return closeagent.Records{}, errors.New("no such folder") }
	e, err := Start(d, "close", []string{cmdeventTestCut})
	if err == nil || err.Error() != cmdeventTestDie {
		t.Errorf("the error is %v, want %s", err, cmdeventTestDie)
	}
	if e.Command != "" || e.target != "" {
		t.Errorf("a failed Start gives an event to log: %+v", e)
	}
	if _, err := Start(d, "close", nil); err != nil {
		t.Errorf("a close with no name read the records: %v", err)
	}
}

func TestEnd(t *testing.T) {
	const later, earlier = "2026-12-27T10:00:05Z", "2026-12-27T09:59:59Z"
	escalate := func(at, slug, outcome string) string { return at + "\tescalate\t" + slug + "\t-\t" + outcome }
	for _, c := range []struct {
		why, events string
		cmd         []string
		code        int
		die, want   string
	}{
		{"ok", "", []string{"finish", "s1"}, 0, "", "finish|s1|ok|"},
		{"ok with its reason", "", []string{"drop", "z1", "a reason"}, 0, "", "drop|z1|ok (a reason)|"},
		{"ok keeps round=", "", []string{"review-agent", "--next", "s1"}, 0, "", "review-agent:next|s1|ok (round 3)|round=3"},
		{"the die line", "", []string{"story", "nope"}, 1, "no story nope\nits second line\n", "story|nope|no story nope|"},
		{"a die keeps round=", "", []string{"review-agent", "s1"}, 1, "not a PR URL\n", "review-agent|s1|not a PR URL|round=3"},
		{"no die line", "", []string{"review", "nope", cmdeventTestPR}, 3, "", "review|nope|failed (exit 3)|"},
		{"an empty first die line", "", []string{"story", "nope"}, 1, "\nsecond\n", "story|nope|failed (exit 1)|"},
		{"a per-item command", "", []string{"reconcile"}, 0, "", "none"},
		{"a per-item command that fails", "", []string{"reconcile"}, 1, "no gh\n", "reconcile||no gh|"},
		{"a command that logs its own lines", "", []string{"merge", cmdeventTestPR}, 0, "", "none"},
		{"such a command that fails", "", []string{"merge", cmdeventTestPR}, 1, "red\n", "none"},
		{"restart", "", []string{"restart", "s1"}, 0, "", "none"},
		{"a failed restart", "", []string{"restart", "s1"}, 1, "not ready\n", "restart|s1|not ready|"},
		{"a queued tell", "", []string{"tell", "s1", "findings", "f"}, 0, "queued: s1 (busy)\n", "tell:findings|s1|queued: s1 (busy)|"},
		{"a replaced tell", "", []string{"tell", "s1", "nudge", "f"}, 0, "replaced: s1's nudge tell\n", "tell:nudge|s1|replaced: s1's nudge tell|"},
		{"a tell with another line", "", []string{"tell", "s1", "nudge", "f"}, 0, "told\n", "tell:nudge|s1|ok|"},
		{"a queued: line of another command", "", []string{"finish", "s1"}, 0, "queued: s1\n", "finish|s1|ok|"},
		{"a close a step-up took", escalate(later, "s1", "ok (stall: opus)"), []string{"close", "s1", "stalled"}, 0, "", "none"},
		{"in the second it started", escalate("2026-12-27T10:00:00Z", "s1", "ok (stall)"), []string{"close", "s1"}, 0, "", "none"},
		{"a failed close a step-up took", escalate(later, "s1", "ok (stall)"), []string{"close", "s1"}, 1, "still open\n", "close|s1|still open|"},
		{"a step-up before the close", escalate(earlier, "s1", "ok (stall)"), []string{"close", "s1"}, 0, "", "close|s1|ok|"},
		{"another story's step-up", escalate(later, "s2", "ok (stall)"), []string{"close", "s1"}, 0, "", "close|s1|ok|"},
		{"a step-up that failed", escalate(later, "s1", "no worktree"), []string{"close", "s1"}, 0, "", "close|s1|ok|"},
		{"a step-up under the cut's full name", escalate(later, cmdeventTestFull, "ok (stall)"), []string{"close", cmdeventTestCut}, 0, "", "none"},
		{"another command after a step-up", escalate(later, "s1", "ok (stall)"), []string{"finish", "s1"}, 0, "", "finish|s1|ok|"},
	} {
		d := cmdeventTestDeps(t, []string{cmdeventTestFull}, c.events)
		got := cmdeventTestShow(cmdeventTestBegin(t, d, c.cmd[0], c.cmd[1:]...).End(d, c.code, c.die))
		if got != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.why, got, c.want)
		}
	}
}

func TestInterrupted(t *testing.T) {
	d := cmdeventTestDeps(t, nil)
	for _, c := range []struct {
		cmd  []string
		want string
	}{
		{[]string{"tell", "s1", "findings", "f"}, "tell:findings|s1|interrupted|"},
		{[]string{"reconcile"}, "reconcile||interrupted|"},
		{[]string{"merge", cmdeventTestPR}, "merge||interrupted|"},
		{[]string{"tidy", "--yes"}, "tidy|-|interrupted|"},
		{[]string{"review-agent", "s1"}, "review-agent|s1|interrupted|"},
	} {
		got := cmdeventTestShow(cmdeventTestBegin(t, d, c.cmd[0], c.cmd[1:]...).Interrupted(), true)
		if got != c.want {
			t.Errorf("%q:\n got  %s\n want %s", c.cmd, got, c.want)
		}
	}
}
