package merge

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

// The bytes the Python ci_gate's own wait_record wrote, its os.getpid patched to 1, for the record of a wait
// on o/r's base rélease at commit shaB for PR 8: first with want None, then with two workflows, one
// of them non-ASCII. Run by hand with Python 3.9.6 and 3.14.7 on 2026-11-25, the same on both; the
// PR shows the run.
const (
	pyRecordNull = `{"repo": "o/r", "base": "r\u00e9lease", "sha": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "pr": "8", "pid": 1, "want": null}`
	pyRecordWant = `{"repo": "o/r", "base": "r\u00e9lease", "sha": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "pr": "8", "pid": 1, "want": [".github/workflows/ci.yml", "docs/\ud83d\ude00.yml"]}`
)

const (
	shaA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" // mine: the older merge's commit
	shaB  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" // the newer merge's
	ciYML = ".github/workflows/ci.yml"
	// aheadAnswer is the compare of shaA...shaB when shaB holds shaA and more.
	aheadAnswer = `{"status": "ahead", "ahead_by": 1, "behind_by": 0}`
)

// compareB is covering's gh call for mine's compare with shaB.
var compareB = "api repos/o/r/compare/" + shaA + "..." + shaB

// spyStore is the real store, with Alive answering from live and a log of each WriteFile, Rename,
// Remove and RemoveDir.
type spyStore struct {
	store.Files
	live map[int]bool
	log  []string
}

func (s *spyStore) Alive(pid int) bool { return s.live[pid] }

func (s *spyStore) WriteFile(path string, data []byte) error {
	s.log = append(s.log, "write "+path)
	return s.Files.WriteFile(path, data)
}

func (s *spyStore) Rename(oldpath, newpath string) error {
	s.log = append(s.log, "rename "+oldpath+" "+newpath)
	return s.Files.Rename(oldpath, newpath)
}

func (s *spyStore) Remove(path string) error {
	s.log = append(s.log, "remove "+path)
	return s.Files.Remove(path)
}

func (s *spyStore) RemoveDir(path string) error {
	s.log = append(s.log, "rmdir "+path)
	return s.Files.RemoveDir(path)
}

// compareHost answers each gh call from answers, keyed by its args joined with spaces, and a failed gh
// for any other, and counts the calls by key.
type compareHost struct {
	answers map[string]iface.GhResult
	calls   map[string]int
}

func (h *compareHost) Run(_ context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls[key]++
	if a, ok := h.answers[key]; ok {
		return a
	}
	return failed(1, "HTTP 404: Not Found")
}

// testWaits is a records folder, not made yet, in a fresh temp folder, with pids 1 and 9 live and
// compareB answered by compare ("" for none).
func testWaits(t *testing.T, compare string) (mainWaits, *spyStore, *compareHost) {
	t.Helper()
	st := &spyStore{live: map[int]bool{1: true, 9: true}}
	host := &compareHost{answers: map[string]iface.GhResult{}, calls: map[string]int{}}
	if compare != "" {
		host.answers[compareB] = answered(compare)
	}
	return mainWaits{st: st, host: hostCalls{host}, dir: filepath.Join(t.TempDir(), "main-waits")}, st, host
}

// put writes text to name in w's folder, making the folder.
func put(t *testing.T, w mainWaits, name, text string) {
	t.Helper()
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// If write named the record or its temp other than Python does, wrote it straight to its path where
// a reader could see half of it, kept a stale temp's tail, or wrote other keys, order or escapes than
// json.dump, a Python wait and a Go wait would not read each other's records: this goes red.
func TestWaitRecordIsPythonsBytesWrittenThroughItsTemp(t *testing.T) {
	w, st, _ := testWaits(t, "")
	rec := &waitRecord{repo: "o/r", base: "rélease", sha: shaB, pr: "8", pid: 1}
	want := filepath.Join(w.dir, shaB+"-1.json")
	for _, c := range []struct {
		name string
		want []string
		file string
	}{
		{"want not read yet", nil, pyRecordNull},
		{"want read, over a stale temp", []string{ciYML, "docs/\U0001F600.yml"}, pyRecordWant},
	} {
		rec.want, st.log = c.want, nil
		if c.want != nil {
			put(t, w, shaB+"-1.json.tmp", strings.Repeat("stale, longer than any record ", 9))
		}
		path, err := w.write(rec)
		if err != nil || path != want {
			t.Fatalf("%s: write = %q, %v; want %q, nil", c.name, path, err, want)
		}
		if log := []string{"write " + want + ".tmp", "rename " + want + ".tmp " + want}; !reflect.DeepEqual(st.log, log) {
			t.Errorf("%s: the store did %q; want %q", c.name, st.log, log)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != c.file {
			t.Errorf("%s: the record holds %s, %v\nwant Python's        %s", c.name, got, err, c.file)
		}
		if got := names(t, w.dir); !reflect.DeepEqual(got, []string{shaB + "-1.json"}) {
			t.Errorf("%s: the folder holds %q; want the record alone", c.name, got)
		}
	}
}

// If covering misread a record Python wrote (its \u escapes, its want list), a Go wait would never
// leave its CI to a newer Python wait that holds it: this goes red.
func TestCoveringReadsARecordPythonWrote(t *testing.T) {
	w, _, _ := testWaits(t, aheadAnswer)
	put(t, w, shaB+"-1.json", pyRecordWant)
	mine := &waitRecord{repo: "o/r", base: "rélease", sha: shaA, pr: "7", pid: 9, want: []string{"docs/\U0001F600.yml"}}
	r, err := w.covering(context.Background(), mine, map[string]bool{})
	if err != nil || r == nil {
		t.Fatalf("covering = %v, %v; want Python's record", r, err)
	}
	if got := Dumps(r); got != pyRecordWant {
		t.Errorf("covering read %s\nwant Python's    %s", got, pyRecordWant)
	}
}

// Each case is one record beside mine's wait, which expects ci.yml. If covering ended a wait for a
// dead wait's record, one on another base or commit, one whose want lacks a workflow mine expects,
// one whose commit is not ahead of mine's, or a name that is not a record, an older wait would hand
// its CI to a wait that never judges it; if it skipped what Python takes (a dot name, a pid of true, a
// behind_by of 0.0 or false), the two would disagree on who reads CI: this goes red.
func TestCoveringEndsAWaitOnlyForANewerLiveWaitThatHoldsIt(t *testing.T) {
	rec := func(base string, pid any, want any) string {
		o := &Object{}
		for _, kv := range []struct {
			k string
			v any
		}{{"repo", "o/r"}, {"base", base}, {"sha", shaB}, {"pr", "8"}, {"pid", pid}, {"want", want}} {
			o.Set(kv.k, kv.v)
		}
		return Dumps(o)
	}
	ci, both := []string{ciYML}, []string{"docs.yml", ciYML}
	covers := rec("main", Int("9"), both)
	cases := []struct {
		name, file, record, compare string
		covered                     bool
		reads                       int // the compare calls covering makes
	}{
		{"a newer live wait that expects every workflow mine does", shaB + "-9.json", covers, aheadAnswer, true, 1},
		{"a dead wait's", shaB + "-8.json", rec("main", Int("8"), ci), aheadAnswer, false, 0},
		{"one on another base", shaB + "-9.json", rec("release", Int("9"), ci), aheadAnswer, false, 0},
		{"one whose want lacks mine's workflow", shaB + "-9.json", rec("main", Int("9"), []string{"docs.yml"}), aheadAnswer, false, 0},
		{"one whose want is not read yet", shaB + "-9.json", rec("main", Int("9"), nil), aheadAnswer, false, 0},
		{"a pid of true, Python's int 1", shaB + "-1.json", rec("main", true, ci), aheadAnswer, true, 1},
		{"a pid written as a string", shaB + "-9.json", rec("main", "9", ci), aheadAnswer, false, 0},
		{"a commit behind mine", shaB + "-9.json", covers, `{"status": "behind", "behind_by": 1}`, false, 1},
		{"a commit that diverged", shaB + "-9.json", covers, `{"status": "diverged", "behind_by": 0}`, false, 1},
		{"a behind_by of 0.0", shaB + "-9.json", covers, `{"status": "ahead", "behind_by": 0.0}`, true, 1},
		{"a behind_by of false", shaB + "-9.json", covers, `{"status": "ahead", "behind_by": false}`, true, 1},
		{"no behind_by", shaB + "-9.json", covers, `{"status": "ahead"}`, false, 1},
		{"a compare that is a list", shaB + "-9.json", covers, `[{"status": "ahead", "behind_by": 0}]`, false, 1},
		{"a temp file's name", shaB + "-9.json.tmp", covers, aheadAnswer, false, 0},
		{"a dot name, which os.listdir lists", "." + shaB + "-9.json", covers, aheadAnswer, true, 1},
		{"a record cut short", shaB + "-9.json", covers[:len(covers)-1], aheadAnswer, false, 0},
		{"a list, not a record", shaB + "-9.json", "[" + covers + "]", aheadAnswer, false, 0},
	}
	mine := &waitRecord{repo: "o/r", base: "main", sha: shaA, pr: "7", pid: 100, want: ci}
	for _, c := range cases {
		w, _, host := testWaits(t, c.compare)
		put(t, w, c.file, c.record)
		r, err := w.covering(context.Background(), mine, map[string]bool{})
		if err != nil || (r != nil) != c.covered {
			t.Errorf("%s: covering = %v, %v; want covered %v", c.name, r, err, c.covered)
		}
		if got := host.calls[compareB]; got != c.reads || len(host.calls) > 1 {
			t.Errorf("%s: gh ran %v; want %s %d times", c.name, host.calls, compareB, c.reads)
		}
	}
	w, _, host := testWaits(t, aheadAnswer)
	put(t, w, shaA+"-9.json", strings.ReplaceAll(covers, shaB, shaA))
	if r, err := covering0(w, mine); r != nil || err != nil || len(host.calls) != 0 {
		t.Errorf("mine's own commit: covering = %v, %v, gh ran %v; want nil, nil and no call", r, err, host.calls)
	}
}

// covering0 is w.covering for mine on a fresh poll.
func covering0(w mainWaits, mine *waitRecord) (*Object, error) {
	return w.covering(context.Background(), mine, map[string]bool{})
}

// ahead lives across polls, as main_wait's does. If covering read a commit's compare on every poll,
// each wait would call the API for every other wait every poll; if it kept a failed or unreadable
// compare's answer, one bad read would keep a newer wait from ever covering mine: this goes red.
func TestCoveringReadsACommitsCompareOnceAndAFailedOneAgain(t *testing.T) {
	mine := &waitRecord{repo: "o/r", base: "main", sha: shaA, pr: "7", pid: 100, want: []string{ciYML}}
	record := (&waitRecord{repo: "o/r", base: "main", sha: shaB, pr: "8", pid: 9, want: []string{ciYML}}).dump()
	w, _, host := testWaits(t, `{"status": "behind", "behind_by": 1}`)
	put(t, w, shaB+"-9.json", record)
	ahead := map[string]bool{}
	for poll := 1; poll <= 3; poll++ {
		if r, err := w.covering(context.Background(), mine, ahead); r != nil || err != nil {
			t.Errorf("poll %d behind: covering = %v, %v; want nil, nil", poll, r, err)
		}
	}
	if got := host.calls[compareB]; got != 1 {
		t.Errorf("3 polls of a commit behind mine read its compare %d times; want once", got)
	}
	for _, bad := range []iface.GhResult{failed(1, "HTTP 502: Bad Gateway"), answered("{cut"), answered("\xff")} {
		w, _, host := testWaits(t, "")
		host.answers[compareB] = bad
		put(t, w, shaB+"-9.json", record)
		ahead := map[string]bool{}
		for poll := 1; poll <= 2; poll++ {
			if r, err := w.covering(context.Background(), mine, ahead); r != nil || err != nil {
				t.Errorf("poll %d, compare %q: covering = %v, %v; want nil, nil", poll, bad.Stdout, r, err)
			}
		}
		host.answers[compareB] = answered(aheadAnswer)
		if r, err := w.covering(context.Background(), mine, ahead); r == nil || err != nil {
			t.Errorf("poll 3, the compare read at last: covering = %v, %v; want the record", r, err)
		}
		if got := host.calls[compareB]; got != 3 {
			t.Errorf("compare %q then ahead read %d times in 3 polls; want 3", bad.Stdout, got)
		}
	}
}

// Python's set() refuses a want that holds a list or an object, and nothing in covering catches it,
// so its wait ends in error; a gh that cannot start is no Err either. If covering skipped either, the
// Go would wait on where Python stops: this goes red.
func TestCoveringFailsWherePythonRaises(t *testing.T) {
	mine := &waitRecord{repo: "o/r", base: "main", sha: shaA, pr: "7", pid: 100, want: []string{ciYML}}
	for want, text := range map[string]string{`[[1], {}]`: "unhashable type: 'list'", `["x", {}, [1]]`: "unhashable type: 'dict'"} {
		w, _, _ := testWaits(t, aheadAnswer)
		put(t, w, shaB+"-9.json", `{"repo": "o/r", "base": "main", "sha": "`+shaB+`", "pid": 9, "want": `+want+`}`)
		if r, err := covering0(w, mine); r != nil || err == nil || err.Error() != text {
			t.Errorf("want %s: covering = %v, %v; want the error %q", want, r, err, text)
		}
	}
	w, _, host := testWaits(t, "")
	host.answers[compareB] = iface.GhResult{Exit: -1, NoStart: errors.New("no gh on PATH")}
	put(t, w, shaB+"-9.json", (&waitRecord{repo: "o/r", base: "main", sha: shaB, pr: "8", pid: 9, want: []string{ciYML}}).dump())
	if r, err := covering0(w, mine); r != nil || err == nil || isErr(err) {
		t.Errorf("a gh that cannot start: covering = %v, %v; want an error that is no Err", r, err)
	}
}

// If recorded left its record behind, a later merge's wait would hand its CI to a wait long gone; if
// it left its temp, or the emptied folder, .swarm/ would fill with them; if it removed the folder
// while it held another wait's record, that wait could no longer be covered; if keepWant did not
// rewrite the record, no newer wait could cover this one: this goes red.
func TestRecordedRemovesItsRecordItsTempAndAnEmptiedFolder(t *testing.T) {
	for _, other := range []string{"", shaB + "-9.json"} {
		w, _, _ := testWaits(t, "")
		if other != "" {
			put(t, w, other, "{}")
		}
		mine := &waitRecord{repo: "o/r", base: "main", sha: shaA, pr: "7", pid: 100}
		path := filepath.Join(w.dir, shaA+"-100.json")
		ran := false
		w.recorded(mine, &bytes.Buffer{}, func(s *sharedWait) {
			ran = true
			if s.path != path {
				t.Errorf("other %q: the wait's record is at %q; want %q", other, s.path, path)
			}
			s.keepWant([]string{ciYML})
			want := `{"repo": "o/r", "base": "main", "sha": "` + shaA + `", "pr": "7", "pid": 100, "want": [".github/workflows/ci.yml"]}`
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Errorf("other %q: after keepWant the record holds %s, %v; want %s", other, got, err, want)
			}
			put(t, w, shaA+"-100.json.tmp", "a temp a killed write left")
		})
		if !ran {
			t.Fatalf("other %q: recorded never ran the wait", other)
		}
		_, err := os.Stat(w.dir)
		switch {
		case other == "" && !os.IsNotExist(err):
			t.Errorf("the emptied folder is left (%v); want it removed", err)
		case other != "" && !reflect.DeepEqual(names(t, w.dir), []string{other}):
			t.Errorf("the folder holds %q after the wait; want only the other wait's record", names(t, w.dir))
		}
	}
}

// If recorded gave up the wait when its record cannot be written, a merge would not wait for CI at
// all; if it said nothing, nobody would know no newer merge can cover it; if keepWant then wrote a
// record anyway, or the tidy-up ran with no record of its own, it would touch files that are not its
// own: this goes red. A folder sits where the record's temp goes, so the write fails there, and a
// second write or any remove shows in the store's log.
func TestRecordedWarnsAndWaitsAloneWhenItCannotRecord(t *testing.T) {
	w, st, _ := testWaits(t, "")
	temp := filepath.Join(w.dir, shaA+"-100.json.tmp")
	if err := os.MkdirAll(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	ran := false
	w.recorded(&waitRecord{repo: "o/r", base: "main", sha: shaA, pr: "7", pid: 100}, &stderr, func(s *sharedWait) {
		ran = true
		if s.path != "" {
			t.Errorf("the wait's record is at %q; want none", s.path)
		}
		s.keepWant([]string{ciYML})
	})
	want := "warning: cannot record this wait in " + w.dir + " (open " + temp + ": is a directory), so no newer merge's wait can cover it\n"
	if !ran || stderr.String() != want {
		t.Errorf("ran %v, stderr %q; want the wait run and %q", ran, stderr.String(), want)
	}
	if log := []string{"write " + temp}; !reflect.DeepEqual(st.log, log) {
		t.Errorf("the store did %q; want only the failed write %q", st.log, log)
	}
}
