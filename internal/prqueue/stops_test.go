package prqueue

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The files under testdata/stops/. record.sh says what each holds, and writes expected.tsv from the
// bash.
const (
	stopsTestDir      = "testdata/stops"
	stopsTestCases    = "cases.tsv"
	stopsTestExpected = "expected.tsv"
	stopsTestTimes    = "times"
	stopsTestPanes    = "panes"
	stopsTestGranted  = "granted"
	stopsTestHeld     = "held"
	stopsTestSeen     = "seen"
	stopsTestListings = "listings"
	stopsTestBoard    = "board"
	stopsTestSwarm    = "swarm"
	stopsTestDotSwarm = ".swarm"
	// stopsTestNoList is a case's listing for a poll with no herdr list.
	stopsTestNoList = "-"
	// stopsTestPin is record.sh's pinned time, 2026-12-12T09:00:00Z, and stopsTestBaseAge how long
	// before it every file is set before the times apply.
	stopsTestPin     = 1797066000
	stopsTestBaseAge = 1000
	// stopsTestProject stands for the project's path in expected.tsv.
	stopsTestProject = "<project>"
	// The functions a row names.
	stopsTestFnUserMerges = "user_merges"
	stopsTestFnStopLines  = "stop_lines"
)

// stopsTestRead is a testdata file's tab-separated rows, each with want fields.
func stopsTestRead(t *testing.T, name string, want int) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stopsTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != want {
			t.Fatalf("%s: %d fields, want %d: %q", name, len(f), want, line)
		}
		rows = append(rows, f)
	}
	return rows
}

// stopsTestLines is a testdata file's lines.
func stopsTestLines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stopsTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return prsLines(string(b))
}

// stopsTestAt is the pin less ago seconds, which may have a fraction.
func stopsTestAt(t *testing.T, ago string) time.Time {
	t.Helper()
	s, err := strconv.ParseFloat(ago, 64)
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(stopsTestPin, 0).Add(-time.Duration(s * float64(time.Second)))
}

// stopsTestProjectDir builds the project record.sh builds, in a temp folder: board/ as its board,
// swarm/ as its .swarm/, every mtime stopsTestBaseAge seconds before the pin, then times applied.
func stopsTestProjectDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for from, to := range map[string]string{stopsTestBoard: stopsTestBoard, stopsTestSwarm: stopsTestDotSwarm} {
		src := filepath.Join(stopsTestDir, from)
		err := filepath.WalkDir(src, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(src, p)
			dest := filepath.Join(dir, to, rel)
			if e.IsDir() {
				return os.MkdirAll(dest, 0o755)
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(dest, b, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	base := time.Unix(stopsTestPin-stopsTestBaseAge, 0)
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(p, base, base)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range stopsTestLines(t, stopsTestTimes) {
		ago, p, _ := strings.Cut(line, " ")
		if rest, ok := strings.CutPrefix(p, stopsTestSwarm+"/"); ok {
			p = stopsTestDotSwarm + "/" + rest
		}
		at := stopsTestAt(t, ago)
		if err := os.Chtimes(filepath.Join(dir, p), at, at); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// stopsTestStops is the Stops record.sh's stand-ins give, over the project at dir.
func stopsTestStops(t *testing.T, dir, merge string, grace int64, listing string) Stops {
	t.Helper()
	granted, held := stopsTestLines(t, stopsTestGranted), stopsTestLines(t, stopsTestHeld)
	s := Stops{
		Store: store.Files{}, Project: dir, Board: dir + "/" + stopsTestBoard,
		EventsLog: dir + "/" + stopsTestDotSwarm + "/events.tsv", Seen: filepath.Join(stopsTestDir, stopsTestSeen),
		Merge: merge, Grace: grace, Now: time.Unix(stopsTestPin, 0), OwnPanes: stopsTestLines(t, stopsTestPanes),
		NoAgentGranted: func(slug string) bool { return slices.Contains(granted, slug) },
		PRsHeld: func(urls []string) ([]string, error) {
			out := make([]string, len(urls))
			for i, u := range urls {
				if slices.Contains(held, u) {
					out[i] = "held"
				}
			}
			return out, nil
		},
		ConductEpic:    func(agent string) string { return strings.TrimPrefix(agent, "conduct-") },
		StoryConductor: func(slug string) string { return "conduct-of-" + slug },
	}
	if listing != stopsTestNoList {
		b, err := os.ReadFile(filepath.Join(stopsTestDir, stopsTestListings, listing+".json"))
		if err != nil {
			t.Fatal(err)
		}
		// bash passes $(cat <listing>) through a here-string: its trailing newlines cut, then one added.
		s.Listed, s.Agents = true, []byte(strings.TrimRight(string(b), "\n")+"\n")
	}
	return s
}

// stopsTestStories is the story files in the order record.sh's loop takes them: bash's *.md, which
// matches no dot name (filepath.Glob's does), then .*.md.
func stopsTestStories(t *testing.T, board string) []string {
	t.Helper()
	plain, err := filepath.Glob(board + "/stories/*.md")
	if err != nil {
		t.Fatal(err)
	}
	plain = slices.DeleteFunc(plain, func(p string) bool { return strings.HasPrefix(filepath.Base(p), ".") })
	dot, err := filepath.Glob(board + "/stories/.*.md")
	if err != nil {
		t.Fatal(err)
	}
	return append(plain, dot...)
}

// TestStopsAgainstBash runs each case of cases.tsv through stops.go over record.sh's project and
// stand-ins, and checks UserMerges for every story file and StopLines' output against the bash's rows
// in expected.tsv. If a rule drifts from its bash, its rows go red: a done story's note, a note with
// no story file, a dot name or a folder shown; a review story whose PR waits on the user's merge
// shown, or one that does not hidden (kept, a merge grant under merge = human, costs money, a held:
// merge, a merge outcome that names the user's merge, a review ok since, a later merge, a tail cut
// off); a note under the grace shown, or one exactly at it hidden; a told conductor that is alive
// shown, or a note hidden whose conductor restarted since the marker, wrote its report, is gone, runs
// in another project's pane, or whose marker is empty or older than the note, in whole seconds; a
// herdr list Python raised on that still hides a note, or one whose fault comes after the match that
// does not; no herdr list that does not keep LEAD_SEEN's stopped: lines; a note's CR or NUL kept.
func TestStopsAgainstBash(t *testing.T) {
	want := map[string]string{}
	for _, r := range stopsTestRead(t, stopsTestExpected, 4) {
		want[r[0]+"\t"+r[1]+"\t"+r[2]] = r[3]
	}
	checked := 0
	for _, c := range stopsTestRead(t, stopsTestCases, 4) {
		name, merge, graceText, listing := c[0], c[1], c[2], c[3]
		grace, err := strconv.ParseInt(graceText, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			dir := stopsTestProjectDir(t)
			s := stopsTestStops(t, dir, merge, grace, listing)
			check := func(fn, slug, got string) {
				t.Helper()
				key := fn + "\t" + name + "\t" + slug
				w, ok := want[key]
				if !ok {
					t.Errorf("%s %s: no row in %s: run record.sh", fn, slug, stopsTestExpected)
					return
				}
				w, err := strconv.Unquote(`"` + w + `"`)
				if err != nil {
					t.Fatalf("%s %s: %v", fn, slug, err)
				}
				checked++
				if got != w {
					t.Errorf("%s %s:\n got %q\nwant %q", fn, slug, got, w)
				}
			}
			for _, story := range stopsTestStories(t, s.Board) {
				rc := "1"
				if s.UserMerges(story) {
					rc = "0"
				}
				check(stopsTestFnUserMerges, stopsSlug(story), rc)
			}
			out := ""
			for _, line := range s.StopLines() {
				out += strings.ReplaceAll(line, dir, stopsTestProject) + "\n"
			}
			check(stopsTestFnStopLines, "-", out)
		})
	}
	if checked != len(want) {
		t.Errorf("checked %d of %s's %d rows: a row names a case or story the test does not run", checked, stopsTestExpected, len(want))
	}
}
