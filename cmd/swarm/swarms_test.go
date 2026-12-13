package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// swarmsTestHerdr answers swarms' three lists from lists, logging each read with its bound. A list in
// cut fails wrapping context.DeadlineExceeded, as the pane and workspace lists' cut does; one in slow
// fails with a plain error once its bound has passed on the test's clock, as the agent list's kill
// leaves it; any other list missing from lists fails at once.
type swarmsTestHerdr struct {
	lists     map[string]string
	cut, slow map[string]bool
	reads     *[]string
	clock     *time.Time
}

func (h swarmsTestHerdr) read(list string, bound time.Duration) ([]byte, error) {
	*h.reads = append(*h.reads, list+" "+bound.String())
	switch {
	case h.cut[list]:
		return nil, fmt.Errorf("herdr %s list cut: %w", list, context.DeadlineExceeded)
	case h.slow[list]:
		*h.clock = h.clock.Add(bound)
		return nil, errors.New("signal: killed")
	}
	v, ok := h.lists[list]
	if !ok {
		return nil, errors.New("herdr " + list + " list failed")
	}
	return []byte(v), nil
}
func (h swarmsTestHerdr) Workspaces(b time.Duration) ([]byte, error) { return h.read("workspace", b) }
func (h swarmsTestHerdr) Panes(b time.Duration) ([]byte, error)      { return h.read("pane", b) }
func (h swarmsTestHerdr) Agents(b time.Duration) ([]byte, error)     { return h.read("agent", b) }

// swarmsTestRun runs swarmsRun with args and env against h, and gives the exit code, stdout, stderr
// and the reads it made.
func swarmsTestRun(t *testing.T, h swarmsTestHerdr, env map[string]string, args ...string) (int, string, string, []string) {
	t.Helper()
	var out, errs strings.Builder
	var reads []string
	now := time.Unix(0, 0)
	h.reads, h.clock = &reads, &now
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	code := swarmsRun(c, h, lookup, func() time.Time { return now })
	return code, out.String(), errs.String(), reads
}

// swarmsTestProject makes a swarm project at root/<rel> (a folder with .claude/swarm/config) and gives
// its path.
func swarmsTestProject(t *testing.T, root, rel string) string {
	t.Helper()
	dir := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Join(dir, ".claude", "swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "swarm", "config"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// swarmsTestLists is herdr's lists for one lead at dir, labelled own, and one more workspace in dir
// labelled label with the agent conduct-e1.
func swarmsTestLists(dir, own, label string) map[string]string {
	return map[string]string{
		"workspace": `{"result":{"workspaces":[{"workspace_id":"L1","label":"swarm-lead · ` + own + `"},` +
			`{"workspace_id":"w1","label":"` + label + `"}]}}`,
		"pane": `{"result":{"panes":[{"pane_id":"L1:p1","workspace_id":"L1","cwd":"` + dir + `"},` +
			`{"pane_id":"w1:p1","workspace_id":"w1","cwd":"` + dir + `"}]}}`,
		"agent": `{"result":{"agents":[{"name":"conduct-e1","pane_id":"w1:p1","workspace_id":"w1"}]}}`,
	}
}

// If swarms reads the lists in another order, at another bound than SWARM_REPORT_SECONDS', or prints
// anything but internal/swarms' lines, this goes red.
func TestSwarmsReadsEachListOnceInOrder(t *testing.T) {
	dir := swarmsTestProject(t, t.TempDir(), "a/app")
	h := swarmsTestHerdr{lists: swarmsTestLists(dir, "app", "app · e1")}
	code, out, errs, reads := swarmsTestRun(t, h, map[string]string{nextEnvSeconds: "5"})
	want := "app  " + dir + "\n  swarm-lead · app: no agents\n  app · e1: conduct-e1\n"
	if code != 0 || out != want || errs != "" {
		t.Fatalf("got %d, %q, %q; want 0, %q, no stderr", code, out, errs, want)
	}
	if w := []string{"workspace 5s", "pane 5s", "agent 5s"}; !slices.Equal(reads, w) {
		t.Fatalf("reads %q, want %q", reads, w)
	}
}

// If the bound is not REPORT_SECONDS' parse (30 for unset, 0 or a word, as bash's ^[1-9][0-9]*$ took
// it), this goes red.
func TestSwarmsBoundDefaultsTo30(t *testing.T) {
	dir := swarmsTestProject(t, t.TempDir(), "a/app")
	for _, v := range []string{"", "0", "x", "05"} {
		env := map[string]string{}
		if v != "" {
			env[nextEnvSeconds] = v
		}
		_, _, _, reads := swarmsTestRun(t, swarmsTestHerdr{lists: swarmsTestLists(dir, "app", "app · e1")}, env)
		if w := []string{"workspace 30s", "pane 30s", "agent 30s"}; !slices.Equal(reads, w) {
			t.Errorf("SWARM_REPORT_SECONDS=%q: reads %q, want %q", v, reads, w)
		}
	}
}

// If swarms takes an argument, or reads herdr before it refuses one, this goes red.
func TestSwarmsTakesNoArguments(t *testing.T) {
	code, out, errs, reads := swarmsTestRun(t, swarmsTestHerdr{}, nil, "x")
	if code != 1 || out != "" || errs != "swarm: swarms: takes no arguments (swarm.sh swarms)\n" || len(reads) != 0 {
		t.Fatalf("got %d, %q, %q, reads %q", code, out, errs, reads)
	}
}

// If a cut list reads as no list, or a failed one as cut, or swarms reads on past either, this goes
// red: a cut workspace or pane list (its error wraps DeadlineExceeded), an agent list killed at its
// bound (a plain error once the bound has passed), and a pane or agent list herdr fails at once.
func TestSwarmsCutAndFailedLists(t *testing.T) {
	dir := swarmsTestProject(t, t.TempDir(), "a/app")
	env := map[string]string{nextEnvSeconds: "7"}
	cases := []struct {
		name      string
		cut, slow string
		drop      string
		want      string
		reads     int
	}{
		{"workspace cut", "workspace", "", "", "swarm: swarms: herdr's workspace list was cut after 7 s\n", 1},
		{"pane cut", "pane", "", "", "swarm: swarms: herdr's pane list was cut after 7 s\n", 2},
		{"agent killed at its bound", "", "agent", "", "swarm: swarms: herdr's agent list was cut after 7 s\n", 3},
		{"pane failed", "", "", "pane", "swarm: swarms: herdr gave no pane list\n", 2},
		{"agent failed", "", "", "agent", "swarm: swarms: herdr gave no agent list\n", 3},
	}
	for _, tc := range cases {
		lists := swarmsTestLists(dir, "app", "app · e1")
		delete(lists, tc.drop)
		h := swarmsTestHerdr{lists: lists, cut: map[string]bool{tc.cut: true}, slow: map[string]bool{tc.slow: true}}
		code, out, errs, reads := swarmsTestRun(t, h, env)
		if code != 1 || out != "" || errs != tc.want || len(reads) != tc.reads {
			t.Errorf("%s: got %d, %q, %q, reads %q; want 1, %q, %d reads", tc.name, code, out, errs, reads, tc.want, tc.reads)
		}
	}
}

// If internal/swarms' error is not swarms' stop, this goes red: an agent list that is not JSON.
func TestSwarmsNotJSON(t *testing.T) {
	dir := swarmsTestProject(t, t.TempDir(), "a/app")
	lists := swarmsTestLists(dir, "app", "app · e1")
	lists["agent"] = "not json"
	code, out, errs, _ := swarmsTestRun(t, swarmsTestHerdr{lists: lists}, nil)
	if code != 1 || out != "" || errs != "swarm: swarms: herdr gave a agent list that is not JSON\n" {
		t.Fatalf("got %d, %q, %q", code, out, errs)
	}
}

// If swarms hands internal/swarms a hash of anything but the dir's whole path (its name, say), the
// workspace labelled app-<hash of b/app> is no one's and this goes red. The lead is `app`, so the
// workspace fits only by the dir's name and hash.
func TestSwarmsHashesTheDirsPath(t *testing.T) {
	dir := swarmsTestProject(t, t.TempDir(), "b/app")
	label := "app-" + pathhash.PathHash(dir) + " · e3"
	code, out, errs, _ := swarmsTestRun(t, swarmsTestHerdr{lists: swarmsTestLists(dir, "app", label)}, nil)
	want := "app  " + dir + "\n  swarm-lead · app: no agents\n  " + label + ": conduct-e1\n"
	if code != 0 || out != want || errs != "" {
		t.Fatalf("got %d, %q, %q; want 0, %q", code, out, errs, want)
	}
}

// If a board_dir of ~/<path> is not read from HOME, the workspace in e/web, whose board holds the
// lead's dir, is no one's and this goes red.
func TestSwarmsBoardFromHome(t *testing.T) {
	root := t.TempDir()
	dir := swarmsTestProject(t, root, "e/web")
	if err := os.WriteFile(filepath.Join(dir, ".claude", "swarm", "config"), []byte("board_dir = ~/web-board\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	board := filepath.Join(root, "home", "web-board")
	if err := os.MkdirAll(board, 0o755); err != nil {
		t.Fatal(err)
	}
	board, err := filepath.EvalSymlinks(board)
	if err != nil {
		t.Fatal(err)
	}
	lists := swarmsTestLists(dir, "web", "web · e10")
	lists["pane"] = `{"result":{"panes":[{"pane_id":"L1:p1","workspace_id":"L1","cwd":"` + board + `"},` +
		`{"pane_id":"w1:p1","workspace_id":"w1","cwd":"` + dir + `"}]}}`
	code, out, errs, _ := swarmsTestRun(t, swarmsTestHerdr{lists: lists}, map[string]string{swarmsHome: filepath.Join(root, "home")})
	want := "web  " + board + "\n  swarm-lead · web: no agents\n  web · e10: conduct-e1\n"
	if code != 0 || out != want || errs != "" {
		t.Fatalf("got %d, %q, %q; want 0, %q", code, out, errs, want)
	}
}
