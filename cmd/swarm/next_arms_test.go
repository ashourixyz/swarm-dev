package main

// This file is the fixture project next's, status's and the lead reads' tests share, with herdr and gh
// stubs on PATH.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// nextArmsTimeout bounds each bash run: the first one may build the checkout's binary.
const nextArmsTimeout = 5 * time.Minute

// nextArmsGhSleep is how long the gh stub sleeps when told to: well past any deadline the tests set.
const nextArmsGhSleep = 30

// nextArmsHerdr is the herdr stub: it logs each call to herdr.log, answers `agent list` from
// agents.json and `agent read <pane>` from pane-<pane>.txt, and fails every other call.
const nextArmsHerdr = `#!/bin/sh
echo "$*" >> "$NEXT_ARMS_ROOT/herdr.log"
case "$1 $2" in
  "agent list") cat "$NEXT_ARMS_ROOT/agents.json" ;;
  "agent read") cat "$NEXT_ARMS_ROOT/pane-$3.txt" 2>/dev/null ;;
  *) exit 1 ;;
esac
`

// nextArmsGh is the gh stub: every repo is o/svc, its open story PRs are the rows in pr-rows, and each
// head's checks all passed in 2020, with no commit status. While gh.sleep exists it sleeps first.
const nextArmsGh = `#!/bin/sh
[ ! -e "$NEXT_ARMS_ROOT/gh.sleep" ] || sleep "$NEXT_ARMS_GH_SLEEP"
case "$*" in
  "repo view"*) echo o/svc ;;
  "pr list"*) cat "$NEXT_ARMS_ROOT/pr-rows" ;;
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2020-01-01T00:00:00Z","html_url":"u"}]}' ;;
  *status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) exit 1 ;;
esac
`

// nextArmsFx is one fixture: a root holding the stubs, and a project in it.
type nextArmsFx struct {
	root, proj, swarm string
}

// nextArmsSetup makes a root with the stubs and an empty project in it, a git repo whose origin is
// o/svc, and returns them.
func nextArmsSetup(t *testing.T) nextArmsFx {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := nextArmsFx{root: root, proj: root + "/proj", swarm: filepath.Join(checkout, "bin", "swarm.sh")}
	for _, d := range []string{"bin", "proj/.claude/swarm", "proj/docs/stories", "proj/docs/epics", "proj/docs/hld", "proj/.swarm/state", "proj/.swarm/briefs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsWrite(t, root+"/bin/herdr", nextArmsHerdr)
	nextArmsWrite(t, root+"/bin/gh", nextArmsGh)
	for _, f := range []string{root + "/bin/herdr", root + "/bin/gh"} {
		if err := os.Chmod(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsWrite(t, fx.proj+"/.claude/swarm/config", "")
	nextArmsWrite(t, root+"/pr-rows", "")
	nextArmsWrite(t, root+"/agents.json", `{"result":{"agents":[]}}`)
	nextArmsRun(t, fx, "git", "init", "-q")
	nextArmsRun(t, fx, "git", "remote", "add", "origin", "https://github.com/o/svc")
	return fx
}

// nextArmsWrite writes body to path, failing the test on an error.
func nextArmsWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nextArmsEnv is the test's environment without the pane's SWARM_, SWARMDEV_ and HERDR_ settings, so
// bash reaches only the fixture, but with SWARMDEV_BIN and SWARM_FORBID_PROJECT as make test sets
// them; then the stubs first on PATH, the fixture project, the report cache off, and extra.
func nextArmsEnv(fx nextArmsFx, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		keep := name == "SWARMDEV_BIN" || name == "SWARM_FORBID_PROJECT"
		drop := strings.HasPrefix(name, "SWARM_") || strings.HasPrefix(name, "SWARMDEV_") || strings.HasPrefix(name, "HERDR_") || name == "PATH"
		if keep || !drop {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+fx.root+"/bin:"+os.Getenv("PATH"), "NEXT_ARMS_ROOT="+fx.root, "NEXT_ARMS_GH_SLEEP="+strconv.Itoa(nextArmsGhSleep),
		"SWARM_PROJECT="+fx.proj, "SWARM_REPORT_CACHE_SECONDS=0", "CLAUDE_CONFIG_DIR="+fx.root+"/claude")
	return append(env, extra...)
}

// nextArmsRun runs a program in the project and returns its stdout, failing the test on an error.
func nextArmsRun(t *testing.T, fx nextArmsFx, prog string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir, cmd.Env = fx.proj, nextArmsEnv(fx)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v", prog, args, err)
	}
	return string(out)
}

// nextArmsAgentsFile writes herdr's agent list for a bash read, one agent a `name status pane` triple, and
// returns the env setting that names it.
func nextArmsAgentsFile(t *testing.T, fx nextArmsFx, agents ...[3]string) string {
	t.Helper()
	var js []string
	for _, a := range agents {
		js = append(js, `{"name":"`+a[0]+`","agent_status":"`+a[1]+`","pane_id":"`+a[2]+`"}`)
	}
	f := fx.root + "/held-agents.json"
	nextArmsWrite(t, f, `{"result":{"agents":[`+strings.Join(js, ",")+`]}}`)
	return nextAgentsEnv + "=" + f
}

// nextArmsEvent appends one events.tsv line, as swarm.sh writes it.
func nextArmsEvent(t *testing.T, fx nextArmsFx, cmd, target, outcome string) {
	t.Helper()
	f, err := os.OpenFile(fx.proj+"/.swarm/events.tsv", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("2026-12-01T09:00:00Z\t" + cmd + "\t" + target + "\t-\t" + outcome + "\n"); err != nil {
		t.Fatal(err)
	}
}

// nextArmsHerdrCalls are the herdr stub's calls so far, one a line.
func nextArmsHerdrCalls(t *testing.T, fx nextArmsFx) []string {
	t.Helper()
	b, err := os.ReadFile(fx.root + "/herdr.log")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// The report fixture: conductors for e1 (stopped on an API error), e2 (on a model error), the backlog
// (working) and a long epic whose name is cut, each in a pane this project opened; another project's
// agent; and a name herdr does not list. e1's story s1 and the backlog's b1 each have a green PR.
func nextArmsReportFx(t *testing.T) (nextArmsFx, []string, string, [][3]string) {
	t.Helper()
	fx := nextArmsSetup(t)
	long := "a-long-epic-whose-conductor-name-is-cut"
	cut := ("conduct-" + long)[:32]
	backlog := strings.TrimSpace(nextArmsRun(t, fx, "bash", fx.swarm, "_conductor", "backlog"))
	for _, e := range []string{"e1", "e2", long} {
		nextArmsWrite(t, fx.proj+"/docs/epics/"+e+".md", "---\nstatus: active\n---\n")
		nextArmsWrite(t, fx.proj+"/.swarm/briefs/conduct-"+e+".md", "brief\n")
	}
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/b1.md", "---\nstatus: review\nkind: code\n---\n")
	nextArmsWrite(t, fx.root+"/pr-rows", "3 h1 story/s1\n5 h5 story/b1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab", "w:p1 conduct-e1\nw:p2 conduct-e2\nw:p3 "+backlog+"\nw:p4 "+cut+"\n")
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "> go on\n⏺ API Error: 500 Internal server error\n")
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "> go on\n⏺ API Error: 400 The provided model identifier is invalid.\n")
	nextArmsWrite(t, fx.root+"/pane-w:p3.txt", "⏺ API Error: 500 Internal server error\n")
	agents := [][3]string{
		{"conduct-e1", "idle", "w:p1"}, {"conduct-e2", "done", "w:p2"}, {backlog, "working", "w:p3"},
		{cut, "idle", "w:p4"}, {"conduct-other", "working", "w:p9"},
	}
	return fx, []string{"conduct-e1", "conduct-e2", backlog, cut, "conduct-other", "conduct-none"}, long, agents
}
