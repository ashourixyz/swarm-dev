package next

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The folders and files under testdata/idle/. record.sh says how the four projects are built from
// them, and wrote expected.tsv: <project> TAB <function> TAB <argument> TAB <stdout> TAB <stderr> TAB
// <exit status>, all but the status Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/idle/record.sh
const (
	idleTestDir       = "testdata/idle"
	idleTestExpected  = "expected.tsv"
	idleTestRows      = "idle-rows"
	idleTestRecords   = "records"
	idleTestStaged    = "staged"
	idleTestWorktrees = "worktrees"
	idleTestOneOff    = "s-oneoff.md" // the buildable story the nobuild projects lack
	idleTestNoBuild   = "nobuild"
	idleTestFail      = "-fail"
	idleTestNoStep    = "-"
	idleTestArgSep    = "|"
	idleTestStageRow  = " 0.1.0 0.0.0" // record.sh's staged_draft line after the slug
	idleTestTrue      = "0"            // a true-or-false function's exit status when true
	idleTestFalse     = "1"
	idleTestFailed    = "1"
	idleTestOK        = "0"
	idleTestFields    = 6
)

// The functions a row names.
const (
	idleFnStage = "idle_stage"
	idleFnPR    = "plan_pr_open"
	idleFnEpics = "idle_epic_lines"
	idleFnNow   = "idle_now"
	idleFnWarn  = "idle_warned"
	idleFnLines = "idle_lines"
)

// idleTestRow is one recorded call.
type idleTestRow struct{ project, fn, arg, out, err, status string }

// TestIdle runs each rule of idle.go on record.sh's four projects and checks each answer is the one the
// bash gave: its lines, its stderr and whether it failed. If a rule drifts from its bash (the epic a
// plan-epic step names given a line, a staged draft or one past the lowest stage offered, a scope
// record or an open plan PR missed, more than IdleCandidates findings offered, findings offered while a
// story is buildable or after a step that is not gate, done, escalated, release or retro, the warning's
// text changed), its rows go red.
func TestIdle(t *testing.T) {
	rows := idleTestRead(t)
	seen := map[string]bool{}
	projects := map[string]IdleDeps{}
	for _, c := range rows {
		seen[c.fn] = true
		d, ok := projects[c.project]
		if !ok {
			d = idleTestProject(t, c.project)
			projects[c.project] = d
		}
		out, err, status := idleTestAnswer(t, d, c)
		if out != c.out || err != c.err || status != c.status {
			t.Errorf("%s %s %q:\n got  %q, stderr %q, exit %s\n want %q, stderr %q, exit %s",
				c.project, c.fn, c.arg, out, err, status, c.out, c.err, c.status)
		}
	}
	for _, fn := range []string{idleFnStage, idleFnPR, idleFnEpics, idleFnNow, idleFnWarn, idleFnLines} {
		if !seen[fn] {
			t.Errorf("expected.tsv has no %s row", fn)
		}
	}
}

// idleTestRead reads expected.tsv.
func idleTestRead(t *testing.T) []idleTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(idleTestDir, idleTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []idleTestRow
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != idleTestFields {
			t.Fatalf("expected.tsv: %q has %d fields, want %d", l, len(f), idleTestFields)
		}
		rows = append(rows, idleTestRow{project: f[0], fn: f[1], arg: idleTestUnquote(t, f[2]),
			out: idleTestUnquote(t, f[3]), err: idleTestUnquote(t, f[4]), status: f[5]})
	}
	return rows
}

func idleTestUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("expected.tsv: %q: %v", s, err)
	}
	return v
}

// idleTestProject builds a project as record.sh does: a git checkout with no commit holding the board,
// .swarm/ and a <project>-wt/<name> folder for each name in worktrees; a nobuild project lacks
// s-oneoff. No rule here writes, so TestIdle builds each project once and shares it between rows.
func idleTestProject(t *testing.T, project string) IdleDeps {
	t.Helper()
	root := filepath.Join(t.TempDir(), project)
	board := filepath.Join(root, readyTestBoard)
	readyTestCopy(t, filepath.Join(idleTestDir, readyTestBoard), board)
	readyTestCopy(t, filepath.Join(idleTestDir, readyTestSwarm), filepath.Join(root, ".swarm"))
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "board-state"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: root, Bound: readyTestBound, Args: []string{"init", "-q", root}})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git init: %v %+v", err, res)
	}
	for _, s := range idleTestLines(t, idleTestWorktrees) {
		if err := os.MkdirAll(root+"-wt/"+s, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if strings.HasPrefix(project, idleTestNoBuild) {
		if err := os.Remove(filepath.Join(board, readyStories, idleTestOneOff)); err != nil {
			t.Fatal(err)
		}
	}
	rows := idleTestLinesOf(t, idleTestRows)
	var idle func() ([]string, error)
	if strings.HasSuffix(project, idleTestFail) {
		idle = func() ([]string, error) { return nil, errors.New("touches_rows.py --idle: exit 1") }
	} else {
		idle = func() ([]string, error) { return slices.Clone(rows), nil }
	}
	return idleTestDeps(root, board, idle)
}

// idleTestDeps is IdleDeps for the project at root, its funcs as record.sh's bash answers: the ready
// rules (ready.go) for plannable_epics, epic_ready_story and buildable_story, with no epic built; the
// stand-ins in staged and records for staged_draft and has_records.
func idleTestDeps(root, board string, idle func() ([]string, error)) IdleDeps {
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
	g := graph.Graph{Reader: r, Repo: git.Repo{}}
	stories := func(epic string) ([]string, error) { return readyTestEpicStories(r, epic) }
	has := func(epic string) (bool, error) {
		s, err := stories(epic)
		return len(s) > 0, err
	}
	ready := ReadyDeps{
		Graph: g, InRepo: true, AgentKinds: readyTestAgentKinds,
		EpicBuilt:      func(string) (bool, error) { return false, nil },
		EpicHasStories: has,
		EpicStories:    stories,
	}
	staged := idleTestFileLines(idleTestStaged)
	records := idleTestFileLines(idleTestRecords)
	return IdleDeps{
		Graph: g, Repo: git.Repo{}, Project: root, Findings: filepath.Join(root, ".swarm", "findings.tsv"),
		Idle:           idle,
		PlannableEpics: ready.PlannableEpics,
		EpicHasStories: has,
		EpicReadyStory: ready.EpicReadyStory,
		StagedDraft: func(files []string) ([]string, error) {
			var out []string
			for _, f := range files {
				if s := readySlug(f); slices.Contains(staged, s) {
					out = append(out, s+idleTestStageRow)
				}
			}
			return out, nil
		},
		BuildableStory: ready.BuildableStory,
		WorktreeFor:    func(src, slug string) string { return path.Dir(src) + "/" + path.Base(src) + "-wt/" + slug },
		HasRecords:     func(label string) bool { return slices.Contains(records, label) },
	}
}

// idleTestAnswer is the Go's answer for one row, as record.sh prints it: stdout, stderr and status.
func idleTestAnswer(t *testing.T, d IdleDeps, c idleTestRow) (out, stderr, status string) {
	t.Helper()
	step := c.arg
	if step == idleTestNoStep {
		step = ""
	}
	var lines []string
	var err error
	switch c.fn {
	case idleFnStage:
		var s string
		s, err = d.IdleStage()
		lines = []string{s}
	case idleFnPR:
		if d.PlanPROpen(c.arg) {
			return "", "", idleTestTrue
		}
		return "", "", idleTestFalse
	case idleFnEpics:
		lines, err = d.IdleEpicLines(step)
	case idleFnNow:
		if lines, err = d.IdleNow(step); err != nil {
			return "", "", idleTestFailed
		}
	case idleFnWarn:
		tail, s, ok := strings.Cut(c.arg, idleTestArgSep)
		if !ok {
			t.Fatalf("idle_warned: %q has no %s", c.arg, idleTestArgSep)
		}
		if s == idleTestNoStep {
			s = ""
		}
		if lines, err = d.IdleWarned(tail, s); err != nil {
			return "", err.Error(), idleTestFailed
		}
	case idleFnLines:
		var warning error
		lines, warning, err = d.IdleLines(step)
		if warning != nil {
			stderr = warning.Error()
		}
	default:
		t.Fatalf("expected.tsv: no function %q", c.fn)
	}
	if err != nil {
		t.Errorf("%s %s %q: %v", c.project, c.fn, c.arg, err)
	}
	return strings.Join(lines, "\n"), stderr, idleTestOK
}

// idleTestLines is the words of testdata/idle/<name>.
func idleTestLines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(idleTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// idleTestLinesOf is the lines of testdata/idle/<name>.
func idleTestLinesOf(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(idleTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// idleTestFileLines is the words of testdata/idle/<name>, none when it cannot be read: the stand-ins'
// lists, read when a func is built, where no *testing.T is to hand.
func idleTestFileLines(name string) []string {
	b, _ := os.ReadFile(filepath.Join(idleTestDir, name))
	return strings.Fields(string(b))
}
