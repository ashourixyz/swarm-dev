package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	framebuild "github.com/redscaresu/swarm-dev/internal/frame"
	"github.com/redscaresu/swarm-dev/internal/framefields"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/rung"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// stepUpTestSwarm is the plugin's bin/swarm.sh for the bridged runs: it logs each call to arms in
// $STEP_UP_TEST_ROOT, answers _stall-reads with fixed reads, and takes a tell.
const stepUpTestSwarm = `#!/usr/bin/env bash
printf '%s|' "$@" >> "${STEP_UP_TEST_ROOT:?}/arms"; echo >> "${STEP_UP_TEST_ROOT}/arms"
case "$1" in
  _stall-reads) echo "bg=1 test=0 sign=1" ;;
  tell) ;;
  *) exit 9 ;;
esac
`

// stepUpTestHerdr wraps stepUpTestHerdrStub: on agent start it copies the story's marker
// beside the stub, as the marker the rung starts under, and with $STEP_UP_TEST_ROOT/hold there it says
// so in started and waits a second, so a test can stop the run mid-start.
const stepUpTestHerdr = `#!/bin/sh
R="${STEP_UP_TEST_ROOT:?}"
if [ "$1 $2" = "agent start" ]; then
  cp "$R/proj/.swarm/briefs/s.step-up" "$R/marker-at-start" 2>/dev/null
  if [ -f "$R/hold" ]; then : > "$R/started"; sleep 1; fi
fi
exec "$R/herdr-stub" "$@"
`

// stepUpTestHerdrStub is a herdr that keeps its state in $STEP_UP_TEST_ROOT/h and appends each call, its
// arguments one a line and a blank line after, to h/log. h/panes and h/agents hold what pane list and
// agent list answer, one a line. A tab create opens the next of panes w:1, w:2, ... in workspace w, a pane
// run copies the launch wrapper it runs (its last word) to h/<its name>, an agent start adds the agent,
// idle, a pane close takes the pane and its agent out of the lists, and any call the tests have no use for
// exits 1.
const stepUpTestHerdrStub = `#!/bin/sh
H="${STEP_UP_TEST_ROOT:?}/h"
{ printf '%s\n' "$@"; echo; } >> "$H/log"
# arg <name> <args...>: the value after --<name>.
arg() { want="--$1"; shift; while [ $# -gt 1 ]; do [ "$1" = "$want" ] && { echo "$2"; return; }; shift; done; }
# list <key> <file> <format>: <file>'s lines, three words each, as the result's <key>.
list() { sep=; printf '{"result":{"%s":[' "$1"; while read -r a b c; do printf "$sep$3" "$a" "$b" "$c"; sep=,; done < "$2"; echo ']}}'; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") p="w:$(($(wc -l < "$H/panes") + 1))"; echo "$p $(arg cwd "$@") w" >> "$H/panes"
    echo "{\"result\":{\"root_pane\":{\"pane_id\":\"$p\"}}}" ;;
  "pane list") list panes "$H/panes" '{"pane_id":"%s","cwd":"%s","workspace_id":"%s"}' ;;
  "pane run") w="${4##* }"; cp "$w" "$H/${w##*/}" 2>/dev/null; exit 0 ;;
  "pane wait-output") echo '{"result":{"matched":true}}' ;;
  "pane close") for f in panes agents; do awk -v p="$3" '$1 != p && $2 != p' "$H/$f" > "$H/tmp"; mv "$H/tmp" "$H/$f"; done
    echo '{"result":{}}' ;;
  "pane rename"|"pane report-agent") echo '{"result":{}}' ;;
  "agent list") list agents "$H/agents" '{"name":"%s","pane_id":"%s","agent_status":"%s"}' ;;
  "agent start") echo "$3 $(arg pane "$@") idle" >> "$H/agents"; echo '{"result":{}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  *) exit 1 ;;
esac
`

// stepUpTestClaude names a version the start takes, and lists no session.
const stepUpTestClaude = `#!/bin/sh
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") echo '[]' ;;
  *) exit 1 ;;
esac
`

// stepUpTestGhStub gives %s, the project's one commit, as a PR's head, and lists no PR.
const stepUpTestGhStub = `#!/bin/sh
case "$1 $2" in
  "pr view") echo %s ;;
  "pr list") echo '[]' ;;
  *) exit 1 ;;
esac
`

// stepUpRig is a project for a step-up (stepUpProject's): story s
// of epic e, kind code, ready, its worktree <root>/proj-wt/s and its code build on sonnet, with
// escalate_ladder sonnet,opus,fable and goal off, so the rung is code on opus; herdr, claude and gh are
// stubs. The call runs in-process in the frame the binary builds under bin/swarm.sh, with
// the plugin root a copy whose swarm.sh is stepUpTestSwarm.
type stepUpRig struct {
	root, proj     string
	stdout, stderr *bytes.Buffer
	out            io.Writer // the run's stdout: stdout, unless a test puts a writer of its own over it
	frameVars      []string  // that frame's SWARMDEV_ names
}

func stepUpNew(t *testing.T) *stepUpRig {
	t.Helper()
	repo, err := filepath.Abs("../..")
	stepUpMust(t, err)
	root := t.TempDir()
	root, err = filepath.EvalSymlinks(root) // as the story's repo dir is read: macOS's /var is /private/var
	stepUpMust(t, err)
	r := &stepUpRig{root: root, proj: filepath.Join(root, "proj"), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	r.out = r.stdout
	head := stepUpProject(t, root)
	stepUpWrite(t, filepath.Join(root, "herdr-stub"), stepUpTestHerdrStub)
	stepUpWrite(t, filepath.Join(root, "gh-stub"), fmt.Sprintf(stepUpTestGhStub, head))
	stepUpWrite(t, filepath.Join(root, "bin", "claude"), stepUpTestClaude)
	stepUpWrite(t, filepath.Join(root, "bin", "herdr"), stepUpTestHerdr)
	stepUpWrite(t, filepath.Join(root, "bin", "gh"), "#!/bin/sh\nexec \""+root+"/gh-stub\" \"$@\"\n")
	home := stubHome(t)
	stepUpWrite(t, filepath.Join(home, "bin", "swarm.sh"), stepUpTestSwarm)
	for _, f := range []string{"rules.md", ".claude-plugin/plugin.json"} {
		data, err := os.ReadFile(filepath.Join(repo, f))
		stepUpMust(t, err)
		stepUpWrite(t, filepath.Join(home, f), string(data))
	}
	for _, kv := range slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") }) {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "SWARM_") {
			t.Setenv(name, "")
			stepUpMust(t, os.Unsetenv(name)) // t.Setenv puts it back
		}
	}
	for k, v := range map[string]string{"PATH": filepath.Join(root, "bin") + ":" + os.Getenv("PATH"), "HOME": filepath.Join(root, "home"),
		"CLAUDE_CONFIG_DIR": filepath.Join(root, "claude-config"), "HERDR_ENV": "1", "HERDR_WORKSPACE_ID": "w", "HERDR_PANE_ID": "w:lead",
		"HERDR_SOCKET_PATH": "", "FX_TOKEN": "fx", "SWARM_SLEEP_SCALE": "0.01", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"STEP_UP_TEST_ROOT": root, "TMPDIR": root} {
		t.Setenv(k, v)
	}
	r.frameVars = r.frame(t, repo, home)
	return r
}

// stepUpProject builds stepUpRig's project under root, and returns its one commit: the bare
// origin.git, its clone proj with the board and config committed on main, story s's worktree
// proj-wt/s on story/s, and the agents.tsv line of its builder, on sonnet with no session, which herdr no
// longer lists. It also makes the herdr stub's empty lists.
func stepUpProject(t *testing.T, root string) string {
	t.Helper()
	proj := filepath.Join(root, "proj")
	stepUpGit(t, root, "init", "-q", "--bare", "origin.git")
	stepUpGit(t, root, "clone", "-q", "origin.git", "proj")
	stepUpFiles(t, root, map[string]string{
		"proj/.claude/swarm/config": "escalate_ladder = sonnet,opus,fable\ngoal = off\n",
		"proj/.gitignore":           ".swarm/\n",
		"proj/docs/epics/e.md":      "---\nstatus: active\n---\n\n# e\n",
		"proj/docs/stories/s.md": "---\nstatus: ready\nkind: code\nepic: e\nenv: [FX_TOKEN]\ntouches: [a.sh]\n---\n\n# s\n\n" +
			"**Done when:**\n- s holds\n",
		"proj/.swarm/agents.tsv": "2026-11-01\tcode\ts\tclaude\tsonnet\tmedium\t-\n",
		"h/panes":                "",
		"h/agents":               "",
	})
	stepUpGit(t, proj, "add", "-A")
	stepUpGit(t, proj, "commit", "-qm", "init")
	stepUpGit(t, proj, "push", "-q", "origin", "main")
	stepUpGit(t, proj, "worktree", "add", "-q", "-b", "story/s", filepath.Join(root, "proj-wt", "s"), "origin/main")
	return stepUpGit(t, proj, "rev-parse", "HEAD")
}

// stepUpGit runs git in dir with a fixed name, email and date and none of the user's config, and returns
// its stdout, trimmed.
func stepUpGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_DATE=2026-11-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-11-01T00:00:00Z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// stepUpFiles writes each file, a path under root, with its text.
func stepUpFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, text := range files {
		path = filepath.Join(root, path)
		stepUpMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
		stepUpMust(t, os.WriteFile(path, []byte(text), 0o644))
	}
}

// frame is the frame mainBuild gives a step-up in the project, with home as the plugin root: its
// SWARMDEV_ names.
func (r *stepUpRig) frame(t *testing.T, repo, home string) []string {
	t.Helper()
	env := map[string]string{"SWARM_PROJECT": r.proj}
	for _, kv := range os.Environ() {
		if k, v, _ := strings.Cut(kv, "="); k != "SWARM_PROJECT" {
			env[k] = v
		}
	}
	f, _, err := framebuild.Build(framebuild.BuildIn{Cwd: r.proj, Env: env, Home: repo, Repo: git.Repo{}, Store: store.Files{}})
	stepUpMust(t, err)
	values, err := framefields.Fields(framefields.FieldsIn{Entry: "step-up", Project: f.Project, Board: f.Board,
		ProjectIsGit: f.ProjectIsGit, Config: f.Config, Env: env})
	stepUpMust(t, err)
	vars := []string{envHome + "=" + home}
	for k, v := range values {
		vars = append(vars, k+"="+v)
	}
	return vars
}

// call is a run of args in the rig's frame and the process environment as it stands, read as the
// binary reads them at its start.
func (r *stepUpRig) call(ctx context.Context, args ...string) *call {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	return &call{args: args, stdin: strings.NewReader(""), stdout: r.out, stderr: r.stderr, store: store.Files{},
		frame: readFrame(append(env, r.frameVars...)), ctx: ctx}
}

// run is a step-up, by hand or (auto) as _step-up, with newStepUpNote as its note.
func (r *stepUpRig) run(ctx context.Context, auto bool, args ...string) int {
	if auto {
		return runStepUpAuto(r.call(ctx, args...), newStepUpNote)
	}
	return runStepUp(r.call(ctx, args...), newStepUpNote)
}

// read is the file at path under the rig's root, "" when it is not there.
func (r *stepUpRig) read(path string) string {
	data, _ := os.ReadFile(filepath.Join(r.root, path))
	return string(data)
}

// events is the project's events.tsv lines, each as `<command> <target> <outcome>[ <fields>]`, its
// version field cut.
func (r *stepUpRig) events() []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(r.read("proj/.swarm/events.tsv")), "\n") {
		if f := strings.Split(l, "\t"); len(f) > 4 {
			line := strings.Join(slices.Concat(f[1:3], f[4:]), " ")
			out = append(out, strings.Replace(tellVersion.ReplaceAllString(line, ""), " ~~ ", " ", 1))
		}
	}
	return out
}

// stopOnStarted ends ctx with SIGTERM as its cause, as stopContext does on a TERM, once a stub has
// written started under the rig's root, and gives the time it did so.
func (r *stepUpRig) stopOnStarted(ctx context.Context, stop context.CancelCauseFunc) <-chan time.Time {
	at := make(chan time.Time, 1)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(filepath.Join(r.root, "started")); err == nil {
				at <- time.Now()
				stop(errors.New("SIGTERM"))
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return at
}

// stopTook is how long after the stop the run ended, failing the test when no stub said it started.
func stopTook(t *testing.T, at <-chan time.Time, r *stepUpRig, code int) time.Duration {
	t.Helper()
	select {
	case when := <-at:
		return time.Since(when)
	default:
		t.Fatalf("no stub said it started; exit %d, stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	return 0
}

// partway leaves the worktree mid-merge (MERGE_HEAD in its git dir), which start_rung refuses once
// the old builder is closed, so the step-up fails partway.
func (r *stepUpRig) partway(t *testing.T) string {
	t.Helper()
	head := filepath.Join(r.proj, ".git", "worktrees", "s", "MERGE_HEAD")
	stepUpWrite(t, head, "0000000000000000000000000000000000000000\n")
	return head
}

func stepUpWrite(t *testing.T, path, text string) {
	t.Helper()
	stepUpMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	writeExecutable(t, path, text)
}

func stepUpMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// stepUpPartwayLine is what a _step-up says on stdout once it failed after closing the builder.
const stepUpPartwayLine = "step-up failed: s stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume s once the cause is fixed; leave s alone: do not close, retry, tell or list it\n"

// If a findings step-up drops the findings from the rung's brief, writes a marker of another form or
// with its parent's pid in place of its own, logs no escalate line, says
// another last line, or passes SWARM_STALL_READS to the rung, this goes red.
func TestStepUpFindingsStartsTheRung(t *testing.T) {
	r := stepUpNew(t)
	t.Setenv(stepUpReadsVar, "bg=0 test=1 sign=0")
	stepUpWrite(t, filepath.Join(r.root, "findings.md"), "- a.sh: the loop never ends (su finding)\n")
	code := r.run(context.Background(), false, "s", "findings-3", filepath.Join(r.root, "findings.md"))
	if code != 0 {
		t.Fatalf("step-up exited %d; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	want := "findings-3 sonnet opus code\npid " + strconv.Itoa(os.Getpid()) + "\nclosed\n"
	if got := r.read("marker-at-start"); got != want {
		t.Errorf("the marker as the rung started: %q, want %q (its own pid, not its parent's %d)", got, want, os.Getppid())
	}
	brief := r.read("proj/.swarm/briefs/s.md")
	if !strings.Contains(brief, "These findings were being sent to the last builder when it was stepped up:\n\n- a.sh: the loop never ends (su finding)\n") ||
		!strings.Contains(brief, "You take this story over from a builder on sonnet, stepped up to you on opus because its builder was sent review findings 3 times.") {
		t.Errorf("the rung's brief does not hand the build on with the findings:\n%s", brief)
	}
	if r.read("proj/.swarm/briefs/s.step-up") != "" || r.read("proj/.swarm/briefs/s.findings.md") != "" {
		t.Error("the marker or the findings are left once the rung runs")
	}
	if ev := r.events(); !slices.Contains(ev, "escalate s ok (findings-3: sonnet -> opus)") {
		t.Errorf("events.tsv %q; want the escalate line", ev)
	}
	if !strings.HasSuffix(r.stdout.String(), "stepped up: s from sonnet to opus (code), in "+r.root+"/proj-wt/s\n") {
		t.Errorf("stdout %q; want it to end on the stepped up line", r.stdout)
	}
	wrapper := r.read("h/s.1") // the launch wrapper the start ran in pane w:1, as the herdr stub kept it
	if !strings.Contains(wrapper, "FX_TOKEN") || strings.Contains(wrapper, stepUpReadsVar) {
		t.Errorf("the rung's launch wrapper carries FX_TOKEN %v and %s %v; want the first and not the second:\n%s",
			strings.Contains(wrapper, "FX_TOKEN"), stepUpReadsVar, strings.Contains(wrapper, stepUpReadsVar), wrapper)
	}
}

// If a _step-up's marker names its parent's pid, where bin/swarm.sh's exec makes this process the
// swarm.sh _step-up the lead's poll looks for, this goes red.
func TestStepUpAutoMarkerNamesItsOwnPid(t *testing.T) {
	r := stepUpNew(t)
	if code := r.run(context.Background(), true, "s", "no-pr"); code != 0 {
		t.Fatalf("_step-up exited %d; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	want := "no-pr sonnet opus code\npid " + strconv.Itoa(os.Getpid()) + "\nclosed\n"
	if got := r.read("marker-at-start"); got != want {
		t.Errorf("the marker as the rung started: %q, want %q (its own pid, not its parent's %d)", got, want, os.Getppid())
	}
}

// If a stalled step-up by hand reads no fresh stalled reads through _stall-reads, or leaves them off
// its marker and escalate line, this goes red.
func TestStepUpStalledByHandReadsStallReads(t *testing.T) {
	r := stepUpNew(t)
	if code := r.run(context.Background(), false, "s", "stalled"); code != 0 {
		t.Fatalf("step-up exited %d; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	if arms := r.read("arms"); arms != "_stall-reads|s||\n" {
		t.Errorf("the bridge ran %q; want one _stall-reads of s, with no pane herdr lists", arms)
	}
	if got := r.read("marker-at-start"); !strings.HasPrefix(got, "stalled sonnet opus code bg=1 test=0 sign=1\n") {
		t.Errorf("the marker %q; want the reads on its first line", got)
	}
	if ev := r.events(); !slices.Contains(ev, "escalate s ok (stalled: sonnet -> opus) bg=1 test=0 sign=1") {
		t.Errorf("events.tsv %q; want the escalate line with the reads", ev)
	}
}

// If a _step-up that fails once the old builder is closed exits other than STEP_UP_PARTWAY, says no
// partway line, logs no step-up:failed line or drops the marker, this goes red. A resume once the cause
// is fixed then starts the rung, drops the marker and frees the lock; if it does not, this goes red.
func TestStepUpPartwayThenResume(t *testing.T) {
	r := stepUpNew(t)
	head := r.partway(t)
	if code := r.run(context.Background(), true, "s", "no-pr"); code != 4 {
		t.Fatalf("_step-up exited %d, want 4; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	if r.stdout.String() != stepUpPartwayLine {
		t.Errorf("stdout %q, want the partway line", r.stdout)
	}
	if ev := r.events(); !slices.Contains(ev, "step-up:failed s ok (git step unfinished: MERGE_HEAD)") {
		t.Errorf("events.tsv %q; want the step-up:failed line", ev)
	}
	if got := r.read("proj/.swarm/briefs/s.step-up"); !strings.HasPrefix(got, "no-pr sonnet opus code\npid ") || !strings.HasSuffix(got, "\nclosed\n") {
		t.Errorf("the marker %q; want it kept, closed", got)
	}
	stepUpMust(t, os.Remove(head))
	r.stdout.Reset()
	if code := r.run(context.Background(), false, "--resume", "s"); code != 0 {
		t.Fatalf("step-up --resume exited %d; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	if !strings.HasSuffix(r.stdout.String(), "stepped up: s from sonnet to opus (code), in "+r.root+"/proj-wt/s\n") {
		t.Errorf("the resume's stdout %q; want it to end on the stepped up line", r.stdout)
	}
	if want := "no-pr sonnet opus code\npid " + strconv.Itoa(os.Getpid()) + "\nclosed\n"; r.read("marker-at-start") != want {
		t.Errorf("the marker the resume started under %q, want %q", r.read("marker-at-start"), want)
	}
	if _, err := os.Stat(filepath.Join(r.proj, ".swarm", "locks", "step-up-s")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the step lock is left after the resume: %v", err)
	}
	if ev := r.events(); !slices.Contains(ev, "escalate s ok (no-pr: sonnet -> opus)") || strings.Count(strings.Join(ev, "\n"), "step-up:failed") != 1 {
		t.Errorf("events.tsv %q; want one step-up:failed line and the escalate line", ev)
	}
}

// If a stop mid-start (the context ended with SIGTERM as its cause) is read as an exit 1, or as no
// stop, by hand, on the auto path or in a resume, the marker goes, or the start goes on to send the
// rung its brief once the stop has come, this goes red: 143 by hand and in the resume, 4 on the auto path.
func TestStepUpStopMidStart(t *testing.T) {
	for _, tc := range []struct {
		name   string
		auto   bool
		args   []string
		code   int
		out    string
		failed int // step-up:failed lines
	}{{"by hand", false, []string{"s", "no-pr"}, 143, "", 1}, {"auto", true, []string{"s", "no-pr"}, 4, stepUpPartwayLine, 1},
		{"a resume", false, []string{"--resume", "s"}, 143, "", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			r := stepUpNew(t)
			if tc.args[0] == stepUpResumeFlag {
				head := r.partway(t)
				if code := r.run(context.Background(), true, "s", "no-pr"); code != 4 {
					t.Fatalf("the _step-up before the resume exited %d, want 4; stderr %q", code, r.stderr)
				}
				stepUpMust(t, os.Remove(head))
				r.stdout.Reset()
			}
			stepUpWrite(t, filepath.Join(r.root, "hold"), "")
			ctx, stop := context.WithCancelCause(context.Background())
			defer stop(nil)
			r.stopOnStarted(ctx, stop)
			if code := r.run(ctx, tc.auto, tc.args...); code != tc.code {
				t.Fatalf("exited %d, want %d; stdout %q, stderr %q", code, tc.code, r.stdout, r.stderr)
			}
			if !strings.HasSuffix(r.stdout.String(), tc.out) {
				t.Errorf("stdout %q; want it to end %q", r.stdout, tc.out)
			}
			if got := r.read("proj/.swarm/briefs/s.step-up"); !strings.HasSuffix(got, "\nclosed\n") {
				t.Errorf("the marker %q; want it kept, closed", got)
			}
			if log := "\n" + r.read("h/log"); strings.Contains(log, "\nagent\nprompt\n") {
				t.Errorf("herdr was asked to send the rung its brief after the stop; its log:%s", log)
			}
			if ev := r.events(); !slices.Contains(ev, "step-up:failed s ok (exit 143)") || strings.Count(strings.Join(ev, "\n"), "step-up:failed") != tc.failed {
				t.Errorf("events.tsv %q; want %d step-up:failed lines, the last the stop's", ev, tc.failed)
			}
		})
	}
}

// stepUpTestCloseFails is herdr for a step-up whose old builder, s in pane w:9 of tab record e, will not
// close: the pane close fails with a server error, and says it was tried in $STEP_UP_TEST_ROOT/closed.
const stepUpTestCloseFails = `#!/bin/sh
R="${STEP_UP_TEST_ROOT:?}"
case "$1 $2" in
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t9","label":"other"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:9","tab_id":"w:t9"}]}}' ;;
  "pane close") : > "$R/closed"; echo '{"error":{"code":"server_error","message":"pane close failed"}}' >&2; exit 1 ;;
  *) exec "$R/herdr-stub" "$@" ;;
esac
`

// If a stop that lands just after the old builder's close failed is read as that close's refusal (the
// marker gone, no failed line, exit 1), where the group's signal had cut the close short, this goes red.
func TestStepUpStopLandsAfterTheClose(t *testing.T) {
	r := stepUpNew(t)
	stepUpWrite(t, filepath.Join(r.root, "h", "agents"), "s w:9 idle\n")
	stepUpWrite(t, filepath.Join(r.proj, ".swarm", "state", "e"), "w:9 s\n")
	stepUpWrite(t, filepath.Join(r.root, "bin", "herdr"), stepUpTestCloseFails)
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(filepath.Join(r.root, "closed")); err == nil {
				time.Sleep(50 * time.Millisecond) // after the close has said it kept the pane
				stop(errors.New("SIGTERM"))
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	if code := r.run(ctx, false, "s", "no-pr"); code != 143 {
		t.Fatalf("exited %d, want 143; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	if got := r.read("proj/.swarm/briefs/s.step-up"); !strings.HasPrefix(got, "no-pr sonnet opus code\npid ") || strings.Contains(got, "closed") {
		t.Errorf("the marker %q; want it kept, not closed", got)
	}
	if ev := r.events(); !slices.Contains(ev, "step-up:failed s ok (exit 143)") {
		t.Errorf("events.tsv %q; want the stop's step-up:failed line", ev)
	}
}

// If the entries run outside a herdr pane, this goes red.
func TestStepUpNeedsHerdr(t *testing.T) {
	var out, errOut bytes.Buffer
	c := &call{stdout: &out, stderr: &errOut, store: store.Files{}, frame: frame{env: map[string]string{}}}
	for _, run := range []func(*call, stepUpNoter) int{runStepUp, runStepUpAuto} {
		errOut.Reset()
		if code := run(c, func(*call) (stepup.NoteDeps, error) { return stepup.NoteDeps{}, nil }); code != 1 || errOut.String() != "swarm: "+tellNoHerdr+"\n" {
			t.Errorf("outside herdr: exit %d, stderr %q; want 1 and require_herdr's die", code, errOut.String())
		}
	}
}

// stepUpTestSSH is the ssh a fetch from the rig's origin runs: it says so in started, then holds the
// fetch until the git that ran it is gone, a minute at most.
const stepUpTestSSH = `#!/bin/sh
: > "${STEP_UP_TEST_ROOT:?}/started"
n=0
while kill -0 "$PPID" 2>/dev/null && [ "$n" -lt 600 ]; do sleep 0.1; n=$((n + 1)); done
`

// If the rung's base lookup, a fetch from origin once the old builder is closed, does not end with the
// stop, the step-up waits out the fetch before it fails, and this goes red: it must end 143 within
// seconds of the stop, its marker kept.
func TestStepUpStopDuringTheBase(t *testing.T) {
	r := stepUpNew(t)
	set := exec.Command("git", "-C", r.proj, "remote", "set-url", "origin", "ssh://stepup.invalid/origin.git")
	if out, err := set.CombinedOutput(); err != nil {
		t.Fatalf("git remote set-url: %v: %s", err, out)
	}
	stepUpWrite(t, filepath.Join(r.root, "ssh"), stepUpTestSSH)
	t.Setenv("GIT_SSH", filepath.Join(r.root, "ssh"))
	t.Setenv("GIT_SSH_VARIANT", "simple")
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	at := r.stopOnStarted(ctx, stop)
	code := r.run(ctx, false, "s", "no-pr")
	if took := stopTook(t, at, r, code); code != 143 || took > 20*time.Second {
		t.Errorf("exited %d %v after the stop; want 143 within 20s", code, took)
	}
	if got := r.read("proj/.swarm/briefs/s.step-up"); !strings.HasSuffix(got, "\nclosed\n") {
		t.Errorf("the marker %q; want it kept, closed", got)
	}
}

// stepUpStopAt passes each write on to w, then calls stop once one holds at.
type stepUpStopAt struct {
	w    io.Writer
	at   string
	stop func()
}

func (s stepUpStopAt) Write(p []byte) (int, error) {
	n, err := s.w.Write(p)
	if strings.Contains(string(p), s.at) {
		s.stop()
	}
	return n, err
}

// If a stop that comes once the rung runs (as it says it stepped up, its escalate line logged) is
// taken for a failed step-up, logging step-up:failed, or on the auto path exiting 4 with the partway
// line, or is lost by a resume, which then exits 0, this goes red: start_rung cleared its EXIT trap
// there, so every form exits 143 and logs no failure of its own.
func TestStepUpStopOnceTheRungRuns(t *testing.T) {
	for _, tc := range []struct {
		name   string
		auto   bool
		args   []string
		failed int // step-up:failed lines: the resume's partway _step-up logs one before it
	}{{"by hand", false, []string{"s", "no-pr"}, 0}, {"auto", true, []string{"s", "no-pr"}, 0}, {"a resume", false, []string{"--resume", "s"}, 1}} {
		r := stepUpNew(t)
		if tc.args[0] == stepUpResumeFlag {
			head := r.partway(t)
			if code := r.run(context.Background(), true, "s", "no-pr"); code != 4 {
				t.Fatalf("%s: the _step-up before the resume exited %d, want 4; stderr %q", tc.name, code, r.stderr)
			}
			stepUpMust(t, os.Remove(head))
			r.stdout.Reset()
		}
		ctx, stop := context.WithCancelCause(context.Background())
		r.out = stepUpStopAt{w: r.stdout, at: "stepped up: s", stop: func() { stop(errors.New("SIGTERM")) }}
		code := r.run(ctx, tc.auto, tc.args...)
		stop(nil)
		if code != 143 || strings.Contains(r.stdout.String(), "step-up failed:") {
			t.Errorf("%s: exited %d, stdout %q; want 143 and no partway line", tc.name, code, r.stdout)
		}
		if ev := r.events(); !slices.Contains(ev, "escalate s ok (no-pr: sonnet -> opus)") || strings.Count(strings.Join(ev, "\n"), "step-up:failed") != tc.failed {
			t.Errorf("%s: events.tsv %q; want the escalate line and %d step-up:failed", tc.name, ev, tc.failed)
		}
		if r.read("proj/.swarm/briefs/s.step-up") != "" {
			t.Errorf("%s: the marker is back once the rung runs", tc.name)
		}
	}
}

// stepUpTestGh is the gh for a story with an open PR: its PR list names it, and its checks say so in
// started and hang for a minute; every other call is stepUpTestGhStub's.
const stepUpTestGh = `#!/bin/sh
R="${STEP_UP_TEST_ROOT:?}"
case "$1 $2" in
  "pr list") echo '[{"state":"OPEN","url":"https://github.com/o/proj/pull/7","autoMergeRequest":null}]' ;;
  "pr checks") : > "$R/started"; sleep 60 ;;
  *) exec "$R/gh-stub" "$@" ;;
esac
`

// If a gh read the step-up makes once the old builder is closed (the brief's read of its PR's failing
// checks) does not end with the stop, the step-up waits it out before it fails, and this goes red: it
// must end 143 within seconds of the stop, its marker kept.
func TestStepUpStopDuringAGhRead(t *testing.T) {
	r := stepUpNew(t)
	stepUpWrite(t, filepath.Join(r.root, "bin", "gh"), stepUpTestGh)
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	at := r.stopOnStarted(ctx, stop)
	code := r.run(ctx, false, "s", "no-pr")
	if took := stopTook(t, at, r, code); code != 143 || took > 20*time.Second {
		t.Errorf("exited %d %v after the stop; want 143 within 20s", code, took)
	}
	if got := r.read("proj/.swarm/briefs/s.step-up"); !strings.HasSuffix(got, "\nclosed\n") {
		t.Errorf("the marker %q; want it kept, closed", got)
	}
}

// If the rung's late read ran on a frame with no usable SLOW_PROMPT_TIMEOUT_MS, STATE_DIR or
// AGENT_NAME_MAX, or answered one with rung.Late's unsure (2, a pane the rung keeps), a row goes red;
// so does a line that names another caller than the one that ran it (the step-up, or restart), and an
// <err> that says the brief did not go out, or was refused, exiting other than 1 with nothing said.
func TestStepUpLateFrameAndClearErr(t *testing.T) {
	env := handoff()
	without := func(drop string) []string {
		return slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, drop+"=") })
	}
	lateBy := func(environ []string, e, who string) (int, string, string) {
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, frame: readFrame(environ), store: store.Files{}}
		return stepUpLate(c, rung.LateArgs{Slug: "s1", Model: "opus", Stderr: e, Who: who}), out.String(), errs.String()
	}
	late := func(environ []string, e string) (int, string, string) { return lateBy(environ, e, "") }
	for _, c := range []struct {
		name string
		env  []string
	}{
		{"no SLOW_PROMPT_TIMEOUT_MS", without(frameEnvSlowPromptTimeoutMs)},
		{"SLOW_PROMPT_TIMEOUT_MS no number", append(without(frameEnvSlowPromptTimeoutMs), frameEnvSlowPromptTimeoutMs+"=x")},
		{"no STATE_DIR", without(frameEnvStateDir)},
		{"AGENT_NAME_MAX no number", append(without(frameEnvAgentNameMax), frameEnvAgentNameMax+"=x")},
	} {
		code, out, errs := late(c.env, "e")
		if code != stepUpLateUsage || errs == "" || out != "" {
			t.Errorf("late read, %s: code %d, stdout %q, stderr %q; want %d, a line on stderr", c.name, code, out, errs, stepUpLateUsage)
		}
	}
	// The line names its caller: the step-up with no Who, and restart's Settle as restart.
	for who, want := range map[string]string{"": "swarm: step-up: ", restartEntry: "swarm: restart: "} {
		if _, _, errs := lateBy(without(frameEnvStateDir), "e", who); !strings.HasPrefix(errs, want) {
			t.Errorf("late read by %q with no STATE_DIR said %q; want it to start %q", who, errs, want)
		}
	}
	// An err that says the brief did not go out, or that herdr refused it as agent_blocked: 1, no warning.
	for _, e := range []string{"s1: its pane could not be read", "s1: herdr did not send it the brief (agent_blocked); may or may not have the brief"} {
		code, out, errs := late(env, e)
		if code != 1 || out != "" || errs != "" {
			t.Errorf("late read over %q: code %d, stdout %q, stderr %q; want 1 and nothing said", e, code, out, errs)
		}
	}
}

// A builder start whose 32-character name another agent runs under is refused, naming the command that
// asked, and makes no agent: the rung a step-up or its --resume starts, a restart's fresh builder and
// story's builder each go through the start's clash check. If one stopped naming its command, or its
// start went on, this goes red.
func TestBuilderStartsRefuseAClash(t *testing.T) {
	const one, two, cut = "clash-start-with-a-slug-past-the-cut-one", "clash-start-with-a-slug-past-the-cut-two", "clash-start-with-a-slug-past-the"
	r := stepUpNew(t)
	stepUpWrite(t, filepath.Join(r.root, "h", "agents"), cut+" w:9 idle\n")
	stepUpWrite(t, filepath.Join(r.proj, ".swarm", "state", "e"), "w:9 "+two+"\n")
	stepUpWrite(t, filepath.Join(r.root, "brief.md"), "a brief\n")
	wt, brief := filepath.Join(r.root, "proj-wt", "s"), filepath.Join(r.root, "brief.md")
	rungStart := func(args ...string) func() (string, bool) {
		return func() (string, bool) {
			w, err := newStepUpWire(r.call(context.Background(), args...), newStepUpNote, false)
			stepUpMust(t, err)
			var said bytes.Buffer
			err = w.start(context.Background(), rung.StartArgs{Group: "e", Slug: one, Worktree: wt, Role: "code", Brief: brief, Model: "opus", Out: r.stdout, Err: &said})
			return said.String(), err != nil
		}
	}
	for _, tc := range []struct {
		name, command string
		start         func() (string, bool)
	}{
		{"step-up", "step-up", rungStart("s", "no-pr")},
		{"step-up --resume", "step-up", rungStart("--resume", "s")},
		{"restart", "restart", func() (string, bool) {
			w, err := newRestartWire(r.call(context.Background(), "s"))
			stepUpMust(t, err)
			run := w.start(restart.StartArgs{Tab: "e", Slug: one, Worktree: wt, Role: "code", Prompt: brief, Model: "opus"})
			return run.Stderr, run.Err != nil
		}},
		{"story", "story", func() (string, bool) {
			c := r.call(context.Background(), one)
			w := storyWire{c: c, slug: one, environ: os.Environ()}
			said, code := w.start(start.Request{Tab: "e", Name: one, Cwd: wt, Role: "code", PromptFile: brief, PaneName: one, Model: "opus"})
			return said, code != 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			said, failed := tc.start()
			want := "swarm: " + tc.command + ": " + one + " would run as " + cut + ", its first 32 characters (herdr's limit on an agent name), and " +
				two + " already runs under that name; nothing was started: "
			if !failed || !strings.Contains(said, want) {
				t.Errorf("the start failed %v and said %q; want it refused with %q", failed, said, want)
			}
			if got := r.read("h/agents"); got != cut+" w:9 idle\n" {
				t.Errorf("herdr's agents after it: %q; want %s's alone, under its own name", got, two)
			}
		})
	}
}

// If a step-up closes the pane herdr lists under its slug's first 32 characters, which another agent
// holds, or goes on when it could not close its own builder, this goes red: nothing is closed or stepped
// up, and the .step-up marker goes.
func TestStepUpSharedCutClosesNothing(t *testing.T) {
	const one, two, cut = "clash-step-with-a-slug-past-the-cut-one", "clash-step-with-a-slug-past-the-cut-two", "clash-step-with-a-slug-past-the-"
	r := stepUpNew(t)
	stepUpWrite(t, filepath.Join(r.proj, "docs", "stories", one+".md"), r.read("proj/docs/stories/s.md"))
	stepUpWrite(t, filepath.Join(r.proj, ".swarm", "agents.tsv"), "2026-11-01\tcode\t"+cut+"\tclaude\tsonnet\tmedium\t-\n")
	wt := exec.Command("git", "-C", r.proj, "worktree", "add", "-q", "-b", "story/"+one, filepath.Join(r.root, "proj-wt", one), "origin/main")
	if out, err := wt.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v: %s", err, out)
	}
	stepUpWrite(t, filepath.Join(r.root, "h", "agents"), cut+" w:9 idle\n")
	stepUpWrite(t, filepath.Join(r.proj, ".swarm", "state", "e"), "w:9 "+two+"\n")
	code := r.run(context.Background(), false, one, "stalled")
	if want := "step-up: " + one + "'s builder pane was not closed (see above), so nothing was stepped up"; code != 1 || !strings.Contains(r.stderr.String(), want) {
		t.Errorf("step-up exited %d; stdout %q, stderr %q; want 1 and %q", code, r.stdout, r.stderr, want)
	}
	if got := r.read("h/agents"); got != cut+" w:9 idle\n" || r.read("proj/.swarm/state/e") != "w:9 "+two+"\n" {
		t.Errorf("herdr's agents after it: %q, and the panes on record %q; want %s's as they were", got, r.read("proj/.swarm/state/e"), two)
	}
	if _, err := os.Stat(filepath.Join(r.proj, ".swarm", "briefs", one+".step-up")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the .step-up marker is left: %v", err)
	}
	if ev := strings.Join(r.events(), "\n"); strings.Contains(ev, "escalate ") {
		t.Errorf("events.tsv %q; want no escalate line", ev)
	}
}

// If a step-up by hand with no --resume took the step lock, it would refuse while another holds it: this
// goes red, as it does when the step-up touches that lock.
func TestStepUpByHandTakesNoStepLock(t *testing.T) {
	r := stepUpNew(t)
	held := strconv.Itoa(os.Getppid()) + "\n"
	stepUpWrite(t, filepath.Join(r.proj, ".swarm", "locks", "step-up-s", "pid"), held)
	if code := r.run(context.Background(), false, "s", "no-pr"); code != 0 {
		t.Errorf("step-up s no-pr with the step lock held exited %d; stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
	if got := r.read("proj/.swarm/locks/step-up-s/pid"); got != held {
		t.Errorf("the step lock's pid is %q after it; want %q, its holder's", got, held)
	}
}
