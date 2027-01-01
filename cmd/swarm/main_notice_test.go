package main

// The tests of the line a command ends with when GitHub reads have left a spent budget (mainNotice), each
// over this binary run as the command.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// mainNoticeLimited is a fixture that a spent GraphQL budget stops: it ends with the rate limited: line.
const mainNoticeLimited = "main-notice-limited"

func init() {
	register(mainNoticeLimited, entry{fixture: true, needsFrame: true, run: waitGithubRun(func(c *call) int {
		c.spent.until = clock.Real().Add(time.Hour).Unix()
		return c.die(1, "the read failed")
	})})
}

// mainNoticeTest is a project whose GraphQL budget gh-rate has spent until reset.
type mainNoticeTest struct {
	t       *testing.T
	project string
	env     []string
}

func mainNoticeNew(t *testing.T, reset time.Time) *mainNoticeTest {
	t.Helper()
	project, env := mainLogProject(t)
	n := &mainNoticeTest{t: t, project: project, env: env}
	n.spend(reset)
	return n
}

func (n *mainNoticeTest) spend(reset time.Time) {
	n.t.Helper()
	tellWrite(n.t, filepath.Join(n.project, rateBackoffFile), fmt.Sprintf("5000 5000 %d\ngraphql 0 5000 %d\n", reset.Unix(), reset.Unix()))
}

// stderr is a command's stderr, run with env added, which must exit with code.
func (n *mainNoticeTest) stderr(code int, env []string, args ...string) string {
	n.t.Helper()
	got, stdout, stderr := runMain(n.t, append(append([]string{}, n.env...), env...), "", args...)
	if got != code {
		n.t.Errorf("%q: exit %d, stdout %.80q, stderr %q; want %d", args, got, stdout, stderr, code)
	}
	return stderr
}

// mainNoticeLine is the line for a GraphQL budget spent until reset.
func mainNoticeLine(reset time.Time) string {
	return "GitHub's GraphQL budget is spent until " + ghrate.UTC(reset.Unix()) + ", so reads go by REST until then\n"
}

// Two commands in one spent hour say it once between them, and one after a new reset says it again. If main
// kept no gh-switched, the second would say it too.
func TestMainNoticeOncePerReset(t *testing.T) {
	first, next := time.Now().Add(30*time.Minute), time.Now().Add(90*time.Minute)
	n := mainNoticeNew(t, first)
	for i, step := range []struct {
		reset time.Time
		want  string
	}{{first, mainNoticeLine(first)}, {first, ""}, {next, mainNoticeLine(next)}} {
		n.spend(step.reset)
		if got := n.stderr(0, nil, "wrapper-fixture"); got != step.want {
			t.Errorf("command %d: stderr %q; want %q", i+1, got, step.want)
		}
	}
}

// A mark 5 minutes ahead is asked about through the real gh on PATH, and REST's budget is named under
// gh_api = rest. If main handed Notice no mark, no gh or no setting, one goes red.
func TestMainNoticeReadsTheMarkAndTheSetting(t *testing.T) {
	reset := time.Now().Add(40 * time.Minute)
	n := mainNoticeNew(t, reset)
	tellWrite(t, filepath.Join(n.project, rateBackoffFile), fmt.Sprintf("0 5000 %d\n", reset.Unix()))
	want := strings.NewReplacer("GraphQL", "REST", "REST", "GraphQL").Replace(mainNoticeLine(reset))
	if got := n.stderr(0, []string{"SWARMDEV_CFG_gh_api=rest", "SWARMDEV_SRC_gh_api=config"}, "wrapper-fixture"); got != want {
		t.Errorf("under rest: stderr %q; want %q", got, want)
	}
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "gh"), fmt.Sprintf("#!/bin/sh\necho '{\"data\":{\"rateLimit\":{\"remaining\":0,\"resetAt\":\"%s\"}}}'\n", ghrate.UTC(reset.Unix())))
	tellWrite(t, filepath.Join(n.project, waitGithubFile), fmt.Sprintln(time.Now().Add(4*time.Minute).Unix()))
	if got := n.stderr(0, []string{"PATH=" + bin + ":/usr/bin:/bin"}, "wrapper-fixture"); got != mainNoticeLine(reset) {
		t.Errorf("with the mark: stderr %q; want %q", got, mainNoticeLine(reset))
	}
}

// A run that is not the outermost command, one with room in both budgets, one a signal stopped and one that
// ends with rate limited: say nothing and keep nothing, so that line stays last. If main did not check one of
// them, its case goes red.
func TestMainNoticeSaysNothing(t *testing.T) {
	reset := time.Now().Add(30 * time.Minute)
	for _, c := range []struct {
		name string
		full bool
		env  []string
		code int
		args []string
		last string // what stderr's last line starts with
	}{
		{name: "a nested run", env: []string{"SWARM_GH_VIA=swarm.sh merge"}, args: []string{"wrapper-fixture"}},
		{name: "an entry swarm.sh did not dispatch, such as a hook's", env: []string{envDispatched + "="}, args: []string{"wrapper-fixture"}},
		{name: "both budgets full", full: true, args: []string{"wrapper-fixture"}},
		{name: "a run a TERM stopped", code: 143, args: []string{"wrapper-fixture", "--fail", "143"}},
		{name: "a rate limited: line", code: 1, args: []string{mainNoticeLimited}, last: "rate limited: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := mainNoticeNew(t, reset)
			if c.full {
				tellWrite(t, filepath.Join(n.project, rateBackoffFile), fmt.Sprintf("5000 5000 %d\ngraphql 5000 5000 %[1]d\n", reset.Unix()))
			}
			got := n.stderr(c.code, c.env, c.args...)
			lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
			if strings.Contains(got, "is spent until") || !strings.HasPrefix(lines[len(lines)-1], c.last) || (c.last == "" && got != "") {
				t.Errorf("stderr %q; want no notice, and a last line that starts %q", got, c.last)
			}
			if data, err := os.ReadFile(filepath.Join(n.project, mainSwitchedFile)); err == nil {
				t.Errorf("gh-switched holds %q; want no file", data)
			}
		})
	}
}

// A parent takes its child's last "swarm: " line for why it failed. If the notice started so, the parent
// would say the budget failed it.
func TestMainNoticeLeavesTheChildsReason(t *testing.T) {
	reset := time.Now().Add(30 * time.Minute)
	got := mainNoticeNew(t, reset).stderr(3, nil, "wrapper-fixture", "--fail", "3", "--line", "it broke here")
	tail := &bridgeTail{}
	_, _ = tail.Write([]byte(got)) // bridgeTail's Write cannot fail
	if want := "swarm: it broke here\n" + mainNoticeLine(reset); got != want || tail.last() != "it broke here" {
		t.Errorf("stderr %q gives the reason %q; want %q and the child's own", got, tail.last(), want)
	}
}
