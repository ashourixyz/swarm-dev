package leadstart

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// fixrunTestDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one
// row a case, <case> TAB <fixes> TAB <logs> TAB <calls>, the last three Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/leadstart/testdata/fixrun/record.sh
const fixrunTestDir = "testdata/fixrun"

// fixrunTestMtime is the mtime record.sh gives every file under lead/ its stub names no mtime for.
const fixrunTestMtime = 1700000000

// fixrunTestCases are the cases expected.tsv must hold, so a re-recording that drops one fails. Each
// names the state or rule it pins.
var fixrunTestCases = []string{
	"no-bases", "empty-bases", "new-head", "two-heads", "no-red", "reds-fail", "alive",
	"alive-other-sha", "overdue", "under-time", "gone-stale", "stale-newer", "gone-skip",
	"gone-absent", "absent-newer", "absent-no-log", "gone-failed", "tries-out", "ps-fail",
	"merge-hold", "no-repo", "repo-names", "new-unwritable", "at-changed", "skip-stays",
}

type fixrunTestRow struct{ name, fixes, logs, calls string }

func fixrunTestLoad(t *testing.T) map[string]fixrunTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixrunTestDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]fixrunTestRow{}
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv row %q has %d fields, want 4", l, len(f))
		}
		for i := 1; i < len(f); i++ {
			if f[i], err = strconv.Unquote(`"` + f[i] + `"`); err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
		}
		rows[f[0]] = fixrunTestRow{name: f[0], fixes: f[1], logs: f[2], calls: f[3]}
	}
	return rows
}

// fixrunTestFake answers FixRun's reads from a case's stub file, as record.sh's stubs do, and logs
// each call in the stubs' words.
type fixrunTestFake struct {
	t      *testing.T
	stub   [][]string
	calls  []string
	starts []string
	pids   int
	// startErr, when set, is what every start gives.
	startErr error
}

func (f *fixrunTestFake) has(key string) bool {
	for _, s := range f.stub {
		if len(s) == 1 && s[0] == key {
			return true
		}
	}
	return false
}

// rest is the rest of each stub line that starts with key.
func (f *fixrunTestFake) rest(key string) []string {
	var out []string
	for _, s := range f.stub {
		if len(s) > 1 && s[0] == key {
			out = append(out, strings.Join(s[1:], " "))
		}
	}
	return out
}

func (f *fixrunTestFake) keyReds(key string, live bool) ([]string, error) {
	if !live {
		f.t.Errorf("KeyReds(%q) called without live", key)
	}
	f.calls = append(f.calls, "key_reds "+key+" live")
	if f.has("reds-fail") {
		return nil, errors.New("events.tsv could not be read")
	}
	var out []string
	for _, r := range f.rest("reds") {
		w := strings.Fields(r)
		if w[0]+" "+w[1] == key {
			out = append(out, w[2])
		}
	}
	return out, nil
}

func (f *fixrunTestFake) processes(columns string) (string, error) {
	f.calls = append(f.calls, "ps -A -ww -o "+columns)
	if f.has("ps-fail") {
		return "", errors.New("ps failed")
	}
	var out string
	for _, s := range f.stub {
		if s[0] == "ps" {
			out += strings.Join(s[1:], " ") + "\n"
		}
	}
	return out, nil
}

func (f *fixrunTestFake) signalGroup(pgid int, sig iface.ProcSignal) error {
	if sig != iface.ProcTerm {
		f.t.Errorf("SignalGroup(%d, %v): want TERM", pgid, sig)
	}
	f.calls = append(f.calls, "kill -TERM -- -"+strconv.Itoa(pgid))
	return nil
}

// start is record.sh's nohup: it writes `started <short sha>` to the run's log and logs the start.
func (f *fixrunTestFake) start(s FixStart) (int, error) {
	if f.startErr != nil {
		return 0, f.startErr
	}
	sha := s.Argv[len(s.Argv)-1]
	fh, err := os.OpenFile(s.Log, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		f.t.Fatalf("the start's log %s is not there to append to: %v", s.Log, err)
	}
	defer func() { _ = fh.Close() }()
	if _, err := fh.WriteString("started " + sha[:fixrunShortLen] + "\n"); err != nil {
		f.t.Fatal(err)
	}
	f.starts = append(f.starts, "start "+strings.Join(s.Argv, " ")+" | "+strings.Join(s.Env, " "))
	f.pids++
	return 9000 + f.pids, nil
}

// fixrunTestCase copies the case to a temp dir with record.sh's mtimes and gives its FixRun and fake.
func fixrunTestCase(t *testing.T, name string) (FixRun, *fixrunTestFake, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(fixrunTestDir, name))); err != nil {
		t.Fatal(err)
	}
	stub, err := os.ReadFile(filepath.Join(root, "stub"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixrunTestFake{t: t}
	for _, l := range strings.Split(strings.TrimSuffix(string(stub), "\n"), "\n") {
		f.stub = append(f.stub, strings.Split(l, " "))
	}
	lead := filepath.Join(root, "lead")
	fixrunTestMtimes(t, f, lead)
	now, _ := strconv.ParseInt(f.rest("now")[0], 10, 64)
	run := FixRun{
		Store: store.Files{}, LeadDir: lead, Project: "/p", Home: "/h",
		Repos: strings.Join(f.rest("repo"), "\n"), Now: time.Unix(now, 0),
		KeyReds: f.keyReds, Processes: f.processes, SignalGroup: f.signalGroup, Start: f.start,
	}
	return run, f, lead
}

// fixrunTestMtimes sets each file under lead/ to its stub mtime, or fixrunTestMtime.
func fixrunTestMtimes(t *testing.T, f *fixrunTestFake, lead string) {
	t.Helper()
	ents, err := os.ReadDir(lead)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		n := int64(fixrunTestMtime)
		for _, m := range f.rest("mtime") {
			if w := strings.Fields(m); w[0] == e.Name() {
				n, _ = strconv.ParseInt(w[1], 10, 64)
			}
		}
		if err := os.Chtimes(filepath.Join(lead, e.Name()), time.Unix(n, 0), time.Unix(n, 0)); err != nil {
			t.Fatal(err)
		}
	}
}

// fixrunTestState is LEAD_FIXES, - when it is not there, and the logs as record.sh joins them.
func fixrunTestState(t *testing.T, lead string) (string, string) {
	t.Helper()
	fixes := "-"
	if b, err := os.ReadFile(filepath.Join(lead, "fixes")); err == nil {
		fixes = string(b)
	}
	paths, _ := filepath.Glob(filepath.Join(lead, "fix-main-*.log"))
	var logs strings.Builder
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		logs.WriteString("== " + filepath.Base(p) + "\n" + string(b))
	}
	return fixes, logs.String()
}

// TestFixRunMatchesTheBash replays each case record.sh ran through main_red_fix: LEAD_FIXES, the logs
// and the calls (key_reds, ps, kill, then the starts with their argv and variables) must be the
// bash's, poll for poll.
func TestFixRunMatchesTheBash(t *testing.T) {
	rows := fixrunTestLoad(t)
	for _, name := range fixrunTestCases {
		if _, ok := rows[name]; !ok {
			t.Errorf("expected.tsv has no case %q", name)
		}
	}
	for name, want := range rows {
		t.Run(name, func(t *testing.T) {
			run, f, lead := fixrunTestCase(t, name)
			polls := 1
			if p := f.rest("polls"); p != nil {
				polls, _ = strconv.Atoi(p[0])
			}
			for range polls {
				run.Run()
				f.calls, f.starts = append(f.calls, f.starts...), nil
			}
			fixes, logs := fixrunTestState(t, lead)
			if fixes != want.fixes {
				t.Errorf("LEAD_FIXES:\n%s\nwant the bash's:\n%s", fixes, want.fixes)
			}
			if logs != want.logs {
				t.Errorf("logs:\n%s\nwant the bash's:\n%s", logs, want.logs)
			}
			if calls := strings.Join(f.calls, "\n"); calls != want.calls {
				t.Errorf("calls:\n%s\nwant the bash's:\n%s", calls, want.calls)
			}
		})
	}
}

// TestFixRunStartLog pins the start's log path, and that the run line is in it before the start.
func TestFixRunStartLog(t *testing.T) {
	run, f, lead := fixrunTestCase(t, "new-head")
	log := filepath.Join(lead, "fix-main-aaaaaaa.log")
	start := run.Start
	run.Start = func(s FixStart) (int, error) {
		if s.Log != log {
			t.Errorf("the start's log is %s, want %s", s.Log, log)
		}
		if b, _ := os.ReadFile(log); !strings.HasPrefix(string(b), "run 1 of 2, 2027-01-15T08:00:00Z: ") {
			t.Errorf("at the start the log holds %q, want the run line first", b)
		}
		return start(s)
	}
	run.Run()
	if len(f.starts) != 1 {
		t.Errorf("%d starts, want 1", len(f.starts))
	}
}

// TestFixRunStartFails: a start that fails leaves the run counted with no pid and says why in its log,
// and the next poll counts it failed and starts the next.
func TestFixRunStartFails(t *testing.T) {
	run, f, lead := fixrunTestCase(t, "new-head")
	f.startErr = errors.New("fork failed")
	run.Run()
	fixes, logs := fixrunTestState(t, lead)
	sha := strings.Repeat("a", 40)
	if want := "o/r main " + sha + " 100 1 - 1800000000 run\n"; fixes != want {
		t.Errorf("LEAD_FIXES %q, want %q", fixes, want)
	}
	if !strings.HasSuffix(logs, "wait --lead: run 1 of 2 did not start: fork failed\n") {
		t.Errorf("log %q does not say the start failed", logs)
	}
	f.startErr = nil
	run.Run()
	fixes, logs = fixrunTestState(t, lead)
	if want := "o/r main " + sha + " 100 2 9001 1800000000 run\n"; fixes != want {
		t.Errorf("after the next poll LEAD_FIXES %q, want %q", fixes, want)
	}
	if !strings.Contains(logs, "wait --lead: run 1 of 2 ended with no main-red logged: it failed\nrun 2 of 2, ") {
		t.Errorf("log %q: the next poll did not count the run failed and start run 2", logs)
	}
}

// If a run that reran a cancelled head's jobs counted as failed, two of them would leave the head to the
// lead with its story never written; if its head did not wait for the next heads pass, the next run would
// read the red the rerun has yet to replace. Each goes red.
func TestFixRunRerunCountsAsNone(t *testing.T) {
	want := fixrunTestLoad(t)["gone-stale"].fixes
	run, f, lead := fixrunTestCase(t, "gone-stale")
	log := "run 1 of 2, x\nrerun: https://github.com/o/r/actions/runs/5; no fix-main story written\n"
	if err := os.WriteFile(filepath.Join(lead, "fix-main-aaaaaaa.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	fixrunTestMtimes(t, f, lead)
	run.Run()
	fixes, logs := fixrunTestState(t, lead)
	if fixes != want {
		t.Errorf("LEAD_FIXES %q; want what a stale: run leaves, %q", fixes, want)
	}
	if logs != "== fix-main-aaaaaaa.log\n"+log || len(f.starts) != 0 {
		t.Errorf("the log is %q after starts %q; want it as it was, and no start", logs, f.starts)
	}
}

// If the main-red: line read a row whose run ended with no story, and whose next start a merge held
// back, as a run still writing it however long the hold lasts, a red main would wait on a story no
// run writes: this goes red. The run ends before it writes the story; the next poll finds it gone
// and cannot start another; once FixSeconds have passed since its start the line is the lead's check.
func TestFixRunEndedRunReadsFailed(t *testing.T) {
	const sha = "aaaaaaa1111111111111111111111111111111aa"
	const at = 1765500000
	proj := t.TempDir()
	board := filepath.Join(proj, "board")
	lead := filepath.Join(proj, ".swarm", "lead")
	for _, d := range []string{filepath.Join(board, "stories"), lead} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lead, "bases"), []byte("o/r main "+sha+" red "+strconv.Itoa(at)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fixrunTestFake{t: t}
	run := FixRun{
		Store: store.Files{}, LeadDir: lead, Project: proj, Home: "/h", Repos: ". o/r", Now: time.Unix(at+10, 0),
		KeyReds: f.keyReds, Processes: f.processes, SignalGroup: f.signalGroup, Start: f.start,
	}
	run.Run()
	if len(f.starts) != 1 {
		t.Fatalf("the first poll made starts %q; want one", f.starts)
	}
	// The run has ended with no story, and a merge into o/r now holds the next start back.
	f.stub = [][]string{{"ps", "5000", "bash", "swarm.sh", "merge", "https://github.com/o/r/pull/7"}}
	run.Now = time.Unix(at+20, 0)
	run.Run()
	if len(f.starts) != 1 {
		t.Fatalf("the merge did not hold the second start: starts %q", f.starts)
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: proj}
	reads := prqueue.MainRedReads{Ready: next.ReadyDeps{Graph: graph.Graph{Reader: r}},
		FixesFile: filepath.Join(lead, "fixes"), CIData: func(c string) string { return c }, FixBound: FixSeconds * time.Second}
	red := sha + " o/r main test"
	for _, c := range []struct {
		after int64
		want  string
	}{
		{FixSeconds - 1, "wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first"},
		{FixSeconds, "read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix main by hand"},
	} {
		reads.Now = func() time.Time { return time.Unix(at+10+c.after, 0) }
		lines, err := reads.MainRedLines(red, "")
		if err != nil {
			t.Fatalf("MainRedLines: %v", err)
		}
		if want := []string{"main-red: aaaaaaa o/r main (test), exit: " + c.want}; !slices.Equal(lines, want) {
			t.Errorf("%d s after the start, MainRedLines() = %q; want %q", c.after, lines, want)
		}
	}
}
