package restart

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
)

// The lines these tests want are bash's, copied from restart_resume, restart_fresh, restart_fresh_ready
// and restart_settle (bin/lib/lifecycle.sh) and from tests/restart_test.sh's recorded runs.

// startHerdr is herdr under resumestart's Restart: each agent start answered from starts in turn (ok
// once they run out), the report with report, and every call logged into the fake's log.
type startHerdr struct {
	iface.Panes
	f      *startFake
	starts []iface.HerdrCall
	report iface.HerdrCall
}

func (h *startHerdr) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	h.f.add(fmt.Sprintf("herdr start %s %s %v %v", a.Name, a.Pane, a.Timeout, a.Args))
	if len(h.starts) == 0 {
		return iface.HerdrCall{}
	}
	c := h.starts[0]
	h.starts = h.starts[1:]
	return c
}

func (h *startHerdr) ReportAgent(pane string, r iface.AgentReport) iface.HerdrCall {
	h.f.add(fmt.Sprintf("herdr report %s %s %v", pane, r.Session, r.Argv))
	return h.report
}

func (h *startHerdr) PaneClose(pane string, _ time.Duration) (string, string, error) {
	h.f.add("herdr close " + pane)
	return "", "", nil
}

// startFake logs each dep's call; its fields say how each answers.
type startFake struct {
	log                          []string
	herdr                        *startHerdr
	policy, goal                 string
	policyErr, goalErr, baseErr  error
	trustErr, herdrErr, briefErr error
	deliver, start               StartRun
	late                         int
	goalSendErr                  error
	stop                         context.CancelCauseFunc // called inside the start or delivery when set
}

func (f *startFake) add(s string) { f.log = append(f.log, s) }

func startNewFake() *startFake {
	f := &startFake{policy: "claude opus high"}
	f.herdr = &startHerdr{f: f}
	return f
}

// deps is StartDeps over f.
func (f *startFake) deps() StartDeps {
	return StartDeps{
		Trusted:  func(wt string) error { f.add("trusted " + wt); return f.trustErr },
		Claude:   func() error { f.add("claude"); return nil },
		Herdr:    func() error { f.add("herdr version"); return f.herdrErr },
		DropPane: func(name string) error { f.add("drop pane " + name); return nil },
		Pane: func(tab, wt, slug string) (string, error) {
			f.add("pane " + tab + " " + wt + " " + slug)
			return "w:11", nil
		},
		EnvNames: func() ([]string, error) { return []string{"AGENT_X"}, nil },
		CleanEnv: func(pane, name string, names []string, set map[string]string) error {
			f.add(fmt.Sprintf("clean %s %s %v %v", pane, name, names, set))
			return nil
		},
		ReadFile: func(path string) ([]byte, error) {
			f.add("read " + path)
			return []byte("python3\n-I\n/r/s.py\nclaude\n--resume\nsess-1\n--model\nopus\n"), nil
		},
		Reopen: func(r resumestart.Reopen) error {
			f.add("reopen")
			return resumestart.Restart(resumestart.Deps{Starts: f.herdr, Panes: f.herdr, Nap: func(float64) error { return nil },
				Now: func() time.Time { return time.Unix(0, 7) }}, r)
		},
		Deliver: func(name, text, pane string) StartRun {
			f.add("deliver " + name + " " + pane + " " + text)
			f.stopNow()
			return f.deliver
		},
		Late:   func(slug, model, stderr string) int { f.add("late " + slug + " " + model); return f.late },
		Model:  func(slug string) string { return "opus" },
		Policy: func(role string) (string, error) { f.add("policy " + role); return f.policy, f.policyErr },
		Goal:   func(slug, src string) (string, error) { f.add("goal " + slug + " " + src); return f.goal, f.goalErr },
		Base:   func(src string) (string, error) { f.add("base " + src); return "main", f.baseErr },
		Brief:  func(b StartBrief) error { f.add(fmt.Sprintf("brief %+v", b)); return f.briefErr },
		Start: func(s StartArgs) StartRun {
			f.add(fmt.Sprintf("start %+v", s))
			f.stopNow()
			return f.start
		},
		SendGoal: func(slug, goal, file string, since time.Time) error {
			f.add(fmt.Sprintf("send goal %s %s %s %d", slug, goal, file, since.Unix()))
			return f.goalSendErr
		},
		Record: func(kind, target, outcome string) { f.add("record " + kind + " " + target + " " + outcome) },
		Now:    func() time.Time { return time.Unix(100, 0) },
		Out:    func(l string) { f.add("out " + l) },
		Warn:   func(l string) { f.add("warn " + l) },
	}
}

func (f *startFake) stopNow() {
	if f.stop != nil {
		f.stop(errors.New("terminated"))
	}
}

// startHas fails t unless f's log has every want line, in that order.
func startHas(t *testing.T, f *startFake, want ...string) {
	t.Helper()
	i := 0
	for _, l := range f.log {
		if i < len(want) && l == want[i] {
			i++
		}
	}
	if i < len(want) {
		t.Errorf("log lacks %q (in order); log:\n%s", want[i], strings.Join(f.log, "\n"))
	}
}

// startLacks fails t when a line of f's log starts with prefix.
func startLacks(t *testing.T, f *startFake, prefix string) {
	t.Helper()
	for _, l := range f.log {
		if strings.HasPrefix(l, prefix) {
			t.Errorf("log has %q, want none starting %q", l, prefix)
		}
	}
}

func startErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

var startResumed = StartResumed{Slug: "w1", Name: "build-w1", Tab: "builds", Worktree: "/p-wt/w1", ResumeDir: "/p/.swarm/resume",
	Session: "s-old", ID: "sess-1", Names: []string{"STORY_Y"}}

const startCarryOnText = "swarm.sh restart reopened this session in a new pane: your last one was gone, and with it any background " +
	"command, subagent or monitor you had running (a wait-pr, a codex-review). You are in the same worktree, /p-wt/w1, on story/w1. " +
	"Check git status and your PR, start again any wait you still need, and carry on where you stopped.\n"

func TestResumeReopens(t *testing.T) {
	f := startNewFake()
	if err := Resume(context.Background(), f.deps(), startResumed); err != nil {
		t.Fatal(err)
	}
	want := []string{"trusted /p-wt/w1", "claude", "herdr version", "drop pane build-w1", "pane builds /p-wt/w1 w1",
		"clean w:11 build-w1 [AGENT_X STORY_Y] map[SWARM_RESUME:/p/.swarm/resume/s-old.argv]",
		"read /p/.swarm/resume/s-old.argv", "reopen",
		"herdr start build-w1 w:11 1m0s [--resume sess-1 --model opus]",
		"herdr report w:11 sess-1 [python3 -I /r/s.py claude --resume sess-1 --model opus]",
		"deliver build-w1 w:11 " + startCarryOnText}
	if !reflect.DeepEqual(f.log, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(f.log, "\n"), strings.Join(want, "\n"))
	}
}

func TestResumeRefusedTwice(t *testing.T) {
	f := startNewFake()
	no := iface.HerdrCall{Stderr: "no such pane\n", Exit: 1, Err: errors.New("exit status 1")}
	f.herdr.starts = []iface.HerdrCall{no, no}
	err := Resume(context.Background(), f.deps(), startResumed)
	startErr(t, err, "restart: herdr could not reopen build-w1's session sess-1: no such pane")
	startHas(t, f, "herdr start build-w1 w:11 1m0s [--resume sess-1 --model opus]", "herdr start build-w1 w:11 1m0s [--resume sess-1 --model opus]", "herdr close w:11")
	startLacks(t, f, "deliver")
}

func TestResumeReportRefused(t *testing.T) {
	f := startNewFake()
	f.herdr.report = iface.HerdrCall{Stderr: "bad seq\n", Exit: 1, Err: errors.New("exit status 1")}
	err := Resume(context.Background(), f.deps(), startResumed)
	startErr(t, err, "restart: herdr did not take build-w1's resume command, so a herdr restart would drop its guards; its pane is closed: bad seq")
	startHas(t, f, "herdr close w:11")
	startLacks(t, f, "deliver")
}

func TestResumeNotDelivered(t *testing.T) {
	f := startNewFake()
	f.deliver = StartRun{Stderr: "swarm: herdr refused\n", Err: errors.New("exit 1")}
	err := Resume(context.Background(), f.deps(), startResumed)
	startErr(t, err, "restart: build-w1's session sess-1 is open in pane w:11, but it was not told to carry on: tell it (swarm.sh tell w1 resume <file>)")
	startLacks(t, f, "late")
}

func TestResumeLate(t *testing.T) {
	warned := "swarm: build-w1: herdr did not show the turn start\n"
	f := startNewFake()
	f.deliver = StartRun{Stderr: warned}
	if err := Resume(context.Background(), f.deps(), startResumed); err != nil {
		t.Fatal(err)
	}
	startHas(t, f, "late w1 opus", "out restart: w1's builder took up its prompt after all")

	f = startNewFake()
	f.deliver, f.late = StartRun{Stderr: warned}, 2
	err := Resume(context.Background(), f.deps(), startResumed)
	startErr(t, err, "restart: w1's builder runs in its pane, but herdr does not show that it took up its prompt (herdr could not say); "+
		"it may not have taken up the prompt to carry on: read it (herdr agent read build-w1) and, if it sits idle, tell it to carry on (swarm.sh tell w1 resume <file>)")
	startLacks(t, f, "herdr close")
}

func TestSettleOnlyOnTheWarning(t *testing.T) {
	f := startNewFake()
	f.late = 1
	if err := Settle(f.deps(), "w1", "opus", "swarm: some other warning\n", "x"); err != nil {
		t.Fatal(err)
	}
	startLacks(t, f, "late")
	err := Settle(f.deps(), "w1", "opus", "herdr did not show the turn start", "x")
	startErr(t, err, "restart: w1's builder runs in its pane, but herdr does not show that it took up its prompt; x")
}

var startFreshIn = StartFresh{Slug: "o1", Name: "build-o1", Tab: "builds", Src: "/home/p", Role: "opus-high", Model: "opus",
	Prompt: "/p/.swarm/briefs/o1.md", Names: []string{"STORY_Y"}}

func TestFreshRuns(t *testing.T) {
	f := startNewFake()
	f.goal = "the goal"
	if err := Fresh(context.Background(), f.deps(), startFreshIn); err != nil {
		t.Fatal(err)
	}
	want := []string{"policy opus-high", "goal o1 /home/p", "trusted /home/p-wt/o1", "herdr version", "base /home/p",
		"brief {Slug:o1 Src:/home/p Base:main Trigger:restart From:opus To:opus Prompt:/p/.swarm/briefs/o1.md}",
		"start {Tab:builds Slug:o1 Worktree:/home/p-wt/o1 Role:opus-high Prompt:/p/.swarm/briefs/o1.md Model:opus Names:[STORY_Y]}",
		"record restart o1 ok (fresh on opus: no session to resume)",
		"out restarted: o1, a fresh opus-high builder on opus in /home/p-wt/o1",
		"send goal o1 the goal /p/.swarm/briefs/o1.goal.md 100"}
	if !reflect.DeepEqual(f.log, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(f.log, "\n"), strings.Join(want, "\n"))
	}
}

func TestFreshManual(t *testing.T) {
	f := startNewFake()
	in := startFreshIn
	in.Manual = true
	if err := Fresh(context.Background(), f.deps(), in); err != nil {
		t.Fatal(err)
	}
	startHas(t, f, "brief {Slug:o1 Src:/home/p Base:main Trigger:restart-manual From:opus To:opus Prompt:/p/.swarm/briefs/o1.md}",
		"record restart o1 ok (fresh on opus: out of manual mode)",
		"out restarted: o1, a fresh opus-high builder on opus in /home/p-wt/o1, out of manual mode")
	startLacks(t, f, "send goal")
}

func TestFreshFails(t *testing.T) {
	f := startNewFake()
	f.start = StartRun{Stderr: "swarm: herdr could not start it\n", Err: errors.New("exit 1")}
	err := Fresh(context.Background(), f.deps(), startFreshIn)
	startErr(t, err, "restart: o1's fresh builder did not start cleanly (see above); if herdr lists it, read it (herdr agent read build-o1) and, "+
		"with no brief taken up, send /p/.swarm/briefs/o1.md (swarm.sh tell o1 nudge /p/.swarm/briefs/o1.md)")
	startLacks(t, f, "record")
}

func TestFreshNotTakenUp(t *testing.T) {
	f := startNewFake()
	f.start, f.late = StartRun{Stderr: "swarm: build-o1: herdr did not show the turn start\n"}, 1
	err := Fresh(context.Background(), f.deps(), startFreshIn)
	startErr(t, err, "restart: o1's builder runs in its pane, but herdr does not show that it took up its prompt; "+
		"read it (herdr agent read build-o1) and, if it sits idle with no brief, send it (swarm.sh tell o1 nudge /p/.swarm/briefs/o1.md)")
	startHas(t, f, "late o1 opus")
	startLacks(t, f, "record")
	startLacks(t, f, "out")
}

func TestFreshGoalFails(t *testing.T) {
	f := startNewFake()
	f.goal, f.goalSendErr = "the goal", errors.New("waiting")
	if err := Fresh(context.Background(), f.deps(), startFreshIn); err != nil {
		t.Fatal(err)
	}
	startHas(t, f, "send goal o1 the goal /p/.swarm/briefs/o1.goal.md 100",
		"warn swarm: o1: restarted, and its builder runs, but its /goal did not set (see above): send /p/.swarm/briefs/o1.goal.md as its /goal by hand")
}

func TestStopMidStart(t *testing.T) {
	for _, resume := range []bool{false, true} {
		f := startNewFake()
		ctx, cancel := context.WithCancelCause(context.Background())
		f.stop = cancel
		var err error
		if resume {
			err = Resume(ctx, f.deps(), startResumed)
		} else {
			err = Fresh(ctx, f.deps(), startFreshIn)
		}
		startErr(t, err, "terminated")
		startLacks(t, f, "record")
		startLacks(t, f, "out")
		startLacks(t, f, "late")
	}
}

func TestFreshReadyRefusals(t *testing.T) {
	cases := []struct {
		name string
		set  func(*startFake)
		want string
	}{
		{"role", func(f *startFake) { f.policyErr = errors.New("exit 1") },
			"restart: o1's last build ran as opus-high, a role nothing starts now; nothing was started"},
		{"goal", func(f *startFake) {
			f.goalErr = errors.New("o1's /goal needs Claude Code 2.1.0 or later")
		}, "o1's /goal needs Claude Code 2.1.0 or later"},
		{"trust", func(f *startFake) { f.trustErr = errors.New("Claude Code does not trust /home/p-wt/o1 yet") },
			"Claude Code does not trust /home/p-wt/o1 yet"},
		{"herdr", func(f *startFake) { f.herdrErr = errors.New("herdr 0.9.0 is too old") }, "herdr 0.9.0 is too old"},
		{"base", func(f *startFake) { f.baseErr = errors.New("exit 1") },
			"restart: origin's default branch could not be read (see above); nothing was started"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := startNewFake()
			c.set(f)
			err := Fresh(context.Background(), f.deps(), startFreshIn)
			startErr(t, err, c.want)
			startLacks(t, f, "brief")
			startLacks(t, f, "start")
		})
	}
}

func TestFreshReadyCodex(t *testing.T) {
	f := startNewFake()
	f.policy, f.trustErr, f.herdrErr = "codex gpt-5 high", errors.New("untrusted"), errors.New("too old")
	ready, err := FreshReady(f.deps(), "o1", "/home/p", "codex-high")
	if err != nil {
		t.Fatal(err)
	}
	if ready != (StartReady{Base: "main"}) {
		t.Errorf("ready %+v", ready)
	}
	startLacks(t, f, "trusted")
	startLacks(t, f, "herdr version")
}

func TestResumeReopensOnce(t *testing.T) {
	f := startNewFake()
	if err := Resume(context.Background(), f.deps(), startResumed); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range f.log {
		if l == "reopen" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Reopen ran %d times, want 1", n)
	}
	startHas(t, f, "read /p/.swarm/resume/s-old.argv", "reopen")
}
