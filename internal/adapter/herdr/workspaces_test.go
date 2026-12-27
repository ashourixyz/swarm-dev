package herdr

import (
	"context"
	"errors"
	"testing"
	"time"
)

// workspacesLists is each list iface.Workspaces reads: its name, the call and herdr's arguments.
var workspacesLists = []struct {
	name string
	call func(time.Duration) ([]byte, error)
	args string
}{
	{"WorkspaceList", Runner{}.WorkspaceList, "workspace list"},
	{"PaneList", Runner{}.PaneList, "pane list"},
}

// If a list ran herdr with another list's arguments, or gave stderr in place of stdout, the stub's echo
// would differ: _herdr-workspaces would read panes as workspaces.
func TestWorkspacesListsGiveHerdrOutput(t *testing.T) {
	for _, c := range workspacesLists {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", `echo "args: $*"; echo noise >&2`)
			if got, err := c.call(runBound); err != nil || string(got) != "args: "+c.args+"\n" {
				t.Errorf("%s() = %q, %v; want args: %s", c.name, got, err, c.args)
			}
		})
	}
}

// If a list or the create ran herdr without its bound, a hung herdr would hang the lead's label and every
// conductor start; if it gave the cut as a plain failure, nothing could tell the two apart.
func TestWorkspacesCutAtBound(t *testing.T) {
	stub(t, "herdr", "exec sleep "+sleepSecs)
	for _, c := range workspacesLists {
		timed(t, c.name, func() {
			if got, err := c.call(cutBound); !errors.Is(err, context.DeadlineExceeded) || got != nil {
				t.Errorf("%s() past its bound = %q, %v; want no output and a cut", c.name, got, err)
			}
		})
	}
	timed(t, "WorkspaceCreate", func() {
		if c := (Runner{}).WorkspaceCreate("app · e1", "/a", cutBound); !errors.Is(c.Err, context.DeadlineExceeded) {
			t.Errorf("WorkspaceCreate() past its bound = %+v; want a cut", c)
		}
	})
	timed(t, "WorkspaceRename", func() {
		if c := (Runner{}).WorkspaceRename("w1", "swarm-lead · app", cutBound); !errors.Is(c.Err, context.DeadlineExceeded) {
			t.Errorf("WorkspaceRename() past its bound = %+v; want a cut", c)
		}
	})
	// panesWait past the time timed allows, so only PanesWait can cut the call.
	defer func(was time.Duration) { panesWait = was }(panesWait)
	panesWait = time.Minute
	timed(t, "TabRename", func() {
		if c := (Runner{PanesWait: cutBound}).TabRename("w1:t1", "swarm-lead · app"); !errors.Is(c.Err, context.DeadlineExceeded) {
			t.Errorf("TabRename() past PanesWait = %+v; want a cut", c)
		}
	})
}

// If WorkspaceCreate dropped --no-focus, split the label at its spaces or lost stdout, the conductor's
// workspace would take the user's focus, or be labelled wrong, or not be found.
func TestWorkspaceCreateArgs(t *testing.T) {
	stub(t, "herdr", `for a in "$@"; do printf '[%s]' "$a"; done; echo; exit 3`)
	c := Runner{}.WorkspaceCreate("app · e1", "/a b", runBound)
	if want := "[workspace][create][--label][app · e1][--cwd][/a b][--no-focus]\n"; c.Stdout != want || c.Exit != 3 {
		t.Errorf("WorkspaceCreate() = %q, exit %d; want %q, exit 3", c.Stdout, c.Exit, want)
	}
}

// If WorkspaceRename swapped its arguments, split the label at its spaces or lost stderr or the exit, the
// lead's workspace would be labelled wrong, or a refusal would be said with no reason.
func TestWorkspaceRenameArgs(t *testing.T) {
	stub(t, "herdr", `for a in "$@"; do printf '[%s]' "$a"; done; echo no such workspace >&2; exit 3`)
	c := Runner{}.WorkspaceRename("w1", "swarm-lead · app", runBound)
	if want := "[workspace][rename][w1][swarm-lead · app]"; c.Stdout != want || c.Stderr != "no such workspace\n" || c.Exit != 3 || c.Err == nil {
		t.Errorf("WorkspaceRename() = %+v; want %q, its stderr and exit 3", c, want)
	}
}
