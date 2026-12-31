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
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The files under testdata/stops/. record.sh says what each holds, and wrote expected.tsv from the
// bash.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/prqueue/testdata/stops/record.sh
const (
	stopsTestDir      = "testdata/stops"
	stopsTestCases    = "cases.tsv"
	stopsTestExpected = "expected.tsv"
	stopsTestTimes    = "times"
	stopsTestGranted  = "granted"
	stopsTestHeld     = "held"
	stopsTestSeen     = "seen"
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
		Merge: merge, Grace: grace, Now: time.Unix(stopsTestPin, 0), Listed: listing != stopsTestNoList,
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
		StoryConductor: func(slug string) string { return "conduct-of-" + slug },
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
// in expected.tsv. If a rule drifts from its bash, its rows go red: a done or blocked story's note, a note with
// no story file, a dot name or a folder shown; a review story whose PR waits on the user's merge
// shown, or one that does not hidden (kept, a merge grant under merge = human, costs money, a held:
// merge, a merge outcome that names the user's merge, a review ok since, a later merge, a tail cut
// off); a note under the grace shown, or one exactly at it hidden; a told note hidden, whatever its
// marker, its conductor or herdr's list says; no herdr list that does not keep LEAD_SEEN's stopped:
// lines; a note's CR or NUL kept. The told notes' lines are not the bash's: record.sh says why. Nor is
// the blocked story's missing line: the bash hid only a done story's.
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
					t.Errorf("%s %s: no row in %s", fn, slug, stopsTestExpected)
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

// The told test's project: its notes' line, conductor and grace, and the pinned time it polls at.
const (
	stopsToldTestNote    = "the PR's head moved under the review"
	stopsToldTestCond    = "conduct-e"
	stopsToldTestGrace   = 120
	stopsToldTestNoteAge = 600
)

// stopsToldTestProject writes a project under a temp folder and the Stops that reads it. Its three
// stories each have a stop note stopsToldTestNoteAge seconds before the pin: told-ready is ready,
// told-done is done, and told-review is in review under merge = human with no grant, so its PR waits
// on the user's merge. Conductor conduct-e has a brief older than every note and no report.
func stopsToldTestProject(t *testing.T) (string, Stops) {
	t.Helper()
	dir := t.TempDir()
	noted := time.Unix(stopsTestPin-stopsToldTestNoteAge, 0)
	write := func(p, text string, at time.Time) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	for slug, status := range map[string]string{"told-ready": "ready", "told-done": "done", "told-review": "review"} {
		write(filepath.Join(dir, "board", "stories", slug+".md"), "---\nstatus: "+status+"\nkind: code\n---\n", noted)
		write(filepath.Join(dir, ".swarm", "reviews", slug+".stop.md"), stopsToldTestNote+"\n", noted)
	}
	write(filepath.Join(dir, ".swarm", "briefs", stopsToldTestCond+".md"), "brief\n", noted.Add(-time.Hour))
	return dir, Stops{
		Store: store.Files{}, Project: dir, Board: dir + "/board", EventsLog: dir + "/.swarm/events.tsv",
		Seen: dir + "/.swarm/lead/seen", Merge: "human", Grace: stopsToldTestGrace, Now: time.Unix(stopsTestPin, 0),
		Listed:         true,
		NoAgentGranted: func(string) bool { return false },
		PRsHeld:        func(urls []string) ([]string, error) { return make([]string, len(urls)), nil },
		StoryConductor: func(string) string { return stopsToldTestCond },
	}
}

// stopsToldTestTell writes each note's tell marker as `swarm.sh tell conduct-e note <note>` leaves
// it: the note's path with .md swapped for .told, naming the conductor, a second after the note.
func stopsToldTestTell(t *testing.T, dir string) {
	t.Helper()
	notes, err := filepath.Glob(filepath.Join(dir, ".swarm", "reviews", "*.stop.md"))
	if err != nil || len(notes) != 3 {
		t.Fatalf("notes %q, %v; want 3", notes, err)
	}
	at := time.Unix(stopsTestPin-stopsToldTestNoteAge+1, 0)
	for _, n := range notes {
		marker := strings.TrimSuffix(n, ".md") + ".told"
		if err := os.WriteFile(marker, []byte(stopsToldTestCond+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(marker, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

// If StopLines hid a note whose tell reached a running conductor, the lead heard nothing while that
// conductor sat on it; if the tell's marker changed the line's text, a tell after the line would wake
// the lead with it again, as LEAD_SEEN holds whole lines; if a told note skipped the grace, the done
// check or UserMerges, the lead would hear of a note on its way, a merged story or the user's merge:
// this goes red. Only told-ready gets a line, the first poll at its grace, before and after the tell.
func TestStopsToldNote(t *testing.T) {
	dir, s := stopsToldTestProject(t)
	want := []string{"stopped: told-ready (" + stopsToldTestNote + "), exit: act on its why as " + stopsToldTestCond +
		"'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note " +
		dir + "/.swarm/reviews/told-ready.stop.md"}
	before := s.StopLines()
	if !slices.Equal(before, want) {
		t.Fatalf("untold notes: %q\nwant %q", before, want)
	}
	stopsToldTestTell(t, dir)
	if after := s.StopLines(); !slices.Equal(after, before) {
		t.Errorf("told notes: %q\nwant the untold lines, byte for byte: %q", after, before)
	}
	noted := time.Unix(stopsTestPin-stopsToldTestNoteAge, 0)
	s.Now = noted.Add((stopsToldTestGrace - 1) * time.Second)
	if got := s.StopLines(); len(got) != 0 {
		t.Errorf("told notes a second inside the grace: %q; want none", got)
	}
	s.Now = noted.Add(stopsToldTestGrace * time.Second)
	if got := s.StopLines(); !slices.Equal(got, want) {
		t.Errorf("told notes the first poll at the grace: %q\nwant %q", got, want)
	}
}

// If StopLines went by the note alone, or hid only a done story, a story the lead then blocked or put off
// would keep its line: this goes red. The same story, its note past the grace and its PR not the
// user's to merge, gives its line while in review or ready and none once it is anything else.
func TestStopsLineGoesWithStatus(t *testing.T) {
	dir, s := stopsToldTestProject(t)
	s.Merge = stopsMergeAgent
	const slug = "told-review"
	for _, c := range []struct {
		status string
		want   bool
	}{{"review", true}, {"ready", true}, {"blocked", false}, {"later", false}, {"done", false}} {
		text := "---\nstatus: " + c.status + "\nkind: code\n---\n"
		if err := os.WriteFile(filepath.Join(dir, "board", "stories", slug+".md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		lines := s.StopLines()
		got := slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, stopsPrefix+slug+" ") })
		if got != c.want {
			t.Errorf("a %s story: a stopped: line %v, want %v, in %q", c.status, got, c.want, lines)
		}
	}
}

// If a line for a hold an --asked-file run went past read as a hold, a PR whose run then stopped with no
// other line would read as one that waits on the user's merge: red.
func TestStopsAskedLiftLines(t *testing.T) {
	dir, s := stopsToldTestProject(t)
	s.Merge = stopsMergeAgent
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	for _, line := range []string{merge.AskedMoneyLine("told-review"), merge.AskedProtectedLine("told-review", "hooks/x.sh")} {
		for outcome, want := range map[string]bool{"held: told-review costs money; the user merges it": true, line: false} {
			if err := log.Append(s.Now, stopsEventMerge, "told-review", outcome, merge.AskedField("merge it")); err != nil {
				t.Fatal(err)
			}
			if got := s.UserMerges(s.Board + "/stories/told-review.md"); got != want {
				t.Errorf("%q as the last merge line: UserMerges = %v, want %v", outcome, got, want)
			}
		}
	}
}

// If the words the user typed for merge --asked-file reached the outcome, a PR the user asked for would
// read as one that waits on the user's merge: red. Each line goes through the events writer and is read
// back from the file, and the same words written as the outcome do read so.
func TestStopsAskedWords(t *testing.T) {
	dir, s := stopsToldTestProject(t)
	s.Merge = stopsMergeAgent
	story := s.Board + "/stories/told-review.md"
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	for _, words := range []string{"the user merges it", "it waits on the user's merge", "check it by hand", "with no ticket"} {
		if err := log.Append(s.Now, "merge", "told-review", "ok", merge.AskedField(words)); err != nil {
			t.Fatal(err)
		}
		if s.UserMerges(story) {
			t.Errorf("%q in the asked field: UserMerges = true, want false", words)
		}
		if err := log.Append(s.Now, "merge", "told-review", words); err != nil {
			t.Fatal(err)
		}
		if got, want := s.UserMerges(story), stopsUserText.MatchString(words); got != want {
			t.Errorf("%q as the outcome: UserMerges = %v, want %v", words, got, want)
		}
	}
}

// If merge's line for going past the no-grant hold read as one that hands the PR to the user, a PR whose
// last merge line it is would be left off the lead's list as the user's: red. It goes through the events
// writer and is read back from the file.
func TestStopsAskedGrantLine(t *testing.T) {
	dir, s := stopsToldTestProject(t)
	s.Merge = stopsMergeAgent
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	line := merge.AskedGrantLine("told-review")
	if err := log.Append(s.Now, "merge", "told-review", line, merge.AskedField("merge it")); err != nil {
		t.Fatal(err)
	}
	if s.UserMerges(s.Board + "/stories/told-review.md") {
		t.Errorf("%q as the last merge line: UserMerges = true, want false", line)
	}
}
