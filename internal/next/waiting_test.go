package next

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The folders and files under testdata/waiting/. record.sh says how the two projects are built from
// them, and wrote expected.tsv: <project> TAB <function> TAB <argument> TAB <output>, the last two
// Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/waiting/record.sh
// The kind-* stories and their rows were added since, from the cases of the bash test of next's steps.
const (
	waitTestDir       = "testdata/waiting"
	waitTestToday     = "@TODAY@"
	waitTestNoHolds   = "-"
	waitTestGiven     = "given="
	waitTestArgSep    = "|"
	waitTestBoardOnly = "/"
	// waitTestNow is an instant whose day differs by zone: 2026-06-15 at 22:30 UTC, and so
	// 2026-06-16 at 03:30 in waitTestZone, the local zone the test pins.
	waitTestNow       = "1781562600"
	waitTestNowVar    = "SWARM_DASH_NOW"
	waitTestZoneSecs  = 5 * 60 * 60
	waitTestLocalDay  = "2026-06-16"
	waitTestFnWaiting = "waiting_on_user"
)

// The helper functions a row names, whose answers WaitDeps' funcs give back.
const (
	waitFnEscalated  = "is_escalated"
	waitFnHasStories = "epic_has_stories"
	waitFnStaged     = "staged_draft"
	waitFnStages     = "stage_worktrees"
	waitFnBlocked    = "hld_blocked"
	waitFnPROpen     = "hld_pr_open"
	waitFnMergeRows  = "merge_rows"
)

// waitTestCalls counts the funcs' calls in one WaitingOnUser call.
type waitTestCalls struct{ mergeRows, staged int }

// TestWaitingOnUser runs WaitingOnUser on record.sh's two projects, with no holds, with empty holds
// given and with holds given that hold another PR, and checks each answer is the one the bash gave:
// one row of each kind, a ready story of a kind no agent builds (verify, operator, Lead, two words), a
// later epic agreed today on a board in and out of the repo, a declined unasked plan, a staged draft on
// the board in the repo only. If a rule drifts from its bash (such a story or an escalated lead one
// listed wrongly, a kept story offered to merge, today read as the UTC date, the given holds ignored),
// its rows go red. The clock is pinned to an instant whose local day (waitTestLocalDay) is a day past
// its UTC one, and the agreed-today epics carry the local day. Every review item goes to one MergeRows
// call, so the holds are read once for them all: a second call goes red too.
func TestWaitingOnUser(t *testing.T) {
	t.Setenv(waitTestNowVar, waitTestNow)
	local := time.Local
	time.Local = time.FixedZone("waitTest", waitTestZoneSecs)
	t.Cleanup(func() { time.Local = local })
	answers := map[string]string{}
	var wants []readyTestRow
	for _, c := range waitTestRows(t) {
		if c.fn == waitTestFnWaiting {
			wants = append(wants, c)
			continue
		}
		answers[c.project+"\t"+c.fn+"\t"+c.arg] = c.want
	}
	if len(wants) == 0 {
		t.Fatal("expected.tsv has no waiting_on_user row")
	}
	for _, c := range wants {
		var calls waitTestCalls
		d := waitTestProject(t, c.project, answers, &calls)
		holds, given := strings.CutPrefix(c.arg, waitTestGiven)
		if !given {
			holds = ""
		}
		rows, err := d.WaitingOnUser(holds, given)
		if err != nil {
			t.Errorf("%s waiting_on_user %q: %v", c.project, c.arg, err)
		}
		if got := strings.Join(rows, "\n"); got != c.want {
			t.Errorf("%s waiting_on_user %q: %s", c.project, c.arg, waitTestFirstDiff(rows, strings.Split(c.want, "\n")))
		}
		if calls.mergeRows != 1 || calls.staged != 1 {
			t.Errorf("%s waiting_on_user %q: MergeRows ran %d times and StagedDraft %d, want once each",
				c.project, c.arg, calls.mergeRows, calls.staged)
		}
	}
}

// TestWaitingOnUserNoRows checks the rows WaitingOnUser writes where a func gives none: a review item
// MergeRows gives no rows for is said to be unread, never dropped and never a merge row. If someone
// leaves such an item out, or prints it as "awaiting your merge", this goes red.
func TestWaitingOnUserNoRows(t *testing.T) {
	answers := map[string]string{}
	for _, c := range waitTestRows(t) {
		answers[c.project+"\t"+c.fn+"\t"+c.arg] = c.want
	}
	var calls waitTestCalls
	d := waitTestProject(t, readyTestOut, answers, &calls)
	d.MergeRows = func([]string, string, bool) ([]string, error) { return nil, os.ErrNotExist }
	rows, err := d.WaitingOnUser("", false)
	if err == nil {
		t.Error("WaitingOnUser gave no error for a MergeRows that failed")
	}
	var unread []string
	for _, r := range rows {
		if strings.Contains(r, "could not be read") && strings.HasPrefix(r, "  review: ") {
			unread = append(unread, r)
		}
	}
	want := []string{
		"  review: rev-dropped (its merge rows could not be read)",
		"  review: rev-held (its merge rows could not be read)",
		"  review: rev-money (its merge rows could not be read)",
		"  review: rev-plain (its merge rows could not be read)",
		"  review: epic rev-epic (its merge rows could not be read)",
	}
	if strings.Join(unread, "\n") != strings.Join(want, "\n") {
		t.Errorf("unread rows:\ngot  %q\nwant %q", unread, want)
	}
}

// waitTestFirstDiff names the first row where got and want part, or the row one of them lacks.
func waitTestFirstDiff(got, want []string) string {
	for i := 0; i < len(got) || i < len(want); i++ {
		var g, w string
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			return "row " + strconv.Itoa(i+1) + " is " + strconv.Quote(g) + ", want " + strconv.Quote(w)
		}
	}
	return "the rows agree"
}

// waitTestRows reads expected.tsv.
func waitTestRows(t *testing.T) []readyTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(waitTestDir, readyTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []readyTestRow
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv: %q has %d fields, want 4", l, len(f))
		}
		rows = append(rows, readyTestRow{project: f[0], fn: f[1], arg: readyTestUnquote(t, f[2]),
			want: readyTestUnquote(t, f[3])})
	}
	return rows
}

// waitTestProject builds a project as record.sh does: a git checkout with no commit holding the board,
// with each @TODAY@ as waitTestLocalDay, and .swarm/. Its WaitDeps' funcs give the answers record.sh
// recorded for the bash helpers, from answers, and count their calls in calls; a call the bash was
// never asked fails the test.
func waitTestProject(t *testing.T, project string, answers map[string]string, calls *waitTestCalls) WaitDeps {
	t.Helper()
	root := filepath.Join(t.TempDir(), project)
	board := filepath.Join(root, readyTestBoard)
	readyTestCopy(t, filepath.Join(waitTestDir, readyTestBoard), board)
	readyTestCopy(t, filepath.Join(waitTestDir, readyTestSwarm), filepath.Join(root, ".swarm"))
	files, _ := filepath.Glob(filepath.Join(board, "*", "*.md"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err == nil {
			err = os.WriteFile(f, []byte(strings.ReplaceAll(string(b), waitTestToday, waitTestLocalDay)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: root, Bound: readyTestBound, Args: []string{"init", "-q", root}})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git init: %v %+v", err, res)
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
	rel := func(f string) string { return strings.TrimPrefix(f, board+waitTestBoardOnly) }
	answer := func(fn, arg string) string {
		v, ok := answers[project+"\t"+fn+"\t"+arg]
		if !ok {
			t.Fatalf("%s: %s %q: record.sh recorded no answer", project, fn, arg)
		}
		return v
	}
	lines := func(v string) []string {
		if v == "" {
			return nil
		}
		return strings.Split(v, "\n")
	}
	return WaitDeps{
		Graph:      graph.Graph{Reader: r, Repo: git.Repo{}},
		InRepo:     project == readyTestIn,
		AgentKinds: readyTestAgentKinds,
		Draft: epicguard.Draft{Store: r.Store, Board: board,
			Grants: func(_ string, data []byte) ([]string, int, error) { return hld.GrantsData(data) }},
		MergeRows: func(files []string, holds string, given bool) ([]string, error) {
			calls.mergeRows++
			v := waitTestNoHolds
			if given {
				v = waitTestGiven + holds
			}
			out := make([]string, len(files))
			for i, f := range files {
				out[i] = answer(waitFnMergeRows, rel(f)+waitTestArgSep+v)
			}
			return out, nil
		},
		StagedDraft: func(drafts []string) ([]string, error) {
			calls.staged++
			names := make([]string, len(drafts))
			for i, f := range drafts {
				names[i] = rel(f)
			}
			return lines(answer(waitFnStaged, strings.Join(names, " "))), nil
		},
		StageWorktrees: func() ([]string, error) { return lines(answer(waitFnStages, readyTestNoArg)), nil },
		HLDBlocked:     func(f string) (string, error) { return answer(waitFnBlocked, rel(f)), nil },
		HLDPROpen: func(name, kind string) bool {
			return answer(waitFnPROpen, name+" "+kind) == readyTestTrue
		},
		EpicHasStories: func(epic string) (bool, error) {
			return answer(waitFnHasStories, epic) == readyTestTrue, nil
		},
		IsEscalated: func(f string) (bool, error) {
			return answer(waitFnEscalated, rel(f)) == readyTestTrue, nil
		},
	}
}

// TestWaitTestNow checks the pinned instant is the one its comment names, so the agreed-today rows
// test the local day and not the UTC one: if someone changes waitTestNow so the two days agree, this
// goes red.
func TestWaitTestNow(t *testing.T) {
	secs, err := strconv.ParseInt(waitTestNow, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(secs, 0)
	utc := at.UTC().Format(waitTodayLayout)
	day := at.In(time.FixedZone("waitTest", waitTestZoneSecs)).Format(waitTodayLayout)
	if day != waitTestLocalDay || utc == day {
		t.Errorf("waitTestNow is %s UTC and %s local, want local %s on another day than UTC", utc, day, waitTestLocalDay)
	}
}
