package main

// These tests run next and status in this process on status_test.go's fixture project, for the lines they
// print under the step: also:, release-held:, unlisted:, idle: and lead-bottleneck:, and status --all's
// blocked: rows. Each line's rule has its own table where it lives; these hold next.go and status.go, and the
// lead queue's idle: lines, to handing it what they read.

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// nextLinesTestGh is the gh stub: it logs each call, names the repo o/r, lists prs.json's merged PRs and
// mine.json's open ones of the user's, and fails every other call.
const nextLinesTestGh = `#!/bin/sh
echo "gh $*" >> "$NEXT_ARMS_ROOT/calls.log"
case "$*" in
  "repo view"*) echo '{"nameWithOwner":"o/r"}' ;;
  "pr list"*"--author @me"*) cat "$NEXT_ARMS_ROOT/mine.json" ;;
  "pr list"*"--state merged"*) cat "$NEXT_ARMS_ROOT/prs.json" ;;
  *) exit 1 ;;
esac
`

// nextLinesTestSetup is statusTestSetup's project with an empty board, no agent and nextLinesTestGh, in a
// report no loaded machine runs out of.
func nextLinesTestSetup(t *testing.T, herdrOn bool) statusTestFx {
	t.Helper()
	fx := statusTestSetup(t, herdrOn, "600")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "CLAUDE_CODE_SESSION_ID": "",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	closeTestWrite(t, fx.root+"/bin/gh", nextLinesTestGh)
	for _, f := range []string{"docs/stories/s1.md", ".swarm/briefs/s1.step-up", ".swarm/state/tab-1", ".swarm/state/tab-2"} {
		if err := os.Remove(filepath.Join(fx.proj, f)); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[]}}`)
	nextArmsWrite(t, fx.proj+"/docs/stories/README.md", "# Stories\n")
	return fx
}

// nextLinesTestItem writes the board file docs/<name>.md with the front-matter lines.
func nextLinesTestItem(t *testing.T, fx statusTestFx, name string, front ...string) {
	t.Helper()
	nextArmsWrite(t, fx.proj+"/docs/"+name+".md", "---\n"+strings.Join(front, "\n")+"\n---\n")
}

// nextLinesTestRun runs next, or status, on fx's project, its call changed by with, and gives its stdout's
// lines, its stderr and the calls the stubs logged, which it then clears.
func nextLinesTestRun(t *testing.T, fx statusTestFx, cmd string, with ...func(*call)) (lines []string, errs, calls string) {
	t.Helper()
	var out, errb bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, store: store.Files{},
		frame: frame{home: tellRepo(t), project: fx.proj, board: fx.proj + "/docs", boardRel: "docs/", boardInRepo: true,
			agentNameMax: "32", env: statusArmsFrameEnv(fx.nextArmsFx), agentKinds: "code docs chore", noAgentStarts: noAgentTestStarts,
			backlog: "conduct-backlog", backlogSet: true, agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv",
			findingsLog: fx.proj + "/.swarm/findings.tsv", claudeProjects: fx.root + "/claude/projects",
			settings: []setting{{key: mergeKey, value: "human"}, {key: nextPromptsMinutesKey, value: "10"}, {key: queueMinutesKey, value: "30"}, {key: nextPatchBatchKey, value: "1"}}}}
	for _, f := range with {
		f(c)
	}
	code := 0
	if cmd == statusEntry {
		code = statusRun(c, (&statusCmdCatch{}).catch, func(int) {})
	} else {
		code = nextCmd(c)
	}
	if code != 0 {
		t.Fatalf("%s exited %d, stdout %q, stderr %q", cmd, code, out.String(), errb.String())
	}
	b, _ := os.ReadFile(fx.root + "/calls.log") // none when no stub ran
	_ = os.Remove(fx.root + "/calls.log")
	return strings.Split(strings.TrimRight(out.String(), "\n"), "\n"), errb.String(), string(b)
}

// nextLinesTestWith is the lines that hold part, their leading spaces kept.
func nextLinesTestWith(lines []string, part string) []string {
	return slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !strings.Contains(l, part) })
}

// nextLinesTestCommit commits the project's tree and gives the commit.
func nextLinesTestCommit(t *testing.T, fx statusTestFx) string {
	t.Helper()
	readerReleaseGit(t, fx.proj, "add", "-A")
	readerReleaseGit(t, fx.proj, "commit", "-q", "-m", "change")
	return readerReleaseGit(t, fx.proj, "rev-parse", "HEAD")
}

// nextLinesTestRelease gives fx's project an origin whose main has, since the tag v1.2.0, one commit
// outside the board: the merge of story fx's PR, a fix: true one.
func nextLinesTestRelease(t *testing.T, fx statusTestFx) {
	t.Helper()
	nextArmsWrite(t, fx.proj+"/.git/info/exclude", ".swarm/\n.claude/\n")
	nextArmsWrite(t, fx.proj+"/.claude-plugin/plugin.json", `{"name":"x","version":"1.2.0"}`)
	nextLinesTestItem(t, fx, "stories/fx", "kind: code", "fix: true")
	base := nextLinesTestCommit(t, fx)
	readerReleaseGit(t, fx.proj, "tag", "v1.2.0")
	nextArmsWrite(t, fx.proj+"/bin/x", "x\n")
	if err := os.Remove(fx.proj + "/docs/stories/fx.md"); err != nil {
		t.Fatal(err)
	}
	merged := nextLinesTestCommit(t, fx)
	nextArmsWrite(t, fx.root+"/prs.json", `[{"number":1,"headRefName":"release/v1.2.0","mergeCommit":{"oid":"`+base+`"}},`+
		`{"number":2,"headRefName":"story/fx","mergeCommit":{"oid":"`+merged+`"}}]`)
	readerReleaseGit(t, fx.root, "init", "-q", "--bare", "--template=", fx.root+"/origin.git")
	nextLinesTestPush(t, fx)
}

// nextLinesTestPush pushes HEAD and the tags to origin's main, and fetches it.
func nextLinesTestPush(t *testing.T, fx statusTestFx) {
	t.Helper()
	readerReleaseGit(t, fx.proj, "push", "-q", "--tags", "origin", "HEAD:main")
	readerReleaseGit(t, fx.proj, "fetch", "-q", "origin")
	readerReleaseGit(t, fx.proj, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// If the first next with a release due says on stderr that .swarm/origin-repo is not there yet, or
// status loses the release-held: line of a stage still open, this goes red.
func TestNextLinesReleaseHeld(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextLinesTestRelease(t, fx)
	kept := fx.proj + "/.swarm/origin-repo"
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Fatalf("the fixture has %s before the first next (%v)", kept, err)
	}
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	if lines[0] != "release" || errs != "" {
		t.Errorf("the first next printed %q, stderr %q; want the release step and nothing on stderr", lines, errs)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the first next kept no origin's name, so the case shows nothing: %v", err)
	}

	nextLinesTestItem(t, fx, "epics/e1", "status: active", "stage: v1.3.0")
	nextLinesTestItem(t, fx, "stories/s1", "status: review", "kind: code", "epic: e1")
	nextLinesTestCommit(t, fx)
	nextLinesTestPush(t, fx)
	lines, errs, _ = nextLinesTestRun(t, fx, statusEntry)
	step, held := slices.Index(lines, "  release v1.2.1 (patch)"), slices.Index(lines, "  release-held: v1.3.0, open epics: e1, patches only")
	if at := slices.Index(lines, "Next"); at < 0 || step != at+1 || held < step {
		t.Errorf("status printed %q, stderr %q; want the patch, then the release-held: line, under Next", lines, errs)
	}
}

// If next stops handing Unlisted the board's prs: lines, its origin or gh's answer, it names the user's
// open PRs wrongly or not at all; if status asks for them too, each status makes one more gh call: either
// way this goes red. One PR is on no item, one is a story's branch, one is on a story's prs: and one on an
// epic's.
func TestNextLinesUnlisted(t *testing.T) {
	const pull = "https://github.com/o/r/pull/"
	fx := nextLinesTestSetup(t, false)
	readerReleaseGit(t, fx.proj, "remote", "set-url", "origin", "https://github.com/o/r.git")
	nextLinesTestItem(t, fx, "stories/s", "status: review", "kind: code", "prs: "+pull+"3")
	nextLinesTestItem(t, fx, "epics/e", "status: review", "prs: "+pull+"4")
	nextArmsWrite(t, fx.root+"/mine.json", `[{"url":"`+pull+`1","headRefName":"docs/x"},{"url":"`+pull+`2","headRefName":"story/s"},`+
		`{"url":"`+pull+`3","headRefName":"fix/y"},{"url":"`+pull+`4","headRefName":"fix/z"}]`)
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	want := []string{"unlisted: " + pull + "1 (docs/x): no story or epic lists it; list it under the kind: lead story that covers it with swarm.sh review <slug> " +
		pull + "1, then swarm.sh merge " + pull + "1; with none, it waits on the user"}
	if got := nextLinesTestWith(lines, "unlisted:"); !slices.Equal(got, want) || lines[0] != "gate" {
		t.Errorf("next printed %q, stderr %q; want the gate and %q", lines, errs, want)
	}
	lines, _, calls := nextLinesTestRun(t, fx, statusEntry)
	if got := nextLinesTestWith(lines, "unlisted:"); len(got) != 0 || strings.Contains(calls, "--author") {
		t.Errorf("status printed %q and made the calls %q; want no unlisted: line and no gh pr list --author", got, calls)
	}
}

// If status stops passing next's step to the idle check, the epic that step plans gets an idle: line too;
// if it drops the check's warning, a failed check reads as no idle work: either way this goes red. The
// check cannot read the state file of epic e, a folder.
func TestNextLinesStatusIdle(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextLinesTestItem(t, fx, "epics/e", "status: active")
	nextLinesTestItem(t, fx, "epics/f", "status: active")
	lines, errs, _ := nextLinesTestRun(t, fx, statusEntry)
	want := []string{"  idle: epic f has no plan running, exit: /swarm-dev:plan-epic f"}
	if got := nextLinesTestWith(lines, "idle: "); !slices.Equal(got, want) || !slices.Contains(lines, "  plan-epic e") || errs != "" {
		t.Errorf("status printed %q, stderr %q; want plan-epic e and only %q", lines, errs, want)
	}
	if err := os.MkdirAll(fx.proj+"/.swarm/board-state/epics/e", 0o755); err != nil {
		t.Fatal(err)
	}
	lines, errs, _ = nextLinesTestRun(t, fx, statusEntry)
	if n := strings.Count(errs, "warning: the idle check failed"); n != 1 || len(nextLinesTestWith(lines, "idle: ")) != 0 {
		t.Errorf("status over a check that fails printed %q, stderr %q; want no idle: line and one warning, not %d", lines, errs, n)
	}
}

// nextLinesTestIdle is the epics that lines' idle: epic lines name, in order.
func nextLinesTestIdle(lines []string) string {
	var slugs []string
	for _, l := range nextLinesTestWith(lines, "idle: epic ") {
		slugs = append(slugs, strings.Fields(l)[2])
	}
	return strings.Join(slugs, " ")
}

// If next hands the idle rules less than the board and .swarm/ hold (a built epic, a dependency's stories in
// review, a plan's tab record or board PR, a later epic's ready story, a finished lead's answer), an epic
// loses its line or gets one it should not, or the step's why does not say the lead is done: this goes
// red. The step plans epic a, so a has no line.
func TestNextLinesIdleEpics(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	for name, front := range map[string][]string{
		"epics/a": {"status: active"}, "epics/built": {"status: active"}, "stories/sb": {"status: review", "kind: code", "epic: built"},
		"epics/dep": {"status: active"}, "stories/sd": {"status: review", "kind: code", "epic: dep"}, "epics/after": {"status: active", "depends_on: [dep]"},
		"epics/panes": {"status: active"}, "epics/pr": {"status: active"},
		"epics/go": {"status: later"}, "stories/sg": {"status: ready", "kind: code", "epic: go"},
	} {
		nextLinesTestItem(t, fx, name, front...)
	}
	nextLinesTestCommit(t, fx)
	if err := os.Remove(fx.proj + "/docs/stories/sb.md"); err != nil {
		t.Fatal(err)
	}
	nextLinesTestCommit(t, fx)
	nextArmsWrite(t, fx.proj+"/.swarm/conduct-built.report.md", "report\n") // else the step is its conductor's
	nextArmsWrite(t, fx.proj+"/.swarm/state/scope-panes", "w1:p1 lead-panes\n")
	if err := os.MkdirAll(fx.proj+"-wt/_board-scope-pr", 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(fx.proj+"/docs/epics/a.md", old, old); err != nil {
		t.Fatal(err)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/a/lead.json", `{"stories":[{"slug":"x"},{"slug":"y"}]}`)
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	const why = "the active epic a has a plan whose lead is done with 2 stories, and its reviewers come next"
	if got := nextLinesTestIdle(lines); got != "after go" || !strings.Contains(strings.Join(lines, "\n"), "\nplan-epic a\n"+why+"\n") {
		t.Errorf("next printed %q, stderr %q; want plan-epic a, %q, and idle: lines for after and go alone", lines, errs, why)
	}
}

// If next reads a board outside the repo as one in it, it offers a plan for an epic that a /plan-hld to
// resume will write again: this goes red.
func TestNextLinesIdleOutsideTheRepo(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextLinesTestItem(t, fx, "hld/h", "status: agreed")
	nextLinesTestItem(t, fx, "epics/a", "status: active")
	nextLinesTestItem(t, fx, "epics/b", "status: active", "hld: h")
	nextLinesTestItem(t, fx, "epics/c", "status: active")
	nextArmsWrite(t, fx.proj+"/.swarm/h/writing-epics", "b\n")
	lines, errs, _ := nextLinesTestRun(t, fx, "next", func(c *call) { c.frame.boardInRepo = false })
	if got := nextLinesTestIdle(lines); got != "c" || lines[0] != "plan-epic a" {
		t.Errorf("next printed %q, stderr %q; want plan-epic a and an idle: line for c alone", lines, errs)
	}
}

// If next loses the stage step of a staged draft whose tag is on origin/main, or prints an idle: line for
// that draft too, this goes red. The draft b has no hld:, so it is no staged one.
func TestNextLinesStagedDraft(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextArmsWrite(t, fx.proj+"/.git/info/exclude", ".swarm/\n.claude/\n")
	nextLinesTestItem(t, fx, "hld/h", "status: agreed", "grants: [epics]")
	nextLinesTestItem(t, fx, "epics/a", "status: draft", "stage: v1.3.0", "hld: h", "depends_on: [d]")
	nextLinesTestItem(t, fx, "epics/b", "status: draft", "stage: v1.3.0", "depends_on: [d]")
	nextLinesTestCommit(t, fx)
	readerReleaseGit(t, fx.proj, "tag", "v1.2.0")
	readerReleaseGit(t, fx.root, "init", "-q", "--bare", "--template=", fx.root+"/origin.git")
	nextLinesTestPush(t, fx)
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	if got := nextLinesTestIdle(lines); got != "b" || lines[0] != "stage v1.3.0" {
		t.Errorf("next printed %q, stderr %q; want stage v1.3.0 and an idle: line for b alone", lines, errs)
	}
}

// If next hands the idle check another wait than queue_minutes, or not the name the backlog's conductor
// runs under, a story just readied gets a line, or one's exit starts a build beside its conductor: this
// goes red.
func TestNextLinesIdleStories(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextLinesTestItem(t, fx, "stories/new", "status: ready", "kind: code")
	nextLinesTestItem(t, fx, "stories/old", "status: ready", "kind: code")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(fx.proj+"/docs/stories/old.md", old, old); err != nil {
		t.Fatal(err)
	}
	const conductor = "conduct-backlog-proj-abc"
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", old.UTC().Format(time.RFC3339)+"\tconduct\t--backlog\t-\tok\n")
	lines, errs, _ := nextLinesTestRun(t, fx, "next", func(c *call) { c.frame.backlog = conductor })
	want := []string{"idle: old is ready with no build, exit: swarm.sh tell " + conductor + " note <file>"}
	if got := nextLinesTestWith(lines, "idle: "); !slices.Equal(got, want) {
		t.Errorf("next printed %q, stderr %q; want only %q", lines, errs, want)
	}
}

// If next stops naming the lead story an agent's story waits on, names an escalated one, or one an agent
// builds, or status --all does not say that no agent builds it, this goes red. The step waits on a
// conductor, which has the also: lines.
func TestNextLinesLeadBlocked(t *testing.T) {
	fx := nextLinesTestSetup(t, true)
	for name, front := range map[string][]string{
		"hand": {"status: blocked", "kind: lead"}, "code": {"status: blocked", "kind: code"}, "esc": {"status: ready", "kind: lead", "escalated_from: opus"},
		"on-hand": {"status: blocked", "kind: code", "depends_on: [hand]"}, "on-code": {"status: blocked", "kind: code", "depends_on: [code]"},
		"on-esc": {"status: blocked", "kind: code", "depends_on: [esc]"},
	} {
		nextLinesTestItem(t, fx, "stories/"+name, front...)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/state/conduct-e1", "w:c conduct-e1\n")
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[{"name":"conduct-e1","pane_id":"w:c","agent_status":"working"}]}}`)
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	if got := nextLinesTestWith(lines, "also: "); !slices.Equal(got, []string{"also: lead hand blocks on-hand"}) || lines[0] != "wait conduct-e1" {
		t.Errorf("next printed %q, stderr %q; want the wait and one also: line, for hand", lines, errs)
	}
	lines, errs, _ = nextLinesTestRun(t, fx, statusEntry, func(c *call) { c.args = []string{"--all"} })
	if want := "  blocked: on-hand (by hand, which no agent builds), age not known, docs/stories/on-hand.md"; !slices.Contains(lines, want) {
		t.Errorf("status --all printed %q, stderr %q; want %q", lines, errs, want)
	}
}

// If next stops handing the patch rule patch_batch, the plugin's files or the gh cache, or its gh reads the
// wait they share and its length, a patch is named too soon, swarm-dev's own repo gets another repo's rules,
// or a hung gh holds the lead's Stop hook past its time: this goes red.
func TestNextLinesReleaseSettings(t *testing.T) {
	fx := nextLinesTestSetup(t, false)
	nextLinesTestRelease(t, fx)
	lines, errs, _ := nextLinesTestRun(t, fx, "next", func(c *call) {
		c.frame.settings = append([]setting{{key: nextPatchBatchKey, value: "3"}}, c.frame.settings...)
	})
	const want = "release-held: 1 of 3 fixes since v1.2.0, none loop: true: the patch waits (patch_batch)"
	if !slices.Contains(lines, want) || lines[0] == "release" {
		t.Errorf("next printed %q, stderr %q; want no release step and %q", lines, errs, want)
	}
	t.Setenv(nextNonFixWait, "7")
	w := &nextWire{c: &call{frame: frame{home: "/plugin", project: fx.proj, settings: []setting{{key: reposDirKey, value: "/repos"}}}}}
	d := w.releaseDeps(nil)
	if d.NonFixWait != "7" || d.NonFixEnd == nil || !d.NonFixEnd.IsZero() || d.Tags == nil {
		t.Errorf("the release arm's wait %q, its end %v, its tags' read %v; want 7, one not yet set, and the run's one read", d.NonFixWait, d.NonFixEnd, d.Tags)
	}
	if r := d.Reads.(releaseReads); r.home != "/plugin" || r.project != fx.proj || r.reposDir != "/repos" || r.ghDir != &w.c.frame.ghCache {
		t.Errorf("the release arm reads %+v; want the plugin's own files, the project, repos_dir and the gh cache", r)
	}
}

// nextLinesTestBusy is the lead-bottleneck: line of TestNextLinesBottleneck's project: 28 minutes of the lead's
// session, or 30 from its last turn's end.
var nextLinesTestBusy = regexp.MustCompile(`^ *lead-bottleneck: the lead has worked (2[89]|3[0-9]) min since the last start or hand-off; 1 agent idle; nothing startable, exit: hand the work off by `)

// nextLinesTestWork writes fx's events.tsv and the lead's session log: a story started 60 minutes ago, the
// lead's last turn ended in its pane 30 minutes ago (stopped), and an entry every 2 minutes since.
func nextLinesTestWork(t *testing.T, fx statusTestFx, stopped bool) {
	t.Helper()
	ago := func(minutes int) string {
		return time.Now().UTC().Add(-time.Duration(minutes)*time.Minute - 10*time.Second).Format(time.RFC3339)
	}
	events := ago(60) + "\tstory\ts1\tw:c\tok ~~ version=0.42.0\n"
	if stopped {
		events += ago(30) + "\tlead-stop\t-\tw:lead\tallowed ~~ role=lead version=0.42.0\n"
	}
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", events)
	var log strings.Builder
	for m := 28; m > 0; m -= 2 {
		log.WriteString(`{"type":"assistant","timestamp":"` + ago(m) + `","message":{"content":[{"type":"tool_use","name":"Bash"}]}}` + "\n")
	}
	nextArmsWrite(t, fx.root+"/claude/projects/p/sid-lead.jsonl", log.String())
}

// If next or status hands the bottleneck check another step, idle: lines, pane, agent list, session log or
// project than its own, or drops its line, this goes red. The one agent, a conductor, is idle. With no
// lead-stop line, as with lead_stop = off, the lead is the pane that runs the command.
func TestNextLinesBottleneck(t *testing.T) {
	fx := nextLinesTestSetup(t, true)
	t.Setenv(nextEnvPane, "w:lead")
	nextArmsWrite(t, fx.proj+"/.swarm/state/conduct-e1", "w:c conduct-e1\n")
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[`+
		`{"name":"","pane_id":"w:lead","agent_status":"working","agent_session":{"value":"sid-lead"}},`+
		`{"name":"conduct-e1","pane_id":"w:c","agent_status":"idle"}]}}`)
	for _, c := range []struct {
		name    string
		epic    []string // the front matter of the board's one epic, none for no epic
		stopped bool
		line    bool
	}{
		{name: "busy since its last turn", stopped: true, line: true},
		{name: "busy, with no lead-stop line", line: true},
		{name: "an epic can start", epic: []string{"status: draft", "depends_on: [d]"}, stopped: true},
		{name: "the step plans an epic", epic: []string{"status: active"}, stopped: true},
	} {
		if c.epic != nil {
			nextLinesTestItem(t, fx, "epics/e", c.epic...)
		}
		for _, cmd := range []string{"next", statusEntry} {
			nextLinesTestWork(t, fx, c.stopped)
			lines, errs, _ := nextLinesTestRun(t, fx, cmd)
			got := nextLinesTestWith(lines, "lead-bottleneck:")
			if c.line && (len(got) != 1 || !nextLinesTestBusy.MatchString(got[0])) || !c.line && len(got) != 0 {
				t.Errorf("%s: %s printed %q, stderr %q; want a line that matches %s: %v", c.name, cmd, lines, errs, nextLinesTestBusy, c.line)
			}
		}
	}
}

// If wait --lead's queue drops the idle: lines, or takes a check that fails for one with none, the lead is
// not told of the work, or is woken with every line again by the next good poll: this goes red.
func TestNextLinesLeadQueueIdle(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\n---\n")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", "", false)
	r.c.frame.backlog, r.c.frame.backlogSet = "conduct-backlog", true
	want := []string{"idle: epic e has no plan running, exit: /swarm-dev:plan-epic e"}
	if lines, err := r.idle("kept"); err != nil || !slices.Equal(lines, want) {
		t.Errorf("the queue's idle: lines are %q, %v; want %q", lines, err, want)
	}
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "board-state", "epics", "e"), 0o755); err != nil {
		t.Fatal(err)
	}
	const warning = "warning: the idle check failed (touches_rows.py --idle); kept"
	if lines, err := r.idle("kept"); err == nil || err.Error() != warning || len(lines) != 0 {
		t.Errorf("a check that fails gives %q, %v; want no line and %q", lines, err, warning)
	}
}
