package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// workspacesTestHerdr answers with one workspace, app · e1, whose pane is at /a/app, and makes w9.
type workspacesTestHerdr struct{ created []string }

func (h *workspacesTestHerdr) WorkspaceList(time.Duration) ([]byte, error) {
	return []byte(`{"result":{"workspaces":[{"workspace_id":"w1","label":"app · e1"}]}}`), nil
}

func (h *workspacesTestHerdr) PaneList(time.Duration) ([]byte, error) {
	return []byte(`{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1","cwd":"/a/app"}]}}`), nil
}

func (h *workspacesTestHerdr) WorkspaceCreate(label, _ string, _ time.Duration) iface.HerdrCall {
	h.created = append(h.created, label)
	return iface.HerdrCall{Stdout: `{"result":{"workspace":{"workspace_id":"w9"},"tab":{"tab_id":"w9:t0"}}}`, Stderr: "note: made\n"}
}

func (h *workspacesTestHerdr) WorkspaceRename(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

// workspacesTestRun runs entry with args and stdin, and gives its exit code, stdout and stderr.
func workspacesTestRun(entry func(*call, iface.Workspaces) int, h iface.Workspaces, stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errOut}
	return entry(c, h), out.String(), errOut.String()
}

// If an entry took its arguments in another order, or _project-label read herdr where bash hands it
// lines, the bash wrappers would get another project's label, or a workspace made under the wrong one.
func TestWorkspacesEntries(t *testing.T) {
	h := &workspacesTestHerdr{}
	cases := []struct {
		name  string
		entry func(*call, iface.Workspaces) int
		stdin string
		args  []string
		code  int
		out   string
		err   string
	}{
		{"list", workspacesList, "", []string{"/a/app", "5"}, 0, "w1\tapp · e1\t/a/app\t0\n", ""},
		{"label from herdr", workspacesLabel, "", []string{"/b/app", " · ", "5"}, 0, "app-6e6758", ""},
		{"label from stdin", workspacesLabel, "w1\tapp · e1\t/a/app\t0\n", []string{"/a/app", " · ", "-"}, 0, "app", ""},
		{"epic found", workspacesEpic, "", []string{"/a/app", " · ", "0.5", "e1"}, 0, "w1\tapp · e1\t\n", ""},
		{"epic made", workspacesEpic, "", []string{"/b/app", " · ", "5", "e1"}, 0, "w9\tapp-6e6758 · e1\tw9:t0\n", "note: made\n"},
	}
	for _, c := range cases {
		code, out, errOut := workspacesTestRun(c.entry, h, c.stdin, c.args...)
		if code != c.code || out != c.out || errOut != c.err {
			t.Errorf("%s: exit %d, %q, stderr %q; want exit %d, %q, stderr %q", c.name, code, out, errOut, c.code, c.out, c.err)
		}
	}
	if len(h.created) != 1 || h.created[0] != "app-6e6758 · e1" {
		t.Errorf("workspaces made = %q; want one, app-6e6758 · e1", h.created)
	}
}

// If a bad bound or argument count ran herdr anyway, a typo in bash would hang a start; each must stop
// with exitUsage and say why.
func TestWorkspacesUsage(t *testing.T) {
	for _, args := range [][]string{{"/a/app"}, {"/a/app", "soon"}, {"/a/app", "NaN"}} {
		if code, out, errOut := workspacesTestRun(workspacesList, &workspacesTestHerdr{}, "", args...); code != exitUsage || out != "" || errOut == "" {
			t.Errorf("_herdr-workspaces %q: exit %d, %q, %q; want exitUsage and a line on stderr", args, code, out, errOut)
		}
	}
	if code, _, _ := workspacesTestRun(workspacesEpic, &workspacesTestHerdr{}, "", "/a/app", " · ", "5"); code != exitUsage {
		t.Errorf("_epic-workspace with no label: exit %d; want exitUsage", code)
	}
}
