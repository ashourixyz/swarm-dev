package dataset

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reportTestHeader is a header of outcomes' rows: the slug second, story_merged later.
const reportTestHeader = "date\tslug\tkind\tstory_merged"

// reportTestRepo is git with no history: every story off the board is absent.
type reportTestRepo struct{ iface.Repo }

func (reportTestRepo) Run(iface.GitCall) (iface.GitResult, error) { return iface.GitResult{}, nil }

// reportTestHost is gh in one folder. auth says whether gh auth status passes, failList names the
// slugs whose merged list fails, and calls collects each run's folder and arguments.
type reportTestHost struct {
	dir      string
	auth     bool
	failList map[string]bool
	calls    *[]string
}

func (h reportTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, h.dir+": "+strings.Join(args, " "))
	if args[0] == "auth" {
		if h.auth {
			return iface.GhResult{}
		}
		return iface.GhResult{Exit: 1}
	}
	slug := strings.TrimPrefix(args[3], "story/")
	if h.failList[slug] {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: []byte("u/" + slug + "\t2026-11-02T15:00:00Z\tc0\th\x00\n\nsecond\n\n")}
}

// reportTestIn is a project with a .git, agents.tsv and one story per name in stories (its text the
// value), outcomes printing rows then a recurring block, and the writer keeping what it is handed.
func reportTestIn(t *testing.T, rows string, stories map[string]string, h reportTestHost) (ReportIn, *[2]string, *bytes.Buffer) {
	t.Helper()
	p := t.TempDir()
	for _, d := range []string{".git", "docs/stories"} {
		if err := os.MkdirAll(filepath.Join(p, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"agents.tsv": "x\n"}
	for slug, text := range stories {
		files["docs/stories/"+slug+".md"] = text
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(p, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := &[2]string{"unwritten", ""}
	var stderr bytes.Buffer
	return ReportIn{
		Store: store.Files{}, Repo: reportTestRepo{},
		Host: func(dir string) iface.CodeHost {
			h.dir = dir
			return h
		},
		Outcomes: func() (string, error) { return rows + "\n\nrecurring\tkinds\n", nil },
		Write: func(rows, prs string) error {
			*got = [2]string{rows, prs}
			return nil
		},
		Board: p + "/docs", ProjectDir: p, ReposDir: p + "/repos", AgentsLog: p + "/agents.tsv", Stderr: &stderr,
	}, got, &stderr
}

// If Report stops cutting outcomes' output at its first blank line, keeps a NUL or a trailing newline,
// takes a slug's first row in place of its last, stops sorting, keeps a bad slug, or reads a header
// with no story_merged column as anything but each row's whole line, this goes red.
func TestReportRowsMerged(t *testing.T) {
	if got := ReportRows("h\x00\ta\nr\t1\n\nblock\n"); got != "h\ta\nr\t1" {
		t.Errorf("ReportRows gave %q; want the rows alone", got)
	}
	for _, in := range []string{"", "\n\nblock", "\n"} {
		if got := ReportRows(in); got != "" {
			t.Errorf("ReportRows(%q) gave %q; want nothing", in, got)
		}
	}
	rows := reportTestHeader + "\n" + strings.Join([]string{
		"d\tbeta\tcode\tfalse", "d\talpha\tcode\t", "d\tbeta\tcode\ttrue", "d\tBad\tcode\ttrue", "d\t-x\tcode\ttrue",
		"d\ta-b_c\tcode", "d", "d\tab\tcode\ttrue\textra",
	}, "\n")
	want := [][2]string{{"a-b_c", ""}, {"ab", "true"}, {"alpha", ""}, {"beta", "true"}}
	if got := ReportMerged(rows); !reflect.DeepEqual(got, want) {
		t.Errorf("ReportMerged gave %q; want %q", got, want)
	}
	want = [][2]string{{"s", "d\ts\tx"}}
	if got := ReportMerged("date\tslug\n" + "d\ts\tx"); !reflect.DeepEqual(got, want) {
		t.Errorf("ReportMerged with no story_merged column gave %q; want %q", got, want)
	}
}

// If Report runs on with an argument or no agents.tsv, or after outcomes failed (writing nothing, and
// without outcomes' own line first), this goes red.
func TestReportStops(t *testing.T) {
	var calls []string
	in, got, stderr := reportTestIn(t, reportTestHeader, nil, reportTestHost{calls: &calls})
	in.Args = []string{""}
	if err := Report(in); err == nil || err.Error() != "usage: swarm.sh dataset" {
		t.Errorf("dataset with an empty argument: %v; want the usage line", err)
	}
	in.Args = nil
	agents := in.AgentsLog
	in.AgentsLog += ".gone"
	if err := Report(in); err == nil || err.Error() != "no agents recorded yet in "+in.AgentsLog {
		t.Errorf("dataset with no agents.tsv: %v; want it named", err)
	}
	in.AgentsLog = agents
	in.Outcomes = func() (string, error) { return "rows made", errors.New("outcomes: reading the logs failed") }
	want := "dataset: outcomes failed; " + in.ProjectDir + "/.swarm/dataset.jsonl is left as it was"
	if err := Report(in); err == nil || err.Error() != want {
		t.Errorf("dataset with outcomes failing: %v; want %q", err, want)
	}
	if stderr.String() != "swarm: outcomes: reading the logs failed\n" || got[0] != "unwritten" || len(calls) != 0 {
		t.Errorf("dataset with outcomes failing: stderr %q, written %v, gh %q; want outcomes' line, no write, no gh",
			stderr.String(), got[0] != "unwritten", calls)
	}
}

// Each story dataset skips or passes over, while gh auth status passes:
//
//	empty   its file holds only newlines: skipped, and gh is not asked
//	ghost   no story at all: skipped
//	norepo  its repo: names a folder with no .git: skipped
//	nogh    story_merged empty: skipped, after gh auth status
//	open    story_merged false: passed over, not counted
//	broken  merged, but its merged list fails: skipped, and gh auth status is not asked again
//	merged  merged: its list run in its repo, each non-empty line after its slug and repo
//
// If a skip stops being counted, a test reads the file in place of the text, gh auth status is asked
// twice, the list's arguments or folder change, or an empty line of gh's reaches the PR lines, this
// goes red.
func TestReportStories(t *testing.T) {
	var calls []string
	rows := reportTestHeader + "\n" + strings.Join([]string{"d\tmerged\tcode\ttrue", "d\topen\tcode\tfalse",
		"d\tnogh\tcode\t", "d\tbroken\tcode\ttrue", "d\tnorepo\tcode\ttrue", "d\tghost\tcode\ttrue", "d\tempty\tcode\ttrue"}, "\n")
	stories := map[string]string{"merged": "kind: code\n", "open": "x\n", "nogh": "x\n", "broken": "x\n",
		"norepo": "---\nrepo:   other\nrepo: later\n", "empty": "\n\n"}
	in, got, stderr := reportTestIn(t, rows, stories, reportTestHost{auth: true, failList: map[string]bool{"broken": true}, calls: &calls})
	if err := Report(in); err != nil {
		t.Fatal(err)
	}
	p := in.ProjectDir
	list := " --state merged --json url,mergedAt,mergeCommit,commits --jq " + reportFilter
	wantCalls := []string{p + ": pr list --head story/broken" + list, ": auth status", p + ": pr list --head story/merged" + list}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Errorf("gh calls %q; want %q", calls, wantCalls)
	}
	if want := "merged\t" + p + "\tu/merged\t2026-11-02T15:00:00Z\tc0\th\n" + "merged\t" + p + "\tsecond\n"; got[1] != want {
		t.Errorf("PR lines %q; want %q", got[1], want)
	}
	if got[0] != rows {
		t.Errorf("rows handed on %q; want outcomes' rows alone", got[0])
	}
	if want := "dataset: skipped 5 stories whose story, repo or PRs could not be read; their lines from the last run stay\n"; stderr.String() != want {
		t.Errorf("stderr %q; want %q", stderr.String(), want)
	}
	if st, err := os.Stat(p + "/.swarm"); err != nil || !st.IsDir() {
		t.Errorf(".swarm was not made: %v", err)
	}
}

// If gh auth status failing stops the run anywhere but before the writer, for an empty story_merged or
// a failed list, or a run with nothing skipped says a skipped line, this goes red.
func TestReportGHDown(t *testing.T) {
	for _, row := range []string{"d\ts\tcode\t", "d\ts\tcode\ttrue"} {
		var calls []string
		in, got, stderr := reportTestIn(t, reportTestHeader+"\n"+row, map[string]string{"s": "x\n"},
			reportTestHost{failList: map[string]bool{"s": true}, calls: &calls})
		want := "dataset: gh is not answering (see gh auth status); " + in.ProjectDir + "/.swarm/dataset.jsonl is left as it was"
		if err := Report(in); err == nil || err.Error() != want || got[0] != "unwritten" || stderr.Len() != 0 {
			t.Errorf("row %q with gh down: %v, written %v, stderr %q; want %q and no write", row, err, got[0] != "unwritten", stderr.String(), want)
		}
	}
	var calls []string
	in, got, stderr := reportTestIn(t, reportTestHeader+"\nd\ts\tcode\tfalse", map[string]string{"s": "x\n"}, reportTestHost{calls: &calls})
	if err := Report(in); err != nil || got[1] != "" || stderr.Len() != 0 || len(calls) != 0 {
		t.Errorf("a story that did not merge: %v, PR lines %q, stderr %q, gh %q; want a write with none, no line, no gh",
			err, got[1], stderr.String(), calls)
	}
}
