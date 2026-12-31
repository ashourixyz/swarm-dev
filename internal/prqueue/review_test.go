package prqueue

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// The files under testdata/review/. record.sh says what each holds, and wrote the two expected files
// from the bash.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/prqueue/testdata/review/record.sh
const (
	reviewTestDir            = "testdata/review"
	reviewTestGh             = "gh.tsv"
	reviewTestUnits          = "units.tsv"
	reviewTestUnitsExpected  = "units.expected.tsv"
	reviewTestPasses         = "passes.tsv"
	reviewTestPassesExpected = "passes.expected.tsv"
	// reviewTestNoFile is how an expected row gives a file that is not there.
	reviewTestNoFile = "<none>"
	// reviewTestURL is what @<n> in a case stands before <n>.
	reviewTestURL = "https://github.com/o/r/pull/"
	// reviewTestKept is an item's kind for a kept story, and reviewTestCosts its costs flag for
	// costs: money.
	reviewTestKept  = "k"
	reviewTestCosts = "1"
)

// The functions a case names.
const (
	reviewFnItems      = "items"
	reviewFnShown      = "shown"
	reviewFnUnreported = "unreported"
	reviewFnWakes      = "wakes"
	reviewFnHeads      = "heads"
	reviewFnQueue      = "queue"
)

// The lead folder's files.
const (
	reviewTestSeen     = "seen"
	reviewTestGreen    = "green"
	reviewTestVerdicts = "heads"
	reviewTestHeld     = "held"
	reviewTestMerges   = "merges"
	reviewTestThreads  = "threads"
	// reviewTestThreadsHead is the head the no-thread reader gives every PR.
	reviewTestThreadsHead = "0000000000000000000000000000000000000001"
)

// reviewTestAt is a case's @<n>.
var reviewTestAt = regexp.MustCompile(`@([0-9]+)`)

// reviewTestRead is one of testdata/review's tab-separated files, its @<n> expanded, one row per line
// with want fields each.
func reviewTestRead(t *testing.T, name string, want int) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(reviewTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(reviewTestAt.ReplaceAllString(line, reviewTestURL+"$1"), "\t")
		if len(f) != want {
			t.Fatalf("%s: %d fields, want %d: %q", name, len(f), want, line)
		}
		rows = append(rows, f)
	}
	return rows
}

// reviewTestExpected is an expected file's rows by case name, each field unquoted.
func reviewTestExpected(t *testing.T, name string, want int) map[string][]string {
	t.Helper()
	rows := map[string][]string{}
	for _, r := range reviewTestRead(t, name, want) {
		vals := make([]string, len(r)-1)
		for i, f := range r[1:] {
			v, err := strconv.Unquote(`"` + f + `"`)
			if err != nil {
				t.Fatalf("%s %s: %v", name, r[0], err)
			}
			vals[i] = v
		}
		rows[r[0]] = vals
	}
	return rows
}

// reviewTestAnswers is gh.tsv's answers by key, in the form headsTestAnswers reads.
func reviewTestAnswers(t *testing.T) map[string]headsTestAnswer {
	t.Helper()
	answers := map[string]headsTestAnswer{}
	for _, r := range reviewTestRead(t, reviewTestGh, 4) {
		exit, err := strconv.Atoi(r[1])
		if err != nil {
			t.Fatal(err)
		}
		answers[r[0]] = headsTestAnswer{exit: exit, hang: r[2] == headsTestHang, out: r[3]}
	}
	return answers
}

// reviewTestDropped is dropped_lines_what, as board.sh has it.
func reviewTestDropped(what string) (bool, error) {
	return strings.HasPrefix(what, "dropped base lines: ") || strings.HasPrefix(what, "dropped base lines unchecked: "), nil
}

// reviewTestRows is the waiting_on_user record.sh gives: a kept row for each `k` item and merge_rows'
// rows for each other, with holds.
func reviewTestRows(items []string, holds string) []string {
	var rows []string
	for _, item := range items {
		f := strings.SplitN(item, ",", 4)
		kind, name, prs, costs := f[0], f[1], f[2], f[3]
		if kind == reviewTestKept {
			rows = append(rows, "  kept: "+name+" "+prs+" (not reviewed)")
			continue
		}
		c := ""
		if costs == reviewTestCosts {
			c = " (costs money)"
		}
		var held, dropped, rest string
		if holds != "" {
			nl := "\n" + holds
			for _, u := range strings.Fields(prs) {
				switch {
				case strings.Contains(nl, "\n"+u+" dropped base lines: "), strings.Contains(nl, "\n"+u+" dropped base lines unchecked: "):
					dropped += " " + u
				case strings.Contains(nl, "\n"+u+" "):
					held += " " + u
				default:
					rest += " " + u
				}
			}
		}
		if held+dropped == "" {
			rows = append(rows, "  awaiting your merge"+c+": "+name+" "+prs)
			continue
		}
		for _, r := range [][2]string{{" (protected path)", held}, {" (dropped base lines)", dropped}, {"", rest}} {
			if r[1] != "" {
				rows = append(rows, "  awaiting your merge"+c+r[0]+": "+name+r[1])
			}
		}
	}
	return rows
}

// reviewTestHolds is protected_holds over entries, the board's protected: entries, as record.sh's
// board has them: each entry's URL with urls, else `<PR URL> <what>` for each the held file, read now,
// does not make stale. No trailing newline, as $( ) gives it.
func reviewTestHolds(t *testing.T, held string, entries []string, urls bool) string {
	t.Helper()
	heads, reads := map[string]string{}, map[string]int{}
	if b, err := os.ReadFile(held); err == nil && !urls {
		for _, l := range reviewLines(b) {
			if f := strings.Fields(l); len(f) > 0 {
				heads[f[0]] = reviewTestField(f, 1)
				reads[f[0]], _ = strconv.Atoi(reviewTestField(f, 2))
			}
		}
	}
	var out []string
	for _, e := range entries {
		w := strings.Fields(e)
		if len(w) < 4 || !strings.HasPrefix(w[0], "https://") {
			continue
		}
		if urls {
			out = append(out, w[0])
			continue
		}
		at, _ := strconv.Atoi(w[2])
		if h, ok := heads[w[0]]; ok && h != w[1] && reads[w[0]] > at {
			continue
		}
		out = append(out, w[0]+" "+e[len(w[0])+len(w[1])+len(w[2])+3:])
	}
	return strings.Join(out, "\n")
}

// reviewTestField is f's field i, or "" past its end.
func reviewTestField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// reviewTestWrite makes path hold field's lines, or leaves it missing for headsTestNone.
func reviewTestWrite(t *testing.T, path, field string) {
	t.Helper()
	if field == headsTestNone {
		return
	}
	if err := os.WriteFile(path, []byte(strings.Join(headsTestList(field), "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// reviewTestFile is path's bytes, or reviewTestNoFile when it is not there.
func reviewTestFile(t *testing.T, path string) string {
	t.Helper()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return reviewTestNoFile
	}
	return headsTestFile(t, path)
}

// reviewTestDeps is a ReviewDeps over a lead folder dir, whose gh answers from answers and logs to
// calls, with the merge setting and the items and protected: entries of a passes.tsv row.
func reviewTestDeps(t *testing.T, dir string, answers map[string]headsTestAnswer, calls *strings.Builder,
	mergeSetting, items, protected string) ReviewDeps {
	t.Helper()
	pin := time.Unix(headsTestPinEpoch, 0)
	held := filepath.Join(dir, reviewTestHeld)
	entries := headsTestList(protected)
	return ReviewDeps{
		Heads: HeadsDeps{
			Host: headsTestHost{answers: answers, calls: calls}, Store: store.Files{},
			Now: func() time.Time { return pin }, Wait: headsTestWait,
			Merges: filepath.Join(dir, reviewTestMerges), Green: filepath.Join(dir, reviewTestGreen), Held: held,
			Gate: merge.Deps{Getenv: func(string) string { return "" }, Now: func() time.Time { return pin },
				Sleep: func(time.Duration) {}},
		},
		Merge: mergeSetting,
		Waiting: func(holds string, _ bool) ([]string, error) {
			return reviewTestRows(headsTestList(items), holds), nil
		},
		DroppedWhat: reviewTestDropped,
		Holds:       func() (string, error) { return reviewTestHolds(t, held, entries, false), nil },
		Seen:        filepath.Join(dir, reviewTestSeen),
		Verdicts:    filepath.Join(dir, reviewTestVerdicts),
		// The bash these cases were recorded from read no thread: every PR has none open.
		Threads:     func(string) (review.Threads, error) { return review.Threads{Head: reviewTestThreadsHead}, nil },
		ThreadsFile: filepath.Join(dir, reviewTestThreads),
	}
}

// reviewTestLines is lines as bash prints them, each with a newline.
func reviewTestLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// If a row held for a required review were dropped as a plain one under merge = agent, or its line named
// the hold as a path or gave another exit, the lead would not know the user must merge it: red here.
func TestReviewRequiredHold(t *testing.T) {
	const pr = "https://github.com/o/r/pull/"
	items, err := ReviewItems(ReviewDeps{Merge: "agent", Waiting: func(string, bool) ([]string, error) {
		return []string{"  awaiting your merge (review required): s1 " + pr + "1", "  awaiting your merge (costs money) (review required): s2 " + pr + "2",
			"  awaiting your merge: s3 " + pr + "3"}, nil
	}}, "", false)
	if want := []string{"p merge: s1 " + pr + "1", "p merge: s2 " + pr + "2"}; err != nil || !slices.Equal(items, want) {
		t.Errorf("ReviewItems = %q, %v, want %q", items, err, want)
	}
	line := "merge: s " + pr + "1 " + pr + "2"
	got, err := MergeShown(ReviewTagHeld, line, pr+"1 the repo requires an approving review\n"+pr+"2 bin/x.sh", reviewTestDropped)
	if want := line + " (held: changes bin/x.sh; the repo requires an approving review; exit: the user merges it)"; err != nil || got != want {
		t.Errorf("MergeShown = %q, %v, want %q", got, err, want)
	}
}

// TestReviewUnitsAgainstBash runs each units.tsv case through review.go and checks what it gives
// against the bash's row in units.expected.tsv. If a rule drifts from its bash, its row goes red: a tag
// read from the wrong row kind (items-human-each-tag), a plain item kept under merge = agent or a held
// one dropped (items-agent-drops-plain), a kept or other row misread (items-kept-and-others); a held
// line's why, path or exit missed, doubled, put in the wrong order or given the wrong text (shown-*); a
// seen URL reported again (unreported-*); an unread item waking with its line not in the seen file, or
// a red one waking (wakes-*).
func TestReviewUnitsAgainstBash(t *testing.T) {
	want := reviewTestExpected(t, reviewTestUnitsExpected, 3)
	for _, c := range reviewTestRead(t, reviewTestUnits, 5) {
		name, fn, a1, a2, a3 := c[0], c[1], c[2], c[3], c[4]
		exp, ok := want[name]
		if !ok {
			t.Errorf("%s: no row in %s", name, reviewTestUnitsExpected)
			continue
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			d := ReviewDeps{Heads: HeadsDeps{Store: store.Files{}}, Seen: filepath.Join(dir, reviewTestSeen)}
			out, wakes := "", true
			switch fn {
			case reviewFnItems:
				d.Merge = a1
				d.Waiting = func(string, bool) ([]string, error) { return headsTestList(a2), nil }
				items, err := ReviewItems(d, "", false)
				if err != nil {
					t.Fatal(err)
				}
				out = reviewTestLines(items)
			case reviewFnShown:
				shown, err := MergeShown(a1, a2, strings.Join(headsTestList(a3), "\n"), reviewTestDropped)
				if err != nil {
					t.Fatal(err)
				}
				out = shown + "\n"
			case reviewFnUnreported:
				out = Unreported(a1, headsTestList(a2))
			case reviewFnWakes:
				reviewTestWrite(t, d.Seen, a3)
				wakes = HeadWakes(d, a1, a2)
			default:
				t.Fatalf("no function %s", fn)
			}
			if out != exp[0] {
				t.Errorf("out:\n got %q\nwant %q", out, exp[0])
			}
			if bashWakes := exp[1] == "0"; wakes != bashWakes {
				t.Errorf("wakes: got %v, the bash's status %s", wakes, exp[1])
			}
		})
	}
}

// TestReviewPassesAgainstBash runs each passes.tsv case, a heads pass (Heads) or the queue's review
// lines (ReviewLines), in a lead folder of its own, and checks every output against the bash's row in
// passes.expected.tsv: what it printed, the verdicts, green and held files after it, the folder's other
// files, and every gh call with its arguments in order. If a rule drifts from its bash, its rows go
// red: a verdict wrong for a green, red, unread or empty row (heads-verdicts); a plain item judged under
// merge = agent (*-agent-drops-plain); a held PR reported under both a story and its epic, or not
// reported again under the epic when the story's row was red (*-held-*); a cached head
// not re-read before a wake, re-read when its line is in the seen file, or kept in the green file once
// the re-read found it red (heads-cached-*); the green file keeping a PR that left review or losing one
// a red PR before it hid (heads-green-fold); the holds read before the held file is written, so a hold
// the builder pushed past still holds (heads-holds-after-held); a verdict kept for an item that left
// review, or a file made where there was none (queue-*).
func TestReviewPassesAgainstBash(t *testing.T) {
	headsTestNoSettings(t)
	answers := reviewTestAnswers(t)
	want := reviewTestExpected(t, reviewTestPassesExpected, 8)
	for _, c := range reviewTestRead(t, reviewTestPasses, 9) {
		name, fn, mergeSetting, items, protected := c[0], c[1], c[2], c[3], c[4]
		held, green, seen, verdicts := c[5], c[6], c[7], c[8]
		exp, ok := want[name]
		if !ok {
			t.Errorf("%s: no row in %s", name, reviewTestPassesExpected)
			continue
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			calls := &strings.Builder{}
			d := reviewTestDeps(t, dir, answers, calls, mergeSetting, items, protected)
			reviewTestWrite(t, d.Heads.Held, held)
			reviewTestWrite(t, d.Heads.Green, green)
			reviewTestWrite(t, d.Seen, seen)
			reviewTestWrite(t, d.Verdicts, verdicts)
			var out string
			switch fn {
			case reviewFnHeads:
				urls := reviewTestHolds(t, d.Heads.Held, headsTestList(protected), true)
				var holdURLs []string
				if urls != "" {
					holdURLs = strings.Split(urls, "\n")
				}
				if err := Heads(d, holdURLs); err != nil {
					t.Fatal(err)
				}
			case reviewFnQueue:
				holds := reviewTestHolds(t, d.Heads.Held, headsTestList(protected), false)
				lines, err := ReviewLines(d, holds)
				if err != nil {
					t.Fatal(err)
				}
				out = reviewTestLines(lines)
			default:
				t.Fatalf("no function %s", fn)
			}
			got := []string{out, "0", reviewTestFile(t, d.Verdicts), reviewTestFile(t, d.Heads.Green),
				reviewTestFile(t, d.Heads.Held), reviewTestLeft(t, dir), calls.String()}
			for i, f := range []string{"out", "rc", "verdicts", "green", "held", "leftover", "calls"} {
				if got[i] != exp[i] {
					t.Errorf("%s:\n got %q\nwant %q", f, got[i], exp[i])
				}
			}
		})
	}
}

// reviewTestLeft is the names of dir's files but the four the expected rows give, one a line.
func reviewTestLeft(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, e := range entries {
		switch e.Name() {
		case reviewTestSeen, reviewTestGreen, reviewTestVerdicts, reviewTestHeld, reviewTestThreads:
		default:
			left = append(left, e.Name())
		}
	}
	return strings.Join(left, "\n")
}

// reviewTestHoldsCase is TestReviewFailedReadKeepsFiles' case for a failed holds read.
const reviewTestHoldsCase = "holds"

// errReviewTestFailed is the error a failing read returns in the fail-closed tests.
var errReviewTestFailed = errors.New("the read failed")

// TestReviewFailedReadKeepsFiles checks a failed read of waiting_on_user, the holds or dropped_lines_what
// gives Heads and ReviewLines an error and leaves the verdicts and green files as the last good pass
// left them. bash reads no status of these, so a failed read there empties the queue's merge: lines
// until the next pass. If Heads or ReviewLines weighed what a failed read gave, a row goes red with
// the verdicts or green file emptied, or no error.
func TestReviewFailedReadKeepsFiles(t *testing.T) {
	headsTestNoSettings(t)
	verdicts := "green merge: s1 " + reviewTestURL + "1\n"
	green := reviewTestURL + "1 0000000000000000000000000000000000000001\n"
	protected := reviewTestURL + "1 0000000000000000000000000000000000000001 100 bin/x.sh"
	for _, c := range []struct {
		name string
		fail func(d *ReviewDeps)
	}{
		{"waiting", func(d *ReviewDeps) {
			d.Waiting = func(string, bool) ([]string, error) { return nil, errReviewTestFailed }
		}},
		{reviewTestHoldsCase, func(d *ReviewDeps) { d.Holds = func() (string, error) { return "", errReviewTestFailed } }},
		{"dropped", func(d *ReviewDeps) { d.DroppedWhat = func(string) (bool, error) { return false, errReviewTestFailed } }},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			d := reviewTestDeps(t, dir, reviewTestAnswers(t), &strings.Builder{}, reviewHuman, "r,s1,"+reviewTestURL+"1,0", protected)
			c.fail(&d)
			for _, f := range []struct{ path, data string }{{d.Verdicts, verdicts}, {d.Heads.Green, green}} {
				if err := os.WriteFile(f.path, []byte(f.data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := Heads(d, nil); !errors.Is(err, errReviewTestFailed) {
				t.Errorf("Heads: got error %v, want %v", err, errReviewTestFailed)
			}
			// ReviewLines takes the holds the queue read, so only the other two reads reach it.
			if c.name != reviewTestHoldsCase {
				holds := reviewTestHolds(t, d.Heads.Held, []string{protected}, false)
				if lines, err := ReviewLines(d, holds); !errors.Is(err, errReviewTestFailed) || lines != nil {
					t.Errorf("ReviewLines: got %q and error %v, want no line and %v", lines, err, errReviewTestFailed)
				}
			}
			if got := headsTestFile(t, d.Verdicts); got != verdicts {
				t.Errorf("verdicts file: got %q, want %q", got, verdicts)
			}
			if got := headsTestFile(t, d.Heads.Green); got != green {
				t.Errorf("green file: got %q, want %q", got, green)
			}
		})
	}
}

// reviewTestOverlapStore is one store two runs share. The first Rename onto target runs other, the
// second run, to its end before that Rename lands: so the second starts after the first has made its
// temp files and written the one for target, and ends first, as a wait --lead that a newer one stopped
// can leave its pass running beside the newer one's.
type reviewTestOverlapStore struct {
	store.Files
	target string
	other  func()
	ran    *bool
}

// Rename runs other first, once, when newpath is target.
func (s reviewTestOverlapStore) Rename(oldpath, newpath string) error {
	if newpath == s.target && !*s.ran {
		*s.ran = true
		s.other()
	}
	return s.Files.Rename(oldpath, newpath)
}

// reviewTestFolder is dir's files and what each holds, one "<name>: <bytes>" a line, in name order.
func reviewTestFolder(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Name() + ": " + strconv.Quote(headsTestFile(t, filepath.Join(dir, e.Name()))) + "\n")
	}
	return b.String()
}

// reviewTestPassCase is passes.tsv's case name, its lead folder written to a new folder, and its deps
// there.
func reviewTestPassCase(t *testing.T, name string) (ReviewDeps, []string) {
	t.Helper()
	for _, c := range reviewTestRead(t, reviewTestPasses, 9) {
		if c[0] != name {
			continue
		}
		d := reviewTestDeps(t, t.TempDir(), reviewTestAnswers(t), &strings.Builder{}, c[2], c[3], c[4])
		reviewTestWrite(t, d.Heads.Held, c[5])
		reviewTestWrite(t, d.Heads.Green, c[6])
		reviewTestWrite(t, d.Seen, c[7])
		reviewTestWrite(t, d.Verdicts, c[8])
		return d, headsTestList(c[4])
	}
	t.Fatalf("no case %s in %s", name, reviewTestPasses)
	return ReviewDeps{}, nil
}

// reviewTestOverlapHeads is the case TestHeadsOverlap runs: it writes the held, verdicts, threads and
// green files, each with lines.
const reviewTestOverlapHeads = "heads-held-story-and-epic"

// reviewTestFiles names the lead folder's files after a heads pass, for the folder checks.
const reviewTestFiles = "green heads held threads"

// reviewTestNames is dir's file names, space-joined, in name order.
func reviewTestNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// TestHeadsOverlap runs two heads passes on one store and one lead folder, the second starting once
// the first has made its file of green heads and written its verdicts' temp file, and ending first.
// Both must return nil and leave the folder as one pass alone leaves it: the green, verdicts, held and
// threads files byte for byte, and no temp file. If the pass kept its green heads in a file of a fixed
// name (green.new), the second pass removes the first's and the first fails at its Remove; if it wrote
// the verdicts through one of a fixed name, the first fails at its Rename. Either way this goes red.
func TestHeadsOverlap(t *testing.T) {
	headsTestNoSettings(t)
	alone, protected := reviewTestPassCase(t, reviewTestOverlapHeads)
	dir := filepath.Dir(alone.Verdicts)
	urls := strings.Split(reviewTestHolds(t, alone.Heads.Held, protected, true), "\n")
	if err := Heads(alone, urls); err != nil {
		t.Fatal(err)
	}
	if got := reviewTestNames(t, dir); got != reviewTestFiles {
		t.Errorf("one pass left %q in its folder, want %q", got, reviewTestFiles)
	}
	first, _ := reviewTestPassCase(t, reviewTestOverlapHeads)
	second := first
	var secondErr error
	ran := false
	st := reviewTestOverlapStore{target: first.Verdicts, ran: &ran, other: func() { secondErr = Heads(second, urls) }}
	first.Heads.Store, second.Heads.Store = st, st
	if err := Heads(first, urls); err != nil {
		t.Errorf("the first pass: %v", err)
	}
	if !ran || secondErr != nil {
		t.Errorf("the second pass: ran %v, error %v", ran, secondErr)
	}
	if got, want := reviewTestFolder(t, filepath.Dir(first.Verdicts)), reviewTestFolder(t, dir); got != want {
		t.Errorf("two passes left:\n%s\none pass alone leaves:\n%s", got, want)
	}
}

// TestReviewLinesOverlap runs two of the queue's review loops on one store and one lead folder, the
// second rewriting the verdicts file while the first's temp file for it is there, and ending first.
// Both must give the lines and the verdicts file one alone gives, with no temp file left. If
// ReviewLines wrote through a temp file of a fixed name, the second renames the first's away and the
// first fails at its Rename, and this goes red.
func TestReviewLinesOverlap(t *testing.T) {
	headsTestNoSettings(t)
	const name = "queue-verdicts"
	alone, protected := reviewTestPassCase(t, name)
	dir := filepath.Dir(alone.Verdicts)
	before := reviewTestNames(t, dir)
	holds := reviewTestHolds(t, alone.Heads.Held, protected, false)
	want, err := ReviewLines(alone, holds)
	if err != nil {
		t.Fatal(err)
	}
	if got := reviewTestNames(t, dir); got != before {
		t.Errorf("one loop left %q in its folder, want %q", got, before)
	}
	first, _ := reviewTestPassCase(t, name)
	second := first
	var secondLines []string
	var secondErr error
	ran := false
	st := reviewTestOverlapStore{target: first.Verdicts, ran: &ran, other: func() { secondLines, secondErr = ReviewLines(second, holds) }}
	first.Heads.Store, second.Heads.Store = st, st
	lines, err := ReviewLines(first, holds)
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("the first loop: %q, error %v; want %q", lines, err, want)
	}
	if !ran || secondErr != nil || !slices.Equal(secondLines, want) {
		t.Errorf("the second loop: ran %v, %q, error %v; want %q", ran, secondLines, secondErr, want)
	}
	if got, want := reviewTestFolder(t, filepath.Dir(first.Verdicts)), reviewTestFolder(t, dir); got != want {
		t.Errorf("two loops left:\n%s\none alone leaves:\n%s", got, want)
	}
}

// reviewTestChecks4 is gh.tsv's key for PR 4's check runs, whose read fails.
const reviewTestChecks4 = "repos/o/r/commits/0000000000000000000000000000000000000004/check-runs?per_page=100"

// reviewTestQueue is a heads pass and then the queue's review lines over d.
func reviewTestQueue(t *testing.T, d ReviewDeps) []string {
	t.Helper()
	if err := Heads(d, nil); err != nil {
		t.Fatal(err)
	}
	lines, err := ReviewLines(d, "")
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

// A review item whose head the heads pass cannot read on its first read printed nothing anywhere, so
// the lead never heard that gh failed. If the queue stopped printing the unread: line for it, its
// first step goes red; if it printed it once the head read green, or dropped the item's merge: line
// for it then, its last step does.
func TestReviewLinesUnreadOnAFirstFailedRead(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	answers := reviewTestAnswers(t)
	d := reviewTestDeps(t, dir, answers, &strings.Builder{}, reviewHuman, "r,s3,"+reviewTestURL+"4,0", headsTestNone)
	unread := reviewUnreadLine + "s3 " + reviewTestURL + "4" + reviewUnreadExit
	if got := reviewTestQueue(t, d); !slices.Equal(got, []string{unread}) {
		t.Fatalf("first pass, gh failing: got %q, want %q", got, []string{unread})
	}
	// wait --lead's Fold saves what it printed as seen, which keeps the next poll's same line from waking
	// anyone; the item keeps its verdict.
	reviewTestWrite(t, d.Seen, unread)
	if got := reviewTestQueue(t, d); !slices.Equal(got, []string{unread}) {
		t.Errorf("next poll, gh failing: got %q, want the same line %q", got, []string{unread})
	}
	if got, want := headsTestFile(t, d.Verdicts), "unread merge: s3 "+reviewTestURL+"4\n"; got != want {
		t.Errorf("verdicts after the next poll: got %q, want %q", got, want)
	}
	answers[reviewTestChecks4] = answers[strings.ReplaceAll(reviewTestChecks4, "0004", "0001")]
	merge := "merge: s3 " + reviewTestURL + "4"
	if got := reviewTestQueue(t, d); !slices.Equal(got, []string{merge}) {
		t.Errorf("a pass that reads the head green: got %q, want %q", got, []string{merge})
	}
}

// An unread item whose merge: line the seen file holds keeps that line, as the lead has it already. If
// the unread: line stood in for it, the lead would be woken for a PR it was told of, and this goes red.
func TestReviewLinesUnreadKeepsASeenMergeLine(t *testing.T) {
	dir := t.TempDir()
	merge := "merge: s3 " + reviewTestURL + "4"
	d := reviewTestDeps(t, dir, nil, &strings.Builder{}, reviewHuman, "r,s3,"+reviewTestURL+"4,0", headsTestNone)
	reviewTestWrite(t, d.Seen, merge)
	reviewTestWrite(t, d.Verdicts, "unread "+merge)
	lines, err := ReviewLines(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(lines, []string{merge}) {
		t.Errorf("got %q, want only %q", lines, []string{merge})
	}
}

// A PR held for a protected path that a story and its epic both list is reported once, on the
// story's line. If an unread one were not counted as reported, its epic's row would read it again in
// the heads pass and print a second unread: line for one failed read, and this goes red.
func TestReviewLinesUnreadHeldPRReportedOnce(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	calls := &strings.Builder{}
	protected := reviewTestURL + "4 0000000000000000000000000000000000000004 100 bin/x.sh"
	items := "r,s1," + reviewTestURL + "4,0|r,epic e1," + reviewTestURL + "4,0"
	d := reviewTestDeps(t, dir, reviewTestAnswers(t), calls, reviewHuman, items, protected)
	if err := Heads(d, []string{reviewTestURL + "4"}); err != nil {
		t.Fatal(err)
	}
	lines, err := ReviewLines(d, reviewTestHolds(t, d.Heads.Held, []string{protected}, false))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{reviewUnreadLine + "s1 " + reviewTestURL + "4" + reviewUnreadExit}; !slices.Equal(lines, want) {
		t.Errorf("got %q, want %q", lines, want)
	}
	if n := strings.Count(calls.String(), "check-runs"); n != 1 {
		t.Errorf("PR 4's CI read %d times in the heads pass, want once:\n%s", n, calls)
	}
}
