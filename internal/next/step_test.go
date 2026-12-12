package next

import (
	"errors"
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

// The files under testdata/step/. record.sh says what each case's keys answer, and writes
// expected.tsv: <case> TAB <exit> TAB <stdout> TAB <RELEASE_HELD> TAB <NO_AGENT_SET> TAB
// <NO_AGENT_CHECKED> TAB <NEXT_NO_AGENT> TAB <NO_AGENT_NOW>, the texts Go-quoted.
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
		t.Errorf("cases.tsv has %s, which expected.tsv does not: run record.sh", name)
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
