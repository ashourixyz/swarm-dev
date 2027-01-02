package next

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// The files under testdata/step/. record.sh says what each case's keys answer, and wrote
// expected.tsv: <case> TAB <exit> TAB <stdout> TAB <RELEASE_HELD> TAB <NO_AGENT_SET> TAB
// <NO_AGENT_CHECKED> TAB <NEXT_NO_AGENT> TAB <NO_AGENT_NOW>, the texts Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/step/record.sh
const (
	stepTestDir      = "testdata/step"
	stepTestBoard    = "board"
	stepTestCases    = "cases.tsv"
	stepTestExpected = "expected.tsv"
	stepTestFields   = 8
	stepTestOK       = "0"
	stepTestSet      = "1"
	stepTestHLDDir   = "/hld/"
	// stepTestFailed is the error a case's *_fail key makes its read return.
	stepTestFailed = "the read failed"
)

// stepTestCase is one case's answers, by cases.tsv's key.
type stepTestCase map[string]string

// TestStep runs Step on each case of cases.tsv, with funcs that answer as record.sh's stubs answered
// bash's next_step, and checks it prints what the bash printed, exits as it did, and hands back the
// same release-held: line and no-agent reads. If an arm drifts from its bash (the conductor arms run
// outside herdr, a started one-off's resume comes after the conduct arm, a no-agent: line next-seen
// names is named again, the escalated whys go out of order, a read that stops next is gone past), its
// case goes red. The stage-tags-unread rows are the Go's own, as bash's stage_due read no origin: a
// stage arm whose read of origin's tags failed keeps its release-held: line unless the release arm
// has one of its own, so a lost line, or one that hides the release arm's, goes red.
func TestStep(t *testing.T) {
	cases := stepTestReadCases(t)
	board := filepath.Join(t.TempDir(), stepTestBoard)
	readyTestCopy(t, filepath.Join(stepTestDir, stepTestBoard), board)
	for _, row := range stepTestRows(t, stepTestExpected) {
		name := row[0]
		c, ok := cases[name]
		if !ok {
			t.Errorf("expected.tsv names %s, which cases.tsv does not", name)
			continue
		}
		delete(cases, name)
		res, err := Step(stepTestDeps(board, c))
		if got := strings.Join(res.Lines, "\n"); got != row[2] {
			t.Errorf("%s: printed\n%s\nwant\n%s", name, got, row[2])
		}
		if (err == nil) != (row[1] == stepTestOK) {
			t.Errorf("%s: error %v, want bash's exit %s", name, err, row[1])
			continue
		}
		if err != nil {
			continue
		}
		got := []string{res.Held, stepTestFlag(res.NoAgentRead), stepTestFlag(res.NoAgentChecked), res.NoAgentNamed,
			strings.Join(res.NoAgentLines, "\n")}
		if !slices.Equal(got, row[3:]) {
			t.Errorf("%s: held, read, checked, named and lines %q, want %q", name, got, row[3:])
		}
	}
	for name := range cases {
		t.Errorf("cases.tsv has %s, which expected.tsv does not", name)
	}
}

// stepTestDeps is Step's reads on board for case c, each answering as record.sh's stub of it does.
func stepTestDeps(board string, c stepTestCase) StepDeps {
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: filepath.Dir(board)}
	list := func(dir string) func() []string {
		return func() []string { files, _ := graph.BoardFiles(r.Store, board, dir); return files }
	}
	has := func(key string) func(string) bool {
		return func(w string) bool { return slices.Contains(strings.Fields(c[key]), w) }
	}
	slugHas := func(key string) func(string) bool {
		return func(f string) bool { return has(key)(strings.TrimSuffix(filepath.Base(f), readySuffix)) }
	}
	return StepDeps{
		Board:    board,
		HerdrEnv: c["herdr"] == stepTestSet,
		Stories:  list(readyStories),
		Epics:    list(readyEpics),
		FM: func(file, key string) (string, error) {
			v, _, err := r.FM(file, key)
			return strings.TrimRight(string(v), "\n"), err
		},
		GetFM: func(file, key string) (string, error) {
			v, _, err := r.GetFM(file, key)
			return strings.TrimRight(string(v), "\n"), err
		},
		MainRed: func() (string, string) { sha, checks, _ := strings.Cut(c["main_red"], " "); return sha, checks },
		NoAgent: func() ([]string, bool) { return stepTestLines(c["no_agent"]), c["no_agent_fail"] == "" },
		Seen:    func() []string { return stepTestLines(c["seen"]) },

		Conductors:        func() []string { return stepTestLines(c["conductors"]) },
		ConductorReported: has("reported"),
		ConductorStop:     func(string) (string, error) { return c["stop"], stepTestErr(c, "stop") },
		BetweenTurns:      func(string) bool { return c["between"] != "" },
		BlockingLeads:     func() ([]string, error) { return stepTestLines(c["leads"]), stepTestErr(c, "leads") },
		PlannableEpic:     func() (string, error) { return c["plannable"], stepTestErr(c, "plannable") },
		UnblockedEpic:     func() (string, error) { return c["unblocked"], stepTestErr(c, "unblocked") },

		BuildableStory: slugHas("buildable"),
		OneOffStarted:  has("started"),

		StageDue: func() StageOpen {
			f := append(strings.Fields(c["stage"]), "", "", "")
			return StageOpen{Stage: f[0], When: f[1], Base: f[2], Slugs: strings.Fields(strings.Join(f[3:], " ")),
				Held: c["stage_held"]}
		},
		EpicBuilt:       has("built"),
		EpicReportStale: has("stale"),
		EpicReported:    has("epic_reported"),

		HLDsDue: func() ([]StepHLD, error) {
			var due []StepHLD
			for _, l := range stepTestLines(c["hlds"]) {
				d, slug, _ := strings.Cut(l, " ")
				due = append(due, StepHLD{Due: d, File: board + stepTestHLDDir + slug + readySuffix})
			}
			return due, stepTestErr(c, "hlds")
		},
		HLDBlocked: func(file string) string {
			return stepTestLookup(c["hld_blocked"], strings.TrimSuffix(filepath.Base(file), readySuffix))
		},
		HLDPROpen: func(hld, kind string) bool { return slices.Contains(stepTestLines(c["pr_open"]), hld+" "+kind) },

		IsEscalated:     slugHas("escalated"),
		ResetAt:         func(slug string) string { return stepTestLookup(c["reset"], slug) },
		ImpossibleBlock: slugHas("impossible"),

		Release: func() ([]string, string, error) {
			if c["release"] == "" && c["release_held"] == "" {
				return nil, "", nil
			}
			return stepTestLines(c["release"]), c["release_held"], stepTestErr(c, "release")
		},
		WaitingOnUser: func() (string, error) { return c["waiting"], stepTestErr(c, "waiting") },
	}
}

// stepTestErr is a stepTestFailed error when case c sets <key>_fail.
func stepTestErr(c stepTestCase, key string) error {
	if c[key+"_fail"] != "" {
		return errors.New(stepTestFailed)
	}
	return nil
}

// stepTestLines is text's lines, none for empty text.
func stepTestLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// stepTestLookup is the rest of the first of text's "<word> <rest>" lines whose word is w, else "".
func stepTestLookup(text, w string) string {
	for _, l := range stepTestLines(text) {
		if k, v, _ := strings.Cut(l, " "); k == w {
			return v
		}
	}
	return ""
}

// stepTestFlag is a bash variable that is set (1) or empty.
func stepTestFlag(b bool) string {
	if b {
		return stepTestSet
	}
	return ""
}

// stepTestReadCases reads cases.tsv into each case's answers. A row with no value sets its key empty.
func stepTestReadCases(t *testing.T) map[string]stepTestCase {
	t.Helper()
	cases := map[string]stepTestCase{}
	for _, f := range stepTestRows(t, stepTestCases) {
		if len(f) == 2 {
			f = append(f, "")
		}
		if len(f) != 3 {
			t.Fatalf("cases.tsv: %q has %d fields, want 3", f, len(f))
		}
		if cases[f[0]] == nil {
			cases[f[0]] = stepTestCase{}
		}
		cases[f[0]][f[1]] = f[2]
	}
	return cases
}

// stepTestRows is testdata/step/<name>'s tab-separated rows, each field but the first Go-unquoted. An
// expected.tsv row must have stepTestFields fields.
func stepTestRows(t *testing.T, name string) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stepTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if name == stepTestExpected && len(f) != stepTestFields {
			t.Fatalf("%s: %q has %d fields, want %d", name, l, len(f), stepTestFields)
		}
		for i := 1; i < len(f); i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("%s: %q: %v", name, f[i], err)
			}
			f[i] = v
		}
		rows = append(rows, f)
	}
	return rows
}

// TestStepReleaseBehindWait checks that a conductor's wait still names a due release or retro: while
// any conductor works the step is its wait, and the release arm after it never ran, so a due release
// waited for days. Each case builds a TestRelease fixture, runs the real release arm on it, and hands
// that answer to Step under a working conductor. If the wait skips the release arm, the minor and
// patch cases lose their also: line and go red; if it names the arm's step as the step, or prints an
// also: line with nothing due, the wait and nothing-due cases go red.
func TestStepReleaseBehindWait(t *testing.T) {
	releaseTestUnsetGit(t)
	cases, _ := releaseTestRead(t, false)
	board := filepath.Join(t.TempDir(), stepTestBoard)
	readyTestCopy(t, filepath.Join(stepTestDir, stepTestBoard), board)
	const (
		wait  = "wait conduct-e"
		why   = "the conductor conduct-e is still working (it has not written its report)"
		stuck = "stuck: the conductor conduct-e stopped on an API error; swarm.sh wait --until-report conduct-e resumes it"
		lead  = "also: lead l1 blocks s1"
	)
	for _, tc := range []struct {
		fixture, stop, prefix, held string
	}{
		{fixture: "a minor with no retro", prefix: "also: retro v1.3.0: origin/main has 1 commit(s) since v1.2.0"},
		{fixture: "a patch", prefix: "also: release: origin/main has 1 commit(s) since v1.2.0"},
		{fixture: "a minor with no retro", stop: stepStuck, prefix: "also: retro v1.3.0: "},
		{fixture: "nothing since the tag"},
		{fixture: "a held stage with no patch", held: "release-held: v1.3.0, open epics: e1, patches only"},
	} {
		name := tc.fixture
		if tc.stop != "" {
			name += ", " + tc.stop
		}
		t.Run(name, func(t *testing.T) {
			i := slices.IndexFunc(cases, func(c releaseTestCase) bool { return c.Name == tc.fixture })
			if i < 0 {
				t.Fatalf("no release case %q", tc.fixture)
			}
			got := Release(releaseTestBuild(t, t.TempDir(), cases[i]).deps(nil), 1)
			c := stepTestCase{"herdr": stepTestSet, "conductors": "conduct-e", "stop": tc.stop, "leads": lead}
			d := stepTestDeps(board, c)
			d.Release = func() ([]string, string, error) { return got.Lines, got.Held, nil }
			res, err := Step(d)
			if err != nil || res.Errs != nil {
				t.Fatalf("error %v, errs %v", err, res.Errs)
			}
			want := []string{wait, why}
			if tc.stop != "" {
				want = []string{wait, stuck}
			}
			if tc.prefix != "" {
				want = append(want, stepAlso+strings.Join(got.Lines, stepAlsoJoin))
				if !strings.HasPrefix(want[len(want)-1], tc.prefix) {
					t.Fatalf("the release arm gave %q, want a line starting %q", got.Lines, tc.prefix)
				}
			}
			if tc.stop == "" {
				want = append(want, lead)
			}
			if !slices.Equal(res.Lines, want) {
				t.Errorf("printed\n%s\nwant\n%s", strings.Join(res.Lines, "\n"), strings.Join(want, "\n"))
			}
			if !strings.HasPrefix(res.Held, tc.held) || (tc.held == "") != (res.Held == "") {
				t.Errorf("release-held: line %q, want one starting %q", res.Held, tc.held)
			}
		})
	}
	t.Run("a failed release read", func(t *testing.T) { stepTestReleaseFailed(t, board) })
	t.Run("a plan-epic while a conductor works", func(t *testing.T) { stepTestReleasePlan(t, board) })
}

// stepTestReleaseFailed checks that a release read that fails under a conductor's wait never hides the
// wait: Report prints nothing when Step fails, so the wait still prints, with no also: line, and the
// error goes to stderr through Errs. It goes red if the error stops the step or is dropped unsaid.
func stepTestReleaseFailed(t *testing.T, board string) {
	d := stepTestDeps(board, stepTestCase{"herdr": stepTestSet, "conductors": "conduct-e"})
	d.Release = func() ([]string, string, error) { return nil, "", errors.New(stepTestFailed) }
	res, err := Step(d)
	want := []string{"wait conduct-e", "the conductor conduct-e is still working (it has not written its report)"}
	if err != nil || !slices.Equal(res.Lines, want) {
		t.Errorf("error %v, printed %q; want no error and %q", err, res.Lines, want)
	}
	if res.Errs == nil || !strings.Contains(res.Errs.Error(), stepTestFailed) {
		t.Errorf("errs %v, want the failed read", res.Errs)
	}
}

// stepTestReleasePlan checks that a plan-epic step a working conductor names reads no release: only a
// wait carries the also: line. It goes red if the plan-epic step gains one.
func stepTestReleasePlan(t *testing.T, board string) {
	d := stepTestDeps(board, stepTestCase{"herdr": stepTestSet, "conductors": "conduct-e", "plannable": "e2"})
	d.Release = func() ([]string, string, error) { return []string{"release", "a patch is due"}, "", nil }
	res, err := Step(d)
	if err != nil || len(res.Lines) != 2 || !strings.HasPrefix(res.Lines[0], stepPlanEpic+" e2") {
		t.Errorf("error %v, printed %q; want the plan-epic e2 step and its why alone", err, res.Lines)
	}
}

// TestStepReview checks the review arm: a story in review its review agent merges names its group's
// conductor, an epic's as conduct <epic> and the backlog's as conduct --backlog, and with none, or no
// ReviewStories, the arm names nothing, so the step goes on to done. If the arm drops, the step says
// nothing is open while a PR waits on the swarm's merge, and this goes red.
func TestStepReview(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"an epic's", []string{"s e"}, []string{"conduct e", "s is in review in the active epic e, and waits on its review agent, which a conductor starts"}},
		{"the backlog's", []string{"b -"}, []string{"conduct --backlog", "b is in review in the backlog, and waits on its review agent, which a conductor starts"}},
		{"none", nil, nil},
	}
	for _, c := range cases {
		s := &stepRun{d: StepDeps{ReviewStories: func() ([]string, error) { return c.lines, nil }}}
		named, err := s.review()
		if err != nil || named != (c.want != nil) || !slices.Equal(s.res.Lines, c.want) {
			t.Errorf("%s: named %v, lines %q, err %v; want %q", c.name, named, s.res.Lines, err, c.want)
		}
	}
	if named, _ := (&stepRun{}).review(); named {
		t.Error("no ReviewStories: the arm named a step")
	}
}

// TestStepLeadHold checks the step over ready stories under the lead's hold (Held): the epic act's
// act-a and the one-offs one-a and one-b. If a held story is offered to a conductor or as a one-off, if
// a board whose only ready stories are held reads as done, if a hold on one story hides another, if a
// release does not bring the step back, or if a held one-off whose build has started loses its resume,
// a case goes red.
func TestStepLeadHold(t *testing.T) {
	board := filepath.Join(t.TempDir(), stepTestBoard)
	readyTestCopy(t, filepath.Join(stepTestDir, stepTestBoard), board)
	const (
		hold    = "2026-12-14T09:00:00Z\thold\tSLUG\tlead\tlead (the user's call)\n"
		release = "2026-12-14T10:00:00Z\thold\tSLUG\tlead\treleased\n"
	)
	logged := func(line string, slugs ...string) string {
		var b strings.Builder
		for _, s := range slugs {
			b.WriteString(strings.ReplaceAll(line, "SLUG", s))
		}
		return b.String()
	}
	allHeld := logged(hold, "act-a", "one-a")
	for _, tc := range []struct {
		name, events string
		c            stepTestCase
		want         []string
	}{
		{"all held", allHeld, stepTestCase{"buildable": "act-a one-a"}, []string{"gate", "only you can move the board now:",
			"  held story: act-a, swarm.sh hold --release act-a lets it build",
			"  held story: one-a, swarm.sh hold --release one-a lets it build"}},
		{"all held, with a row of the user's", allHeld, stepTestCase{"buildable": "act-a one-a", "waiting": "  lead: l1"},
			[]string{"gate", "only you can move the board now:", "  lead: l1"}},
		{"the epic's released", allHeld + logged(release, "act-a"), stepTestCase{"buildable": "act-a one-a"},
			[]string{"conduct act", "act-a is ready in the active epic act"}},
		{"the one-off released", allHeld + logged(release, "one-a"), stepTestCase{"buildable": "act-a one-a"},
			[]string{"story one-a", "one-a is ready and belongs to no epic"}},
		{"one one-off held", logged(hold, "one-a"), stepTestCase{"buildable": "one-a one-b"},
			[]string{"story one-b", "one-b is ready and belongs to no epic"}},
		{"a held one-off started", allHeld, stepTestCase{"buildable": "act-a one-a", "started": "one-a"},
			[]string{"resume one-a", "one-a has already started: wait for its agent, then review its PR"}},
	} {
		d := stepTestDeps(board, tc.c)
		d.Held = FrontLeadHolds([]byte(tc.events))
		res, err := Step(d)
		if err != nil || !slices.Equal(res.Lines, tc.want) {
			t.Errorf("%s: error %v, printed\n%s\nwant\n%s", tc.name, err, strings.Join(res.Lines, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

// If a board whose only open items are epics under the lead's hold reads as done, if a held story's row
// goes once an epic is held too, or if a read of the held epics that failed still names a step, this goes red.
func TestStepHeldEpics(t *testing.T) {
	board := filepath.Join(t.TempDir(), stepTestBoard)
	readyTestCopy(t, filepath.Join(stepTestDir, stepTestBoard), board)
	gate := []string{"gate", "only you can move the board now:"}
	row := "  held epic: e, swarm.sh hold --release e lets its plan start"
	for _, tc := range []struct {
		name string
		c    stepTestCase
		want []string
	}{
		{"alone", stepTestCase{}, append(slices.Clone(gate), row)},
		{"beside a held story", stepTestCase{"buildable": "one-a"},
			append(slices.Clone(gate), "  held story: one-a, swarm.sh hold --release one-a lets it build", row)},
		{"with another epic to plan", stepTestCase{"plannable": "f"}, []string{"plan-epic f", "the active epic f has no stories yet"}},
	} {
		d := stepTestDeps(board, tc.c)
		d.Held = map[string]bool{"one-a": true}
		d.HeldEpics = func() ([]string, error) { return []string{"e"}, nil }
		if res, err := Step(d); err != nil || !slices.Equal(res.Lines, tc.want) {
			t.Errorf("%s: step %q, error %v; want %q", tc.name, res.Lines, err, tc.want)
		}
	}
	d := stepTestDeps(board, stepTestCase{})
	d.HeldEpics = func() ([]string, error) { return nil, fs.ErrPermission }
	if res, err := Step(d); !errors.Is(err, fs.ErrPermission) || len(res.Lines) != 0 {
		t.Errorf("an unread hold: step %q, error %v; want none and the read's error", res.Lines, err)
	}
}

// If the plan-epic step's why said the epic has no stories yet once its plan's lead is done, or said the
// lead is done on idleTestLeadCases' stale, unparsed or reviewed ones, a case goes red: for the step alone
// and for the one a working conductor's wait gives way to.
func TestStepPlanLead(t *testing.T) {
	const tail = ", and the conductor conduct-x is still working: start swarm.sh wait --until-report conduct-x in the background, then plan e"
	for _, c := range idleTestLeadCases() {
		why := c.lead
		if why == "" {
			why = "has no stories yet"
		}
		idle := idleTestLead(t, c)
		for _, arm := range []struct {
			c    stepTestCase
			tail string
		}{
			{stepTestCase{"plannable": idleTestLeadEpic}, ""},
			{stepTestCase{"plannable": idleTestLeadEpic, "herdr": stepTestSet, "conductors": "conduct-x"}, tail},
		} {
			d := stepTestDeps(filepath.Join(t.TempDir(), stepTestBoard), arm.c)
			d.PlanLead = idle.PlanLead
			want := []string{"plan-epic e", "the active epic e " + why + arm.tail}
			if res, err := Step(d); err != nil || !slices.Equal(res.Lines, want) {
				t.Errorf("%s: got %q, error %v; want %q", c.name, res.Lines, err, want)
			}
		}
	}
}
