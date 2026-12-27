package leadlabel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

const (
	labelTestSep   = " · "
	labelTestBound = 7 * time.Second
)

// labelTestCut and labelTestNo are a herdr call cut at its bound, and one herdr refused.
var (
	labelTestCut = iface.HerdrCall{Exit: -1, Err: fmt.Errorf("herdr cut at its bound: %w", context.DeadlineExceeded)}
	labelTestNo  = iface.HerdrCall{Exit: 1, Stderr: "no such thing\nmore\n", Err: errors.New("exit status 1")}
)

// labelTestHerdr lists workspaces, each "<id>\t<label>\t<cwd>", and logs each rename.
type labelTestHerdr struct {
	iface.Workspaces
	iface.Panes
	list    []string
	noList  bool
	ws, tab iface.HerdrCall
	calls   []string
	bounds  []time.Duration
}

func (h *labelTestHerdr) lists(bound time.Duration, kind string, row func(f []string) map[string]string) ([]byte, error) {
	h.bounds = append(h.bounds, bound)
	if h.noList {
		return nil, errors.New("exit status 1")
	}
	rows := []map[string]string{}
	for _, w := range h.list {
		rows = append(rows, row(strings.Split(w, "\t")))
	}
	return json.Marshal(map[string]any{"result": map[string]any{kind: rows}})
}

func (h *labelTestHerdr) WorkspaceList(bound time.Duration) ([]byte, error) {
	return h.lists(bound, "workspaces", func(f []string) map[string]string {
		return map[string]string{"workspace_id": f[0], "label": f[1]}
	})
}

func (h *labelTestHerdr) PaneList(bound time.Duration) ([]byte, error) {
	return h.lists(bound, "panes", func(f []string) map[string]string {
		return map[string]string{"workspace_id": f[0], "pane_id": f[0] + ":p1", "cwd": f[2]}
	})
}

func (h *labelTestHerdr) WorkspaceRename(ws, label string, bound time.Duration) iface.HerdrCall {
	h.bounds = append(h.bounds, bound)
	h.calls = append(h.calls, "workspace "+ws+" "+label)
	return h.ws
}

func (h *labelTestHerdr) TabRename(tab, label string) iface.HerdrCall {
	h.calls = append(h.calls, "tab "+tab+" "+label)
	return h.tab
}

// TestLabel holds lead_label's rules on project <root>/a/app, whose board is <root>/kanban, for a lead in
// workspace w1. {A} and {K} in a case stand for the two. record is the record before; want the record
// after, "" for none; renamed the label both renames send, "" for no rename.
func TestLabel(t *testing.T) {
	const app = "swarm-lead · app"
	// {A}'s own label once another dir named app has one: its path hash is worked out per run.
	const hashed = "swarm-lead · app-{hash}"
	cases := []struct {
		name    string
		list    []string
		noList  bool
		ws, tab iface.HerdrCall
		noTab   bool
		record  string
		want    string
		renamed string
		said    string
	}{
		{name: "a fresh label", list: []string{"w1\tmine\t{A}"}, want: "w1\t" + app + "\n", renamed: app},
		{name: "no tab id", list: []string{"w1\tmine\t{A}"}, noTab: true, want: "w1\t" + app + "\n", renamed: app},
		{name: "no list", noList: true},
		{name: "a list without the workspace", list: []string{"w2\tmine\t{A}"}},
		{name: "a conductor's label is kept", list: []string{"w1\tapp · e1\t{A}"}, want: "w1\tkept\n",
			said: "swarm: the lead runs in app · e1, a workspace swarm.sh labelled for a conductor or its agents, so it keeps that label\n"},
		{name: "a bare backlog is kept", list: []string{"w1\tbacklog\t{A}"}, want: "w1\tkept\n",
			said: "swarm: the lead runs in backlog, a workspace swarm.sh labelled for a conductor or its agents, so it keeps that label\n"},
		{name: "a bare epic is kept", list: []string{"w1\te1\t{A}"}, want: "w1\tkept\n",
			said: "swarm: the lead runs in e1, a workspace swarm.sh labelled for a conductor or its agents, so it keeps that label\n"},
		{name: "a bare label that is no epic is taken", list: []string{"w1\te2\t{A}"}, want: "w1\t" + app + "\n", renamed: app},
		{name: "another project's lead's label is kept", list: []string{"w1\tswarm-lead · web\t/w/web"}, want: "w1\tkept\n",
			said: "swarm: the lead runs in swarm-lead · web, a workspace swarm.sh labelled for another project's lead, so it keeps that label\n"},
		{name: "a folder that only starts with the project's is another's", list: []string{"w1\tswarm-lead · app2\t{A}2"}, want: "w1\tkept\n",
			said: "swarm: the lead runs in swarm-lead · app2, a workspace swarm.sh labelled for another project's lead, so it keeps that label\n"},
		{name: "a lead label in the board is its own", list: []string{"w1\tswarm-lead · old\t{K}/epics"}, want: "w1\t" + app + "\n", renamed: app},
		{name: "a lead label with no folder is its own", list: []string{"w1\tswarm-lead · old\t"}, want: "w1\t" + app + "\n", renamed: app},
		{name: "another lead of the same name gives a hash", list: []string{"w1\tmine\t{A}", "w2\t" + app + "\t/w/b/app"},
			want: "w1\t" + hashed + "\n", renamed: hashed},
		{name: "another lead with no folder known gives a hash", list: []string{"w1\tmine\t{A}", "w2\t" + app + "\t"},
			want: "w1\t" + hashed + "\n", renamed: hashed},
		{name: "its own lead workspace, by folder, gives none", list: []string{"w1\tmine\t{A}", "w2\t" + app + "\t{K}"},
			want: "w1\t" + app + "\n", renamed: app},
		{name: "its own lead workspace, by record, gives none", list: []string{"w1\tmine\t{A}", "w2\t" + app + "\t/w/b/app"},
			record: "w2\t" + app + "\n", want: "w2\t" + app + "\nw1\t" + app + "\n", renamed: app},
		{name: "a recorded workspace relabelled since is another's and drops out", list: []string{"w1\tmine\t{A}", "w2\t" + app + "\t/w/b/app"},
			record: "w2\tswarm-lead · app-1\n", want: "w1\t" + hashed + "\n", renamed: hashed},
		{name: "a refused workspace rename sends no tab rename", list: []string{"w1\tmine\t{A}"}, ws: labelTestNo, want: "w1\trefused\n", renamed: app,
			said: "swarm: herdr would not label the lead's workspace w1 " + app + " (no such thing); swarm.sh will not try again in this workspace until you delete {L}/workspace\n"},
		{name: "a refused tab rename", list: []string{"w1\tmine\t{A}"}, tab: labelTestNo, want: "w1\t" + app + "\ttab refused\n", renamed: app,
			said: "swarm: herdr labelled the lead's workspace " + app + " but would not label its tab w1:t1 (no such thing); swarm.sh will not try again in this workspace until you delete {L}/workspace\n"},
		{name: "a cut workspace rename records nothing", list: []string{"w1\tmine\t{A}"}, ws: labelTestCut, renamed: app},
		{name: "a cut tab rename records nothing", list: []string{"w1\tmine\t{A}"}, tab: labelTestCut, renamed: app},
		{name: "a rename a signal cut records nothing", list: []string{"w1\tmine\t{A}"}, ws: iface.HerdrCall{Exit: -1, Err: context.Canceled}, renamed: app},
		{name: "the record keeps what herdr lists", list: []string{"w1\tmine\t{A}", "w2\tany\t{A}", "w3\tany\t{A}", "w4\t" + app + "\t{A}"},
			record: "gone\t" + app + "\nw2\tkept\nw3\trefused\nw1\tkept\nw4\t" + app + "\ttab refused",
			want:   "w2\tkept\nw3\trefused\nw4\t" + app + "\ttab refused\nw1\t" + app + "\n", renamed: app},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			l := Lead{Workspace: "w1", Tab: "w1:t1", Project: root + "/a/app", Board: root + "/kanban", LeadDir: root + "/a/app/.swarm/lead", Sep: labelTestSep, Bound: labelTestBound}
			if c.noTab {
				l.Tab = ""
			}
			labelTestWrite(t, l.Board+"/epics/e1.md", "")
			if c.record != "" {
				labelTestWrite(t, l.LeadDir+"/"+Record, c.record)
			}
			fill := strings.NewReplacer("{A}", l.Project, "{K}", l.Board, "{L}", l.LeadDir, "app-{hash}", labelTestHashed(l.Project)).Replace
			h := &labelTestHerdr{noList: c.noList, ws: c.ws, tab: c.tab}
			for _, w := range c.list {
				h.list = append(h.list, fill(w))
			}
			var said bytes.Buffer
			Label(Deps{Store: store.Files{}, Workspaces: h, Panes: h, Stderr: &said}, l)

			if got := labelTestRead(t, l.LeadDir+"/"+Record); got != fill(c.want) {
				t.Errorf("record = %q; want %q", got, fill(c.want))
			}
			if said.String() != fill(c.said) {
				t.Errorf("stderr = %q; want %q", said.String(), fill(c.said))
			}
			var calls []string
			if c.renamed != "" {
				calls = append(calls, "workspace w1 "+fill(c.renamed))
				if !c.noTab && c.ws.Err == nil {
					calls = append(calls, "tab w1:t1 "+fill(c.renamed))
				}
			}
			if strings.Join(h.calls, "\n") != strings.Join(calls, "\n") {
				t.Errorf("renames = %q; want %q", h.calls, calls)
			}
			for _, b := range h.bounds {
				if b != labelTestBound {
					t.Errorf("a herdr call ran under %s; want the lead's bound, %s", b, labelTestBound)
				}
			}
		})
	}
}

// labelTestHashed is dir's label once another dir of its name has one.
func labelTestHashed(dir string) string {
	return filepath.Base(dir) + "-" + pathhash.PathHash(dir)
}

func labelTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// labelTestRead is path's text, or "" when it is missing.
func labelTestRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}
