package workspaces

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// testSep is bash's WORKSPACE_SEP, and testBound a bound the fake never reaches.
const (
	testSep   = " · "
	testBound = time.Second
)

// testFail is cases.tsv's herdr that prints nothing and exits 1, testQuiet its create that prints nothing.
const (
	testFail  = "@fail"
	testQuiet = "-"
)

// testHerdr answers one case's row of cases.tsv and logs each call as the recorder's stub logged it.
type testHerdr struct {
	ws, panes, create string
	calls             []string
}

var _ iface.Workspaces = (*testHerdr)(nil)

func (h *testHerdr) list(name, v string) ([]byte, error) {
	h.calls = append(h.calls, name)
	if v == testFail {
		return nil, errors.New("exit status 1")
	}
	return []byte(v + "\n"), nil
}

func (h *testHerdr) WorkspaceList(time.Duration) ([]byte, error) {
	return h.list("workspace list", h.ws)
}

func (h *testHerdr) PaneList(time.Duration) ([]byte, error) { return h.list("pane list", h.panes) }

func (h *testHerdr) WorkspaceCreate(label, cwd string, _ time.Duration) iface.HerdrCall {
	h.calls = append(h.calls, "workspace create --label "+label+" --cwd "+cwd+" --no-focus")
	switch h.create {
	case testFail:
		return iface.HerdrCall{Exit: 1, Err: errors.New("exit status 1")}
	case testQuiet:
		return iface.HerdrCall{}
	}
	return iface.HerdrCall{Stdout: h.create + "\n"}
}

func (h *testHerdr) WorkspaceRename(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

// testCase is one case: its cases.tsv row and its expected.tsv row, each output unquoted.
type testCase struct {
	name, dir, label, ws, panes, create string
	want                                []string
}

// testRows is path's rows, # lines skipped, each split at its tabs.
func testRows(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := sc.Text(); !strings.HasPrefix(line, "#") {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return rows
}

// testCases is cases.tsv's cases with expected.tsv's rows, matched by name.
func testCases(t *testing.T) []testCase {
	t.Helper()
	want := map[string][]string{}
	for _, r := range testRows(t, "testdata/expected.tsv") {
		if len(r) != 10 {
			t.Fatalf("expected.tsv: %q has %d fields, not 10", r[0], len(r))
		}
		for i := 2; i < len(r); i += 2 {
			s, err := strconv.Unquote(`"` + r[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv: %q field %d: %v", r[0], i, err)
			}
			r[i] = s
		}
		r[9], _ = strconv.Unquote(`"` + r[9] + `"`)
		want[r[0]] = r[1:]
	}
	var out []testCase
	for _, r := range testRows(t, "testdata/cases.tsv") {
		if len(r) != 6 || want[r[0]] == nil {
			t.Fatalf("cases.tsv: %q has %d fields or no expected.tsv row", r[0], len(r))
		}
		out = append(out, testCase{r[0], r[1], r[2], r[3], r[4], r[5], want[r[0]]})
	}
	return out
}

// testRun is "<exit code>", out as the bash printed it: nothing and 1 on err.
func testRun(out string, err error) (string, string) {
	if err != nil {
		return "1", ""
	}
	return "0", out
}

// testLines is list as herdr_workspaces printed it, one line each.
func testLines(list []Workspace) string {
	var b strings.Builder
	for _, w := range list {
		b.WriteString(w.Line() + "\n")
	}
	return b.String()
}

// If the Go read a pane, skipped a worktree, matched a label or made a workspace other than as the
// bash did, a conductor would open in another project's workspace, or in a new one beside its own.
func TestRecordedBash(t *testing.T) {
	for _, c := range testCases(t) {
		t.Run(c.name, func(t *testing.T) {
			h := &testHerdr{ws: c.ws, panes: c.panes, create: c.create}
			list, err := List(h, c.dir, testBound)
			rc, out := testRun(testLines(list), err)
			testCheck(t, "herdr_workspaces", c.want[0:2], rc, out)

			rc, out = testRun(ProjectLabel(list, c.dir, testSep), err)
			testCheck(t, "project_label", c.want[2:4], rc, out)

			// bash's $(herdr_workspaces) drops the last newline, and <<< adds one back.
			given := strings.TrimRight(testLines(list), "\n") + "\n"
			if err != nil {
				given = "\n"
			}
			testCheck(t, "project_label <lines>", c.want[4:6], "0", ProjectLabel(ParseLines(given), c.dir, testSep))

			h.calls = nil
			line, _, err := EpicWorkspace(h, c.dir, testSep, c.label, testBound)
			rc, out = "0", line
			if err != nil {
				rc, out = "1", err.Error()+"\n"
			}
			testCheck(t, "epic_workspace", c.want[6:8], rc, out)
			if got := strings.Join(h.calls, "\n") + "\n"; got != c.want[8] {
				t.Errorf("epic_workspace's herdr calls = %q; the bash made %q", got, c.want[8])
			}
		})
	}
}

// testCheck fails when rc and out differ from want's exit code and stdout.
func testCheck(t *testing.T, what string, want []string, rc, out string) {
	t.Helper()
	if rc != want[0] || out != want[1] {
		t.Errorf("%s = %s, %q; the bash gave %s, %q", what, rc, out, want[0], want[1])
	}
}

// If EpicWorkspace dropped what herdr's create said on stderr, or its cut, conduct would stop on "herdr
// could not create the workspace" with no reason, where the bash let herdr's own reason through.
func TestEpicWorkspaceGivesHerdrStderr(t *testing.T) {
	cut := fmt.Errorf("herdr workspace create cut at its 1s bound: %w", context.DeadlineExceeded)
	for _, c := range []struct {
		name string
		call iface.HerdrCall
		want string
	}{
		{"refused", iface.HerdrCall{Stderr: "error: no room\n", Exit: 1, Err: errors.New("exit status 1")}, "error: no room\n"},
		{"cut", iface.HerdrCall{Exit: -1, Err: cut}, cut.Error() + "\n"},
	} {
		h := &testCreateHerdr{call: c.call}
		_, got, err := EpicWorkspace(h, "/w/b/app", testSep, "e1", testBound)
		if got != c.want || err == nil {
			t.Errorf("%s: herdrErr %q, err %v; want %q and the line", c.name, got, err, c.want)
		}
	}
}

// testCreateHerdr has no workspace and gives call for its create.
type testCreateHerdr struct{ call iface.HerdrCall }

func (h *testCreateHerdr) WorkspaceList(time.Duration) ([]byte, error) {
	return []byte(`{"result":{"workspaces":[]}}`), nil
}

func (h *testCreateHerdr) PaneList(time.Duration) ([]byte, error) {
	return []byte(`{"result":{"panes":[]}}`), nil
}

func (h *testCreateHerdr) WorkspaceCreate(string, string, time.Duration) iface.HerdrCall {
	return h.call
}

func (h *testCreateHerdr) WorkspaceRename(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}
