package prqueue

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The files under testdata/heads/. record.sh says what each holds, and wrote expected.tsv from the
// bash.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/prqueue/testdata/heads/record.sh
// hg-no-workflow-run came after it: its row is what heads.go gives, checked by hand against the same rule
// the bash test wait_lead_review held.
const (
	headsTestDir      = "testdata/heads"
	headsTestGh       = "gh.tsv"
	headsTestCases    = "cases.tsv"
	headsTestExpected = "expected.tsv"
	// headsTestNone is a list field with no item.
	headsTestNone = "-"
	// headsTestHang is a gh.tsv mode: the call runs until its context ends.
	headsTestHang = "hang"
	// headsTestPinEpoch is record.sh's pinned instant, 2026-12-12T09:00:00Z.
	headsTestPinEpoch = 1797066000
	// headsTestWait is record.sh's LEAD_PRS_WAIT.
	headsTestWait = time.Second
	// headsTestSettingPrefix starts the name of each of swarm.sh's settings in the environment.
	headsTestSettingPrefix = "SWARM_"
	// headsTestLockExt ends a poll cache lock's name.
	headsTestLockExt = ".lock"
	// headsTestCacheAge is the poll cache's max age in TestHeadsGateLockWaitEnds: how long a lock wait
	// lasts with nothing to end it.
	headsTestCacheAge = 60 * time.Second
	// headsTestBound is how long TestHeadsGateLockWaitEnds waits for HeadsGreen: well past
	// headsTestWait on a loaded machine, well short of headsTestCacheAge.
	headsTestBound = 20 * time.Second
)

// The functions a case names.
const (
	headsFnPRHead = "pr_head"
	headsFnGreen  = "heads_green"
	headsFnHeld   = "held_heads"
)

// headsTestAnswer is one gh.tsv row's answer.
type headsTestAnswer struct {
	exit int
	hang bool
	// late answers only once the call's context has ended, as a gh that answers just as its wait runs
	// out: no gh.tsv row has it.
	late bool
	out  string
}

// headsTestHost is a code host that answers from gh.tsv, as record.sh's gh does, and logs each call's
// arguments, tab-joined.
type headsTestHost struct {
	answers map[string]headsTestAnswer
	calls   *strings.Builder
}

// Run answers one gh call.
func (h headsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls.WriteString(strings.Join(args, "\t") + "\n")
	key := args[len(args)-1]
	if args[0] == "pr" {
		key = "pr/" + args[4] + "/" + args[2]
	}
	a, ok := h.answers[key]
	if !ok {
		return iface.GhResult{Stderr: []byte("gh: Not Found (HTTP 404)\n"), Exit: 1}
	}
	if a.hang || a.late {
		<-ctx.Done()
	}
	if a.hang {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	res := iface.GhResult{Exit: a.exit}
	if a.out != "" {
		res.Stdout = []byte(a.out + "\n")
	}
	if a.exit != 0 {
		res.Stderr = []byte("gh: boom\n")
	}
	return res
}

// headsTestNoSettings empties every SWARM_ variable for the test, so no setting of the shell that ran
// go test reaches ci_gate: a poll cache it names would answer the reads.
func headsTestNoSettings(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, headsTestSettingPrefix) {
			t.Setenv(k, "")
		}
	}
}

// headsTestRead is a testdata file's tab-separated rows, each with want fields.
func headsTestRead(t *testing.T, name string, want int) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(headsTestDir, name))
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

// headsTestAnswers is gh.tsv's answers by key.
func headsTestAnswers(t *testing.T) map[string]headsTestAnswer {
	t.Helper()
	answers := map[string]headsTestAnswer{}
	for _, r := range headsTestRead(t, headsTestGh, 4) {
		exit, err := strconv.Atoi(r[1])
		if err != nil {
			t.Fatal(err)
		}
		answers[r[0]] = headsTestAnswer{exit: exit, hang: r[2] == headsTestHang, out: r[3]}
	}
	return answers
}

// headsTestList is a |-separated field's items, none for headsTestNone.
func headsTestList(field string) []string {
	if field == headsTestNone {
		return nil
	}
	return strings.Split(field, "|")
}

// headsTestFile is path's bytes, or "" when it is not there.
func headsTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// headsTestKnown is known as bash's LEAD_KNOWN holds it after a held_heads pass: a newline, then a
// "<url> <line>" line for each. ran says whether a pass ran: with none, LEAD_KNOWN is empty.
func headsTestKnown(known HeadsKnown, ran bool) string {
	if !ran {
		return ""
	}
	var b strings.Builder
	for _, k := range known {
		b.WriteString("\n" + k.URL + " " + k.Line)
	}
	return b.String() + "\n"
}

// TestHeadsAgainstBash runs each case of cases.tsv through heads.go with record.sh's gh answers and
// checks every output against the bash's row in expected.tsv: what it printed, its code, Cached, Red,
// the green .new, merges and held files, the known heads, and every gh call with its arguments in
// order. If a rule drifts from its bash, its rows go red: a cached head re-judged or a fresh pass
// served from the green file; a red or pending head that does not stop the pass, or a ci_gate 3 or a
// cut read counted red; a missing base or count, or a bad head, read as green; a URL that is not a
// PR read, or not ending the pass; a MERGED read with no G line; a held head that cannot be read kept;
// a known head read again; a gh call whose arguments differ from the bash's. hg-no-workflow-run goes red if
// ci_gate is not given the PR's base, number and file count: a head with a green check, on which a
// workflow every pull_request runs has not run, would then read as green.
func TestHeadsAgainstBash(t *testing.T) {
	headsTestNoSettings(t)
	answers := headsTestAnswers(t)
	want := map[string][]string{}
	for _, r := range headsTestRead(t, headsTestExpected, 10) {
		want[r[0]] = r[1:]
	}
	for _, c := range headsTestRead(t, headsTestCases, 6) {
		name, fn, args, fresh, green, held := c[0], c[1], c[2], c[3], c[4], c[5]
		exp, ok := want[name]
		if !ok {
			t.Errorf("%s: no row in %s", name, headsTestExpected)
			continue
		}
		t.Run(name, func(t *testing.T) {
			got := headsTestRun(t, answers, fn, headsTestList(args), fresh == "1", headsTestList(green), held)
			fields := []string{"out", "rc", "cached", "red", "green.new", "merges", "held", "known", "calls"}
			for i, f := range fields {
				w, err := strconv.Unquote(`"` + exp[i] + `"`)
				if err != nil {
					t.Fatalf("%s: %v", f, err)
				}
				if got[i] != w {
					t.Errorf("%s:\n got %q\nwant %q", f, got[i], w)
				}
			}
		})
	}
}

// headsTestRun runs one case in a lead folder of its own and gives its outputs in expected.tsv's
// order.
func headsTestRun(t *testing.T, answers map[string]headsTestAnswer, fn string, urls []string, fresh bool,
	green []string, held string) []string {
	t.Helper()
	dir := t.TempDir()
	calls := &strings.Builder{}
	pin := time.Unix(headsTestPinEpoch, 0)
	d := HeadsDeps{
		Host: headsTestHost{answers: answers, calls: calls}, Store: store.Files{},
		Now: func() time.Time { return pin }, Wait: headsTestWait,
		Merges: filepath.Join(dir, "merges"), Green: filepath.Join(dir, "green"), Held: filepath.Join(dir, "held"),
		Gate: merge.Deps{Getenv: func(string) string { return "" }, Now: func() time.Time { return pin },
			Sleep: func(time.Duration) {}},
	}
	if green != nil {
		if err := os.WriteFile(d.Green, []byte(strings.Join(green, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var known HeadsKnown
	ran := held != headsTestNone
	if ran {
		var err error
		if known, err = HeldHeads(d, headsTestList(held)); err != nil {
			t.Fatal(err)
		}
	}
	d.Fresh = fresh
	var out, rc string
	var r HeadsResult
	switch fn {
	case headsFnPRHead:
		if line, printed := PRHead(d, urls[0]); printed {
			out = line + "\n"
		}
		rc = "0"
	case headsFnGreen:
		r = HeadsGreen(d, urls, known)
		rc = strconv.Itoa(r.Code)
	case headsFnHeld:
		var err error
		if known, err = HeldHeads(d, urls); err != nil {
			t.Fatal(err)
		}
		ran, rc = true, "0"
	default:
		t.Fatalf("no function %s", fn)
	}
	cached := ""
	if r.Cached {
		cached = "1"
	}
	return []string{out, rc, cached, r.Red, headsTestFile(t, d.Green+headsNewSuffix), headsTestFile(t, d.Merges),
		headsTestFile(t, d.Held), headsTestKnown(known, ran), calls.String()}
}

// TestHeadsLateGateIsUnread checks a ci_gate head whose wait ran out is unread, never red, even when
// its reads came back red: within's cut is no answer, whatever the run would have said. gh answers
// PR 2's red check runs only once the wait has ended. If HeadsGreen took the late run's exit, this
// goes red with code 1 and PR 2 as Red.
func TestHeadsLateGateIsUnread(t *testing.T) {
	headsTestNoSettings(t)
	answers := headsTestAnswers(t)
	runs := "repos/o/r/commits/0000000000000000000000000000000000000002/check-runs?per_page=100"
	a := answers[runs]
	a.late = true
	answers[runs] = a
	pin := time.Unix(headsTestPinEpoch, 0)
	d := HeadsDeps{Host: headsTestHost{answers: answers, calls: &strings.Builder{}}, Store: store.Files{},
		Now: func() time.Time { return pin }, Wait: headsTestWait, Green: filepath.Join(t.TempDir(), "green"),
		Gate: merge.Deps{Getenv: func(string) string { return "" }, Now: func() time.Time { return pin },
			Sleep: func(time.Duration) {}}}
	got := HeadsGreen(d, []string{"https://github.com/o/r/pull/2"}, nil)
	if want := (HeadsResult{Code: HeadsUnread}); got != want {
		t.Errorf("HeadsGreen with a late red answer: got %+v, want %+v", got, want)
	}
}

// headsTestLockedStore is a store on which another live reader holds every poll cache lock: a lock
// cannot be made, and reads as this process's pid.
type headsTestLockedStore struct{ store.Files }

// CreateExclusive refuses a lock as one already there.
func (s headsTestLockedStore) CreateExclusive(path string, data []byte) error {
	if strings.HasSuffix(path, headsTestLockExt) {
		return fs.ErrExist
	}
	return s.Files.CreateExclusive(path, data)
}

// ReadFile reads a lock as held by this process, which runs.
func (s headsTestLockedStore) ReadFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, headsTestLockExt) {
		return []byte(strconv.Itoa(os.Getpid())), nil
	}
	return s.Files.ReadFile(path)
}

// headsTestPause sleeps for t on a context's timer.
func headsTestPause(t time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), t)
	defer cancel()
	<-ctx.Done()
}

// TestHeadsGateLockWaitEnds checks a ci_gate head that waits on another reader's poll cache lock ends
// at the pass's wait, unread, as bash's within ends it, and does not wait out the cache's max age. If
// headsGate ran ci_gate on the bare store, the lock wait would last headsTestCacheAge and this goes
// red at headsTestBound.
func TestHeadsGateLockWaitEnds(t *testing.T) {
	headsTestNoSettings(t)
	t.Setenv("SWARM_POLL_CACHE", t.TempDir())
	t.Setenv("SWARM_POLL_CACHE_SECONDS", strconv.Itoa(int(headsTestCacheAge/time.Second)))
	pin := time.Unix(headsTestPinEpoch, 0)
	d := HeadsDeps{Host: headsTestHost{answers: headsTestAnswers(t), calls: &strings.Builder{}},
		Store: headsTestLockedStore{}, Now: func() time.Time { return pin }, Wait: headsTestWait,
		Green: filepath.Join(t.TempDir(), "green"),
		Gate:  merge.Deps{Getenv: os.Getenv, Now: func() time.Time { return pin }, Sleep: headsTestPause}}
	done := make(chan HeadsResult, 1)
	go func() { done <- HeadsGreen(d, []string{"https://github.com/o/r/pull/1"}, nil) }()
	bound, cancel := context.WithTimeout(context.Background(), headsTestBound)
	defer cancel()
	select {
	case got := <-done:
		if want := (HeadsResult{Code: HeadsUnread}); got != want {
			t.Errorf("HeadsGreen behind a held lock: got %+v, want %+v", got, want)
		}
	case <-bound.Done():
		t.Fatalf("HeadsGreen still waited on the poll cache lock %s after a wait of %s", headsTestBound, headsTestWait)
	}
}

// TestHeadsAppendNeedsFolder checks a MERGED read's G line, like bash's `>>`, makes no folder: with the
// merges file's folder missing, nothing is written there. If headsAppend made the folder, as the
// store's AppendLine does, this goes red.
func TestHeadsAppendNeedsFolder(t *testing.T) {
	dir := t.TempDir()
	merges := filepath.Join(dir, "lead", "merges")
	d := HeadsDeps{Host: headsTestHost{answers: headsTestAnswers(t), calls: &strings.Builder{}}, Store: store.Files{},
		Now: func() time.Time { return time.Unix(headsTestPinEpoch, 0) }, Wait: headsTestWait, Merges: merges}
	if _, printed := PRHead(d, "https://github.com/o/r/pull/10"); !printed {
		t.Fatal("PRHead printed no line for a PR")
	}
	if _, err := os.Stat(filepath.Dir(merges)); !os.IsNotExist(err) {
		t.Errorf("the merges file's folder was made: %v", err)
	}
}

// TestHeadsFields checks headsFields against bash's `read -r a b c <<< s` on the shapes record.sh's
// cases do not reach. If a field split drifts (tabs not split, a later line read, the last name's
// inner blanks dropped), a row goes red.
func TestHeadsFields(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", []string{"", "", ""}},
		{"a\tb  c d \t", []string{"a", "b", "c d"}},
		{"\t a\nb c", []string{"a", "", ""}},
		{"a b", []string{"a", "b", ""}},
	} {
		got := headsFields(c.in, 3)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("headsFields(%q): got %q, want %q", c.in, got, c.want)
		}
	}
}

// TestHeldHeadsOverlap runs two HeldHeads on one store, the second writing the held file while the
// first's temp file for it is there, and ending first. Both must return nil and leave the held file one
// alone writes, and no temp file. If HeldHeads wrote through a temp file of a fixed name, the second
// renames the first's away and the first fails at its Rename, and this goes red.
func TestHeldHeadsOverlap(t *testing.T) {
	headsTestNoSettings(t)
	urls := []string{reviewTestURL + "1", reviewTestURL + "15"}
	alone := reviewTestDeps(t, t.TempDir(), reviewTestAnswers(t), &strings.Builder{}, reviewHuman, headsTestNone, headsTestNone).Heads
	if _, err := HeldHeads(alone, urls); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(alone.Held)
	if got := reviewTestNames(t, dir); got != reviewTestHeld {
		t.Errorf("one HeldHeads left %q in its folder, want %q", got, reviewTestHeld)
	}
	first := reviewTestDeps(t, t.TempDir(), reviewTestAnswers(t), &strings.Builder{}, reviewHuman, headsTestNone, headsTestNone).Heads
	second := first
	var secondErr error
	ran := false
	st := reviewTestOverlapStore{target: first.Held, ran: &ran, other: func() { _, secondErr = HeldHeads(second, urls) }}
	first.Store, second.Store = st, st
	if _, err := HeldHeads(first, urls); err != nil {
		t.Errorf("the first HeldHeads: %v", err)
	}
	if !ran || secondErr != nil {
		t.Errorf("the second HeldHeads: ran %v, error %v", ran, secondErr)
	}
	if got, want := reviewTestFolder(t, filepath.Dir(first.Held)), reviewTestFolder(t, dir); got != want {
		t.Errorf("two HeldHeads left:\n%s\none alone leaves:\n%s", got, want)
	}
}
