package main

// These tests run bin/swarm.sh's _next-reads arm on fixture projects (next_arms_test.go's), with a
// herdr stub that logs its calls, through each of status's funcs, and check the answers and the files
// the bash writes.

import (
	"bytes"
	"context"
	"errors"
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

// statusArmsSetup is next_arms_test.go's fixture with statusArmsHerdr in place of its herdr stub,
// statusArmsClaude first on PATH, so no test reaches a real claude, and tab records of panes w:p1 and
// w:p2 that this project opened.
func statusArmsSetup(t *testing.T) nextArmsFx {
	t.Helper()
	fx := nextArmsSetup(t)
	nextArmsWrite(t, fx.root+"/bin/herdr", statusArmsHerdr)
	nextArmsWrite(t, fx.root+"/bin/claude", statusArmsClaude)
	if err := os.Chmod(fx.root+"/bin/claude", 0o755); err != nil {
		t.Fatal(err)
	}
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

// If status-agents reads a pane when a name has none, drops a pane, does not keep each pane's file, keeps a stop for a pane with none,
// does not log the API error a pane stopped on, or loses claude agents' listing or reads it more than
// once, this goes red.
func TestStatusArmsAgentsPanes(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "> go on\n⏺ API Error: 500 internal server error\n")
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "⏺ working on it\n")
	run := nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, [3]string{"a1", "idle", "w:p1"}, [3]string{"a2", "working", "w:p2"}))
	// An odd count is refused before any pane is read: with no check, a1's pane is read and its file kept
	// before the missing pane fails the run.
	if _, err := nextArmsRead(run, statusArmsAgentsKind, "a1", "w:p1", "a2"); err == nil {
		t.Error("status-agents with a name and no pane: no error; want the arm's exit 1")
	}
	if _, err := os.Stat(fx.proj + "/.swarm/panes/a1"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("status-agents with a name and no pane read a1's pane (%v); want no pane read", err)
	}
	listing := "[\n  {\"sessionId\":\"s-a1\",\"status\":\"idle\"}\n]"
	nextArmsWrite(t, fx.root+"/sessions.json", listing+"\n")
	got, err := statusArmsAgentsRead(run, []statusArmsPane{{"a1", "w:p1"}, {"a2", "w:p2"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Claude != listing {
		t.Errorf("claude listing %q; want %q", got.Claude, listing)
	}
	if calls := statusArmsLines(t, fx.root+"/claude.log"); !slices.Equal(calls, []string{"agents --json"}) {
		t.Errorf("claude calls %q; want one claude agents --json", calls)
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

// If builder-state misreads an open builder, a builder in another project's pane or one herdr does not
// list, calls a failed list anything but unknown, or asks herdr for its list when the caller gave it,
// this goes red.
func TestStatusArmsBuilderState(t *testing.T) {
	fx := statusArmsSetup(t)
	slugs := []string{"a1", "gone", "elsewhere"}
	run := nextArmsRunnerFor(t, fx, "HERDR_ENV=1",
		nextArmsAgentsFile(t, fx, [3]string{"a1", "working", "w:p1"}, [3]string{"elsewhere", "idle", "x:p9"}))
	got, err := statusArmsBuilderState(run, slugs)
	if want := []string{statusArmsOpen, statusArmsNone, statusArmsNone}; err != nil || !slices.Equal(got, want) {
		t.Errorf("builder states %q, %v; want %q", got, err, want)
	}
	if calls := nextArmsHerdrCalls(t, fx); len(calls) != 0 {
		t.Errorf("with the agents file given, herdr was called: %q; want no call", calls)
	}

	got, err = statusArmsBuilderState(nextArmsRunnerFor(t, fx, "HERDR_ENV=1"), slugs)
	if want := []string{statusArmsUnknown, statusArmsUnknown, statusArmsUnknown}; err != nil || !slices.Equal(got, want) {
		t.Errorf("with no agents file, builder states %q, %v; want %q", got, err, want)
	}
}

// If status-agents' pane read is not cut at SWARM_REPORT_END, or the cut read is not named in
// SWARM_REPORT_SKIP_FILE, this goes red: the pane read sleeps far past the deadline.
func TestStatusArmsPaneDeadline(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "⏺ working on it\n")
	nextArmsWrite(t, fx.root+"/herdr.sleep", "")
	skip := fx.root + "/skipped"
	end := strconv.FormatFloat(float64(time.Now().Add(2*time.Second).UnixMilli())/1000, 'f', 3, 64)
	began := time.Now()
	_, err := statusArmsAgentsRead(nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, [3]string{"a1", "idle", "w:p1"}),
		"SWARM_REPORT_END="+end, "SWARM_REPORT_SKIP_FILE="+skip), []statusArmsPane{{"a1", "w:p1"}})
	if took := time.Since(began); took >= nextArmsGhSleep*time.Second {
		t.Errorf("the pane check took %v, past the pane read's sleep: its read was not cut", took)
	}
	if err != nil {
		t.Fatal(err)
	}
	// A loaded machine can pass the deadline in the claude read before it, which the file names too.
	if got := statusArmsLines(t, skip); !slices.Contains(got, "herdr agent read") {
		t.Errorf("skip file %q; want it to name herdr agent read", got)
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

// If status-agents' Upgrade lines lose _old-version's line, read it over another agent list or session
// listing than claude gave, drop the upgrade block's blank line, its scope, pid and log or the agents
// not yet moved, or print a block while no upgrade runs, this goes red.
func TestStatusArmsAgentsUpgrade(t *testing.T) {
	fx := statusArmsSetup(t)
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-10-01\tcode\ta1\tclaude\tsonnet\thigh\ts-a1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", "2026-12-01T09:00:00Z\tstory\ta1\tw:p1\tok ~~ version=0.0.1\n")
	live, gone := `[{"sessionId":"s-a1","status":"idle"}]`, `[]`
	run := nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, [3]string{"a1", "idle", "w:p1"}))
	old := "  old version: a1 on 0.0.1 (installed " + statusArmsInstalled(t) + "), exit: swarm.sh upgrade"
	// upgrades is the Upgrade lines over claude's listing, none when claude fails.
	upgrades := func(listing string) ([]string, error) {
		if listing == "" {
			if err := os.Remove(fx.root + "/sessions.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		} else {
			nextArmsWrite(t, fx.root+"/sessions.json", listing)
		}
		got, err := statusArmsAgentsRead(run, nil)
		return got.Upgrade, err
	}

	got, err := upgrades(gone)
	if err != nil || len(got) != 0 {
		t.Errorf("no upgrade, a1's session gone: %q, %v; want no line", got, err)
	}
	got, err = upgrades(live)
	if want := []string{old}; err != nil || !slices.Equal(got, want) {
		t.Errorf("no upgrade, a1 live on 0.0.1: %q, %v; want %q", got, err, want)
	}

	pid, log := statusArmsUpgrading(t, fx, "9.9.9")
	block := []string{"", "Upgrade running (pid " + strconv.Itoa(pid) + ", log " + log + ")", "  still on an old version: a1"}
	got, err = upgrades(live)
	if want := append([]string{old}, block...); err != nil || !slices.Equal(got, want) {
		t.Errorf("an upgrade under way: %q, %v; want %q", got, err, want)
	}
	got, err = upgrades("")
	if want := append([]string{old}, block...); err != nil || !slices.Equal(got, want) {
		t.Errorf("an upgrade under way, claude failing: %q, %v; want %q", got, err, want)
	}
}

// If statusArmsAgentsRead loses a line of claude's listing, keeps a listing whose read failed, or
// drops an Upgrade line or its blank ones, this goes red.
func TestStatusArmsAgentsParse(t *testing.T) {
	panes := []statusArmsPane{{"a1", "w:p1"}, {"a2", "w:p2"}}
	out := "claude\t[\nclaude\t\nclaude\t]\nclaude-exit\t%s\nchecked\ta1\nchecked\ta2\nupgrade\t\nupgrade\tUpgrade running\n"
	got, err := statusArmsAgentsRead(nextArmsCanned(strings.Replace(out, "%s", "0", 1), 0), panes)
	if want := []string{"", "Upgrade running"}; err != nil || got.Claude != "[\n\n]" || !slices.Equal(got.Upgrade, want) {
		t.Errorf("read %+v, %v; want claude %q and upgrade %q", got, err, "[\n\n]", want)
	}
	got, err = statusArmsAgentsRead(nextArmsCanned(strings.Replace(out, "%s", "142", 1), 0), panes)
	if err != nil || got.Claude != "" {
		t.Errorf("a claude read cut with exit 142: %+v, %v; want no listing", got, err)
	}
}

// If statusArmsRunner does not run _next-reads through the frame's swarm.sh with the kind's words,
// the agents file, the deadline and the skip file, this goes red.
func TestStatusArmsRunner(t *testing.T) {
	home := t.TempDir()
	nextArmsWrite(t, home+"/bin/swarm.sh", `printf 'args\t%s\n' "$*"
printf 'env\t%s|%s|%s|%s\n' "$SWARM_PROJECT" "$SWARM_REPORT_AGENTS_FILE" "$SWARM_REPORT_END" "$SWARM_REPORT_SKIP_FILE"
`)
	var out, errs bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: &errs, frame: frame{home: home, project: "/p"}}
	code := statusArmsRunner(c, "/agents.json", "12.5", "/skip")(&out, statusArmsBuilderKind, "s1")
	want := "args\t_next-reads builder-state s1\nenv\t/p|/agents.json|12.5|/skip\n"
	if code != 0 || out.String() != want {
		t.Errorf("runner gave %d, %q (stderr %q); want 0, %q", code, out.String(), errs.String(), want)
	}
}

// If a func takes a run its deadline cut or a failed run as an answer, or one that skips a pane, a
// slug or an unknown record, or a builder state that is none of the three, this goes red.
func TestStatusArmsRefusals(t *testing.T) {
	panes := []statusArmsPane{{"a1", "w:p1"}, {"a2", "w:p2"}}
	agents := func(out string, code int) error {
		_, err := statusArmsAgentsRead(nextArmsCanned(out, code), panes)
		return err
	}
	if err := agents("claude-exit\t0\nchecked\ta1\nchecked\ta2\n", bridgeCutExit); !errors.Is(err, errNextArmsCut) {
		t.Errorf("a cut status-agents: %v; want errNextArmsCut", err)
	}
	cases := []struct {
		name string
		err  error
	}{
		{"a failed status-agents", agents("claude-exit\t0\nchecked\ta1\nchecked\ta2\n", 1)},
		{"a status-agents short of a pane", agents("claude-exit\t0\nchecked\ta1\n", 0)},
		{"a status-agents of another pane", agents("claude-exit\t0\nchecked\ta2\nchecked\ta1\n", 0)},
		{"a status-agents with no claude exit", agents("claude\t[]\nchecked\ta1\nchecked\ta2\n", 0)},
		{"a status-agents with no claude exit before a number", func() error {
			_, err := statusArmsAgentsRead(nextArmsCanned("upgrade\t0\n", 0), nil)
			return err
		}()},
		{"a status-agents with a bad claude exit", agents("claude-exit\tx\nchecked\ta1\nchecked\ta2\n", 0)},
		{"a status-agents with an unknown record", agents("claude-exit\t0\nchecked\ta1\nchecked\ta2\nupgrade\tx\nother\ty\n", 0)},
		{"a failed builder state", func() error {
			_, err := statusArmsBuilderState(nextArmsCanned("builder\ts1\topen\n", 1), []string{"s1"})
			return err
		}()},
		{"a builder state short of a slug", func() error {
			_, err := statusArmsBuilderState(nextArmsCanned("builder\ts1\topen\n", 0), []string{"s1", "s2"})
			return err
		}()},
		{"a builder state of no kind", func() error {
			_, err := statusArmsBuilderState(nextArmsCanned("builder\ts1\tmaybe\n", 0), []string{"s1"})
			return err
		}()},
	}
	for _, c := range cases {
		if c.err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
}
