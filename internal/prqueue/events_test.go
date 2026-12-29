package prqueue

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The files under testdata/events/. record.sh says what each holds, and wrote the .want files from
// the bash.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/prqueue/testdata/events/record.sh
const (
	eventsTestDir        = "testdata/events"
	eventsTestCases      = "events.tsv"
	eventsTestWant       = "events.want"
	eventsTestMerged     = "merged.tsv"
	eventsTestMergedWant = "merged.want"
	// eventsTestNone is a field with no file, story or slug.
	eventsTestNone = "-"
	// eventsTestNoPRs is a story value that gives the story no prs: line.
	eventsTestNoPRs = "~"
	// eventsTestInode stands for the log's inode in a recorded offset file.
	eventsTestInode = "INODE"
)

// eventsTestRows reads a testdata/events file's rows, each split at its tabs.
func eventsTestRows(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(eventsTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		rows = append(rows, strings.Split(sc.Text(), "\t"))
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return rows
}

// eventsTestUnquote reads a Go-quoted field written without its quotes.
func eventsTestUnquote(t *testing.T, v string) string {
	t.Helper()
	s, err := strconv.Unquote(`"` + v + `"`)
	if err != nil {
		t.Fatalf("unquote %q: %v", v, err)
	}
	return s
}

// eventsTestQuote is record.sh's q: s Go-quoted without its quotes.
func eventsTestQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`, "\r", `\r`)
	return r.Replace(s)
}

// eventsTestWorld is one case's files: the log and the lead folder, as record.sh lays them out.
type eventsTestWorld struct {
	t    *testing.T
	deps EventsDeps
	lead string
	// last is the log's inode after the last step that wrote it, "" before one.
	last string
}

func newEventsTestWorld(t *testing.T) *eventsTestWorld {
	t.Helper()
	dir := t.TempDir()
	lead := filepath.Join(dir, "lead")
	if err := os.Mkdir(lead, 0o700); err != nil {
		t.Fatal(err)
	}
	return &eventsTestWorld{t: t, lead: lead, deps: EventsDeps{
		Store:  store.Files{},
		Log:    filepath.Join(dir, "events.tsv"),
		At:     filepath.Join(lead, "events-at"),
		Merges: filepath.Join(lead, "merges"),
	}}
}

// write makes path hold text, failing the test when it cannot.
func (w *eventsTestWorld) write(path, text string, flag int) {
	w.t.Helper()
	f, err := os.OpenFile(path, flag, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		w.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		w.t.Fatal(err)
	}
}

// replace renames a new file holding text over the log, which gives the log a new inode.
func (w *eventsTestWorld) replace(text string) {
	w.t.Helper()
	w.write(w.deps.Log+".new", text, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	if err := os.Rename(w.deps.Log+".new", w.deps.Log); err != nil {
		w.t.Fatal(err)
	}
}

// step runs one of record.sh's steps, and gives an e step's row as events.want has it, from rc on.
func (w *eventsTestWorld) step(step string) []string {
	w.t.Helper()
	kind, text, _ := strings.Cut(step, ":")
	text = eventsTestUnquote(w.t, text)
	var row []string
	switch kind {
	case "w":
		w.write(w.deps.Log, text, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	case "a":
		w.write(w.deps.Log, text, os.O_CREATE|os.O_APPEND|os.O_WRONLY)
	case "r":
		w.replace(text)
	case "t":
		w.write(w.deps.At, text, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	case "x":
		if err := os.Remove(w.deps.Log); err != nil {
			w.t.Fatal(err)
		}
	case "d":
		if err := os.RemoveAll(w.lead); err != nil {
			w.t.Fatal(err)
		}
	case "e":
		rc, err := Events(w.deps)
		if (rc == EventsFailed) != (err != nil) {
			w.t.Errorf("Events = %d, %v: an error comes only with EventsFailed", rc, err)
		}
		at := w.file(w.deps.At)
		if w.last != "" {
			at = strings.Replace(at, " "+w.last+`\n`, " "+eventsTestInode+`\n`, 1)
		}
		row = []string{strconv.Itoa(rc), at, w.file(w.deps.Merges)}
	default:
		w.t.Fatalf("unknown step %q", step)
	}
	if n, err := (store.Files{}).Inode(w.deps.Log); err == nil {
		w.last = strconv.FormatUint(n, 10)
	}
	return row
}

// file is path's bytes Go-quoted, or - when it is not there.
func (w *eventsTestWorld) file(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return eventsTestNone
	}
	return eventsTestQuote(string(b))
}

// TestEventsRecorded runs each case of events.tsv and checks each poll against what lead_events gave
// for it in events.want: its code, the offset file and the merges file. If Events folded a partial last
// line or counted it in the offset, folded a shrunk or replaced log from the saved offset, or folded
// a merge line of the wrong outcome, a row here goes red.
func TestEventsRecorded(t *testing.T) {
	want := map[string][]string{}
	for _, row := range eventsTestRows(t, eventsTestWant) {
		want[row[0]+"/"+row[1]] = row[2:]
	}
	cases := eventsTestRows(t, eventsTestCases)
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	polls := 0
	for _, c := range cases {
		t.Run(c[0], func(t *testing.T) {
			w := newEventsTestWorld(t)
			for i, step := range strings.Split(c[1], "|") {
				got := w.step(step)
				if got == nil {
					continue
				}
				polls++
				key := c[0] + "/" + strconv.Itoa(i)
				if strings.Join(got, "\t") != strings.Join(want[key], "\t") {
					t.Errorf("poll %s = %q; bash gave %q", key, got, want[key])
				}
			}
		})
	}
	if polls != len(want) {
		t.Errorf("ran %d polls; events.want has %d", polls, len(want))
	}
}

// TestMergedRecorded runs each case of merged.tsv and checks Merged against what lead_merged printed
// for it in merged.want, sorted. If Merged counted one merged PR of two as the story's merge, kept a
// merge across a later build start, read a slug with a slash, or matched a slug or URL by its prefix,
// a row here goes red.
func TestMergedRecorded(t *testing.T) {
	want := map[string]string{}
	for _, row := range eventsTestRows(t, eventsTestMergedWant) {
		want[row[0]] = row[1]
	}
	cases := eventsTestRows(t, eventsTestMerged)
	if len(cases) != len(want) || len(cases) == 0 {
		t.Fatalf("%d cases, %d recorded", len(cases), len(want))
	}
	for _, c := range cases {
		t.Run(c[0], func(t *testing.T) {
			dir := t.TempDir()
			board := filepath.Join(dir, "board")
			merges := filepath.Join(dir, "merges")
			if c[1] != eventsTestNone {
				eventsTestWrite(t, merges, eventsTestUnquote(t, c[1]))
			}
			if c[2] != eventsTestNone {
				for _, st := range strings.Split(c[2], ";") {
					slug, v, _ := strings.Cut(st, "=")
					text := "---\nprs: " + v + "\n---\n"
					if v == eventsTestNoPRs {
						text = "---\nstatus: ready\n---\n"
					}
					eventsTestWrite(t, filepath.Join(board, "stories", slug+".md"), text)
				}
			}
			var slugs []string
			if c[3] != eventsTestNone {
				slugs = strings.Split(c[3], "|")
			}
			r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: dir}
			got, err := Merged(r, merges, slugs)
			if err != nil {
				t.Errorf("Merged: %v", err)
			}
			sort.Strings(got)
			if strings.Join(got, "|") != want[c[0]] {
				t.Errorf("Merged = %q; bash gave %q", got, want[c[0]])
			}
		})
	}
}

// eventsTestWrite makes path, and the folders above it, hold text.
func eventsTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// eventsTestSpy is the real store, logging the offset of each ReadFrom of the log and failing any
// other read of it, so a poll that reads the log any other way goes red. Its swap, when set, runs
// once inside the next ReadFrom, after the read: a log replaced between the two inode reads.
type eventsTestSpy struct {
	store.Files
	log     string
	offsets *[]int64
	swap    *func()
}

var errEventsTestWholeRead = errors.New("the log was read whole")

func (s eventsTestSpy) ReadFrom(path string, offset int64) ([]byte, error) {
	if path == s.log {
		*s.offsets = append(*s.offsets, offset)
	}
	b, err := s.Files.ReadFrom(path, offset)
	if f := *s.swap; f != nil {
		*s.swap = nil
		f()
	}
	return b, err
}

func (s eventsTestSpy) ReadFile(path string) ([]byte, error) {
	if path == s.log {
		return nil, errEventsTestWholeRead
	}
	return s.Files.ReadFile(path)
}

func (s eventsTestSpy) ReadTail(path string, n int64) ([]byte, int64, error) {
	if path == s.log {
		return nil, 0, errEventsTestWholeRead
	}
	return s.Files.ReadTail(path, n)
}

// newEventsTestSpy is a world whose store is a spy, and the spy's offsets and swap.
func newEventsTestSpy(t *testing.T) (*eventsTestWorld, *[]int64, *func()) {
	w := newEventsTestWorld(t)
	offsets, swap := &[]int64{}, new(func())
	w.deps.Store = eventsTestSpy{log: w.deps.Log, offsets: offsets, swap: swap}
	return w, offsets, swap
}

// eventsTestPoll runs Events and checks its code.
func eventsTestPoll(t *testing.T, w *eventsTestWorld, want int) {
	t.Helper()
	if rc, err := Events(w.deps); rc != want || err != nil {
		t.Fatalf("Events = %d, %v; want %d", rc, err, want)
	}
}

const (
	eventsTestStart = "2026-12-01T00:00:01Z\tstory\tfoo\tbuild\tok\n"
	eventsTestMerge = "2026-12-01T00:00:02Z\tmerge\tfoo\tx\tok\n"
)

// TestEventsReadsFromSavedOffset: a poll after an append reads the log from the offset the last poll
// saved, and no byte before it, and a poll of an unchanged log reads from its end and folds nothing.
// If Events read the log whole, or from 0, the spy goes red.
func TestEventsReadsFromSavedOffset(t *testing.T) {
	w, offsets, _ := newEventsTestSpy(t)
	w.step("w:" + eventsTestQuote(eventsTestStart))
	eventsTestPoll(t, w, EventsNone)
	w.step("a:" + eventsTestQuote(eventsTestMerge))
	eventsTestPoll(t, w, EventsMerge)
	eventsTestPoll(t, w, EventsNone)
	end := int64(len(eventsTestStart + eventsTestMerge))
	want := []int64{0, int64(len(eventsTestStart)), end}
	if eventsTestInts(*offsets) != eventsTestInts(want) {
		t.Errorf("ReadFrom offsets = %v; want %v", *offsets, want)
	}
	if got := w.file(w.deps.Merges); got != eventsTestQuote("S\t2026-12-01T00:00:01Z\tfoo\nM\t2026-12-01T00:00:02Z\tfoo\n") {
		t.Errorf("merges = %s", got)
	}
}

// eventsTestInts is the numbers, space-joined.
func eventsTestInts(n []int64) string {
	s := make([]string, len(n))
	for i, v := range n {
		s[i] = strconv.FormatInt(v, 10)
	}
	return strings.Join(s, " ")
}

// TestEventsReplacedMidRead: a log replaced between the two inode reads folds nothing and leaves both
// files as they were, and the next poll folds the new log from its start. If Events skipped the second
// inode read, that poll would fold the old log's merge line, which the new log may not hold, and say
// a merge happened.
func TestEventsReplacedMidRead(t *testing.T) {
	w, offsets, swap := newEventsTestSpy(t)
	w.step("w:" + eventsTestQuote(eventsTestStart))
	eventsTestPoll(t, w, EventsNone)
	at, merges := w.file(w.deps.At), w.file(w.deps.Merges)
	w.step("a:" + eventsTestQuote(eventsTestMerge))
	*swap = func() { w.replace(eventsTestMerge) }
	eventsTestPoll(t, w, EventsNone)
	if got := w.file(w.deps.At); got != at {
		t.Errorf("offset file = %s; want it kept, %s", got, at)
	}
	if got := w.file(w.deps.Merges); got != merges {
		t.Errorf("merges = %s; want it kept, %s", got, merges)
	}
	eventsTestPoll(t, w, EventsMerge)
	if got := (*offsets)[len(*offsets)-1]; got != 0 {
		t.Errorf("the poll after the replace read from %d; want 0", got)
	}
	if got := w.file(w.deps.Merges); got != eventsTestQuote("M\t2026-12-01T00:00:02Z\tfoo\n") {
		t.Errorf("merges = %s; want the new log's merge alone", got)
	}
}

// TestEventsMergesNotAFile: a poll that adds no line to a merges file that is now a folder fails with
// EventsFailed and keeps the offset file, as perl's >> open fails. If Events took the folder as a
// merges file, it would save the new offset and the next poll would lose the lines it skipped.
func TestEventsMergesNotAFile(t *testing.T) {
	w := newEventsTestWorld(t)
	w.step("w:" + eventsTestQuote(eventsTestStart))
	eventsTestPoll(t, w, EventsNone)
	at := w.file(w.deps.At)
	if err := os.Remove(w.deps.Merges); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.deps.Merges, 0o700); err != nil {
		t.Fatal(err)
	}
	w.step("a:" + eventsTestQuote("2026-12-01T00:00:02Z\treview\tfoo\tx\tok\n"))
	if rc, err := Events(w.deps); rc != EventsFailed || !errors.Is(err, errEventsNotFile) {
		t.Errorf("Events = %d, %v; want %d and errEventsNotFile", rc, err, EventsFailed)
	}
	if got := w.file(w.deps.At); got != at {
		t.Errorf("offset file = %s; want it kept, %s", got, at)
	}
}
