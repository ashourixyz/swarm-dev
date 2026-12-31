package merge

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Two full commits, as git and GitHub name them, and the head's args past <sha>: base, PR and changed.
const (
	wfcSHA  = "0123456789abcdef0123456789abcdef01234567"
	wfcSHA2 = "89abcdef0123456789abcdef0123456789abcdef"
)

var wfcHeadArgs = []string{"main", "12", "1"}

// wfcHost is a counting fake host: it answers each call from answers, by its words joined with
// spaces, and counts every call it gets. A call whose context has ended is cut short, as the gh
// adapter cuts it.
type wfcHost struct {
	t       *testing.T
	answers map[string]iface.GhResult
	calls   map[string]int
}

func (h *wfcHost) Run(ctx context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls[call]++
	if ctx.Err() != nil {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	r, ok := h.answers[call]
	if !ok {
		h.t.Errorf("gh ran %q, which has no answer", call)
		return failed(1, "no answer")
	}
	return r
}

// wfcListing and wfcFile are the listing read and the file read of path at sha, as workflows makes
// them.
func wfcListing(sha string) []string {
	return []string{"api", "repos/o/r/contents/.github/workflows?ref=" + sha}
}

func wfcFile(sha, path string) []string {
	return []string{"api", "-H", "Accept: application/vnd.github.raw", "repos/o/r/contents/" + path + "?ref=" + sha}
}

// wfcList is a listing whose files are at paths, each entry with the fields GitHub gives one: its
// download_url carries a token, as a private repo's does.
func wfcList(paths ...string) iface.GhResult {
	items := make([]string, len(paths))
	for i, p := range paths {
		items[i] = `{"name": "` + filepath.Base(p) + `", "path": "` + p + `", "sha": "5e1f", "size": 120, ` +
			`"url": "https://api.github.com/repos/o/r/contents/` + p + `", "download_url": "https://raw.githubusercontent.com/o/r/` +
			wfcSHA + "/" + p + `?token=AAAAFAKETOKEN", "type": "file", "_links": {"self": "https://api.github.com/x"}}`
	}
	return answered("[" + strings.Join(items, ", ") + "]")
}

// wfcKept is what the cache keeps of wfcList(paths...): each entry's type, name and path, in the
// order the entry gives them.
func wfcKept(paths ...string) string {
	items := make([]string, len(paths))
	for i, p := range paths {
		items[i] = `{"name": "` + filepath.Base(p) + `", "path": "` + p + `", "type": "file"}`
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// wfcKeptOut is the out of args's entry in dir, failing t when the entry does not read.
func wfcKeptOut(t *testing.T, dir string, args []string) string {
	t.Helper()
	data, err := os.ReadFile(wfcEntry(dir, args))
	if err != nil {
		t.Fatal(err)
	}
	v, err := Loads(string(data))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := v.(*Object).Get("out")
	return Str(out)
}

// wfcHead is head's reads at each of shas: a green check, no merge commit, ci.yml and lint.yml on any
// pull_request, none disabled, one file changed and no workflow run yet. So head waits on both
// workflows, and its line names them.
func wfcHead(t *testing.T, shas ...string) *wfcHost {
	h := &wfcHost{t: t, answers: map[string]iface.GhResult{
		"api repos/o/r/commits/refs/pull/12/merge":                failed(1, "HTTP 404: Not Found"),
		"api --paginate repos/o/r/actions/workflows?per_page=100": answered(`{"total_count": 0, "workflows": []}`),
	}, calls: map[string]int{}}
	for _, sha := range shas {
		commit := "api --paginate repos/o/r/commits/" + sha
		h.answers[commit+"/check-runs?per_page=100"] = answered(`{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "success"}]}`)
		h.answers[commit+"/status?per_page=100"] = answered(`{"total_count": 0, "statuses": []}`)
		h.answers["api repos/o/r/compare/main..."+sha] = answered(`{"files": [{"filename": "src/a.go", "status": "modified"}]}`)
		h.answers["api --paginate repos/o/r/actions/runs?head_sha="+sha+"&per_page=100"] = answered(`{"total_count": 0, "workflow_runs": []}`)
		h.set(wfcListing(sha), wfcList(exWF+"ci.yml", exWF+"lint.yml"))
		h.set(wfcFile(sha, exWF+"ci.yml"), answered("on: pull_request\n"))
		h.set(wfcFile(sha, exWF+"lint.yml"), answered("on: pull_request\n"))
	}
	return h
}

// set answers args with r.
func (h *wfcHost) set(args []string, r iface.GhResult) { h.answers[strings.Join(args, " ")] = r }

// n is how many times args was called.
func (h *wfcHost) n(args []string) int { return h.calls[strings.Join(args, " ")] }

// wfcWant is head's line at sha on wfcHead's reads: it waits on both workflows.
func wfcWant(sha string) printed {
	short := sha[:shortSHA]
	return printed{code: headWaiting, stdout: exWF + "ci.yml (no run on " + short + "); " + exWF + "lint.yml (no run on " + short + ")\n"}
}

// wfcEnv is a Getenv whose environment holds env and nothing else, so a key it lacks is unset.
func wfcEnv(env map[string]string) func(string) string {
	return func(k string) string { return env[k] }
}

// wfcDeps is a run's Deps with the cache in dir, set through Getenv, and the real store. The poll
// cache is off, whatever the shell running the tests sets.
func wfcDeps(t *testing.T, dir string) Deps {
	t.Setenv(pollCacheVar, "")
	return Deps{Store: store.Files{}, Getenv: wfcEnv(map[string]string{wfCacheVar: dir}), Pid: os.Getpid(),
		Sleep: func(time.Duration) { t.Fatal("paused with no lock held") }}
}

// wfcRun runs CIGate's head at sha through host, and gives what it printed.
func wfcRun(d Deps, host iface.CodeHost, sha string) printed {
	var stdout bytes.Buffer
	d.Host, d.Stdout = host, &stdout
	code := CIGate(d, append([]string{"head", "o/r", sha}, wfcHeadArgs...))
	return printed{code: code, stdout: stdout.String()}
}

// wfcEntry is the path of args's entry in dir.
func wfcEntry(dir string, args []string) string {
	return filepath.Join(dir, pollKey(Dumps(args))+".json")
}

// wfcAbsent fails t unless args has no entry in dir.
func wfcAbsent(t *testing.T, name, dir string, args []string) {
	t.Helper()
	if _, err := os.Stat(wfcEntry(dir, args)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: %q has an entry (%v); want none", name, args, err)
	}
}

// If CIGate left the workflow reads off the cache, every wait-pr poll would read the listing and
// each workflow file again; if a run kept nothing, a second process would gain nothing; if the cache
// served an entry from another commit, head would judge another commit's workflows; if it kept a
// listing whole, a private repo's download tokens would sit on disk; if an entry were readable by
// others, so would a private repo's workflows. Each goes red: the listing's entry holds each entry's
// type, name and path and nothing else, and a file's entry holds its text.
func TestWfCacheKeepsWorkflowReadsAtACommit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "wf")
	d, host := wfcDeps(t, dir), wfcHead(t, wfcSHA, wfcSHA2)
	first, second := wfcRun(d, host, wfcSHA), wfcRun(d, host, wfcSHA)
	if first != wfcWant(wfcSHA) || second != first {
		t.Errorf("head gave %+v, then %+v; want %+v twice", first, second, wfcWant(wfcSHA))
	}
	reads := [][]string{wfcListing(wfcSHA), wfcFile(wfcSHA, exWF+"ci.yml"), wfcFile(wfcSHA, exWF+"lint.yml")}
	for _, r := range reads {
		if n := host.n(r); n != 1 {
			t.Errorf("%q was read %d times over two runs; want once", r, n)
		}
	}
	if checks := []string{"api", "--paginate", "repos/o/r/commits/" + wfcSHA + "/check-runs?per_page=100"}; host.n(checks) != 2 {
		t.Errorf("the check runs were read %d times over two runs; want twice, as the cache keeps no other read", host.n(checks))
	}
	if got := wfcRun(d, host, wfcSHA2); got != wfcWant(wfcSHA2) || host.n(wfcListing(wfcSHA2)) != 1 {
		t.Errorf("at a second sha head gave %+v after %d listing reads; want %+v after 1", got, host.n(wfcListing(wfcSHA2)), wfcWant(wfcSHA2))
	}
	for _, r := range reads {
		info, err := os.Stat(wfcEntry(dir, r))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%q's entry is %v, %v; want a file of mode 0600", r, info, err)
		}
	}
	if got, want := wfcKeptOut(t, dir, reads[0]), wfcKept(exWF+"ci.yml", exWF+"lint.yml"); got != want {
		t.Errorf("the listing's entry keeps %q; want %q", got, want)
	}
	if got := wfcKeptOut(t, dir, reads[1]); got != "on: pull_request\n" {
		t.Errorf("ci.yml's entry keeps %q; want its text whole", got)
	}
}

// wfcRequeue is requeueFlake with go-checks red on the merge group too, on a Go package that passed
// on the head: requeue reads the CI workflow, for test's roll-up, and go.mod, for the package.
func wfcRequeue() map[string]string {
	a := requeueFlake()
	a["api --paginate repos/o/r/commits/"+requeueTestGroup+"/check-runs?per_page=100"] = `{"total_count":4,"check_runs":[` +
		requeueJobRun("test-shard (2)", "failure", "11") + "," + requeueJobRun("test", "failure", "12") + "," +
		requeueJobRun("go-checks", "failure", "14") + "," + requeueJobRun("shellcheck", "success", "13") + "]}"
	a["api --allow-escape-sequences repos/o/r/actions/jobs/14/logs"] = requeueLog("--- FAIL: TestX (0.00s)", "FAIL",
		"FAIL\t"+requeueTestMod+"/cmd/swarm\t18.437s")
	return a
}

// If requeue's workflow read at the merge group's commit missed the cache, each requeue would read
// it again; if the cache kept go.mod, which is no workflow file, it would keep more than it was asked
// to. Either goes red.
func TestWfCacheKeepsRequeuesWorkflowReadNotItsGoMod(t *testing.T) {
	d := wfcDeps(t, filepath.Join(t.TempDir(), "wf"))
	host := &requeueHost{answers: wfcRequeue()}
	want := "flake " + requeueTestPkg + ", " + requeueTestMod + "/cmd/swarm"
	for run := 1; run <= 2; run++ {
		var out bytes.Buffer
		d.Host, d.Stdout = host, &out
		code := CIGate(d, []string{"requeue", requeueTestRepo, "7", requeueTestHead, "main", requeueTestLine, requeueTestBoard})
		if got := strings.TrimSpace(out.String()); code != requeueYes || got != want {
			t.Errorf("run %d: requeue = %d %q; want %d %q", run, code, got, requeueYes, want)
		}
	}
	count := func(call string) (n int) {
		for _, c := range host.calls {
			if c == call {
				n++
			}
		}
		return n
	}
	ci := strings.Join(wfcFile(requeueTestGroup, exWF+"ci.yml"), " ")
	goMod := "api -H Accept: application/vnd.github.raw repos/o/r/contents/go.mod?ref=" + requeueTestHead
	if count(ci) != 1 || count(goMod) != 2 {
		t.Errorf("over two runs the workflow was read %d times and go.mod %d; want once and twice", count(ci), count(goMod))
	}
}

// If the cache took a ref that may name a branch, a path outside the workflows folder, or an answer
// that was no clean read (a 404, a failure, a cut read, a signal, a gh that did not start, bytes
// that are not UTF-8), a later run would be served what a live read may not give, or a failure for
// good. If it kept a listing it cannot cut down to its entries' type, name and path, a later run
// could read it apart from the live one. If it answered a call whose context had ended, a stopped caller would read on. Each goes red:
// each such read is made live in both runs and leaves no entry. Each case's listing, a clean read,
// is the control that the cache is on: read once in all.
func TestWfCacheReadsLiveWhatItMustNotKeep(t *testing.T) {
	ci := wfcFile(wfcSHA, exWF+"ci.yml")
	for _, c := range []struct {
		name     string
		sha      string // the head's sha
		edit     func(h *wfcHost)
		live     [][]string // read in both runs, with no entry after
		listings int        // how many times the listing is read over both runs
	}{
		{name: "a short sha", sha: "abc1234def", live: [][]string{wfcListing("abc1234def"), wfcFile("abc1234def", exWF+"ci.yml")}, listings: 2},
		{name: "an uppercase sha", sha: strings.ToUpper(wfcSHA), live: [][]string{wfcListing(strings.ToUpper(wfcSHA))}, listings: 2},
		{name: "41 hex", sha: wfcSHA + "8", live: [][]string{wfcListing(wfcSHA + "8")}, listings: 2},
		{name: "paths outside the folder", sha: wfcSHA, edit: func(h *wfcHost) {
			paths := []string{"docs/x.yml", ".github/workflowsx/y.yml", exWF + "../z.yml", exWF + "./w.yml", exWF + "a//v.yml"}
			h.set(wfcListing(wfcSHA), wfcList(paths...))
			for _, p := range paths {
				h.set(wfcFile(wfcSHA, p), answered("on: push\n"))
			}
		}, live: [][]string{wfcFile(wfcSHA, "docs/x.yml"), wfcFile(wfcSHA, ".github/workflowsx/y.yml"), wfcFile(wfcSHA, exWF+"../z.yml"),
			wfcFile(wfcSHA, exWF+"./w.yml"), wfcFile(wfcSHA, exWF+"a//v.yml")}, listings: 1},
		{name: "a 404 listing", sha: wfcSHA, edit: func(h *wfcHost) { h.set(wfcListing(wfcSHA), failed(1, "HTTP 404: Not Found")) },
			live: [][]string{wfcListing(wfcSHA)}, listings: 2},
		{name: "a listing that is an object", sha: wfcSHA, edit: func(h *wfcHost) {
			h.set(wfcListing(wfcSHA), answered(`{"type": "file", "name": "ci.yml", "path": ".github/workflows/ci.yml"}`))
		}, live: [][]string{wfcListing(wfcSHA)}, listings: 2},
		{name: "a listing holding a string", sha: wfcSHA, edit: func(h *wfcHost) { h.set(wfcListing(wfcSHA), answered(`["ci.yml"]`)) },
			live: [][]string{wfcListing(wfcSHA)}, listings: 2},
		{name: "a failed file read", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, failed(1, "HTTP 500: oops")) }, live: [][]string{ci}, listings: 1},
		{name: "a cut read", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, iface.GhResult{Exit: -1, CutShort: true}) }, live: [][]string{ci}, listings: 1},
		{name: "a signal", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, iface.GhResult{Stdout: []byte("on: push\n"), Exit: -1, Signal: 9}) },
			live: [][]string{ci}, listings: 1},
		{name: "no start", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}) },
			live: [][]string{ci}, listings: 1},
		{name: "stdout not UTF-8", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, answered("on: push\n\xff")) }, live: [][]string{ci}, listings: 1},
		{name: "stderr not UTF-8", sha: wfcSHA, edit: func(h *wfcHost) { h.set(ci, iface.GhResult{Stdout: []byte("on: push\n"), Stderr: []byte("\xfe")}) },
			live: [][]string{ci}, listings: 1},
	} {
		dir := filepath.Join(t.TempDir(), "wf")
		d, host := wfcDeps(t, dir), wfcHead(t, c.sha)
		if c.edit != nil {
			c.edit(host)
		}
		first, second := wfcRun(d, host, c.sha), wfcRun(d, host, c.sha)
		if first != second {
			t.Errorf("%s: head gave %+v, then %+v; want the same twice", c.name, first, second)
		}
		if n := host.n(wfcListing(c.sha)); n != c.listings {
			t.Errorf("%s: the listing was read %d times over two runs; want %d", c.name, n, c.listings)
		}
		for _, r := range c.live {
			if n := host.n(r); n != 2 {
				t.Errorf("%s: %q was read %d times over two runs; want twice", c.name, r, n)
			}
			wfcAbsent(t, c.name, dir, r)
		}
	}
	// The control for the cases whose listing the cache may not keep: the same run at a full sha
	// reads the listing once.
	d, host := wfcDeps(t, filepath.Join(t.TempDir(), "wf")), wfcHead(t, wfcSHA)
	wfcRun(d, host, wfcSHA)
	wfcRun(d, host, wfcSHA)
	if n := host.n(wfcListing(wfcSHA)); n != 1 {
		t.Errorf("the control's listing was read %d times over two runs; want once", n)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := wfCacheWrap(Deps{Host: host, Store: d.Store, Getenv: d.Getenv}).Run(ctx, wfcListing(wfcSHA)...); !got.CutShort || host.n(wfcListing(wfcSHA)) != 2 {
		t.Errorf("a call whose context had ended gave %+v after %d listing reads; want it cut short by gh, after 2", got, host.n(wfcListing(wfcSHA)))
	}
}

// If a read took an entry by its key alone, an entry of another argv (or one hand-edited or broken)
// would be served in place of the read. Each goes red: the run reads live and gives the real line,
// and the entry it leaves names the call's argv.
func TestWfCacheTakesNoEntryOfAnotherArgv(t *testing.T) {
	listing := wfcListing(wfcSHA)
	for _, c := range []struct{ name, entry string }{
		{"another argv", `{"argv": ` + Dumps(wfcListing(wfcSHA2)) + `, "out": "[]"}`},
		{"no argv", `{"out": "[]"}`},
		{"an out that is no string", `{"argv": ` + Dumps(listing) + `, "out": []}`},
		{"an out that is not UTF-8", `{"argv": ` + Dumps(listing) + `, "out": "\udcff"}`},
		{"no JSON", `{"argv": `},
	} {
		dir := filepath.Join(t.TempDir(), "wf")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wfcEntry(dir, listing), []byte(c.entry), 0o600); err != nil {
			t.Fatal(err)
		}
		d, host := wfcDeps(t, dir), wfcHead(t, wfcSHA)
		got := wfcRun(d, host, wfcSHA)
		kept, err := os.ReadFile(wfcEntry(dir, listing))
		wantKept := `{"argv": ` + Dumps(listing) + `, "out": ` + Dumps(wfcKept(exWF+"ci.yml", exWF+"lint.yml")) + `}`
		if got != wfcWant(wfcSHA) || host.n(listing) != 1 || err != nil || string(kept) != wantKept {
			t.Errorf("%s: head gave %+v after %d listing reads, and left %q, %v; want %+v after 1, leaving %q",
				c.name, got, host.n(listing), kept, err, wfcWant(wfcSHA), wantKept)
		}
	}
}

// wfcStore is the real store, counting each stat and glob under dir and each write, with a hook
// after each write.
type wfcStore struct {
	store.Files
	dir                  string
	stats, globs, writes int
	mkdirs               int
	afterWrite           func(n int)
}

func (s *wfcStore) Stat(p string) (fs.FileInfo, error) {
	if strings.HasPrefix(p, s.dir) {
		s.stats++
	}
	return s.Files.Stat(p)
}

func (s *wfcStore) Glob(dir, pattern string) ([]string, error) {
	if strings.HasPrefix(dir, s.dir) {
		s.globs++
	}
	return s.Files.Glob(dir, pattern)
}

func (s *wfcStore) MkdirAll(p string) error {
	s.mkdirs++
	return s.Files.MkdirAll(p)
}

func (s *wfcStore) MakePrivateDir(p string) error {
	s.mkdirs++
	return s.Files.MakePrivateDir(p)
}

func (s *wfcStore) WriteAtomic(p string, data []byte) error {
	err := s.Files.WriteAtomic(p, data)
	s.writes++
	if s.afterWrite != nil {
		s.afterWrite(s.writes)
	}
	return err
}

// If the cache read the variable some other way than through Getenv, or wrote with it unset or
// empty, a run that never asked for a cache would leave files. This goes red: the store sees no write
// and every workflow read is made twice. The control, the variable set, writes.
func TestWfCacheIsOffWithTheVariableUnsetOrEmpty(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct {
		name   string
		getenv func(string) string
		writes bool
	}{
		{"unset", wfcEnv(map[string]string{"SWARM_OTHER": root}), false},
		{"empty", wfcEnv(map[string]string{wfCacheVar: ""}), false},
		{"no Getenv", nil, false},
		{"set (the control)", wfcEnv(map[string]string{wfCacheVar: filepath.Join(root, "wf")}), true},
	} {
		st := &wfcStore{dir: root}
		d, host := wfcDeps(t, ""), wfcHead(t, wfcSHA)
		d.Store, d.Getenv = st, c.getenv
		wfcRun(d, host, wfcSHA)
		wfcRun(d, host, wfcSHA)
		wrote := st.writes > 0 || st.mkdirs > 0
		if want := map[bool]int{false: 2, true: 1}[c.writes]; wrote != c.writes || host.n(wfcListing(wfcSHA)) != want {
			t.Errorf("%s: the store saw %d writes and %d mkdirs, and the listing was read %d times; want writes %v and %d reads",
				c.name, st.writes, st.mkdirs, host.n(wfcListing(wfcSHA)), c.writes, want)
		}
	}
}

// wfcPlant writes an entry named for argv's key into dir, with its mtime at mod, and gives its path.
func wfcPlant(t *testing.T, dir string, argv []string, mod time.Time) string {
	t.Helper()
	p := wfcEntry(dir, argv)
	if err := os.WriteFile(p, []byte(`{"argv": `+Dumps(argv)+`, "out": ""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
	return p
}

// wfcEntries is how many files in dir are named as entries.
func wfcEntries(t *testing.T, dir string) int {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range list {
		if wfCacheName.MatchString(e.Name()) {
			n++
		}
	}
	return n
}

// If the prune kept an entry past wfCacheMaxAge, or deleted a file that is no entry, the folder would
// grow for good or lose a file the cache never wrote. Either goes red: after a run's first write the
// 8-day entry is gone, and the 6-day entry and the files that are no entry are kept.
func TestWfCachePrunesEntriesPastSevenDays(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "wf")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := wfcPlant(t, dir, []string{"old"}, now.Add(-8*24*time.Hour))
	young := wfcPlant(t, dir, []string{"young"}, now.Add(-6*24*time.Hour))
	other := filepath.Join(dir, "notes.json")
	if err := os.WriteFile(other, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, now.Add(-30*24*time.Hour), now.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	d := wfcDeps(t, dir)
	wfcRun(d, wfcHead(t, wfcSHA), wfcSHA)
	_, oldErr := os.Stat(old)
	_, youngErr := os.Stat(young)
	_, otherErr := os.Stat(other)
	if !errors.Is(oldErr, fs.ErrNotExist) || youngErr != nil || otherErr != nil {
		t.Errorf("after a run the 8-day entry stats %v, the 6-day one %v and notes.json %v; want the first gone and the others kept",
			oldErr, youngErr, otherErr)
	}
}

// If the prune let the folder pass wfCacheMaxEntries, or deleted the newest in place of the oldest,
// the folder would grow for good or lose the entries a run still reads. If it ran on every write, a
// run would stat the whole folder once a file. Each goes red: with 2,001 entries, a run's first write
// leaves 2,000, the two oldest gone and the new one there, and its later writes stat no entry.
func TestWfCachePrunesTheOldestPastTwoThousandOnceARun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "wf")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	planted := make([]string, wfCacheMaxEntries+1) // planted[0] is the oldest
	for i := range planted {
		planted[i] = wfcPlant(t, dir, []string{"entry", strconv.Itoa(i)}, now.Add(-time.Hour-time.Duration(len(planted)-i)*time.Second))
	}
	st := &wfcStore{dir: dir}
	st.afterWrite = func(n int) {
		if n != 1 {
			return
		}
		_, oldest := os.Stat(planted[0])
		_, second := os.Stat(planted[1])
		_, third := os.Stat(planted[2])
		_, kept := os.Stat(wfcEntry(dir, wfcListing(wfcSHA)))
		if got := wfcEntries(t, dir); got != wfCacheMaxEntries || !errors.Is(oldest, fs.ErrNotExist) || !errors.Is(second, fs.ErrNotExist) ||
			third != nil || kept != nil {
			t.Errorf("after the first write the folder holds %d entries; the two oldest stat %v, %v, the third %v and the new one %v; "+
				"want %d, the two oldest gone and the others there", got, oldest, second, third, kept, wfCacheMaxEntries)
		}
		st.stats, st.globs = 0, 0
	}
	d := wfcDeps(t, dir)
	d.Store = st
	if got := wfcRun(d, wfcHead(t, wfcSHA), wfcSHA); got != wfcWant(wfcSHA) || st.writes != 3 || st.stats != 0 || st.globs != 0 {
		t.Errorf("head gave %+v after %d writes, whose later ones made %d stats and %d globs in the folder; want %+v after 3 writes, and none",
			got, st.writes, st.stats, st.globs, wfcWant(wfcSHA))
	}
}

// If the cache sat over the poll cache's host, pages would no longer see a pollHost and every pages
// read would go to gh; if the two shared a folder or entries, one would serve the other's. Each goes
// red: the second run reads gh only for the merge ref and the compare, the check-runs page from the
// poll cache's folder and the listing from this cache's.
func TestWfCacheSitsBeneathThePollCache(t *testing.T) {
	root := t.TempDir()
	poll, wf := filepath.Join(root, "poll-cache"), filepath.Join(root, "wf")
	d := wfcDeps(t, wf)
	d.Getenv = wfcEnv(map[string]string{wfCacheVar: wf, pollCacheVar: poll, pollSecondsVar: "60", pollAgeVar: filepath.Join(root, "age")})
	host := wfcHead(t, wfcSHA)
	first := wfcRun(d, host, wfcSHA)
	before := make(map[string]int, len(host.calls))
	for k, v := range host.calls {
		before[k] = v
	}
	second := wfcRun(d, host, wfcSHA)
	var again []string
	for k, v := range host.calls {
		if v > before[k] {
			again = append(again, k)
		}
	}
	want := []string{"api repos/o/r/commits/refs/pull/12/merge", "api repos/o/r/compare/main..." + wfcSHA}
	if first != wfcWant(wfcSHA) || second != first || !sameSet(again, want) {
		t.Errorf("head gave %+v, then %+v, the second run reading %q; want %+v twice, the second reading only %q", first, second, again, wfcWant(wfcSHA), want)
	}
	page := []string{"api", "--paginate", "repos/o/r/commits/" + wfcSHA + "/check-runs?per_page=100"}
	pageEntry := filepath.Join(poll, pollKey(pollForm(page, ""))+pollEntry)
	_, inPoll := os.Stat(pageEntry)
	_, pageInWf := os.Stat(wfcEntry(wf, page))
	_, inWf := os.Stat(wfcEntry(wf, wfcListing(wfcSHA)))
	_, listingInPoll := os.Stat(filepath.Join(poll, pollKey(pollForm(wfcListing(wfcSHA), ""))+pollEntry))
	if inPoll != nil || inWf != nil || !errors.Is(pageInWf, fs.ErrNotExist) || !errors.Is(listingInPoll, fs.ErrNotExist) {
		t.Errorf("the page's poll entry stats %v and its workflow entry %v; the listing's workflow entry %v and its poll entry %v; "+
			"want each in its own folder only", inPoll, pageInWf, inWf, listingInPoll)
	}
}

// sameSet reports whether a and b hold the same strings, in any order.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		if seen[s]--; seen[s] < 0 {
			return false
		}
	}
	return true
}

// If an entry lost bytes on the way to disk and back (non-ASCII, a \r, a NUL, quotes, backslashes),
// a cached workflow would read apart from a live one. This goes red: the second run's answer is the
// first's, byte for byte.
func TestWfCacheGivesBackTheBytesItKept(t *testing.T) {
	const text = "on: pull_request\r\nname: \"é \U0001F600\" \\ \x00  end\n"
	dir := filepath.Join(t.TempDir(), "wf")
	d, host := wfcDeps(t, dir), wfcHead(t, wfcSHA)
	h := wfCacheWrap(Deps{Host: host, Store: d.Store, Getenv: d.Getenv})
	args := wfcFile(wfcSHA, exWF+"ci.yml")
	host.set(args, answered(text))
	first := h.Run(t.Context(), args...)
	second := wfCacheWrap(Deps{Host: host, Store: d.Store, Getenv: d.Getenv}).Run(t.Context(), args...)
	if string(first.Stdout) != text || string(second.Stdout) != text || second.Exit != 0 || host.n(args) != 1 {
		t.Errorf("the reads gave %q, then %q (exit %d) after %d gh calls; want %q twice after 1", first.Stdout, second.Stdout, second.Exit, host.n(args), text)
	}
}

// If the cache used a folder other users can write, one of them could plant an entry, such as an
// empty listing that leaves a head waiting on no workflow. If it followed a symlink, the entries
// would land wherever it points, and a trailing slash makes Lstat follow one. If it chmodded a folder it did not make, a folder named by mistake
// would lose its mode. Each goes red: a missing folder is made 0700 and used; a folder at 0775, a
// symlink and a file leave the cache off, the planted entry untaken and the mode as it was.
func TestWfCacheUsesOnlyAPrivateFolder(t *testing.T) {
	listing := wfcListing(wfcSHA)
	planted := `{"argv": ` + Dumps(listing) + `, "out": "[]"}`
	for _, c := range []struct {
		name     string
		make     func(t *testing.T, dir string)
		listings int
		mode     os.FileMode // the folder's mode after both runs; 0 for no folder check
		slash    bool        // the variable ends in a slash
	}{
		{"a missing folder", func(*testing.T, string) {}, 1, 0o700, false},
		{"a missing folder, named with a trailing slash", func(*testing.T, string) {}, 1, 0o700, true},
		{"a folder at 0775 with a planted entry", func(t *testing.T, dir string) {
			wfcMkdir(t, dir, 0o775)
			if err := os.WriteFile(wfcEntry(dir, listing), []byte(planted), 0o644); err != nil {
				t.Fatal(err)
			}
		}, 2, 0o775, false},
		{"a symlink to a private folder", wfcLink, 2, 0, false},
		{"a symlink to a private folder, named with a trailing slash", wfcLink, 2, 0, true},
		{"a file", func(t *testing.T, dir string) {
			if err := os.WriteFile(dir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, 2, 0, false},
	} {
		dir := filepath.Join(t.TempDir(), "swarm", "wf")
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		c.make(t, dir)
		named := dir
		if c.slash {
			named += "/"
		}
		d, host := wfcDeps(t, named), wfcHead(t, wfcSHA)
		first, second := wfcRun(d, host, wfcSHA), wfcRun(d, host, wfcSHA)
		if first != wfcWant(wfcSHA) || second != first || host.n(listing) != c.listings {
			t.Errorf("%s: head gave %+v, then %+v, after %d listing reads; want %+v twice after %d",
				c.name, first, second, host.n(listing), wfcWant(wfcSHA), c.listings)
		}
		if c.mode != 0 {
			if info, err := os.Lstat(dir); err != nil || info.Mode().Perm() != c.mode {
				t.Errorf("%s: the folder is %v, %v after both runs; want mode %v", c.name, info, err, c.mode)
			}
		}
	}
	target := filepath.Join(t.TempDir(), "wf-target")
	wfcMkdir(t, target, 0o700)
	link := filepath.Join(filepath.Dir(target), "wf")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	wfcRun(wfcDeps(t, link), wfcHead(t, wfcSHA), wfcSHA)
	if list, err := os.ReadDir(target); err != nil || len(list) != 0 {
		t.Errorf("a symlinked folder's target holds %d files, %v; want none written through the link", len(list), err)
	}
}

// wfcLink makes dir a symlink to a private folder beside it.
func wfcLink(t *testing.T, dir string) {
	t.Helper()
	wfcMkdir(t, dir+"-target", 0o700)
	if err := os.Symlink(dir+"-target", dir); err != nil {
		t.Fatal(err)
	}
}

// wfcMkdir makes dir at mode, whatever the umask.
func wfcMkdir(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if err := os.Mkdir(dir, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
}

// If the cache cleaned the folder's path before it named an entry, a path with a symlink and then a
// .. would check one folder and read and write another, which may be shared, so an entry planted
// there would be taken. This goes red: with base/link/../wf, where link points at other/sub, the
// entries go to other/wf, which the cache made private, and base/wf's planted empty listing is left
// untaken.
func TestWfCacheKeepsEntriesInTheFolderItChecked(t *testing.T) {
	root := t.TempDir()
	base, sub := filepath.Join(root, "base"), filepath.Join(root, "other", "sub")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	listing := wfcListing(wfcSHA)
	shared := filepath.Join(base, "wf")
	wfcMkdir(t, shared, 0o775)
	planted := `{"argv": ` + Dumps(listing) + `, "out": "[]"}`
	if err := os.WriteFile(wfcEntry(shared, listing), []byte(planted), 0o644); err != nil {
		t.Fatal(err)
	}
	d, host := wfcDeps(t, base+"/link/../wf"), wfcHead(t, wfcSHA)
	first, second := wfcRun(d, host, wfcSHA), wfcRun(d, host, wfcSHA)
	if first != wfcWant(wfcSHA) || second != first || host.n(listing) != 1 {
		t.Errorf("head gave %+v, then %+v, after %d listing reads; want %+v twice after 1", first, second, host.n(listing), wfcWant(wfcSHA))
	}
	checked := filepath.Join(root, "other", "wf")
	info, err := os.Lstat(checked)
	kept, keptErr := os.ReadFile(wfcEntry(checked, listing))
	left, leftErr := os.ReadFile(wfcEntry(shared, listing))
	if err != nil || info.Mode().Perm() != wfCacheDirMode || keptErr != nil || len(kept) == 0 || leftErr != nil || string(left) != planted {
		t.Errorf("other/wf is %v, %v holding %q, %v; base/wf's entry holds %q, %v; want other/wf at 0700 with the listing, and base/wf's entry as planted",
			info, err, kept, keptErr, left, leftErr)
	}
}
