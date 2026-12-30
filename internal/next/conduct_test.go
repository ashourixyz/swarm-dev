package next

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// The files and folders under testdata/conduct/. record.sh says what each holds and wrote
// expected.tsv: <function> TAB <argument> TAB <output> TAB <exit code>, the middle two Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/conduct/record.sh
const (
	conductTestDir      = "testdata/conduct"
	conductTestExpected = "expected.tsv"
	conductTestCases    = "cases.tsv"
	conductTestListings = "listings"
	conductTestReady    = "ready"
	conductTestBoard    = "board"
	conductTestSwarm    = "swarm"
	conductTestProjects = "projects"
	conductTestTimes    = "times"
	conductTestPanes    = "panes"
	conductTestNames    = "names"
	conductTestStops    = "stops"
	conductTestStarted  = "started"
	conductTestClaude   = "claude.json"
	conductTestJSON     = ".json"
	conductTestFail     = "fail"      // the listing herdr fails to give
	conductTestStopsLs  = "stops"     // the listing conductor_stop's rows read
	conductTestNone     = "-"         // no say, no rule, no touch
	conductTestSay      = "say:"      // the say column's start
	conductTestTried    = " tried"    // a report_collected row's argument ends in it for tried
	conductTestPathMark = "<project>" // the project's path in a recorded output
	conductTestBacklog  = "conduct-backlog-proj-abc123"
	conductTestStampFmt = "200601021504.05" // touch -t's [[CC]YY]MMDDhhmm.SS
	conductTestOK       = "ok"
	conductTestOn       = "1"
	conductTestStartOut = "conductor up\n"
	conductTestFailCode = 3
	// conductTestNameField is the field NameHeld reads: the agent's name, which every agent has.
	conductTestNameField = "name"
)

// The functions a row names.
const (
	conductFnRunning   = "running_conductors"
	conductFnStop      = "conductor_stop"
	conductFnCollected = "report_collected"
	conductFnReady     = "conduct_ready"
	conductFnStarts    = "starts"
)

// conductTestRow is one recorded answer.
type conductTestRow struct{ fn, arg, want, code string }

// conductTestCase is one line of cases.tsv.
type conductTestCase struct {
	name, listing, ready, say, herdrEnv, agent, rule, cut, start, touch string
}

// TestConduct runs each rule of conduct.go on record.sh's projects and checks each answer is the one
// the bash gave. If a rule drifts from its bash, its rows go red: a retired <name>-done2 counted as
// running (it stopped on an API error, so every case on the main listing says so), a cut read that
// still starts a conductor, a backlog story matched under not started: by a prefix of its slug, a
// close-when-idle that did not close read as a collect, a running cut name looked up under its epic's
// name, a stop line said once per group that differs, a start's warning without its output's last
// line.
func TestConduct(t *testing.T) {
	rows := conductTestRows(t)
	cases := conductTestCaseMap(t)
	base := conductTestProject(t, "base", conductTestNone)
	seen := map[string]bool{}
	starts := map[string][]string{}
	for _, r := range rows {
		seen[r.fn] = true
		var got, code string
		switch r.fn {
		case conductFnRunning:
			d := conductTestDeps(t, base, conductTestCase{listing: r.arg}, nil)
			listing, err := d.Agents()
			if err != nil {
				t.Fatalf("listing %s: %v", r.arg, err)
			}
			got, code = strings.Join(RunningConductors(listing, d.OwnPanes), "\n"), "0"
		case conductFnStop:
			d := conductTestDeps(t, base, conductTestCase{listing: conductTestStopsLs}, nil)
			k, err := d.ConductorStop(r.arg)
			if err != nil {
				t.Errorf("conductor_stop %s: %v", r.arg, err)
			}
			got, code = k, "0"
		case conductFnCollected:
			d := conductTestDeps(t, base, conductTestCase{}, nil)
			name, tried := strings.CutSuffix(r.arg, conductTestTried)
			code = "1"
			if d.ReportCollected(name, d.conductReport(name), tried) {
				code = "0"
			}
		case conductFnReady:
			c, ok := cases[r.arg]
			if !ok {
				t.Fatalf("expected.tsv: no case %q in cases.tsv", r.arg)
			}
			var calls []string
			root := conductTestProject(t, c.name, c.touch)
			d := conductTestDeps(t, root, c, &calls)
			say, groups := conductTestSayOf(c)
			lines, failed, err := d.ConductReady(say, groups)
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			got, code = strings.ReplaceAll(strings.Join(lines, "\n"), root, conductTestPathMark), "0"
			if failed {
				code = "1"
			}
			starts[c.name] = calls
		case conductFnStarts:
			calls, ok := starts[r.arg]
			if !ok {
				t.Fatalf("expected.tsv: a starts row for %q before its conduct_ready row", r.arg)
			}
			got, code = strings.Join(calls, "\n"), "0"
		default:
			t.Fatalf("expected.tsv: no function %q", r.fn)
		}
		if got != r.want || code != r.code {
			t.Errorf("%s %q: got %q (exit %s), want %q (exit %s)", r.fn, r.arg, got, code, r.want, r.code)
		}
	}
	for _, fn := range []string{conductFnRunning, conductFnStop, conductFnCollected, conductFnReady, conductFnStarts} {
		if !seen[fn] {
			t.Errorf("expected.tsv has no %s row", fn)
		}
	}
	for name := range cases {
		if _, ok := starts[name]; !ok {
			t.Errorf("cases.tsv's %s has no conduct_ready row in expected.tsv", name)
		}
	}
}

// conductTestWrites is a store that fails the test on any write, and else reads as store.Files does.
type conductTestWrites struct {
	store.Files
	writes *[]string
}

func (w conductTestWrites) AppendLine(path, _ string) error {
	*w.writes = append(*w.writes, path)
	return errors.New("conduct_test: no write")
}

func (w conductTestWrites) WriteFile(path string, _ []byte) error {
	*w.writes = append(*w.writes, path)
	return errors.New("conduct_test: no write")
}

func (w conductTestWrites) WriteAtomic(path string, _ []byte) error {
	*w.writes = append(*w.writes, path)
	return errors.New("conduct_test: no write")
}

func (w conductTestWrites) CreateExclusive(path string, _ []byte) error {
	*w.writes = append(*w.writes, path)
	return errors.New("conduct_test: no write")
}

// TestConductReadyStartsOnceAndWritesNoEvent checks a start that works and one that fails each run
// Start once, for the group's argument, and that ConductReady appends no event and writes no file of
// its own: Start's swarm.sh conduct logs its event when it is dispatched. If ConductReady logs a
// conduct line (two per start, with the dispatch's), retries a failed start, or starts a group twice,
// this goes red.
func TestConductReadyStartsOnceAndWritesNoEvent(t *testing.T) {
	cases := conductTestCaseMap(t)
	for _, name := range []string{"start-works", "start-fails"} {
		c := cases[name]
		root := conductTestProject(t, name, c.touch)
		var calls, writes []string
		d := conductTestDeps(t, root, c, &calls)
		d.Store = conductTestWrites{writes: &writes}
		d.Sessions.Store = d.Store
		events := filepath.Join(root, ".swarm", "events.tsv")
		before, err := os.ReadFile(events)
		if err != nil {
			t.Fatal(err)
		}
		lines, failed, err := d.ConductReady(false, nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		after, err := os.ReadFile(events)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"e-start"}; !slices.Equal(calls, want) {
			t.Errorf("%s: Start ran for %q, want once for %q", name, calls, want)
		}
		if len(writes) != 0 || string(after) != string(before) {
			t.Errorf("%s: ConductReady wrote %q, and events.tsv went from %q to %q; want no write", name, writes, before, after)
		}
		if want := name == "start-fails"; failed != want || len(lines) != 1 {
			t.Errorf("%s: lines %q, failed %v; want one line and failed %v", name, lines, failed, want)
		}
	}
}

// TestConductReadyLeadHold checks next's conductor starts over a board whose epic e-start has one
// ready story, h1: with h1 under the lead's hold, BoardReady (with Held from FrontLeadHolds, as next
// wires it) leaves it out and ConductReady starts no conductor; once the hold is released it starts
// e-start's. If BoardReady stopped leaving a held story out, the held case starts a conductor that
// finds nothing to build, and goes red.
func TestConductReadyLeadHold(t *testing.T) {
	c := conductTestCaseMap(t)["start-works"]
	held := "2026-12-14T09:00:00Z\thold\th1\tlead\tlead (the user's call)\n"
	cases := []struct {
		name, events string
		want         []string
	}{
		{"held", held, nil},
		{"released", held + "2026-12-14T10:00:00Z\thold\th1\tlead\treleased\n", []string{"e-start"}},
	}
	for _, tc := range cases {
		root := conductTestProject(t, "lead-hold-"+tc.name, c.touch)
		board := filepath.Join(t.TempDir(), "board")
		items := map[string]string{
			"stories/h1.md":    "---\nstatus: ready\nkind: code\nepic: e-start\n---\n",
			"epics/e-start.md": "---\nstatus: active\n---\n",
		}
		for rel, text := range items {
			p := filepath.Join(board, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
		ready := ReadyDeps{Graph: graph.Graph{Reader: r, Repo: git.Repo{}}, AgentKinds: readyTestAgentKinds,
			Held: FrontLeadHolds([]byte(tc.events))}
		var calls []string
		d := conductTestDeps(t, root, c, &calls)
		d.BoardReady = func() ([]string, error) { return ready.BoardReady(ReadyStarted) }
		if _, _, err := d.ConductReady(false, nil); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if !slices.Equal(calls, tc.want) {
			t.Errorf("%s: Start ran for %q, want %q", tc.name, calls, tc.want)
		}
	}
}

// conductTestReview is one case of a group in review: a cases.tsv case, ReviewStories' lines, a touch,
// a ready file and a merge rule's stop line in place of the case's, whether ConductReview runs in place of
// ConductReady, and the lines and starts it must give.
type conductTestReview struct {
	name, base string
	review     []string
	touch      string
	ready      string
	rule       string
	gaps       bool
	want       []string
	starts     []string
}

// TestConductReviewGroups checks that a group whose stories are all in review, waiting on a review
// agent, gets a conductor when none runs, from ConductReady and from ConductReview, and that one whose
// conductor runs gets none. If ReviewStories' groups are dropped from either (an epic in review with no
// conductor waits for ever, as in the v0.31.0 retro), or ConductReview starts a ready group's conductor
// or a group whose conductor runs, or speaks when herdr cannot list its agents, a case goes red. So
// does a review story's state file, newer than the group's collected report, read as no change, and a
// group in review whose own conductor runs stopped named as a stop for the run. So does ConductReview
// starting a conductor the merge rule stops, or saying the rule's line once a group.
func TestConductReviewGroups(t *testing.T) {
	started := "started: conduct-e-start (swarm.sh conduct e-start)"
	same := "no conductor for epic e-same started: no story or epic changed after <project>/.swarm/conduct-e-same.report.md, so a new one would stop as the last did; read it"
	newer := "2026-06-01T00:00:01Z swarm/board-state/stories/rv"
	rule := "no conductor started: merge = agent and no allow rule for swarm.sh merge"
	cases := []conductTestReview{
		{name: "ready-review-only", base: "none-ready", review: []string{"rv e-start"}, want: []string{started}, starts: []string{"e-start"}},
		{name: "ready-say-review-only", base: "say-none-ready", review: []string{"rv e-start"}, want: []string{started}, starts: []string{"e-start"}},
		{name: "ready-review-and-ready", base: "start-works", review: []string{"rv e-start"}, want: []string{started}, starts: []string{"e-start"}},
		{name: "ready-review-runs", base: "none-ready", review: []string{"rv e-busy"}},
		{name: "ready-review-outside-herdr", base: "herdr-env-unset", review: []string{"rv e-rev"},
			want: []string{
				"no backlog conductor started: no story or epic changed after <project>/.swarm/conduct-backlog.report.md, so a new one would stop as the last did; read it",
				"no conductor: run swarm.sh conduct e-rev for its stories in review",
				"no conductor: run swarm.sh conduct e-start for its ready stories",
				"no conductor: run swarm.sh conduct e-x for its ready stories",
			}},
		{name: "ready-review-no-change", base: "none-ready", review: []string{"rv e-same"}, want: []string{same}},
		{name: "ready-review-state-newer", base: "none-ready", review: []string{"rv e-same"}, touch: newer,
			want: []string{"started: conduct-e-same (swarm.sh conduct e-same)"}, starts: []string{"e-same"}},
		{name: "ready-review-own-stopped", base: "stop-stuck", ready: "none", review: []string{"rv e-stuck"}},
		{name: "review-gap", base: "none-ready", review: []string{"rv e-start"}, gaps: true, want: []string{started}, starts: []string{"e-start"}},
		{name: "review-gap-leaves-ready", base: "start-works", review: []string{"rv e-busy"}, gaps: true},
		{name: "review-none", base: "start-works", gaps: true},
		{name: "review-runs", base: "none-ready", review: []string{"rv e-busy", "rw e-reported"}, gaps: true},
		{name: "review-herdr-fails", base: "herdr-fails", review: []string{"rv e-start"}, gaps: true},
		{name: "review-stopped", base: "stop-auth", review: []string{"rv e-start"}, gaps: true,
			want: []string{"no conductor started: conduct-e-auth stopped on an expired login, which would stop a new one too"}},
		{name: "review-state-newer", base: "none-ready", review: []string{"rv e-same"}, touch: newer, gaps: true,
			want: []string{"started: conduct-e-same (swarm.sh conduct e-same)"}, starts: []string{"e-same"}},
		{name: "review-merge-rule", base: "none-ready", review: []string{"rv e-start"}, rule: rule, gaps: true, want: []string{rule}},
		{name: "review-merge-rule-two-epics", base: "none-ready", review: []string{"rv e-start", "rw e-rev"}, rule: rule, gaps: true, want: []string{rule}},
	}
	all := conductTestCaseMap(t)
	for _, rc := range cases {
		c, ok := all[rc.base]
		if !ok {
			t.Fatalf("%s: no case %q in cases.tsv", rc.name, rc.base)
		}
		if rc.ready != "" {
			c.ready = rc.ready
		}
		if rc.rule != "" {
			c.rule = rc.rule
		}
		touch := c.touch
		if rc.touch != "" {
			touch = rc.touch
		}
		root := conductTestProject(t, rc.name, touch)
		var calls []string
		d := conductTestDeps(t, root, c, &calls)
		d.ReviewStories = func() ([]string, error) { return rc.review, nil }
		var lines []string
		var err error
		if rc.gaps {
			lines, _, err = d.ConductReview()
		} else {
			lines, _, err = d.ConductReady(conductTestSayOf(c))
		}
		if err != nil {
			t.Errorf("%s: %v", rc.name, err)
		}
		for i, l := range lines {
			lines[i] = strings.ReplaceAll(l, root, conductTestPathMark)
		}
		if !slices.Equal(lines, rc.want) || !slices.Equal(calls, rc.starts) {
			t.Errorf("%s: lines %q and starts %q, want %q and %q", rc.name, lines, calls, rc.want, rc.starts)
		}
	}
}

// conductTestRows reads expected.tsv.
func conductTestRows(t *testing.T) []conductTestRow {
	t.Helper()
	var rows []conductTestRow
	for _, f := range conductTestTable(t, conductTestExpected, 4) {
		rows = append(rows, conductTestRow{fn: f[0], arg: conductTestUnquote(t, f[1]), want: conductTestUnquote(t, f[2]), code: f[3]})
	}
	return rows
}

// conductTestCaseMap reads cases.tsv, by case name.
func conductTestCaseMap(t *testing.T) map[string]conductTestCase {
	t.Helper()
	out := map[string]conductTestCase{}
	for _, f := range conductTestTable(t, conductTestCases, 10) {
		out[f[0]] = conductTestCase{name: f[0], listing: f[1], ready: f[2], say: f[3], herdrEnv: f[4], agent: f[5],
			rule: f[6], cut: f[7], start: f[8], touch: f[9]}
	}
	return out
}

// conductTestTable is testdata/conduct/<name>'s tab-separated lines, each of n fields.
func conductTestTable(t *testing.T, name string, n int) [][]string {
	t.Helper()
	var out [][]string
	for _, l := range conductTestLines(t, name) {
		f := strings.Split(l, "\t")
		if len(f) != n {
			t.Fatalf("%s: %q has %d fields, want %d", name, l, len(f), n)
		}
		out = append(out, f)
	}
	return out
}

func conductTestUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("expected.tsv: %q: %v", s, err)
	}
	return v
}

// conductTestLines is testdata/conduct/<name>'s lines, none for an empty file.
func conductTestLines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(conductTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// conductTestSayOf is a case's say column as ConductReady takes it.
func conductTestSayOf(c conductTestCase) (bool, []string) {
	groups, say := strings.CutPrefix(c.say, conductTestSay)
	if !say || groups == "" {
		return say, nil
	}
	return true, strings.Split(groups, ",")
}

// conductTestProject builds a project as record.sh does, at <temp>/<name>: board/ as its board,
// swarm/ as its .swarm/, then the times in times applied in order (a folder with everything under it),
// then touch, unless it is -. A time with a T is touch -d's, for a file record.sh's touch makes.
func conductTestProject(t *testing.T, name, touch string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	readyTestCopy(t, filepath.Join(conductTestDir, conductTestBoard), filepath.Join(root, conductTestBoard))
	readyTestCopy(t, filepath.Join(conductTestDir, conductTestSwarm), filepath.Join(root, ".swarm"))
	stamps := conductTestLines(t, conductTestTimes)
	if touch != conductTestNone {
		stamps = append(stamps, touch)
	}
	for _, l := range stamps {
		at, rel, ok := strings.Cut(l, " ")
		if p, isSwarm := strings.CutPrefix(rel, conductTestSwarm+"/"); isSwarm {
			rel = ".swarm/" + p
		}
		layout := conductTestStampFmt
		if strings.Contains(at, "T") {
			// touch -d's form, which makes the file when it is missing and leaves one there as it is.
			layout = time.RFC3339Nano
			f, err := os.OpenFile(filepath.Join(root, rel), os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}
		when, err := time.Parse(layout, at)
		if !ok || err != nil {
			t.Fatalf("times: %q: %v", l, err)
		}
		err = filepath.WalkDir(filepath.Join(root, rel), func(p string, _ os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Chtimes(p, when, when)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// conductTestDeps is ConductDeps over the project at root for case c, its funcs answering as
// record.sh's stand-ins do. Each Start appends its argument to calls when calls is not nil.
func conductTestDeps(t *testing.T, root string, c conductTestCase, calls *[]string) ConductDeps {
	t.Helper()
	projects, err := filepath.Abs(filepath.Join(conductTestDir, conductTestProjects))
	if err != nil {
		t.Fatal(err)
	}
	listing := ""
	var listErr error
	if c.listing == conductTestFail {
		listErr = errors.New("herdr: cannot list")
	} else if c.listing != "" {
		b, err := os.ReadFile(filepath.Join(conductTestDir, conductTestListings, c.listing+conductTestJSON))
		if err != nil {
			t.Fatal(err)
		}
		listing = string(b)
	}
	claude, err := os.ReadFile(filepath.Join(conductTestDir, conductTestClaude))
	if err != nil {
		t.Fatal(err)
	}
	panes := conductTestLines(t, conductTestPanes)
	names := map[string]string{}
	for _, l := range conductTestLines(t, conductTestNames) {
		e, n, _ := strings.Cut(l, " ")
		names[e] = n
	}
	stops := map[string]string{}
	for _, l := range conductTestLines(t, conductTestStops) {
		n, k, _ := strings.Cut(l, " ")
		stops[n] = k
	}
	started := conductTestLines(t, conductTestStarted)
	var ready []string
	if c.ready != "" {
		ready = conductTestLines(t, filepath.Join(conductTestReady, c.ready))
	}
	cuts := 0
	st := store.Files{}
	return ConductDeps{
		Store:     st,
		Project:   root,
		Board:     filepath.Join(root, conductTestBoard),
		StateDir:  filepath.Join(root, ".swarm", "board-state"),
		EventsLog: filepath.Join(root, ".swarm", "events.tsv"),
		AgentsLog: filepath.Join(root, ".swarm", "agents.tsv"),
		Sessions:  sessions.Sessions{Store: st, Projects: projects},
		HerdrEnv:  c.herdrEnv == conductTestOn,
		Agent:     c.agent == conductTestOn,

		Agents:       func() (string, error) { return listing, listErr },
		OwnPanes:     func() []string { return panes },
		ClaudeAgents: func() (string, error) { return string(claude), nil },
		AgentField: func(name, field string) string {
			if listErr != nil {
				return ""
			}
			return conductTestField(listing, panes, name, field, false)
		},
		NameHeld: func(name string) bool {
			return listErr == nil && conductTestField(listing, panes, name, conductTestNameField, true) != ""
		},
		StopKind: func(name, _ string) string { return stops[name] },
		ConductorName: func(epic string) string {
			if epic == conductBacklog {
				return conductTestBacklog
			}
			if n, ok := names[epic]; ok {
				return n
			}
			return conductPrefix + epic
		},
		ConductEpic: func(agent string) string {
			if agent == conductTestBacklog {
				return conductBacklog
			}
			for e, n := range names {
				if n == agent {
					return e
				}
			}
			return strings.TrimPrefix(agent, conductPrefix)
		},
		BoardReady:    func() ([]string, error) { return ready, nil },
		ReviewStories: func() ([]string, error) { return nil, nil },
		OneOffStarted: func(slug string) (bool, error) { return slices.Contains(started, slug), nil },
		MergeRuleStop: func() (string, bool) { return c.rule, c.rule != conductTestNone && c.rule != "" },
		Cuts: func() (int, error) {
			cuts++
			if c.cut == conductTestOn && cuts > 1 {
				return 1, nil
			}
			return 0, nil
		},
		Start: func(arg string) (int, string) {
			if calls != nil {
				*calls = append(*calls, arg)
			}
			if c.start == conductTestOK {
				return 0, conductTestStartOut
			}
			return conductTestFailCode, "building the brief\nswarm: conduct: " + arg + ": the workspace could not be made\n"
		},
	}
}

// conductTestField is list_field's answer over listing: <field> of the first agent named <name>, in
// panes unless any, or "" (agent_status: unknown) when it has none; "" for no such agent or a listing
// that is no JSON.
func conductTestField(listing string, panes []string, name, field string, anyProject bool) string {
	var d struct {
		Result struct {
			Agents []map[string]any `json:"agents"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(listing), &d) != nil {
		return ""
	}
	for _, a := range d.Result.Agents {
		pane, _ := a[conductPaneField].(string)
		if a["name"] != name || !(anyProject || slices.Contains(panes, pane)) {
			continue
		}
		v, _ := a[field].(string)
		return v
	}
	return ""
}

// conductTestWrites must stay a whole store, so ConductDeps takes it in place of store.Files.
var _ iface.Store = conductTestWrites{}
