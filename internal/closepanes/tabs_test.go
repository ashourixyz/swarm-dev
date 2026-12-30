package closepanes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixture's names, as cmd/swarm/moved_close_test.go's conductor ce, its tab ce and its builder cb1 have them.
const (
	tabsTestTab    = "w:t7"
	tabsTestOwn    = "w:p90" // the conductor's pane
	tabsTestPane   = "w:p91" // cb1's pane
	tabsTestOrigin = "https://github.com/o/r"
	tabsTestRecord = "w:p90 conductor\nw:p91 cb1\n"
	tabsTestLong   = "a-story-whose-slug-is-cut-by-her" // 32 characters: herdr's cut of a longer name
)

// tabsFake is one close's world: a project folder with tab ce's record, story cb1 and agents.tsv,
// and herdr's, Claude Code's, git's and gh's answers, with each call it gets logged.
type tabsFake struct {
	dir                   string
	pane                  string              // HERDR_PANE_ID
	panes, agents, claude string              // what each list printed; "" fails the read
	ids                   map[string][]string // the tab ids by record label; a label not here fails
	failClose             map[string]bool     // tabs herdr cannot close
	stray                 bool                // RecordKept finds the pane in no record of this project
	origins               map[string]string   // each repo's origin; a repo not here has none
	heads                 map[string]string   // gh's answer for each origin; one not here fails
	reads                 map[string]int      // each list's reads, and git's and gh's calls
	closed, archived      []string
	paneClosed, kept      []string
	out, err              strings.Builder
}

// tabsAgent is one agent of herdr's list, as tabsAgents writes it.
type tabsAgent struct{ pane, status, name string }

// tabsAgents is herdr's agent list holding agents; a status or name of "" is left out.
func tabsAgents(agents ...tabsAgent) string {
	var list []map[string]string
	for _, a := range agents {
		e := map[string]string{"pane_id": a.pane}
		if a.status != "" {
			e["agent_status"] = a.status
		}
		if a.name != "" {
			e["name"] = a.name
		}
		list = append(list, e)
	}
	b, _ := json.Marshal(map[string]any{"result": map[string]any{"agents": list}})
	return string(b)
}

// tabsSessions is Claude Code's list: one session for each "<id> <status>" pair.
func tabsSessions(pairs ...string) string {
	var list []map[string]string
	for _, p := range pairs {
		id, st, _ := strings.Cut(p, " ")
		list = append(list, map[string]string{"sessionId": id, "status": st})
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// newTabsFake is the fixture: tab ce (w:t7) holds the conductor's pane w:p90 and cb1's w:p91, both
// idle, cb1 with a Claude session s-cb1 and no open PR.
func newTabsFake(t *testing.T) *tabsFake {
	t.Helper()
	f := &tabsFake{
		dir:       t.TempDir(),
		panes:     `{"result":{"panes":[{"pane_id":"w:p90","tab_id":"w:t7"},{"pane_id":"w:p91","tab_id":"w:t7"}]}}`,
		agents:    tabsAgents(tabsAgent{tabsTestOwn, "idle", "conduct-ce"}, tabsAgent{tabsTestPane, "idle", "cb1"}),
		claude:    tabsSessions("s-cb1 idle"),
		ids:       map[string][]string{"ce": {tabsTestTab}},
		failClose: map[string]bool{},
		heads:     map[string]string{tabsTestOrigin: "story/other\n"},
		reads:     map[string]int{},
	}
	f.origins = map[string]string{f.dir: tabsTestOrigin}
	for _, d := range []string{".git", ".swarm/state", ".swarm/briefs", "docs/stories", "docs/epics"} {
		if err := os.MkdirAll(f.dir+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.write(t, ".swarm/state/ce", tabsTestRecord)
	f.write(t, "docs/stories/cb1.md", "---\nstatus: in-progress\n---\n")
	f.write(t, ".swarm/agents.tsv", "2026-12-19T00:00:00Z\tw:p91\tcb1\tclaude\topus\tx\ts-cb1\n")
	return f
}

// write makes the file rel under the project hold text.
func (f *tabsFake) write(t *testing.T, rel, text string) {
	t.Helper()
	if err := os.WriteFile(f.dir+"/"+rel, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// cutOnStray has herdr list agents, one of them under the cut of a long name on w:p99, a pane of tab ce
// in no record, and puts that name's story on the board.
func (f *tabsFake) cutOnStray(t *testing.T, agents string) {
	t.Helper()
	f.panes = `{"result":{"panes":[{"pane_id":"w:p99","tab_id":"w:t7"}]}}`
	f.agents = agents
	f.write(t, "docs/stories/"+tabsTestLong+"-one.md", "x\n")
}

// record is the tab record rel's text, or "gone".
func (f *tabsFake) record(rel string) string {
	b, err := os.ReadFile(f.dir + "/.swarm/state/" + rel)
	if err != nil {
		return "gone"
	}
	return string(b)
}

// list is one of the list reads: what it printed, or an error for "".
func (f *tabsFake) list(name, text string) func() ([]byte, error) {
	return func() ([]byte, error) {
		f.reads[name]++
		if text == "" {
			return nil, errors.New("exit 1")
		}
		return []byte(text), nil
	}
}

// tabsLabelRecord is label_record: <label> or <label>-<n>, never a longer label.
var tabsLabelRecord = regexp.MustCompile(`^-[0-9]+$`)

// deps is the fixture as TabsDeps.
func (f *tabsFake) deps() TabsDeps {
	return TabsDeps{
		Store: store.Files{}, Repo: tabsFakeRepo{f}, Host: tabsFakeHost{f},
		State: f.dir + "/.swarm/state", Board: f.dir + "/docs", Project: f.dir, ReposDir: f.dir + "/repos",
		AgentsLog: f.dir + "/.swarm/agents.tsv", Pane: f.pane, Out: &f.out, Err: &f.err,
		PaneList: f.list("panes", f.panes), AgentList: f.list("agents", f.agents), ClaudeList: f.list("claude", f.claude),
		TabIDs: func(record string) ([]string, error) {
			ids, ok := f.ids[path.Base(record)]
			if !ok {
				return nil, errors.New("herdr could not list")
			}
			return ids, nil
		},
		LabelRecord: func(record, label string) bool {
			rest, ok := strings.CutPrefix(path.Base(record), label)
			return ok && (rest == "" || tabsLabelRecord.MatchString(rest))
		},
		RecordKept: func(record, pane, name, agent string) bool {
			f.kept = append(f.kept, path.Base(record)+" "+pane+" "+name+" "+agent)
			return !f.stray
		},
		PaneClosed: func(pane, name, recorded string) { f.paneClosed = append(f.paneClosed, pane+" "+name+" "+recorded) },
		Archive:    func(name string) { f.archived = append(f.archived, name) },
		TabClose: func(tab string) iface.HerdrCall {
			if f.failClose[tab] {
				return iface.HerdrCall{Exit: 1, Err: errors.New("exit status 1")}
			}
			f.closed = append(f.closed, tab)
			return iface.HerdrCall{}
		},
	}
}

// tabsGitSlow is the origin a repo has when git's read of it runs past its bound.
const tabsGitSlow = "slow"

// tabsGitNoStart is the origin a repo has when git cannot start, and tabsGitFails when git fails on it
// with an exit that does not say it has no origin.
const (
	tabsGitNoStart = "no start"
	tabsGitFails   = "fails"
)

// tabsFakeRepo answers git remote get-url origin from the fixture's origins.
type tabsFakeRepo struct{ f *tabsFake }

func (r tabsFakeRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.f.reads["git"]++
	if r.f.origins[c.Dir] == tabsGitSlow {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	if r.f.origins[c.Dir] == tabsGitNoStart {
		return iface.GitResult{}, errors.New("exec: \"git\": executable file not found in $PATH")
	}
	if r.f.origins[c.Dir] == tabsGitFails {
		return iface.GitResult{Code: 128, Stderr: "fatal: not a git repository\n"}, nil
	}
	if url, ok := r.f.origins[c.Dir]; ok && strings.Join(c.Args, " ") == "remote get-url origin" {
		return iface.GitResult{Stdout: url + "\n"}, nil
	}
	return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
}

func (tabsFakeRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	return iface.SignerResult{}, nil
}
func (tabsFakeRepo) LookPath(string) (string, error)                { return "", errors.New("none") }
func (tabsFakeRepo) Probe(iface.Probe, time.Duration) (bool, error) { return false, nil }

// tabsFakeHost answers gh pr list from the fixture's heads, and fails a call with no deadline.
type tabsFakeHost struct{ f *tabsFake }

func (h tabsFakeHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.f.reads["gh"]++
	want := "pr list -R " + args[min(3, len(args)-1)] + " --state open --limit 1000 --json headRefName --jq .[].headRefName"
	out, ok := h.f.heads[args[min(3, len(args)-1)]]
	if _, dl := ctx.Deadline(); !dl || !ok || strings.Join(args, " ") != want {
		return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502")}
	}
	return iface.GhResult{Stdout: []byte(out)}
}

// closeCE runs close_tab over tab ce's record with its ids, the conductor's own pane aside, as
// close_panes passes it.
func (f *tabsFake) closeCE(all bool) {
	NewLists(f.deps()).CloseTab(f.dir+"/.swarm/state/ce", f.ids["ce"], tabsTestOwn, all)
}

// keptLine is close_tab's line for an agent it keeps and records.
func keptLine(name, why string) string {
	return "kept " + name + " (" + why + ") in tab ce: --all closes it too\n"
}

// Each live reason close_tab keeps ce for, rule for rule from live_agents, with the line
// cmd/swarm/moved_close_test.go pins for it. If a reason were read as finished, or another reason won first,
// its row's tab would close or its line would name another reason. The idle rows close the tab.
func TestCloseTabLiveReasons(t *testing.T) {
	if len(tabsTestLong) != closeagent.CutLen {
		t.Fatalf("tabsTestLong is %d characters, not herdr's cut of %d", len(tabsTestLong), closeagent.CutLen)
	}
	long := tabsAgents(tabsAgent{tabsTestOwn, "idle", "conduct-ce"}, tabsAgent{"w:p99", "idle", tabsTestLong})
	for _, tc := range []struct {
		name string
		set  func(*tabsFake)
		want string // the kept line, "" for a tab that closes
	}{
		{"the pane running this command, idle", func(f *tabsFake) { f.pane = tabsTestPane },
			keptLine("cb1", tabsWhyOwn)},
		{"working: its session is busy", func(f *tabsFake) { f.claude = tabsSessions("s-cb1 busy") },
			keptLine("cb1", "working")},
		{"waiting: its session waits for a prompt", func(f *tabsFake) { f.claude = tabsSessions("s-cb1 waiting") },
			keptLine("cb1", "waiting")},
		{"working: herdr's word, its session gone", func(f *tabsFake) {
			f.claude = tabsSessions("s-other busy")
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "working", "cb1"})
		}, keptLine("cb1", "working")},
		{"waiting: herdr's blocked, no session recorded", func(f *tabsFake) {
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "blocked", "cx"})
			f.write(t, ".swarm/state/ce", "w:p91 cx\n")
		}, keptLine("cx", "waiting")},
		{"its state unknown: Claude Code's list failed", func(f *tabsFake) { f.claude = "" },
			keptLine("cb1", tabsWhyUnread)},
		{"its state unknown: herdr gave no status", func(f *tabsFake) {
			f.claude = tabsSessions("s-other idle")
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "", "cb1"})
		}, keptLine("cb1", tabsWhyUnread)},
		{"no agent list from herdr", func(f *tabsFake) { f.agents = "" }, keptLine("cb1", tabsWhyNoList)},
		{"an agent list that does not parse", func(f *tabsFake) { f.agents = `{"result":{}}` }, keptLine("cb1", tabsWhyNoList)},
		{"starting: a recorded pane with no agent yet", func(f *tabsFake) {
			f.agents = tabsAgents(tabsAgent{tabsTestOwn, "idle", "conduct-ce"})
		}, keptLine("cb1", tabsWhyStarting)},
		{"state starting: herdr's word, no session recorded", func(f *tabsFake) {
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "starting", "mark-tasks-done"})
			f.write(t, ".swarm/state/ce", "w:p91 mark-tasks-done\n")
			f.write(t, ".swarm/agents.tsv", "t\tw:p91\tmark-tasks-done\tcodex\tgpt\tx\t-\n")
		}, keptLine("mark-tasks-done", "state starting")},
		{"PR open on story/cb1", func(f *tabsFake) { f.heads[tabsTestOrigin] = "story/other\nstory/cb1\n" },
			keptLine("cb1", tabsWhyPR)},
		{"gh failing", func(f *tabsFake) { delete(f.heads, tabsTestOrigin) }, keptLine("cb1", tabsWhyGh)},
		{"its story not found: a cut name no record holds", func(f *tabsFake) {
			f.panes = `{"result":{"panes":[{"pane_id":"w:p99","tab_id":"w:t7"}]}}`
			f.agents = long
		}, keptLine(tabsTestLong, tabsWhyNoStory)},
		{"its story not found: a cut name two records hold", func(f *tabsFake) {
			f.panes = `{"result":{"panes":[{"pane_id":"w:p99","tab_id":"w:t7"}]}}`
			f.agents = long
			f.write(t, "docs/stories/"+tabsTestLong+"-one.md", "x\n")
			f.write(t, "docs/stories/"+tabsTestLong+"-two.md", "x\n")
		}, keptLine(tabsTestLong, tabsWhyNoStory)},
		{"its story not found: a cut name a story and a brief hold", func(f *tabsFake) {
			f.cutOnStray(t, long)
			f.write(t, ".swarm/briefs/"+tabsTestLong+"-two.md", "x\n")
		}, keptLine(tabsTestLong, tabsWhyNoStory)},
		{"its story not found: a cut name one brief holds and no story", func(f *tabsFake) {
			f.cutOnStray(t, long)
			f.write(t, ".swarm/briefs/"+tabsTestLong+"-one.md", "x\n")
			panesNoErr(t, os.Remove(f.dir+"/docs/stories/"+tabsTestLong+"-one.md"))
		}, keptLine(tabsTestLong, tabsWhyNoStory)},
		{"its story not found: a story holds the cut name, and a tab record named brief-e9 another", func(f *tabsFake) {
			f.cutOnStray(t, long)
			f.write(t, ".swarm/state/brief-e9", "w:p10 "+tabsTestLong+"-two\n")
		}, keptLine(tabsTestLong, tabsWhyNoStory)},
		{"a brief copy among the tab records holds no name, so the cut is its one story's: the tab closes", func(f *tabsFake) {
			f.cutOnStray(t, long)
			f.write(t, ".swarm/state/brief-x.md", "w:p10 "+tabsTestLong+"-two\n")
		}, ""},
		{"a cut name for one story, its PR open, kept under the story's name", func(f *tabsFake) {
			f.panes = `{"result":{"panes":[{"pane_id":"w:p99","tab_id":"w:t7"}]}}`
			f.agents = long
			f.write(t, "docs/stories/"+tabsTestLong+"-one.md", "x\n")
			f.heads[tabsTestOrigin] = "story/" + tabsTestLong + "-one\n"
		}, keptLine(tabsTestLong+"-one", tabsWhyPR)},
		{"idle with no PR: the tab closes", func(*tabsFake) {}, ""},
		{"herdr's done, no session recorded: the tab closes", func(f *tabsFake) {
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "done", "cx"})
			f.write(t, ".swarm/state/ce", "w:p91 cx\n")
		}, ""},
		{"a retired builder herdr has starting: the tab closes", func(f *tabsFake) {
			f.agents = tabsAgents(tabsAgent{tabsTestPane, "starting", "cb1-done"})
		}, ""},
		{"an unrecorded pane with no agent: the tab closes", func(f *tabsFake) {
			f.panes = `{"result":{"panes":[{"pane_id":"w:p98","tab_id":"w:t7"}]}}`
		}, ""},
		{"a pane herdr lists in another tab: the tab closes", func(f *tabsFake) {
			f.claude = tabsSessions("s-cb1 busy")
			f.panes = `{"result":{"panes":[{"pane_id":"w:p90","tab_id":"w:t7"},{"pane_id":"w:p91","tab_id":"w:t8"}]}}`
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTabsFake(t)
			tc.set(f)
			f.closeCE(false)
			if tc.want == "" {
				tabsEq(t, "closed ce\n", f.out.String())
				tabsEq(t, []string{tabsTestTab}, f.closed)
				tabsEq(t, "gone", f.record("ce"))
				return
			}
			tabsEq(t, tc.want, f.out.String())
			tabsEmpty(t, f.closed, "a tab kept for a live agent is not closed")
			tabsEmpty(t, f.archived, "nor is a session archived")
			tabsNe(t, "gone", f.record("ce"), "and its record stays")
		})
	}
}

// If CloseTabs decided a tab on lists read before it read the tab's id, an agent that starts in the tab
// in between would be closed with it: this goes red. The late agent, working, keeps tab ce.
func TestCloseTabsKeepsALateStart(t *testing.T) {
	f := newTabsFake(t)
	d := f.deps()
	ids := d.TabIDs
	d.TabIDs = func(rec string) ([]string, error) {
		f.panes = `{"result":{"panes":[{"pane_id":"w:p90","tab_id":"w:t7"},{"pane_id":"w:p91","tab_id":"w:t7"},{"pane_id":"w:p93","tab_id":"w:t7"}]}}`
		f.agents = tabsAgents(tabsAgent{tabsTestOwn, "idle", "conduct-ce"}, tabsAgent{tabsTestPane, "idle", "cb1"}, tabsAgent{"w:p93", "working", "worker"})
		return ids(rec)
	}
	d.PaneList = func() ([]byte, error) { return []byte(f.panes), nil }
	d.AgentList = func() ([]byte, error) { return []byte(f.agents), nil }
	NewLists(d).CloseTabs("ce", tabsTestOwn, false)
	tabsEq(t, keptLine("worker", "working"), f.out.String())
	tabsEmpty(t, f.closed, "a tab an agent has just started in is not closed")
}

// A kept agent that is this project's is put in the record with its herdr name, "-" given as none;
// one that is not is said to stay unrecorded. If the kept agent's name or the stray line were wrong,
// or a kept tab went on to close, this goes red.
func TestCloseTabKeptRecords(t *testing.T) {
	f := newTabsFake(t)
	f.claude = tabsSessions("s-cb1 busy")
	f.closeCE(false)
	tabsEq(t, []string{"ce w:p91 cb1 cb1"}, f.kept)

	f = newTabsFake(t)
	f.agents = ""
	f.stray = true
	f.closeCE(false)
	tabsEq(t, []string{"ce w:p91 cb1 "}, f.kept, "herdr's - for no agent is passed as none")
	tabsEq(t, "kept cb1 ("+tabsWhyNoList+") in tab ce: no tab record of this project has it, so it stays unrecorded\n", f.out.String())
	tabsEmpty(t, f.closed)
}

// --all closes a tab that holds a working agent, archiving each recorded name's session and logging
// each recorded pane's pane-closed line, the conductor's under tab_conductor's name. If all were
// dropped, the tab would be kept; if the conductor line were logged under its word, its row would
// differ.
func TestCloseTabAll(t *testing.T) {
	f := newTabsFake(t)
	f.claude = tabsSessions("s-cb1 busy")
	f.write(t, ".swarm/state/ce", tabsTestRecord+"w:p92\nw:p93 two words\nnot-a-pane cb9\n")
	f.closeCE(true)
	tabsEq(t, "closed ce\n", f.out.String())
	tabsEq(t, []string{tabsTestTab}, f.closed)
	tabsEq(t, []string{"conductor", "cb1", "two words", "cb9"}, f.archived)
	tabsEq(t, []string{"w:p90 conduct-ce ", "w:p91 cb1 cb1", "w:p92 - "}, f.paneClosed)
	tabsEq(t, "gone", f.record("ce"))
	tabsEq(t, 0, f.reads["agents"], "close --all reads no list")
}

// A tab with no herdr tab of its label closes nothing, logs no pane closed, and its record goes.
func TestCloseTabNoTab(t *testing.T) {
	f := newTabsFake(t)
	f.ids["ce"] = nil
	f.closeCE(false)
	tabsEq(t, "closed ce\n", f.out.String())
	tabsEmpty(t, f.closed)
	tabsEmpty(t, f.paneClosed)
	tabsEq(t, "gone", f.record("ce"))
}

// A herdr tab close that fails keeps the tab's record, says so on stderr and logs no pane closed. If
// the record went after the failure, or the close went on, this goes red.
func TestCloseTabFailedClose(t *testing.T) {
	f := newTabsFake(t)
	f.failClose[tabsTestTab] = true
	f.closeCE(false)
	tabsEq(t, tabsTestRecord, f.record("ce"))
	tabsEq(t, "swarm: could not close tab ce (w:t7): it is still open, and its record keeps it\n", f.err.String())
	tabsEmpty(t, f.out.String())
	tabsEmpty(t, f.paneClosed)
}

// close_tabs lists every tab of the label and its numbered overflow before it keeps or closes any: a
// tab whose ids herdr could not list is kept and said, the rest go on, and a longer label's or a
// temporary file's record is not the label's. Keeping ce for cb1 moves no line here (the fake
// RecordKept writes nothing), so ce-2 closes after ce is kept.
func TestCloseTabs(t *testing.T) {
	f := newTabsFake(t)
	f.claude = tabsSessions("s-cb1 busy")
	f.write(t, ".swarm/state/ce-2", "w:p94 cb2\n")
	f.write(t, ".swarm/state/ce-3", "w:p95 cb3\n")
	f.write(t, ".swarm/state/ce-foo", "w:p96 cf\n")
	f.write(t, ".swarm/state/ce-2.tmp", "w:p97 ct\n")
	f.agents = tabsAgents(tabsAgent{tabsTestPane, "idle", "cb1"}, tabsAgent{"w:p94", "idle", "cb2"})
	f.ids["ce-2"] = []string{"w:t8"}
	f.ids["ce-foo"] = []string{"w:t9"}
	NewLists(f.deps()).CloseTabs("ce", tabsTestOwn, false)
	tabsEq(t, "kept tab ce-3: herdr could not list its workspace's tabs, so it was neither checked nor closed\n"+
		keptLine("cb1", "working")+"closed ce-2\n", f.out.String())
	tabsEq(t, []string{"w:t8"}, f.closed)
	tabsEq(t, "w:p95 cb3\n", f.record("ce-3"))
	tabsEq(t, "w:p96 cf\n", f.record("ce-foo"))
}

// The pane passed to close_tabs is set aside from the check, so a conductor closing its own tab is not
// kept by itself.
func TestCloseTabsPaneAside(t *testing.T) {
	f := newTabsFake(t)
	f.claude = tabsSessions("s-cb1 busy")
	NewLists(f.deps()).CloseTabs("ce", tabsTestPane, false)
	tabsEq(t, "closed ce\n", f.out.String())
}

// herdr's pane list failing leaves the record's panes to stand in, so cb1's open PR still keeps ce.
func TestLiveAgentsRecordStandsIn(t *testing.T) {
	for _, panes := range []string{"", `{"result":{"panes":[]}}`} {
		f := newTabsFake(t)
		f.panes = panes
		f.heads[tabsTestOrigin] = "story/cb1\n"
		live := NewLists(f.deps()).LiveAgents([]string{tabsTestTab}, f.dir+"/.swarm/state/ce", "")
		tabsEq(t, []TabsLive{{tabsTestPane, "cb1", tabsWhyPR, "cb1"}}, live, "pane list "+panes)
	}
}

// A story whose repo is not found keeps nothing, and that is said on stderr.
func TestLiveAgentsNoRepo(t *testing.T) {
	f := newTabsFake(t)
	f.write(t, "docs/stories/cb1.md", "---\nrepo: nosuch\n---\n")
	f.closeCE(false)
	tabsEq(t, "closed ce\n", f.out.String())
	tabsEq(t, "swarm: cb1: no repo at "+f.dir+"/repos/nosuch, so no PR of its was looked for\n", f.err.String())
}

// If a git that could not start, failed or was cut short read as no origin, a close would close the tab
// of a finished agent whose story's PR may still be open: this goes red. Each keeps the tab, saying git
// could not read the origin, and not that gh failed; a repo with no origin keeps nothing.
func TestCloseTabOriginUnread(t *testing.T) {
	for _, git := range []string{tabsGitSlow, tabsGitNoStart, tabsGitFails} {
		f := newTabsFake(t)
		f.origins[f.dir] = git
		f.closeCE(false)
		tabsEq(t, keptLine("cb1", "git could not read its repo's origin"), f.out.String(), "git: "+git)
		tabsEq(t, 0, len(f.closed), "git: "+git)
	}
	f := newTabsFake(t)
	delete(f.origins, f.dir)
	f.closeCE(false)
	tabsEq(t, "closed ce\n", f.out.String(), "no origin")
}

// close_heads' two failures, git's own, and its one read per repo: no origin is 1 with no gh call, gh failing
// is 2, and a second ask of any repo calls nothing. A git that cannot start, that fails, or that its
// bound cut short is 3, not 1: it says nothing of the origin, so the tab is kept.
func TestOpenHeads(t *testing.T) {
	f := newTabsFake(t)
	f.heads[tabsTestOrigin] = "story/a\n\n  \nstory/b\n"
	l := NewLists(f.deps())
	heads, code := l.OpenHeads(f.dir)
	tabsEq(t, 0, code)
	tabsEq(t, []string{"story/a", "story/b"}, heads)

	none := f.dir + "/repos/none"
	_, code = l.OpenHeads(none)
	tabsEq(t, OpenHeadsNoOrigin, code)

	f.origins[none+"2"] = "https://github.com/o/down"
	_, code = l.OpenHeads(none + "2")
	tabsEq(t, OpenHeadsUnread, code)

	f.origins[none+"3"] = tabsGitSlow
	f.origins[none+"4"] = tabsGitNoStart
	f.origins[none+"5"] = tabsGitFails
	for _, src := range []string{none + "3", none + "4", none + "5"} {
		_, code = l.OpenHeads(src)
		tabsEq(t, OpenHeadsOriginUnread, code, "git: "+f.origins[src])
	}

	for _, src := range []string{f.dir, none, none + "2", none + "3", none + "4", none + "5"} {
		l.OpenHeads(src)
	}
	tabsEq(t, 6, f.reads["git"], "one origin read per repo")
	tabsEq(t, 2, f.reads["gh"], "one gh read per repo with an origin")
}

// One Lists read serves conductor_busy's Session and Herdr and the close's CloseTabs: each list is
// read once.
func TestListsOneRead(t *testing.T) {
	f := newTabsFake(t)
	f.write(t, ".swarm/agents.tsv", "t\tw:p90\tconduct-ce\tclaude\topus\tx\ts-ce\n"+
		"t\tw:p91\tcb1\tclaude\topus\tx\ts-cb1\n")
	f.claude = tabsSessions("s-ce waiting", "s-cb1 idle")
	l := NewLists(f.deps())
	tabsEq(t, "waiting", l.Session("conduct-ce"))
	tabsEq(t, tabsHerdr, l.Session("nobody"))
	status, listed := l.Herdr("conduct-ce")
	tabsEq(t, "idle", status)
	tabsEq(t, true, listed)
	status, listed = l.Herdr("nobody")
	tabsEmpty(t, status)
	tabsEq(t, true, listed)
	l.CloseTabs("ce", tabsTestOwn, false)
	tabsEq(t, "closed ce\n", f.out.String())
	tabsEq(t, map[string]int{"panes": 1, "agents": 1, "claude": 1, "git": 1, "gh": 1}, f.reads)
}

// close_lists' reads of herdr's lists: a missing status is unknown and a missing name -, an agent
// list that fails or holds an agent with no pane_id is no list at all, and a pane with no tab is -.
func TestListsHerdr(t *testing.T) {
	f := newTabsFake(t)
	f.panes = `{"result":{"panes":[{"pane_id":"w:p1"},{"pane_id":"w:p2","tab_id":""}]}}`
	f.agents = `{"result":{"agents":[{"pane_id":"w:p1","agent_status":null},{"pane_id":"w:p2","agent_status":"working"}]}}`
	l := NewLists(f.deps())
	tabsEq(t, []TabsPane{{"w:p1", "-"}, {"w:p2", "-"}}, l.Panes())
	agents, ok := l.Agents()
	if !ok {
		t.Fatal("herdr's agent list read as none")
	}
	tabsEq(t, []string{"w:p1 unknown -", "w:p2 working -"},
		[]string{agents[0].Pane + " " + agents[0].Status + " " + agents[0].Name, agents[1].Pane + " " + agents[1].Status + " " + agents[1].Name})

	for _, list := range []string{"", "not json", `{"result":{"agents":[{"name":"x"}]}}`, `{"result":{"agents":"x"}}`} {
		f := newTabsFake(t)
		f.agents = list
		agents, ok := NewLists(f.deps()).Agents()
		tabsEq(t, false, ok, "agent list "+list)
		tabsEmpty(t, agents)
		_, listed := NewLists(f.deps()).Herdr("cb1")
		tabsEq(t, false, listed)
	}
	f = newTabsFake(t)
	f.panes = `{"result":{"panes":[{"tab_id":"w:t7"}]}}`
	tabsEmpty(t, NewLists(f.deps()).Panes(), "a pane with no pane_id fails the whole list")
}

// bash's read splits a line into its words with the rest in the last variable.
func TestTabsRead(t *testing.T) {
	tabsEq(t, []string{"a", "b c"}, tabsRead("  a   b c  ", 2))
	tabsEq(t, []string{"a", "", ""}, tabsRead("a", 3))
	tabsEq(t, []string{"", ""}, tabsRead("", 2))
}

// tabsEq fails the test, going on, when got is not want.
func tabsEq(t *testing.T, want, got any, why ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s\n got %#v\nwant %#v", fmt.Sprint(why...), got, want)
	}
}

// tabsNe fails the test, going on, when got is bad.
func tabsNe(t *testing.T, bad, got any, why ...any) {
	t.Helper()
	if reflect.DeepEqual(bad, got) {
		t.Errorf("%s: got %#v", fmt.Sprint(why...), got)
	}
}

// tabsEmpty fails the test, going on, when v, a slice or a string, holds anything.
func tabsEmpty(t *testing.T, v any, why ...any) {
	t.Helper()
	if reflect.ValueOf(v).Len() != 0 {
		t.Errorf("%s: want none, got %#v", fmt.Sprint(why...), v)
	}
}
