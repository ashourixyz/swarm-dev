package codexreview

// refusals_test.go holds the runs of Review that start no codex, or in which a fallback must not start,
// and the seams and arguments a run hands codex.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// refusalsNoCodex is a codex that must not start: a start fails the test.
type refusalsNoCodex struct{ t *testing.T }

func (c refusalsNoCodex) StartCodex(s iface.CodexStart) (iface.CodexRun, error) {
	c.t.Errorf("codex started with %q, want no start", s.Args)
	return nil, errors.New("no codex here")
}

// refusalsBoard is a board with s1, a story codex can review, and s3, which has no Done when item.
func refusalsBoard(t *testing.T) string {
	t.Helper()
	board := t.TempDir()
	if err := os.Mkdir(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"s1": "**Done when:**\n- it holds\n",
		"s3": "**Done when:**\n\n**From review:**\n- a review item\n",
	} {
		if err := os.WriteFile(filepath.Join(board, "stories", name+".md"), []byte("---\ntouches: [x.sh]\n---\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return board
}

// refusalsRun runs Review over codex with in's Base, times, folders and agent filled in where it has none,
// its clock now and sleep, and gives its end and the events it logged.
func refusalsRun(t *testing.T, codex iface.Codex, in ReviewInput, now func() time.Time, sleep func(time.Duration)) (ReviewEnd, []string) {
	t.Helper()
	var events []string
	var stderr bytes.Buffer
	procs, _ := codex.(StopProcs) // none for a codex no case stops
	d := ReviewDeps{Store: store.Files{}, Codex: codex, Procs: procs,
		Fields:   func(_, story string) string { return strings.TrimSpace("slug=" + story + " role=code") },
		FM:       func(string, string) []byte { return []byte("[x.sh]\n") },
		Declines: func() []byte { return nil },
		Event: func(command, target, outcome string, _ ...string) {
			events = append(events, command+" "+target+" "+outcome)
		},
		Fallback: FallbackDeps{Now: now}, // outside herdr, so one that starts says so and does no more
		Now:      now, Sleep: func(_ context.Context, d time.Duration) { sleep(d) }, Out: &stderr, Err: &stderr}
	in.Base, in.Minutes, in.Project = "main", 10, t.TempDir()
	if in.Tmp == "" {
		in.Tmp = t.TempDir()
	}
	end := Review(context.Background(), d, in)
	if stderr.Len() > 0 {
		t.Logf("Review said %s", stderr.String())
	}
	return end, events
}

// TestRefusals: a PR that is no PR URL, a story that is no slug, has no file or has no Done when item, and
// a temp folder that cannot be made each end the run with their line before codex starts. If a check goes,
// codex reviews the wrong thing, or nothing, and a row goes red.
func TestRefusals(t *testing.T) {
	board := refusalsBoard(t)
	missing := filepath.Join(board, "no-such-folder")
	noPR := func(pr string) ReviewEnd { return reviewDie("SWARM_PR: not a PR URL '" + pr + "'") }
	for _, c := range []struct {
		name string
		in   ReviewInput
		want ReviewEnd
	}{
		{"a PR as owner/repo#n", ReviewInput{Story: "s1", PR: "o/r#12"}, noPR("o/r#12")},
		{"a PR number with a letter after it", ReviewInput{Story: "s1", PR: "https://github.com/o/r/pull/12x"}, noPR("https://github.com/o/r/pull/12x")},
		{"a PR URL with a word after it", ReviewInput{Story: "s1", PR: "https://github.com/o/r/pull/12 x"}, noPR("https://github.com/o/r/pull/12 x")},
		{"a PR on another host", ReviewInput{Story: "s1", PR: "https://example.com/o/r/pull/12"}, noPR("https://example.com/o/r/pull/12")},
		{"a story that is a path", ReviewInput{Story: "../epics/e1"}, reviewDie("SWARM_STORY: bad slug '../epics/e1'")},
		{"a story with no file", ReviewInput{Story: "missing"},
			reviewDie("SWARM_STORY=missing: no story file " + board + "/stories/missing.md")},
		{"a story with no Done when item", ReviewInput{Story: "s3"},
			reviewDie("SWARM_STORY=s3: " + board + "/stories/s3.md has no **Done when** with an item under it")},
		{"a temp folder that cannot be made", ReviewInput{Tmp: missing},
			ReviewEnd{Message: "mktemp: cannot make a folder in " + missing + ": ", Exit: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.in.Board = board
			end, events := refusalsRun(t, refusalsNoCodex{t}, c.in, time.Now, func(time.Duration) {})
			if end.Exit != 1 || end.Die != c.want.Die || !strings.HasPrefix(end.Message, c.want.Message) || end.Fields != nil {
				t.Errorf("Review ended %+v, want %+v", end, c.want)
			}
			if len(events) != 0 {
				t.Errorf("Review logged %q, want no line", events)
			}
		})
	}
}

// TestRefusalsCodexOff: with the codex setting off, codex-review says so, exits 0 with codex=off beside the
// run's own fields and starts no codex, for a story or none. If it started one, a project with a review bot
// would pay for both reviews.
func TestRefusalsCodexOff(t *testing.T) {
	for story, fields := range map[string][]string{"s1": {"slug=s1", "role=code", "codex=off"}, "": {"role=code", "codex=off"}} {
		end, events := refusalsRun(t, refusalsNoCodex{t}, ReviewInput{Story: story, Codex: "off", Board: refusalsBoard(t)}, time.Now, func(time.Duration) {})
		if !slices.Equal(end.Fields, fields) || end.Out != "codex skipped: off\n" || end.Message != "" || end.Exit != 0 || len(events) != 0 {
			t.Errorf("story %q: Review ended %+v and logged %q, want fields %q and its skipped line alone", story, end, events, fields)
		}
	}
}

// refusalsClock is a clock its sleeps move, and a codex that exits 0 once it has run for lasts on it, or
// at a signal, so a run that times it out fails its case and does not hang. It keeps codex's start, and the
// mode and the names of the folder its log goes in.
type refusalsClock struct {
	*stopFake
	now    time.Time
	ends   time.Time
	lasts  time.Duration
	exited chan struct{}
	start  iface.CodexStart
	mode   os.FileMode
	names  []string
	err    error
}

func (c *refusalsClock) StartCodex(s iface.CodexStart) (iface.CodexRun, error) {
	c.start, c.ends = s, c.now.Add(c.lasts)
	if c.err = os.WriteFile(s.Log, []byte("No findings.\n"), 0o600); c.err != nil {
		return nil, c.err
	}
	dir := filepath.Dir(s.Log)
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	c.mode = info.Mode().Perm()
	entries, err := os.ReadDir(dir)
	for _, e := range entries {
		c.names = append(c.names, e.Name())
	}
	return c, err
}

func (c *refusalsClock) sleep(d time.Duration) {
	c.now = c.now.Add(d)
	if !c.now.Before(c.ends) {
		c.end()
	}
}

func (c *refusalsClock) end() {
	if !c.Exited() {
		close(c.exited)
	}
}

func (c *refusalsClock) Signal(pid int, sig iface.ProcSignal) error {
	c.end()
	return c.stopFake.Signal(pid, sig)
}

func (c *refusalsClock) Pid() int { return stopCodex }

func (c *refusalsClock) Exited() bool {
	select {
	case <-c.exited:
		return true
	default:
		return false
	}
}

func (c *refusalsClock) Wait() int { <-c.exited; return 0 }

// TestRefusalsSeams runs a codex that ends before its time, over a fake clock. Seconds or a grace that is no
// whole number is ignored for codex_minutes and the shipped grace, and the sleep scale quickens the polls
// alone. If a bad value were taken as 0, or the scale cut codex's time, codex would be timed out here. A
// story's codex gets the safe settings, then the story's prompt and no base, and a log alone in a folder
// only its owner can read.
func TestRefusalsSeams(t *testing.T) {
	board := refusalsBoard(t)
	for _, c := range []struct {
		name, seconds, grace, scale string
		lasts, grants               time.Duration
	}{
		{"fractions", "2.5", "2.5", "1", 30 * time.Second, ReviewGraceSeconds * time.Second},
		{"words", "x", "x", "1", 30 * time.Second, ReviewGraceSeconds * time.Second},
		{"a quick scale", "3", "7", "0.01", 2 * time.Second, 7 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SWARM_SLEEP_SCALE", c.scale)
			f := &refusalsClock{stopFake: stopNewFake(), now: time.Unix(0, 0), lasts: c.lasts, exited: make(chan struct{})}
			end, events := refusalsRun(t, f, ReviewInput{Story: "s1", Seconds: c.seconds, Grace: c.grace, Board: board},
				func() time.Time { return f.now }, f.sleep)
			if f.err != nil {
				t.Fatal(f.err)
			}
			if want := []string{"slug=s1", "role=code", "codex=reviewed", "findings=0"}; !slices.Equal(end.Fields, want) || end.Exit != 0 || len(events) != 0 {
				t.Errorf("Review ended %+v and logged %q, want fields %q", end, events, want)
			}
			if f.start.Grace != c.grants {
				t.Errorf("codex's grace is %v, want %v", f.start.Grace, c.grants)
			}
			safe := append([]string{"exec", "review"}, reviewSafeArgs...)
			if got := f.start.Args; len(got) != len(safe)+1 || !slices.Equal(got[:len(safe)], safe) || !strings.Contains(got[len(safe)], "- it holds") {
				t.Errorf("codex ran with %q, want %q then the story's prompt", got, safe)
			}
			if f.mode != 0o700 || !slices.Equal(f.names, []string{reviewLog}) {
				t.Errorf("codex's log is in a folder of mode %o with %q, want 700 with the log alone", f.mode, f.names)
			}
		})
	}
}

// TestRefusalsQuotedLimit: a codex that exits 0 has reviewed, though its last lines hold a limit's words, as
// a review of this repo's own code may. If the log were read for a limit whatever the exit, the review
// would be thrown away for an incident and a fallback.
func TestRefusalsQuotedLimit(t *testing.T) {
	f := &reviewTestCodex{t: t, log: "review: one\nERROR: rate limit exceeded: Your requests have exceeded token rate limit.\n"}
	end, events := refusalsRun(t, f, ReviewInput{Model: "sonnet"}, time.Now, func(time.Duration) {})
	if want := []string{"role=code", "codex=reviewed", "findings=0"}; !slices.Equal(end.Fields, want) || end.Message != "" || end.Exit != 0 {
		t.Errorf("Review ended %+v, want fields %q and no line", end, want)
	}
	if len(events) != 0 || len(f.args) != 1 {
		t.Errorf("Review logged %q and ran codex %d times, want no line and once", events, len(f.args))
	}
}
