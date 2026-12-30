package nextpane

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The lead-agents workspace a start finds through its record, R, and the panes it finds there. {P} in a
// row is the project. If a row's workspace were dropped, taken when it is gone or another's, or left with a
// folder outside the project as its first pane's, the lead's agents would open in a workspace of their own
// each time, in the user's, or in one the next conduct reads as another project's.
func TestLeadWorkspaceFound(t *testing.T) {
	const (
		label   = "proj · lead-agents"
		mine    = "R\t" + label + "\n"
		made    = "L\t" + label + "\n"
		outside = "/elsewhere"
		here    = "; the agent opens in this workspace instead\n"
	)
	create := []string{"workspace create " + label, "tab create L {P} t", "tab close L:t"}
	for _, c := range []struct {
		name        string
		workspaces  []string
		panes       []string
		cwd         string
		noList      bool
		refuse      string // the label of the tab herdr will not open
		calls       []string
		record, err string
	}{
		{name: "its one pane is in another repo's worktree: found by the record alone",
			workspaces: []string{"R " + label}, panes: []string{"R:1 /x/web-wt/s9 R"}, cwd: "{P}",
			calls: []string{"tab create R {P} t"}, record: mine},
		{name: "herdr no longer lists it: a new one is made and recorded", cwd: "{P}", calls: create, record: made},
		{name: "herdr lists it under another label: a new one is made and recorded",
			workspaces: []string{"R my scratch"}, panes: []string{"R:1 {P} R"}, cwd: "{P}", calls: create, record: made},
		{name: "no pane is left in it: one is made at the project ahead of an agent outside it",
			workspaces: []string{"R " + label}, cwd: outside,
			calls: []string{"tab create R {P} lead-agents", "tab create R /elsewhere t"}, record: mine},
		{name: "a pane in another repo's worktree does not count as one at the project",
			workspaces: []string{"R " + label}, panes: []string{"R:1 /x/web-wt/s9 R"}, cwd: outside,
			calls: []string{"tab create R {P} lead-agents", "tab create R /elsewhere t"}, record: mine},
		{name: "its first pane is at the project: an agent outside it opens there",
			workspaces: []string{"R " + label}, panes: []string{"R:1 {P} R", "R:2 /elsewhere R"}, cwd: outside,
			calls: []string{"tab create R /elsewhere t"}, record: mine},
		{name: "herdr refuses the pane at the project",
			workspaces: []string{"R " + label}, cwd: outside, refuse: "lead-agents",
			calls: []string{"tab create R {P} lead-agents", "tab create w /elsewhere t"}, record: mine,
			err: "swarm: herdr would not open a pane at {P} in the lead-agents workspace ahead of this one, outside the project" + here},
		{name: "its first pane is outside the project, one at the project behind it",
			workspaces: []string{"R " + label}, panes: []string{"R:1 /elsewhere R", "R:2 {P} R"}, cwd: outside,
			calls: []string{"tab create w /elsewhere t"}, record: mine,
			err: "swarm: the lead-agents workspace's first pane is at /elsewhere, outside the project, and a pane made at {P} would go after it" + here},
		{name: "herdr gives no workspace list", cwd: "{P}", noList: true, calls: []string{"tab create w {P} t"}, record: mine,
			err: "swarm: herdr gave no workspace or pane list, so the workspace for lead-agents could not be found" + here},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &testHerdr{workspaces: c.workspaces, noList: c.noList, refuseLabel: c.refuse}
			d, r, errs := testScene(t, h)
			fill := strings.NewReplacer("{P}", r.Project).Replace
			for _, p := range c.panes {
				h.panes = append(h.panes, fill(p))
			}
			r.Lead, r.Cwd = true, fill(c.cwd)
			must(t, os.MkdirAll(r.LeadDir, 0o755))
			must(t, os.WriteFile(r.LeadDir+"/"+record, []byte(mine), 0o644))
			_, err := NextPane(d, r)
			must(t, err)
			same(t, fill(strings.Join(c.calls, "\n")), strings.Join(h.calls, "\n"))
			rec, err := os.ReadFile(r.LeadDir + "/" + record)
			must(t, err)
			same(t, c.record, string(rec))
			same(t, fill(c.err), errs.String())
		})
	}
}

// Two first starts at once share one lead-agents workspace and leave no lock. The second starts while herdr
// makes the first's workspace, which ends only once the second waits on the lock, or is done. If the lookup
// took no lock, the second would find no record and make a workspace of its own.
func TestLeadWorkspaceTwoFirstStarts(t *testing.T) {
	h := &testHerdr{}
	d, r, _ := testScene(t, h)
	r.Lead = true
	d.Now, d.Sleep = time.Now, time.Sleep
	waits, done := make(chan struct{}, 1), make(chan error, 1)
	h.onCreate = func() {
		go func() {
			second, u := d, r
			u.Tab = "u"
			second.Sleep = func(p time.Duration) {
				select {
				case waits <- struct{}{}:
				default:
				}
				time.Sleep(p)
			}
			_, err := NextPane(second, u)
			done <- err
			close(waits)
		}()
		<-waits
	}
	_, err := NextPane(d, r)
	must(t, err)
	must(t, <-done)
	made := 0
	for _, c := range h.calls {
		if strings.HasPrefix(c, "workspace create") {
			made++
		}
	}
	same(t, 1, made)
	same(t, true, slicesHas(h.calls, "tab create L "+r.Project+" t") && slicesHas(h.calls, "tab create L "+r.Project+" u"))
	same(t, false, exists(r.LeadDir+"/"+record+".lock"))
}
