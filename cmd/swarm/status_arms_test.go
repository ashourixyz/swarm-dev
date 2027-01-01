package main

// These tests run status's pane checks and its lines on agents' versions on fixture projects
// (next_arms_test.go's), with herdr and claude stubs that log their calls, and check the answers and the
// files they write. The project's swarm.sh is no file, so a read that started bash would fail.

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// statusArmsHerdr is the herdr stub: next_arms_test.go's, but while herdr.sleep exists its pane reads
// sleep first, well past any deadline the tests set.
const statusArmsHerdr = `#!/bin/sh
echo "$*" >> "$NEXT_ARMS_ROOT/herdr.log"
case "$1 $2" in
  "agent list") cat "$NEXT_ARMS_ROOT/agents.json" ;;
  "agent read") [ ! -e "$NEXT_ARMS_ROOT/herdr.sleep" ] || sleep "$NEXT_ARMS_GH_SLEEP"
    cat "$NEXT_ARMS_ROOT/pane-$3.txt" 2>/dev/null ;;
  *) exit 1 ;;
esac
`

// statusArmsClaude is the claude stub: it logs its call, and prints the fixture's sessions.json as
// claude agents --json's listing, or fails while there is none.
const statusArmsClaude = `#!/bin/sh
echo "$*" >> "$NEXT_ARMS_ROOT/claude.log"
[ -e "$NEXT_ARMS_ROOT/sessions.json" ] || exit 1
cat "$NEXT_ARMS_ROOT/sessions.json"
`

// statusArmsUpgrader is the script a running upgrade's stand-in runs, as `bash <it> upgrade`, so ps
// names it as upgrade_holder looks for: it waits on its stdin, and ends once the test closes it.
const statusArmsUpgrader = "read -r -t 60 _ || true\n"

// statusArmsFrameEnv is the folders, board paths and starts a review swarm.sh hands the binary for fx's project, inside herdr.
func statusArmsFrameEnv(fx nextArmsFx) map[string]string {
	return map[string]string{nextEnvHerdr: nextHerdrOn, frameEnvStateDir: fx.proj + "/.swarm/state",
		frameEnvPaneDir: fx.proj + "/.swarm/panes", frameEnvVersionsDir: fx.proj + "/.swarm/versions",
		frameEnvResumeDir: fx.root + "/resume", frameEnvBoardPaths: "docs/stories/\ndocs/epics/", frameEnvStartsPerReview: "3"}
}

// statusArmsWire is a started status run in fx over agents, one a `name status pane` triple, in a report
// of seconds. What it says on stderr goes to errs.
func statusArmsWire(t *testing.T, fx nextArmsFx, seconds string, errs io.Writer, agents ...[3]string) *statusWire {
	t.Helper()
	nextArmsAgentsFile(t, fx, agents...)
	nextArmsRun(t, fx, "cp", fx.root+"/held-agents.json", fx.root+"/agents.json")
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"PATH": fx.root + "/bin:" + os.Getenv("PATH"), "NEXT_ARMS_ROOT": fx.root,
		"NEXT_ARMS_GH_SLEEP": strconv.Itoa(nextArmsGhSleep), nextEnvHerdr: nextHerdrOn, nextEnvSeconds: seconds,
		nextEnvTmp: fx.root, waitEnvStarted: ""} {
		t.Setenv(name, v)
	}
	s := &statusWire{c: &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: errs, store: store.Files{},
		frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", agentNameMax: "32", env: statusArmsFrameEnv(fx),
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv"}}}
	if _, err := s.start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.end)
	return s
}

// statusArmsSetup is next_arms_test.go's fixture with statusArmsHerdr in place of its herdr stub,
// statusArmsClaude first on PATH, so no test reaches a real claude, and tab records of panes w:p1 and
// w:p2 that this project opened.
func statusArmsSetup(t *testing.T) nextArmsFx {
	t.Helper()
	fx := nextArmsSetup(t)
	closeTestWrite(t, fx.root+"/bin/herdr", statusArmsHerdr)
	closeTestWrite(t, fx.root+"/bin/claude", statusArmsClaude)
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-1", "w:p1 a1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-2", "w:p2 a2\n")
	return fx
}

// statusArmsLines is a file's lines, failing the test when it cannot be read.
func statusArmsLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// If status checks a pane twice or drops one, does not keep each pane's file, keeps a stop for a pane with
// none, or does not log the API error a pane stopped on, or asks herdr for its agent list again for each
// check, this goes red.
func TestStatusArmsCheckPanes(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "> go on\n⏺ API Error: 500 internal server error\n")
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "⏺ working on it\n")
	var errs bytes.Buffer
	s := statusArmsWire(t, fx, "120", &errs, [3]string{"a1", "idle", "w:p1"}, [3]string{"a2", "working", "w:p2"})
	if _, err := s.agentList(); err != nil {
		t.Fatal(err)
	}
	s.checkPanes([]statusArmsPane{{"a1", "w:p1"}, {"a2", "w:p2"}})
	want := []string{"agent list", "agent read w:p1 --source recent-unwrapped", "agent read w:p2 --source recent-unwrapped"}
	if calls := nextArmsHerdrCalls(t, fx); !slices.Equal(calls, want) || errs.Len() != 0 {
		t.Errorf("herdr calls %q, stderr %q; want %q and none", calls, errs.String(), want)
	}
	for _, c := range []struct {
		name string
		stop bool
	}{{"a1", true}, {"a2", false}} {
		f := statusArmsLines(t, fx.proj+"/.swarm/panes/"+c.name)
		cols := strings.Split(f[0], "\t")
		if len(f) != 1 || len(cols) != 3 || cols[0] == "" || !regexp.MustCompile(`^[0-9]+$`).MatchString(cols[1]) || (cols[2] != "") != c.stop {
			t.Errorf("%s's pane file %q; want its sum, a time and a stop id only when it stopped (%v)", c.name, f, c.stop)
		}
	}
	var incidents []string
	for _, l := range statusArmsLines(t, fx.proj+"/.swarm/events.tsv") {
		if cols := strings.Split(l, "\t"); len(cols) > 4 && cols[1] == "incident" {
			incidents = append(incidents, cols[2]+" "+eventsoutcome.Outcome(cols))
		}
	}
	if want := []string{"a1 api-error: API Error: 500 internal server error"}; !slices.Equal(incidents, want) {
		t.Errorf("incidents %q; want %q", incidents, want)
	}
}

// If a pane check is not cut at the report's deadline, one due past it still starts, or either is not
// named in the skip file, this goes red: the pane read sleeps far past the deadline.
func TestStatusArmsPaneDeadline(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.root+"/herdr.sleep", "")
	s := statusArmsWire(t, fx, "2", io.Discard, [3]string{"a1", "idle", "w:p1"}, [3]string{"a2", "idle", "w:p2"})
	began := time.Now()
	s.checkPanes([]statusArmsPane{{"a1", "w:p1"}, {"a2", "w:p2"}})
	if took := time.Since(began); took >= nextArmsGhSleep*time.Second {
		t.Errorf("the pane checks took %v, past the pane read's sleep: the read was not cut", took)
	}
	if got := statusArmsLines(t, s.w.window.SkipFile); !slices.Equal(got, []string{paneCheckReadName, paneCheckReadName}) {
		t.Errorf("skip file %q; want it to name herdr agent read for each pane", got)
	}
	if calls := nextArmsHerdrCalls(t, fx); slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "agent read w:p2") }) {
		t.Errorf("herdr calls %q; want no read of w:p2, which was due past the deadline", calls)
	}
}

// statusArmsUpgrading starts a stand-in for a running swarm.sh upgrade to version, of every agent, and
// writes its pid file as upgrade_lock does. It returns the pid and the log the file names; the
// stand-in ends when the test does.
func statusArmsUpgrading(t *testing.T, fx nextArmsFx, version string) (int, string) {
	t.Helper()
	script := fx.root + "/swarm.sh"
	nextArmsWrite(t, script, statusArmsUpgrader)
	ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
	cmd := exec.CommandContext(ctx, "bash", script, "upgrade")
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
		cancel()
	})
	log := fx.proj + "/.swarm/upgrade-" + version + ".log"
	nextArmsWrite(t, fx.proj+"/.swarm/upgrade.pid", strconv.Itoa(cmd.Process.Pid)+" - "+log+"\n")
	return cmd.Process.Pid, log
}

// statusArmsInstalled is the checkout's plugin version, the one _old-version compares against.
func statusArmsInstalled(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"version": *"([^"]+)"`).FindSubmatch(b)
	if m == nil {
		t.Fatal("plugin.json names no version")
	}
	return string(m[1])
}

// If status's version lines lose _old-version's line, read it over another agent list or session
// listing than claude gave, drop the upgrade block's blank line, its scope, pid and log or the agents
// not yet moved, or print a block while no upgrade runs, this goes red.
func TestStatusArmsUpgradeLines(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-10-01\tcode\ta1\tclaude\tsonnet\thigh\ts-a1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", "2026-12-01T09:00:00Z\tstory\ta1\tw:p1\tok ~~ version=0.0.1\n")
	s := statusArmsWire(t, fx, "120", io.Discard, [3]string{"a1", "idle", "w:p1"})
	live, gone := `[{"sessionId":"s-a1","status":"idle"}]`, `[]`
	old := "  old version: a1 on 0.0.1 (installed " + statusArmsInstalled(t) + "), exit: swarm.sh upgrade\n"
	if got := s.upgradeLines(gone); got != "" {
		t.Errorf("no upgrade, a1's session gone: %q; want no line", got)
	}
	if got := s.upgradeLines(live); got != old {
		t.Errorf("no upgrade, a1 live on 0.0.1: %q; want %q", got, old)
	}
	pid, log := statusArmsUpgrading(t, fx, "9.9.9")
	block := "\nUpgrade running (pid " + strconv.Itoa(pid) + ", log " + log + ")\n  still on an old version: a1\n"
	for _, listing := range []string{live, ""} { // "" is a claude read that failed
		if got := s.upgradeLines(listing); got != old+block {
			t.Errorf("an upgrade under way, claude giving %q: %q; want %q", listing, got, old+block)
		}
	}
}

// If status read an agent's version from its last line alone, or looked for its record in another folder
// than an upgrade writes it to, an agent the upgrade moved would still be named as old: this goes red. So
// it does if a line logged on an older version after the record went unnamed.
func TestStatusArmsUpgradedAgent(t *testing.T) {
	fx := statusArmsSetup(t)
	line := func(at time.Time) string {
		return at.UTC().Format(time.RFC3339) + "\tstory\ta1\tw:p1\tok ~~ version=0.0.1\n"
	}
	before, after := line(time.Now().Add(-time.Hour)), line(time.Now().Add(time.Hour))
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", before)
	nextArmsWrite(t, fx.proj+"/.swarm/versions/a1", statusArmsInstalled(t)+"\n")
	s := statusArmsWire(t, fx, "120", io.Discard, [3]string{"a1", "idle", "w:p1"})
	if got := s.upgradeLines(""); got != "" {
		t.Errorf("a1 moved to the installed version after its last line: %q; want no line", got)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", before+after)
	want := "  old version: a1 on 0.0.1 (installed " + statusArmsInstalled(t) + "), exit: swarm.sh upgrade\n"
	if got := s.upgradeLines(""); got != want {
		t.Errorf("a1 ran 0.0.1 after its record: %q; want %q", got, want)
	}
}
