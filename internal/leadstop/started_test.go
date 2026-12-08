package leadstop

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// startedRecordFile holds what hooks/lead-stop.sh's started() gave for each case of startedCases:
// its verdict and the lookups it called, recorded by testdata/started/record.sh.
const startedRecordFile = "testdata/started/started.tsv"

// startedFixtureDir, when set, makes TestStarted build every case's fixture in that folder and write
// cases.tsv there, for record.sh to run the hook's functions over. It is how startedRecordFile was
// recorded, over v0.40.0's hooks/lead-stop.sh, the last that holds those functions:
//
//	go test ./internal/leadstop/ -run TestStarted -leadstop-fixtures /tmp/ls
//	git show v0.40.0:hooks/lead-stop.sh > /tmp/ls/lead-stop.sh
//	bash internal/leadstop/testdata/started/record.sh /tmp/ls/lead-stop.sh /tmp/ls > internal/leadstop/testdata/started/started.tsv
var startedFixtureDir = flag.String("leadstop-fixtures", "", "build the Started fixtures in this folder and write cases.tsv")

// The verdicts a case records.
const (
	isStarted  = "started"
	notStarted = "not"
	isError    = "error" // a lookup failed: the hook allows the stop
)

// The lookups a case records as called, in order; none is "-".
const (
	callBoard = "board"
	callHerdr = "herdr"
	noCalls   = "-"
)

// fixtureEpoch is every fixture path's time unless the case sets one: 2026-01-01T00:00:00Z.
const fixtureEpoch = 1767225600

// herdrFails is a case's herdr list when the lookup fails.
const herdrFails = "FAIL"

// gitBound bounds each fixture git call and each of Started's.
const gitBound = 30 * time.Second

// fixture is one case's project: <root>/proj, its board at proj/board.
type fixture struct {
	t       *testing.T
	root    string
	project string
	times   map[string]int // a path under the project, and its time past fixtureEpoch
	agents  []string       // herdr's agent entries, as JSON
}

func (f *fixture) write(rel, text string) {
	f.t.Helper()
	path := filepath.Join(f.project, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) mkdir(rel string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(f.root, rel), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

// at gives rel, under the project, the time secs past fixtureEpoch.
func (f *fixture) at(rel string, secs int) { f.times[rel] = secs }

// record writes the tab record .swarm/state/<tab>, one line each.
func (f *fixture) record(tab string, lines ...string) {
	f.write(".swarm/state/"+tab, strings.Join(lines, "\n")+"\n")
}

// agent adds herdr's entry for an agent in pane, with name (none when "") and status working.
func (f *fixture) agent(pane, name string) {
	f.agentWith(pane, name, `"agent_status":"working"`)
}

func (f *fixture) agentWith(pane, name, status string) {
	e := fmt.Sprintf(`{"pane_id":%q`, pane)
	if name != "" {
		e += fmt.Sprintf(`,"name":%q`, name)
	}
	if status != "" {
		e += "," + status
	}
	f.agents = append(f.agents, e+"}")
}

// git runs git in the project with no user or system config, its names pinned.
func (f *fixture) git(args ...string) string {
	f.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: f.project, Bound: gitBound, Args: args, Env: []string{
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	}})
	if err != nil || got.Code != 0 {
		f.t.Fatalf("git %v: %v %s", args, err, got.Stderr)
	}
	return strings.TrimSpace(got.Stdout)
}

// planBranch makes the project a repo whose origin's default branch is main, and branch, with a
// commit past it when past.
func (f *fixture) planBranch(branch string, past bool) {
	f.git("init", "-q", "-b", "main")
	f.git("commit", "-q", "--allow-empty", "-m", "base")
	f.git("update-ref", "refs/remotes/origin/main", "HEAD")
	f.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	head := f.git("rev-parse", "HEAD")
	if past {
		head = f.git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "plan")
	}
	f.git("update-ref", "refs/heads/"+branch, head)
}

// finish writes herdr's list and gives every path in the case fixtureEpoch's time, then each path
// the case set its own.
func (f *fixture) finish(herdr string) {
	f.t.Helper()
	if herdr == "" {
		herdr = `{"result":{"agents":[` + strings.Join(f.agents, ",") + `]}}`
	}
	if herdr != herdrFails {
		if err := os.WriteFile(filepath.Join(f.root, "herdr.json"), []byte(herdr), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	epoch := time.Unix(fixtureEpoch, 0)
	err := filepath.WalkDir(f.root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, epoch, epoch)
	})
	if err != nil {
		f.t.Fatal(err)
	}
	for rel, secs := range f.times {
		at := time.Unix(fixtureEpoch+int64(secs), 0)
		if err := os.Chtimes(filepath.Join(f.project, rel), at, at); err != nil {
			f.t.Fatal(err)
		}
	}
}

// startedCase is one call of Started over a fixture, with the verdict and the lookups it calls.
type startedCase struct {
	name, step, subject string
	build               func(f *fixture)
	boardFails          bool
	herdr               string // herdr's list as it prints it, herdrFails, or "" for f.agents
	want, calls         string // calls: the lookups called in order, comma-joined
}

const reportPath = ".swarm/conduct-backlog.report.md"

// startedCases covers each step started and not, and each rule of started's lookups.
var startedCases = []startedCase{
	{name: "plan-epic-none", step: "plan-epic", subject: "e", want: notStarted, calls: "board,herdr"},
	{name: "plan-epic-tab", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.record("scope-e", "w1:p1 planner")
		f.agent("w1:p1", "planner")
	}, want: isStarted, calls: "board,herdr"},
	{name: "plan-epic-tab-n", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.record("scope-e-2", "w1:p1")
		f.agent("w1:p1", "")
	}, want: isStarted, calls: "board,herdr"},
	{name: "plan-epic-tab-other", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.record("scope-e-x", "w1:p1")
		f.record("scope-ex", "w1:p2")
		f.agent("w1:p1", "")
		f.agent("w1:p2", "")
	}, want: notStarted, calls: "board,herdr"},
	// The pane's first record is in tab a; its second, in scope-e, still counts.
	{name: "plan-epic-two-files", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.record("a", "w1:p1 planner")
		f.record("scope-e", "w1:p1 planner")
		f.agent("w1:p1", "planner")
	}, want: isStarted, calls: "board,herdr"},
	{name: "critic-older", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.write(".swarm/e/critic.json", `{"ok": true}`)
		f.at(".swarm/e/critic.json", 5)
		f.at("board/epics/e.md", 10)
	}, want: notStarted, calls: "board,herdr"},
	{name: "critic-bad", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.write(".swarm/e/critic.json", `{"ok": `)
		f.at(".swarm/e/critic.json", 20)
		f.at("board/epics/e.md", 10)
	}, want: notStarted, calls: "board,herdr"},
	{name: "critic-newer", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.write(".swarm/e/critic.json", `{"ok": true}`)
		f.at(".swarm/e/critic.json", 20)
		f.at("board/epics/e.md", 10)
	}, want: isStarted, calls: callBoard},
	{name: "branch-past", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.planBranch("board/scope-e", true)
	}, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "branch-even", step: "plan-epic", subject: "e", build: func(f *fixture) {
		f.planBranch("board/scope-e", false)
	}, want: notStarted, calls: "board,herdr"},
	{name: "plan-hld-none", step: "plan-hld", subject: "h", want: notStarted, calls: "board,herdr"},
	{name: "plan-hld-tab", step: "plan-hld", subject: "h", build: func(f *fixture) {
		f.record("plan-h", "w1:p1")
		f.agent("w1:p1", "")
	}, want: isStarted, calls: "board,herdr"},
	{name: "plan-hld-critic", step: "plan-hld", subject: "h", build: func(f *fixture) {
		f.write(".swarm/h/critic.json", `[]`)
		f.at(".swarm/h/critic.json", 20)
		f.at("board/hld/h.md", 10)
	}, want: isStarted, calls: callBoard},
	{name: "plan-hld-branch", step: "plan-hld", subject: "h", build: func(f *fixture) {
		f.planBranch("board/plan-h", true)
	}, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "hld-started", step: "hld", subject: "h", build: func(f *fixture) {
		f.mkdir("proj-wt/_board-finish-h")
	}, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "hld-not", step: "hld", subject: "h", boardFails: true, herdr: herdrFails, want: notStarted, calls: noCalls},
	{name: "story-builder", step: "story", subject: "Big_Slug", build: func(f *fixture) {
		f.record("t", "w1:p1 other")
		f.agent("w1:p1", "big_slug")
	}, want: isStarted, calls: callHerdr},
	{name: "story-record-name", step: "story", subject: "Big_Slug", build: func(f *fixture) {
		f.record("t", "w1:p1 big_slug")
		f.agent("w1:p1", "")
	}, want: isStarted, calls: callHerdr},
	{name: "story-none", step: "story", subject: "s", want: notStarted, calls: callHerdr},
	{name: "story-backlog", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "conduct-backlog-1")
	}, want: isStarted, calls: callHerdr},
	{name: "story-retired", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "conduct-backlog-1-done")
	}, want: notStarted, calls: callHerdr},
	{name: "story-retired2", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "conduct-backlog-1-done2")
	}, want: notStarted, calls: callHerdr},
	{name: "story-no-agent", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p9 s")
		f.agent("w1:p1", "s")
	}, want: notStarted, calls: callHerdr},
	{name: "story-unknown", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p1 s", "w1:p2 s")
		f.agentWith("w1:p1", "s", `"agent_status":"unknown"`)
		f.agentWith("w1:p2", "s", "")
	}, want: notStarted, calls: callHerdr},
	{name: "story-3-fields", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1:p1 s extra")
		f.agent("w1:p1", "s")
	}, want: notStarted, calls: callHerdr},
	{name: "story-not-pane", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t", "w1p1 s")
		f.agent("w1p1", "s")
	}, want: notStarted, calls: callHerdr},
	{name: "story-tmp", step: "story", subject: "s", build: func(f *fixture) {
		f.record("t.tmp", "w1:p1 s")
		f.record(".t", "w1:p1 s")
		f.agent("w1:p1", "s")
	}, want: notStarted, calls: callHerdr},
	{name: "story-herdr-fails", step: "story", subject: "s", herdr: herdrFails, want: isError, calls: callHerdr},
	{name: "story-herdr-not-json", step: "story", subject: "s", herdr: "not json", want: isError, calls: callHerdr},
	{name: "story-herdr-no-agents", step: "story", subject: "s", herdr: `{"result":{}}`, want: isError, calls: callHerdr},
	{name: "story-report-newer", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
		f.at(reportPath, 20)
		f.at("board/stories/s.md", 10)
	}, herdr: herdrFails, want: isStarted, calls: callBoard},
	{name: "story-report-older", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
		f.at(reportPath, 5)
		f.at("board/stories/s.md", 10)
	}, want: notStarted, calls: "board,herdr"},
	{name: "story-report-new-folder", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
		f.mkdir("proj/board/stories/sub")
		f.at(reportPath, 20)
		f.at("board/stories/sub", 30)
	}, want: notStarted, calls: "board,herdr"},
	{name: "story-report-new-text", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
		f.write("board/epics/sub/notes.txt", "x\n")
		f.write("board/epics/sub/deep/e2.md", "x\n")
		f.at(reportPath, 20)
		f.at("board/epics/sub/notes.txt", 30)
	}, herdr: herdrFails, want: isStarted, calls: callBoard},
	{name: "story-report-deep-epic", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
		f.write("board/epics/sub/deep/e2.md", "x\n")
		f.at(reportPath, 20)
		f.at("board/epics/sub/deep/e2.md", 30)
	}, want: notStarted, calls: "board,herdr"},
	{name: "story-board-fails", step: "story", subject: "s", build: func(f *fixture) {
		f.write(reportPath, "done\n")
	}, boardFails: true, want: isError, calls: callBoard},
	{name: "resume-x", step: "resume", subject: "x", build: func(f *fixture) {
		f.write(reportPath, "- not started: x (no budget)\n")
	}, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "resume-x-vs-x2", step: "resume", subject: "x", build: notStartedReport, want: notStarted, calls: "board,herdr"},
	{name: "resume-x2", step: "resume", subject: "x-2", build: notStartedReport, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "resume-xy", step: "resume", subject: "xy", build: notStartedReport, boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
	{name: "resume-stopped", step: "resume", subject: "x", build: func(f *fixture) {
		f.write(reportPath, "nothing to do\n")
		f.at(reportPath, 20)
	}, herdr: herdrFails, want: isStarted, calls: callBoard},
	{name: "resume-builder", step: "resume", subject: "x", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "x")
	}, want: isStarted, calls: callHerdr},
	{name: "conduct-started", step: "conduct", subject: "e", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "conduct-e")
	}, want: isStarted, calls: callHerdr},
	{name: "conduct-not", step: "conduct", subject: "e", build: func(f *fixture) {
		f.record("t", "w1:p1")
		f.agent("w1:p1", "e")
	}, want: notStarted, calls: callHerdr},
	{name: "collect", step: "collect", subject: "e", boardFails: true, herdr: herdrFails, want: notStarted, calls: noCalls},
	{name: "other-step", step: "release", subject: "e", boardFails: true, herdr: herdrFails, want: isStarted, calls: noCalls},
}

// notStartedReport lists x-2 and xy as not started, in a report older than the story.
func notStartedReport(f *fixture) {
	f.write(reportPath, "- not started: x-2 (a)\n- not started: xy\n")
	f.at(reportPath, 5)
	f.at("board/stories/s.md", 10)
}

// lay lays out c's fixture under root.
func (c startedCase) lay(t *testing.T, root string) *fixture {
	t.Helper()
	f := &fixture{t: t, root: root, project: filepath.Join(root, "proj"), times: map[string]int{}}
	f.write("board/stories/s.md", "# s\n")
	f.write("board/epics/e.md", "# e\n")
	f.write("board/hld/h.md", "# h\n")
	f.mkdir("proj/.swarm/state")
	if c.build != nil {
		c.build(f)
	}
	f.finish(c.herdr)
	return f
}

// ceilingRepo runs git with GIT_CEILING_DIRECTORIES at the case's folder, so a project that is no
// repo never finds one above it.
type ceilingRepo struct {
	git.Repo
	ceiling string
}

func (r ceilingRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	call.Env = append(call.Env, "GIT_CEILING_DIRECTORIES="+r.ceiling)
	return r.Repo.Run(call)
}

// run calls Started over f as the case says, and gives its verdict and the lookups it called.
func (c startedCase) run(f *fixture) (verdict, called string) {
	var calls []string
	check := Check{
		Store:    store.Files{},
		Repo:     ceilingRepo{ceiling: f.root},
		Project:  f.project,
		GitBound: func() time.Duration { return gitBound },
		Board: func() (string, error) {
			calls = append(calls, callBoard)
			if c.boardFails {
				return "", errors.New("no board")
			}
			return f.project + "/board", nil
		},
		Agents: func() ([]byte, error) {
			calls = append(calls, callHerdr)
			return os.ReadFile(filepath.Join(f.root, "herdr.json"))
		},
		Listed: listed,
		Cut:    bashCut,
	}
	started, err := check.Started(c.step, c.subject)
	verdict = notStarted
	switch {
	case err != nil:
		verdict = isError
	case started:
		verdict = isStarted
	}
	if len(calls) == 0 {
		return verdict, noCalls
	}
	return verdict, strings.Join(calls, ",")
}

// listed stands in for panes.Listed: the hook's live() skips an agent whose status is missing, null
// or unknown.
func listed(a pyjson.Object) bool {
	v, ok := a.Get("agent_status")
	return ok && v != nil && v != "unknown"
}

// bashCut stands in for agentnames.Cut on ASCII names: the hook's name() rule.
func bashCut(name string, max int) string {
	b := []byte(name)
	for i, c := range b {
		switch {
		case c >= 'A' && c <= 'Z':
			b[i] = c - 'A' + 'a'
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			b[i] = '-'
		}
	}
	if len(b) == 0 || b[0] < 'a' || b[0] > 'z' {
		b = append([]byte("s"), b...)
	}
	return string(b[:min(len(b), max)])
}

// readStartedRecord gives startedRecordFile's verdict and calls by case.
func readStartedRecord(t *testing.T) map[string][2]string {
	t.Helper()
	data, err := os.ReadFile(startedRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	rec := map[string][2]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("%s: %q is not <case> <verdict> <calls>", startedRecordFile, line)
		}
		rec[f[0]] = [2]string{f[1], f[2]}
	}
	return rec
}

// TestStarted runs each case through Started and checks its verdict and the lookups it called, both
// against the case's want and against what the hook's started() gave over the same fixture. If the
// -done rule goes, story-retired reads the retired conductor live. If collect counts as started,
// collect goes red. If BoardNewer ignores a folder's time, story-report-new-folder reads the report
// as newest. If a record line of 3 fields is read, story-3-fields finds its builder. If Started
// looks the board up before the step's branch, collect, hld and the drafted plans call it.
func TestStarted(t *testing.T) {
	if *startedFixtureDir != "" {
		writeStartedFixtures(t, *startedFixtureDir)
		return
	}
	rec := readStartedRecord(t)
	if len(rec) != len(startedCases) {
		t.Errorf("%s has %d cases, startedCases %d: record it again", startedRecordFile, len(rec), len(startedCases))
	}
	for _, c := range startedCases {
		t.Run(c.name, func(t *testing.T) {
			verdict, calls := c.run(c.lay(t, t.TempDir()))
			if verdict != c.want || calls != c.calls {
				t.Errorf("Started(%s %s) = %s, calls %s; want %s, calls %s", c.step, c.subject, verdict, calls, c.want, c.calls)
			}
			if got, ok := rec[c.name]; !ok || got != [2]string{verdict, calls} {
				t.Errorf("Started(%s %s) = %s, calls %s; the hook recorded %v", c.step, c.subject, verdict, calls, got)
			}
		})
	}
}

// writeStartedFixtures builds each case under dir/<case> and lists them in dir/cases.tsv: the case,
// its step, its subject and 1 when its board lookup fails.
func writeStartedFixtures(t *testing.T, dir string) {
	var lines []string
	for _, c := range startedCases {
		root := filepath.Join(dir, c.name)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		c.lay(t, root)
		fails := "0"
		if c.boardFails {
			fails = "1"
		}
		lines = append(lines, strings.Join([]string{c.name, c.step, c.subject, fails}, "\t"))
	}
	if err := os.WriteFile(filepath.Join(dir, "cases.tsv"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAgentsByPane pins the shapes of herdr's list the hook's python3 read without raising: an
// empty object or string under agents is no agent, and a later entry for a pane wins.
func TestAgentsByPane(t *testing.T) {
	for _, raw := range []string{`{"result":{"agents":{}}}`, `{"result":{"agents":""}}`} {
		if got, err := agentsByPane([]byte(raw)); err != nil || len(got) != 0 {
			t.Errorf("agentsByPane(%s) = %v, %v; want no agents", raw, got, err)
		}
	}
	got, err := agentsByPane([]byte(`{"result":{"agents":[{"pane_id":"w:1","name":"a"},{"pane_id":7},{"pane_id":"w:1","name":"b"}]}}`))
	if n, _ := got["w:1"].Get("name"); err != nil || len(got) != 1 || n != "b" {
		t.Errorf("agentsByPane gave %v, %v; want w:1 alone, named b", got, err)
	}
	for _, raw := range []string{`[]`, `{"result":[]}`, `{"result":{"agents":{"a":1}}}`, `{"result":{"agents":"x"}}`,
		`{"result":{"agents":null}}`, `{"result":{"agents":[1]}}`, `{"result":{"agents":[{"pane_id":["w:1"]}]}}`} {
		if _, err := agentsByPane([]byte(raw)); err == nil {
			t.Errorf("agentsByPane(%s) gave no error; the hook's python3 raised on it", raw)
		}
	}
}
