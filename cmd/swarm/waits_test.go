package main

// swarm.sh waits (waits.go, waits_decisions.go) over status_test.go's fixture, its board in git, so each row
// has a time to give.

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// waitsTestPR is the PR of story r, which is in review.
const waitsTestPR = "https://github.com/o/r/pull/7"

// The two agents that wait on the user: a1, whose login expired 4 hours ago, and a2, a builder of story s1, 11
// minutes on a question.
const (
	waitsTestLogin    = "  login: a1, its login expired, exit: the user runs /login, then swarm.sh tell a1 resume <file>, waiting 4 h, pane w:p1"
	waitsTestQuestion = "  question: s1 waiting 11 min, exit: the user answers it in pane w:p2"
	waitsTestSession2 = "44444444-4444-5555-6666-777777777777"
)

// waitsTestCommit commits the whole project as made ago, which dates the board's statuses. It starts no git
// maintenance, whose lock would come and go under .git while a test lists the files.
func waitsTestCommit(t *testing.T, fx statusTestFx, ago time.Duration) {
	t.Helper()
	nextArmsRun(t, fx.nextArmsFx, "git", "add", "-A", "docs")
	at := clock.Real().Add(-ago).Format(time.RFC3339)
	nextArmsRun(t, fx.nextArmsFx, "env", "GIT_COMMITTER_DATE="+at, "git", "-c", "user.name=t", "-c", "user.email=t@example.com",
		"-c", "commit.gpgsign=false", "-c", "maintenance.auto=false", "commit", "-q", "-m", "the board", "--date", at)
}

// waitsTestFx is a board with one thing of each kind that waits: the PR of r, held up for 3 hours; lead story l,
// for 2 days, which b1 and b2 wait on; draft epic dr, for 5 hours; and the two agents.
func waitsTestFx(t *testing.T) statusTestFx {
	t.Helper()
	fx, log := statusWaitsLoginFx(t)
	hour := func(h int) string { return clock.Real().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339) }
	nextArmsWrite(t, log, `{"type":"assistant","timestamp":"`+hour(4)+`","error":"authentication_failed","message":{"content":[]}}`+"\n")
	// s1's builder asked at its last work, and wait --lead found the prompt 11 minutes ago.
	worked := clock.Real().Add(-time.Hour).Unix()
	nextArmsWrite(t, fx.root+"/claude/projects/p/"+waitsTestSession2+".jsonl",
		`{"type":"assistant","timestamp":"`+time.Unix(worked, 0).UTC().Format(time.RFC3339)+`","message":{"model":"claude-opus","content":[]}}`+"\n")
	now := clock.Real().Unix()
	nextArmsWrite(t, fx.proj+"/.swarm/lead/stuck", fmt.Sprintf("s1\tw:p2\tblocked:%d\tprompt\t%d\t%d\n", worked, now, now-11*60-5))
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-2", "w:p2 s1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tconduct\ta1\tclaude\topus\thigh\t"+statusWaitsSession+"\n"+
		"2026-12-01\tcode\ts1\tclaude\topus\thigh\t"+waitsTestSession2+"\n")
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[{"name":"a1","agent_status":"idle","pane_id":"w:p1"},`+
		`{"name":"s1","agent_status":"blocked","pane_id":"w:p2"}]}}`)
	closeTestWrite(t, fx.root+"/bin/herdr", strings.Replace(statusTestHerdr, `{"result":{"panes":[]}}`, `{"result":{"panes":[{"pane_id":"w:p1"},{"pane_id":"w:p2"}]}}`, 1))

	nextArmsWrite(t, fx.proj+"/docs/stories/l.md", "---\nstatus: ready\nkind: lead\n---\n\n# l\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/r.md", "---\nstatus: review\nkind: code\nprs: "+waitsTestPR+"\n---\n\n# r\n")
	for _, b := range []string{"b1", "b2"} {
		nextArmsWrite(t, fx.proj+"/docs/stories/"+b+".md", "---\nstatus: blocked\nkind: code\ndepends_on: [l]\n---\n\n# "+b+"\n")
	}
	waitsTestCommit(t, fx, 50*time.Hour)
	nextArmsWrite(t, fx.proj+"/docs/epics/dr.md", "---\nstatus: draft\n---\n\n# dr\n")
	waitsTestCommit(t, fx, 5*time.Hour+time.Minute)
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", hour(3)+"\treview\tr\tw:p\tok ("+waitsTestPR+") ~~ version=0.53.0\n")
	return fx
}

// waitsTestRun is what swarm.sh waits with args prints in the fixture. Another exit than 0, a line on stderr,
// or a file left in TMPDIR fails the test.
func waitsTestRun(t *testing.T, fx statusTestFx, args ...string) string {
	t.Helper()
	var out, errs bytes.Buffer
	c := fx.call(t, &out, &errs)
	c.args = args
	if code := waitsCmd(c); code != 0 || errs.Len() > 0 {
		t.Errorf("waits %q exited %d and said %q; want 0 and nothing", args, code, errs.String())
	}
	if left, err := os.ReadDir(fx.tmp); err != nil || len(left) > 0 {
		t.Errorf("waits %q left %v in TMPDIR (%v); want nothing", args, left, err)
	}
	return out.String()
}

// waitsTestUnread is how waits ends the row of waitsTestPR in the fixture, whose gh fails.
const waitsTestUnread = " (not checked: the PR: gh cannot read the head of " + waitsTestPR + ":)"

// status and waits print the same rows, each with its age and a link or a pane, and differ in the PR's answer
// alone. If either dropped a kind, its age or its link, called a PR ready that gh gave nothing for, or status
// asked gh about one, this goes red.
func TestWaitsSameRowsAsStatus(t *testing.T) {
	fx := waitsTestFx(t)
	want := "Waiting on you\n" + strings.Join([]string{
		waitsTestQuestion,
		"  lead: l, waiting 2 d, docs/stories/l.md",
		"  awaiting your merge: r " + waitsTestPR + ", waiting 3 h (ready: not checked)",
		"  draft epic: dr, run /epic dr, waiting 5 h, docs/epics/dr.md",
		waitsTestLogin,
		"  2 blocked stories wait on others (swarm.sh status --all lists them)",
	}, "\n")
	checked := strings.NewReplacer("  awaiting", "  not ready: awaiting", waitsReady, waitsTestUnread).Replace(want)
	if got := waitsTestRun(t, fx); got != checked+"\n" {
		t.Errorf("waits printed\n%s\nwant\n%s", got, checked)
	}
	log := fx.root + "/calls.log"
	calls, err := os.ReadFile(log)
	if err != nil || strings.Contains(string(calls), "agent read") || strings.Count(string(calls), "gh ") != 1 ||
		!strings.Contains(string(calls), "gh pr view 7 --repo o/r ") || strings.Count(string(calls), "agent list") != 1 {
		t.Errorf("waits called\n%s(%v)\nwant herdr's agent list once, gh once for the PR's head, and no pane read", calls, err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	if got := fx.run(t).out; !strings.Contains(got, "\n"+want+"\n"+statusWaitingEnd+"\n\nNext\n") {
		t.Errorf("status printed\n%s\nwant in it\n%s\n%s", got, want, statusWaitingEnd)
	}
	if calls, err := os.ReadFile(log); err != nil || strings.Contains(string(calls), "gh pr view 7") {
		t.Errorf("status called\n%s(%v)\nwant no gh for the PR", calls, err)
	}
}

// Each run works the rows out anew. If one were kept from the run before, a story set done would stay: red.
func TestWaitsDoneIsGone(t *testing.T) {
	fx := waitsTestFx(t)
	if got := waitsTestRun(t, fx); !strings.Contains(got, "  lead: l, ") {
		t.Fatalf("waits printed\n%s\nwant story l in it", got)
	}
	nextArmsWrite(t, fx.proj+"/docs/stories/l.md", "---\nstatus: done\nkind: lead\n---\n\n# l\n")
	if got := waitsTestRun(t, fx); strings.Contains(got, "  lead: l") || !strings.Contains(got, "awaiting your merge: r") {
		t.Errorf("once l is done waits printed\n%s\nwant no row for it, and r's still there", got)
	}
}

// --decisions is the decisions and questions, oldest first, with what each holds up. If a PR or a login were
// among them, they came in the board's order, or one that holds up nothing did not say so, this goes red.
func TestWaitsDecisions(t *testing.T) {
	fx := waitsTestFx(t)
	nextArmsWrite(t, fx.proj+"/docs/hld/h.md", "---\nstatus: draft\n---\n\n# h\n") // not committed, so of no known age
	want := "Waiting on your decision\n" +
		"  lead: l, waiting 2 d, docs/stories/l.md, holds up: b1, b2\n" +
		"  draft epic: dr, run /epic dr, waiting 5 h, docs/epics/dr.md, holds up nothing on the board\n" +
		waitsTestQuestion + ", holds up: s1\n" +
		"  draft hld: h, run /hld h, age not known, docs/hld/h.md, holds up nothing on the board\n"
	if got := waitsTestRun(t, fx, waitsDecisionsFlag); got != want {
		t.Errorf("waits --decisions printed\n%s\nwant\n%s", got, want)
	}
}

// The item a stopped agent holds up. If a review agent's or a conductor's name were read as no item's, the slug
// of an old story, review-r, came before r's review agent, or a done item were named, this goes red.
func TestWaitsDecisionsAgent(t *testing.T) {
	fx := waitsTestFx(t)
	nextArmsWrite(t, fx.proj+"/docs/stories/review-r.md", "---\nstatus: done\n---\n\n# review-r\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/review-x.md", "---\nstatus: building\n---\n\n# review-x\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/d.md", "---\nstatus: done\n---\n\n# d\n")
	for agent, want := range map[string][]string{"s1": {"s1"}, "review-r": {"r"}, "review-x": {"review-x"}, "conduct-dr": {"dr"}, "d": nil, "review-d": nil, "a1": nil} {
		if got := waitsDecisionsAgent(fx.call(t, nil, nil), agent); !slices.Equal(got, want) {
			t.Errorf("agent %s holds up %q; want %q", agent, got, want)
		}
	}
}

// What herdr could not say is never "nothing". If outside herdr, or with no agent list, the run said nothing
// waits, or did not inside herdr with nothing waiting, this goes red.
func TestWaitsNothing(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	for _, c := range []struct{ name, herdr, agents, want string }{
		{"inside herdr", nextHerdrOn, `{"result":{"agents":[]}}`, "  nothing"},
		{"outside herdr", "", `{"result":{"agents":[]}}`, "  questions and logins: not checked; run this inside a herdr pane"},
		{"no agent list", nextHerdrOn, "", "  questions and logins: not checked: herdr gave no agent list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(nextEnvHerdr, c.herdr)
			nextArmsWrite(t, fx.root+"/agents.json", c.agents)
			if c.agents == "" {
				if err := os.Remove(fx.root + "/agents.json"); err != nil {
					t.Fatal(err)
				}
			}
			if got := waitsTestRun(t, fx); got != "Waiting on you\n"+c.want+"\n" {
				t.Errorf("waits printed\n%s\nwant\n%s", got, c.want)
			}
			if got := waitsTestRun(t, fx, waitsDecisionsFlag); got != "Waiting on your decision\n"+c.want+"\n" {
				t.Errorf("waits --decisions printed\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// A git log that runs past the deadline is cut and named, and its rows say their age is not known. If it were
// waited out, or cut with no word, this goes red: it sleeps far past the deadline.
func TestWaitsCutRead(t *testing.T) {
	fx := waitsTestFx(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	closeTestWrite(t, fx.root+"/bin/git", "#!/bin/sh\ncase \" $* \" in *\" log \"*) exec sleep 60 ;; esac\nexec "+git+" \"$@\"\n")
	t.Setenv(nextEnvSeconds, "5")
	began := clock.Real()
	got := waitsTestRun(t, fx)
	if took := clock.Real().Sub(began); took > 30*time.Second {
		t.Errorf("waits took %v, past git's sleep: the read was not cut", took)
	}
	if !strings.Contains(got, "  lead: l, age not known, docs/stories/l.md\n") || !strings.HasSuffix(got, "\nskipped (over 5 s): "+waitsItemsRead+", "+waitsReadyRead+"\n") {
		t.Errorf("waits printed\n%s\nwant l's age not known, and the git log and the PR's check named as skipped", got)
	}
}

// The board PRs' git reads end at the deadline too, and none starts past it. If one ran to its own bound, or
// was cut with no word, this goes red.
func TestWaitsCutBoardPRs(t *testing.T) {
	fx := waitsTestFx(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	closeTestWrite(t, fx.root+"/bin/git", "#!/bin/sh\ncase \" $* \" in *\" refs/heads/board \"*) exec sleep 60 ;; esac\nexec "+git+" \"$@\"\n")
	t.Setenv(nextEnvSeconds, "5")
	got := waitsTestRun(t, fx)
	if !strings.Contains(got, "\n  board PRs: not checked: git for-each-ref ran out of time\n") ||
		!strings.HasSuffix(got, "\nskipped (over 5 s): "+waitsBoardPRsRead+", "+waitsItemsRead+", "+waitsReadyRead+"\n") {
		t.Errorf("waits printed\n%s\nwant the board PRs not checked, and their reads named as skipped", got)
	}
	s := &statusWire{c: fx.call(t, nil, nil)}
	if _, err := s.start(); err != nil {
		t.Fatal(err)
	}
	defer s.end()
	s.w.window.End = "1" // long past
	if r, err := s.waitsRepo().Run(iface.GitCall{Dir: fx.proj, Bound: time.Minute, Args: []string{"version"}}); err == nil {
		t.Errorf("past the deadline git ran and gave %q; want it not started", r.Stdout)
	}
}

// An argument no form takes is refused with the usage before any read, so a mistyped flag never reads as the
// plain list: if it did, this goes red.
func TestWaitsUsage(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	for _, args := range [][]string{{"--all"}, {"x"}, {"", "x"}, {waitsDecisionsFlag, "x"}} {
		var out, errs bytes.Buffer
		c := fx.call(t, &out, &errs)
		c.args = args
		if code := waitsCmd(c); code != exitUsage || out.Len() > 0 || !strings.HasPrefix(errs.String(), "swarm: usage: swarm.sh waits") {
			t.Errorf("waits %q exited %d, printed %q and said %q; want %d and the usage", args, code, out.String(), errs.String(), exitUsage)
		}
	}
	if calls, err := os.ReadFile(fx.root + "/calls.log"); err == nil {
		t.Errorf("a refused waits called\n%s", calls)
	}
}

// A registered form runs with the arguments after its flag, and the usage names it. If either were lost, a flag
// that is a file of its own would not work: this goes red.
func TestWaitsForm(t *testing.T) {
	const flag = "--test-form"
	var got []string
	registerWaits(flag, waitsForm{usage: flag + " <x>", run: func(_ *call, args []string) int { got = args; return 3 }})
	defer delete(waitsForms, flag)
	fx := statusTestSetup(t, true, "120")
	var errs bytes.Buffer
	c := fx.call(t, nil, &errs)
	c.args = []string{flag, "a"}
	if code := waitsCmd(c); code != 3 || strings.Join(got, " ") != "a" {
		t.Errorf("waits %s a exited %d and ran the form with %q; want 3 and a", flag, code, got)
	}
	if waitsBadUsage(c); !strings.Contains(errs.String(), flag+" <x>") {
		t.Errorf("the usage is %q; want it to name %s", errs.String(), flag)
	}
}

// waitsTestFiles is each file under dir with its size and the time it was written.
func waitsTestFiles(t *testing.T, dir string) string {
	t.Helper()
	var files strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			fmt.Fprintln(&files, p, info.Size(), info.ModTime())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files.String()
}

// waitsTestDiff is the lines of two file lists that only one of them has, - for before's and + for after's.
func waitsTestDiff(before, after string) string {
	var diff strings.Builder
	for _, s := range []struct{ sign, lines, other string }{{"- ", before, after}, {"+ ", after, before}} {
		for l := range strings.Lines(s.lines) {
			if !strings.Contains(s.other, l) {
				diff.WriteString(s.sign + l)
			}
		}
	}
	return diff.String()
}

// swarm.sh waits, as a process of its own, only reads. If it logged an events.tsv line, as it would with no
// bin/readonly/waits, left a file in the project, as an entry that is timed does, but the gh shim's log of its
// calls, called gh for more than the PR's head, or ran on a project the tests must keep off, this goes red.
func TestWaitsReadOnly(t *testing.T) {
	fx := waitsTestFx(t)
	before := waitsTestFiles(t, fx.proj)
	run := func(env ...string) (string, error) {
		cmd := exec.Command("bash", fx.swarm, "waits")
		cmd.Dir, cmd.Env = fx.proj, nextArmsEnv(fx.nextArmsFx, append(env, "SWARMDEV_BIN="+os.Args[0], runMainEnv+"=1", "HERDR_ENV=1")...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil || !strings.HasPrefix(out, "Waiting on you\n") || !strings.Contains(out, "  not ready: awaiting your merge: r "+waitsTestPR) {
		t.Errorf("waits printed\n%s(%v)\nwant the list", out, err)
	}
	if calls, err := os.ReadFile(fx.root + "/calls.log"); err != nil || strings.Count(string(calls), "gh ") != 1 {
		t.Errorf("waits called\n%s(%v)\nwant gh once", calls, err)
	}
	if out, err := run("SWARM_FORBID_PROJECT=" + fx.proj); err == nil || !strings.Contains(out, "SWARM_FORBID_PROJECT: ") {
		t.Errorf("on a forbidden project waits printed\n%s(%v)\nwant it refused", out, err)
	}
	if diff := waitsTestDiff(before, waitsTestFiles(t, fx.proj)); !strings.HasPrefix(diff, "+ "+fx.proj+"/.swarm/gh-calls.tsv ") || strings.Count(diff, "\n") != 1 {
		t.Errorf("waits changed the project's files:\n%swant the log of its gh calls alone", diff)
	}
}
