package dataset

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The cases under testdata/records hold what dataset.py read and wrote, recorded once by hand from a
// run of python3 3.14.7 (2026-12-07; the PR that added them has the run), so the test outlives the
// .py and starts no python3:
//
//	project            a project of merged stories planned in one board PR, run through swarm.sh dataset
//	extras             costs that are not whole, a non-ASCII story, estimates that are not numbers, a
//	                   last run's bad, falsey and nested lines, step-ups, planners and build days
//	zone               a build with no start, its day read in a zone four hours behind UTC
//	zone-gap           builds with no start in America/Santiago, one on a day whose midnight its
//	                   clocks skip
//	bad-results-*      a kept line whose results is a truthy list or string: dataset.py raised
//	bad-estimate       an estimate of a superscript digit, which isdigit takes and int() refuses:
//	                   dataset.py raised
//
// Each case holds SWARM_ROWS (rows.tsv) and SWARM_PRS (prs.tsv) as swarm.sh handed them over, the
// files dataset.py read (agents.tsv, events.tsv, projects/, archive/, repo/ and last.jsonl, the
// file before the run; archive/ holds each of close's logs unzipped, as the tree's scans read text,
// and the test zips it), and its answer: the file after (want.jsonl), its stdout line with the file's
// path as <out> (want.out) and its exit (want.exit). zone, where there is one, is the case's zone:
// an offset in seconds or the name TZ held; the rest ran under TZ=UTC. Each story's text and diff come from want.jsonl, as
// git computed them for dataset.py, or from stories/, the board's copy, where dataset.py wrote none.

// recTestCases is the folder of the recorded cases.
const recTestCases = "testdata/records"

// recTestWant is the part of a written line a story's input comes from.
type recTestWant struct {
	Slug   string `json:"slug"`
	Inputs *struct {
		Text string `json:"text"`
	} `json:"inputs"`
	Results struct {
		DiffLines *int `json:"diff_lines"`
		DiffFiles *int `json:"diff_files"`
	} `json:"results"`
}

func recTestRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// recTestRows is SWARM_ROWS as dataset.py reads it: a header, then one row per build, each column by
// name.
func recTestRows(text string) []map[string]string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if lines[0] == "" {
		return nil
	}
	head := strings.Split(lines[0], "\t")
	var rows []map[string]string
	for _, l := range lines[1:] {
		row := map[string]string{}
		for i, v := range strings.Split(l, "\t") {
			if i < len(head) {
				row[head[i]] = v
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// recTestStories is one Story per slug of SWARM_PRS, in the order the slugs first appear, as
// dataset.py builds them: its newest merged PR (the first of the latest mergedAt), its builds, and
// the text and diff want gives it, or for a story dataset.py wrote no line of, its text in stories/.
func recTestStories(t *testing.T, dir, prs string, rows []map[string]string, want map[string]recTestWant) []Story {
	t.Helper()
	var stories []Story
	at := map[string]int{}
	for _, l := range strings.Split(prs, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 6 || f[3] == "" {
			continue
		}
		i, ok := at[f[0]]
		if !ok {
			i, at[f[0]] = len(stories), len(stories)
			stories = append(stories, Story{Slug: f[0], PR: f[2], MergedAt: f[3]})
		}
		s := &stories[i]
		s.PRs = append(s.PRs, f[2])
		if f[3] > s.MergedAt {
			s.PR, s.MergedAt = f[2], f[3]
		}
	}
	for i := range stories {
		s := &stories[i]
		w, ok := want[s.Slug]
		switch {
		case ok && w.Inputs != nil:
			s.Text = w.Inputs.Text
		case recTestHas(dir, s.Slug):
			s.Text = recTestRead(t, recTestStory(dir, s.Slug))
		default:
			t.Fatalf("want.jsonl and stories/ have no record of %s", s.Slug)
		}
		if w.Results.DiffLines != nil && w.Results.DiffFiles != nil {
			s.Diff = DiffSize{Lines: *w.Results.DiffLines, Files: *w.Results.DiffFiles, Known: true}
		}
		for _, r := range rows {
			if r["slug"] == s.Slug {
				s.Builds = append(s.Builds, r)
			}
		}
	}
	return stories
}

// recTestStory is the path of a case's copy of slug's story, which dataset.py read from the board.
func recTestStory(dir, slug string) string { return filepath.Join(dir, "stories", slug+".md") }

// recTestHas reports whether the case holds slug's story.
func recTestHas(dir, slug string) bool {
	_, err := os.Stat(recTestStory(dir, slug))
	return err == nil
}

// recTestWants is the records want.jsonl holds by slug; a kept line encoding/json cannot read (NaN)
// is no record of this run, and is skipped.
func recTestWants(text string) map[string]recTestWant {
	out := map[string]recTestWant{}
	for _, l := range strings.Split(text, "\n") {
		var w recTestWant
		if json.Unmarshal([]byte(l), &w) == nil && w.Inputs != nil {
			out[w.Slug] = w
		}
	}
	return out
}

// recTestZip gzips each log under dir/archive into the .jsonl.gz close writes, removing the plain one.
func recTestZip(t *testing.T, dir string) {
	t.Helper()
	logs, _ := filepath.Glob(filepath.Join(dir, "archive", "*.jsonl"))
	for _, l := range logs {
		data := []byte(recTestRead(t, l))
		f, err := os.Create(l + ".gz")
		if err != nil {
			t.Fatal(err)
		}
		w := gzip.NewWriter(f)
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(l); err != nil {
			t.Fatal(err)
		}
	}
}

// recTestZone is the case's zone: its zone file's offset in seconds or its zone's name, else UTC.
func recTestZone(t *testing.T, dir string) *time.Location {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "zone"))
	if err != nil {
		return time.UTC
	}
	name := strings.TrimSpace(string(data))
	if off, err := strconv.Atoi(name); err == nil {
		return time.FixedZone("", off)
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

// TestRecordsAsRecorded runs each recorded case: the records of its stories, then the write over
// its last run's file, and checks the file byte for byte and the line Write gives against what
// dataset.py wrote and printed. If a record, the kept lines, the sort or the JSON writer drifts from
// dataset.py's, a case goes red.
func TestRecordsAsRecorded(t *testing.T) {
	cases, err := filepath.Glob(filepath.Join(recTestCases, "*"))
	if err != nil || len(cases) == 0 {
		t.Fatalf("no cases under %s: %v", recTestCases, err)
	}
	for _, src := range cases {
		t.Run(filepath.Base(src), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
				t.Fatal(err)
			}
			recTestZip(t, dir)
			out := filepath.Join(dir, "dataset.jsonl")
			if last, err := os.ReadFile(filepath.Join(dir, "last.jsonl")); err == nil {
				if err := os.WriteFile(out, last, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want := recTestRead(t, filepath.Join(dir, "want.jsonl"))
			r := Records{
				Store: store.Files{},
				Paths: Paths{
					Agents: filepath.Join(dir, "agents.tsv"), Events: filepath.Join(dir, "events.tsv"),
					Projects: filepath.Join(dir, "projects"), Archive: filepath.Join(dir, "archive"),
					Project: filepath.Join(dir, "repo"), Out: out,
				},
				Zone: recTestZone(t, dir),
			}
			stories := recTestStories(t, dir, recTestRead(t, filepath.Join(dir, "prs.tsv")),
				recTestRows(recTestRead(t, filepath.Join(dir, "rows.tsv"))), recTestWants(want))
			exit := strings.TrimSpace(recTestRead(t, filepath.Join(dir, "want.exit")))
			var records []*merge.Object
			var line string
			var err error // this case's own, so a case that fails cannot pass the next one
			for _, s := range stories {
				var rec *merge.Object
				if rec, err = r.Record(s); err != nil {
					break
				}
				records = append(records, rec)
			}
			if err == nil {
				line, err = r.Write(records)
			}
			if exit != "0" {
				if err == nil {
					t.Errorf("Write gave %q, where dataset.py exited %s", line, exit)
				}
			} else if wantLine := strings.ReplaceAll(strings.TrimRight(recTestRead(t, filepath.Join(dir, "want.out")), "\n"), "<out>", out); err != nil || line != wantLine {
				t.Errorf("Write gave %q, %v; want %q", line, err, wantLine)
			}
			if got := recTestRead(t, out); got != want {
				t.Errorf("dataset.jsonl differs from dataset.py's:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
