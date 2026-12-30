package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// leadBasesTestSHA is the base's head in every pass here.
var leadBasesTestSHA = strings.Repeat("a", 40)

// leadBasesTestRed is ci_gate base's read of the head's check runs: one failed, its first line's checks.
const leadBasesTestRed = `{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "failure", ` +
	`"html_url": "https://github.com/o/proj/runs/3", "completed_at": "2026-12-12T00:00:00Z", "app": {"id": 15368}}]}`

// leadBasesTestAnswers is gh's answers for the project's repo, o/proj, whose default branch main is at
// leadBasesTestSHA, red, and whose one story PR is open.
var leadBasesTestAnswers = map[string]string{
	"repo view https://github.com/o/proj.git --json nameWithOwner -q .nameWithOwner":       "o/proj\n",
	"api --jq .default_branch repos/o/proj":                                                "main\n",
	"api --jq .sha repos/o/proj/commits/main":                                              leadBasesTestSHA + "\n",
	"api --paginate repos/o/proj/commits/" + leadBasesTestSHA + "/check-runs?per_page=100": leadBasesTestRed,
	"api --paginate repos/o/proj/commits/" + leadBasesTestSHA + "/status?per_page=100":     `{"state": "pending", "statuses": [], "total_count": 0}`,
	"pr list -R o/proj " + strings.Join(leadBasesTestListArgs, " "): `[{"url":"https://github.com/o/proj/pull/7","headRefName":"story/s","headRefOid":"` +
		leadBasesTestSHA + `","mergeable":"CONFLICTING","createdAt":"2026-11-01T00:00:00Z","isCrossRepository":false,"statusCheckRollup":[]}]`,
}

// leadBasesTestListArgs is open_story_prs' gh pr list after `-R <owner/repo>`.
var leadBasesTestListArgs = []string{"--state", "open", "--limit", "1000",
	"--json", "url,headRefName,headRefOid,mergeable,statusCheckRollup,createdAt,isCrossRepository,baseRefName"}

// leadBasesTestHost is a gh that answers from a table, fails every call it has no answer for, and keeps
// each call with how long its context had left. A call named in hang waits for its context to end.
type leadBasesTestHost struct {
	answers map[string]string
	hang    string
	mu      sync.Mutex
	calls   []string
	left    map[string]time.Duration
}

func (h *leadBasesTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.mu.Lock()
	h.calls = append(h.calls, key)
	if d, ok := ctx.Deadline(); ok {
		if h.left == nil {
			h.left = map[string]time.Duration{}
		}
		h.left[key] = time.Until(d)
	}
	h.mu.Unlock()
	if key == h.hang {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	out, ok := h.answers[key]
	if !ok {
		return iface.GhResult{Stderr: []byte("gh: HTTP 502\n"), Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(out)}
}

// count is how many calls h was given with args.
func (h *leadBasesTestHost) count(key string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, c := range h.calls {
		if c == key {
			n++
		}
	}
	return n
}

// leadBasesTestRepo is a git whose every clone has origin github.com/o/<the clone's folder name>.
type leadBasesTestRepo struct{}

func (leadBasesTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if len(call.Args) == 3 && call.Args[0] == "remote" {
		return iface.GitResult{Stdout: "https://github.com/o/" + filepath.Base(call.Dir) + ".git\n"}, nil
	}
	return iface.GitResult{Code: 1}, nil
}

func (leadBasesTestRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic(doubleRanSigner)
}
func (leadBasesTestRepo) LookPath(string) (string, error)                { panic(doubleRanSigner) }
func (leadBasesTestRepo) Probe(iface.Probe, time.Duration) (bool, error) { panic(doubleRanSigner) }

// leadBasesTestFx is a project, o/proj, a git checkout with its board's lead folder, and a plugin root with
// no swarm.sh: an entry that asks bash fails.
type leadBasesTestFx struct {
	proj, home, bases string
}

func leadBasesTestSetup(t *testing.T) leadBasesTestFx {
	t.Helper()
	root := t.TempDir()
	fx := leadBasesTestFx{proj: filepath.Join(root, "proj"), home: filepath.Join(root, "home")}
	fx.bases = filepath.Join(fx.proj, ".swarm", "lead", "bases")
	for _, d := range []string{filepath.Join(fx.proj, ".git"), filepath.Dir(fx.bases), filepath.Join(fx.home, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return fx
}

// leadBasesTestMemory is stdin as lead_exchange writes it: the memory's values, then the input, each
// after a 0x1e byte, and the here-string's newline.
func leadBasesTestMemory(m prqueue.Memory, input string) string {
	s := string(prqueue.RunSep)
	return m.Repos + s + m.PRsFails + s + m.BaseOf + s + m.BaseFails + s + input + "\n"
}

// leadBasesTestRun runs entry with args and stdin in fx's frame, and gives its exit, stdout and stderr.
func leadBasesTestRun(t *testing.T, fx leadBasesTestFx, host iface.CodeHost, entry func(*call, iface.CodeHost, iface.Repo) int,
	stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errb, store: store.Files{},
		frame: frame{home: fx.home, project: fx.proj, board: filepath.Join(fx.proj, "docs")}}
	code := entry(c, host, leadBasesTestRepo{})
	return code, out.String(), errb.String()
}

// leadBasesTestBack is the entry's own output and the memory it printed back, as lead_exchange splits
// them, or false when the answer holds no memory.
func leadBasesTestBack(out string) (string, prqueue.Memory, bool) {
	v := strings.Split(out, string(prqueue.RunSep))
	if len(v) < 5 {
		return "", prqueue.Memory{}, false
	}
	n := len(v)
	return strings.Join(v[:n-4], string(prqueue.RunSep)), prqueue.Memory{Repos: v[n-4], PRsFails: v[n-3], BaseOf: v[n-2], BaseFails: v[n-1]}, true
}

// If the memory were read after the input, or the here-string's newline left on the input, an input
// that holds the 0x1e byte, or none, would read as another memory or another story: this goes red.
func TestLeadBasesStdin(t *testing.T) {
	s := string(prqueue.RunSep)
	for name, tc := range map[string]struct {
		in    string
		m     prqueue.Memory
		input string
		bad   bool
	}{
		"empty memory, no input": {in: s + s + s + s + "\n"},
		"a full memory and an input": {in: ". o/r\n" + s + ". 2" + s + "o/r main\n" + s + "o/r\t1" + s + "a\x1f.\nb\x1frx\n",
			m: prqueue.Memory{Repos: ". o/r\n", PRsFails: ". 2", BaseOf: "o/r main\n", BaseFails: "o/r\t1"}, input: "a\x1f.\nb\x1frx"},
		"an input that holds the byte":  {in: s + s + s + s + "x" + s + "y\n", input: "x" + s + "y"},
		"only the one newline goes":     {in: s + s + s + s + "x\n\n", input: "x\n"},
		"the memory alone is too short": {in: s + s + s, bad: true},
		"no stdin":                      {in: "", bad: true},
	} {
		t.Run(name, func(t *testing.T) {
			m, input, err := leadBasesStdin(strings.NewReader(tc.in))
			if (err != nil) != tc.bad {
				t.Fatalf("err %v, want an error %v", err, tc.bad)
			}
			if !tc.bad && (m != tc.m || input != tc.input) {
				t.Errorf("memory %+v, input %q; want %+v, %q", m, input, tc.m, tc.input)
			}
		})
	}
}

// If _lead-nwo printed no memory after a code of 1 or 2, or bash could not tell a failed run from a repo
// with no clone, lead_nwo would read a usage error as "no clone" and drop the repo's lines: this goes red.
func TestLeadBasesNwoCodes(t *testing.T) {
	fx := leadBasesTestSetup(t)
	cached := prqueue.Memory{Repos: ". o/cached\n"}
	for name, tc := range map[string]struct {
		answers  map[string]string
		mem      prqueue.Memory
		args     []string
		code     int
		nwo      string
		repos    string
		noMemory bool
	}{
		"a name the memory has asks gh nothing": {mem: cached, args: []string{"30", "."}, nwo: "o/cached", repos: ". o/cached\n"},
		"gh names it, and the memory keeps it":  {answers: leadBasesTestAnswers, args: []string{"30", "."}, nwo: "o/proj", repos: ". o/proj\n"},
		"gh fails: 1, with the memory back":     {args: []string{"30", "."}, code: 1},
		"no clone: 2, with the memory back":     {args: []string{"30", "nosuch"}, code: 2},
		"a bad argument: no memory":             {args: []string{"30"}, code: exitUsage, noMemory: true},
		"a bad wait: no memory":                 {args: []string{"soon", "."}, code: exitUsage, noMemory: true},
	} {
		t.Run(name, func(t *testing.T) {
			host := &leadBasesTestHost{answers: tc.answers}
			code, out, _ := leadBasesTestRun(t, fx, host, leadBasesNwo, leadBasesTestMemory(tc.mem, ""), tc.args...)
			nwo, m, ok := leadBasesTestBack(out)
			if code != tc.code || ok == tc.noMemory {
				t.Fatalf("exit %d, memory back %v; want %d, %v (out %q)", code, ok, tc.code, !tc.noMemory, out)
			}
			if ok && (nwo != tc.nwo || m.Repos != tc.repos) {
				t.Errorf("printed %q and repos %q; want %q and %q", nwo, m.Repos, tc.nwo, tc.repos)
			}
			if name == "a name the memory has asks gh nothing" && len(host.calls) != 0 {
				t.Errorf("gh calls %q; want none", host.calls)
			}
		})
	}
}

// If _open-story-prs dropped a story on stdin, or printed the memory it was handed and not the one the
// pass left, the next pass would read the repo's name again or lose its count: this goes red.
func TestLeadBasesOpenRows(t *testing.T) {
	fx := leadBasesTestSetup(t)
	host := &leadBasesTestHost{answers: leadBasesTestAnswers}
	code, out, errs := leadBasesTestRun(t, fx, host, leadBasesOpen, leadBasesTestMemory(prqueue.Memory{PRsFails: ". 2"}, "s\x1f"), "30", "3")
	rows, m, ok := leadBasesTestBack(out)
	want := "= . o/proj\n+ o/proj s https://github.com/o/proj/pull/7 " + leadBasesTestSHA + " CONFLICTING not 1793491200\n"
	if code != 0 || !ok || rows != want {
		t.Fatalf("exit %d, rows %q (stderr %q); want 0, %q", code, rows, errs, want)
	}
	if m.Repos != ". o/proj\n" || m.PRsFails != "" {
		t.Errorf("memory back %+v; want the repo named and its count cleared", m)
	}
	code, out, _ = leadBasesTestRun(t, fx, host, leadBasesOpen, leadBasesTestMemory(m, "s\x1f"), "30", "3")
	if _, _, ok := leadBasesTestBack(out); code != 0 || !ok || host.count(strings.Join([]string{"repo", "view", "https://github.com/o/proj.git", "--json", "nameWithOwner", "-q", ".nameWithOwner"}, " ")) != 1 {
		t.Errorf("a second pass with that memory: exit %d, calls %q; want one repo view in all", code, host.calls)
	}
	if code, out, _ := leadBasesTestRun(t, fx, host, leadBasesOpen, "no memory", "30", "3"); code != exitUsage || out != "" {
		t.Errorf("a stdin with no memory: exit %d, out %q; want exitUsage and nothing", code, out)
	}
}

// If an argument fed another read's bound, such as BASE_HEAD_WAIT's to the repo's name, a hung gh would
// run past the bound wait --lead counts on: this goes red. Each bound here is a different number of
// seconds, so each read's deadline names the argument it came from.
func TestLeadBasesBounds(t *testing.T) {
	fx := leadBasesTestSetup(t)
	bases := &leadBasesTestHost{answers: leadBasesTestAnswers}
	if code, _, errs := leadBasesTestRun(t, fx, bases, leadBasesBases, leadBasesTestMemory(prqueue.Memory{}, ""), "7", "3", "11", "13", fx.bases); code != 0 {
		t.Fatalf("_lead-bases exit %d, stderr %q", code, errs)
	}
	open := &leadBasesTestHost{answers: leadBasesTestAnswers}
	if code, _, errs := leadBasesTestRun(t, fx, open, leadBasesOpen, leadBasesTestMemory(prqueue.Memory{}, "s\x1f"), "5", "3"); code != 0 {
		t.Fatalf("_open-story-prs exit %d, stderr %q", code, errs)
	}
	nwo := &leadBasesTestHost{answers: leadBasesTestAnswers}
	if code, _, errs := leadBasesTestRun(t, fx, nwo, leadBasesNwo, leadBasesTestMemory(prqueue.Memory{}, ""), "3", "."); code != 0 {
		t.Fatalf("_lead-nwo exit %d, stderr %q", code, errs)
	}
	view := "repo view https://github.com/o/proj.git --json nameWithOwner -q .nameWithOwner"
	for _, tc := range []struct {
		host *leadBasesTestHost
		key  string
		want time.Duration
	}{
		{bases, view, 7 * time.Second},
		{bases, "api --jq .default_branch repos/o/proj", 11 * time.Second},
		{bases, "api --jq .sha repos/o/proj/commits/main", 11 * time.Second},
		{bases, "api --paginate repos/o/proj/commits/" + leadBasesTestSHA + "/check-runs?per_page=100", 13 * time.Second},
		{open, view, 5 * time.Second},
		{open, "pr list -R o/proj " + strings.Join(leadBasesTestListArgs, " "), 5 * time.Second},
		{nwo, view, 3 * time.Second},
	} {
		left, ok := tc.host.left[tc.key]
		if !ok || left > tc.want || left < tc.want-2*time.Second {
			t.Errorf("%s: %s left of its bound; want just under %s", tc.key, left, tc.want)
		}
	}
}

// If the head read's bound were not BASE_HEAD_WAIT's, a gh that hangs there would hold the heads pass
// past it, and the base's line would not stand: this goes red.
func TestLeadBasesHungHead(t *testing.T) {
	fx := leadBasesTestSetup(t)
	old := "o/proj main " + strings.Repeat("b", 40) + " green 1790000000\n"
	if err := os.WriteFile(fx.bases, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	host := &leadBasesTestHost{answers: leadBasesTestAnswers, hang: "api --jq .sha repos/o/proj/commits/main"}
	start := time.Now()
	code, out, errs := leadBasesTestRun(t, fx, host, leadBasesBases, leadBasesTestMemory(prqueue.Memory{}, ""), "30", "3", "1", "60", fx.bases)
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("a hung head read held the pass %s; want about 1 s", took)
	}
	got, _ := os.ReadFile(fx.bases)
	_, m, ok := leadBasesTestBack(out)
	if code != 0 || !ok || string(got) != old || m.BaseFails != "\no/proj main\t1" {
		t.Errorf("exit %d, bases %q, fails %q (stderr %q); want 0, the old line, and one failed read", code, got, m.BaseFails, errs)
	}
}

// If a red line's checks kept their URLs, or a control character CI printed, the lead's main-red: line and
// the fix-main story would quote them; if a red base whose required checks cannot be read had no closed line,
// the lead would be told to run merges that merge refuses: this goes red.
func TestLeadBasesRedChecks(t *testing.T) {
	fx := leadBasesTestSetup(t)
	reds := leadBasesTestSHA + " o/proj main test"
	host := &leadBasesTestHost{answers: leadBasesTestAnswers}
	code, out, errs := leadBasesTestRun(t, fx, host, leadBasesBases, leadBasesTestMemory(prqueue.Memory{}, reds), "30", "3", "30", "60", fx.bases)
	got, _ := os.ReadFile(fx.bases)
	red, closed, _ := strings.Cut(string(got), "\n")
	f := strings.Fields(red)
	own, m, ok := leadBasesTestBack(out)
	if code != 0 || !ok || own != "" || len(f) < 6 || strings.Join(f[:4], " ") != "o/proj main "+leadBasesTestSHA+" red" ||
		!strings.HasSuffix(red, " test (failure)") {
		t.Fatalf("exit %d, own output %q, bases %q (stderr %q); want the red line with its checks, no URL", code, own, got, errs)
	}
	if !strings.HasPrefix(closed, "o/proj main "+leadBasesTestSHA+" closed ") {
		t.Errorf("bases %q; want a closed line after the red one, as the base's required checks could not be read", got)
	}
	if m.Repos != ". o/proj\n" || m.BaseOf != "o/proj main\n" {
		t.Errorf("memory back %+v; want the repo and its base", m)
	}
	if got := leadBasesRedChecks("te\x01st (failure) https://u/1; lint (cancelled) https://u/2"); got != "test (failure); lint (cancelled)" {
		t.Errorf("leadBasesRedChecks = %q; want each URL and the control character taken off", got)
	}
}

// leadBasesTestGreenGh is a gh that says main is at fixMainTestGreen, and asks the next gh on PATH, which it
// is given, for the rest.
const leadBasesTestGreenGh = `case "$*" in
  "api --jq .sha "*/commits/main) echo ` + fixMainTestGreen + ` ;;
  *) exec "%s" "$@" ;;
esac`

// If a pass that read a base green did not clear the red main it holds, or cleared another key's, the red's
// fix-main story would stay to be built: this goes red.
func TestLeadBasesClearsRed(t *testing.T) {
	w := fixMainTestSetup(t)
	if code, _, errs := w.run(t, fixMainRunName, ".", "main", fixMainTestRed); code != 0 {
		t.Fatalf("_fix-main: exit %d, stderr %q", code, errs)
	}
	leadReadsTestStub(t, "gh", strings.Replace(leadBasesTestGreenGh, "%s", filepath.Join(w.root, "stub", "gh"), 1))
	bases := filepath.Join(w.proj, ".swarm", "lead", "bases")
	if err := os.MkdirAll(filepath.Dir(bases), 0o700); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	c := &call{args: []string{"30", "3", "30", "60", bases}, stdout: &out, stderr: &errs, frame: readFrame(w.env), store: store.Files{},
		stdin: strings.NewReader(leadBasesTestMemory(prqueue.Memory{Repos: ". o/r\n", BaseOf: fixMainTestKey + "\n"}, fixMainTestRed+" "+fixMainTestKey+" test (failure)"))}
	if code := entries["_lead-bases"].run(c); code != 0 {
		t.Fatalf("_lead-bases: exit %d, stderr %q", code, errs.String())
	}
	if got := refsRead(t, bases); !strings.HasPrefix(got, fixMainTestKey+" "+fixMainTestGreen+" green ") {
		t.Errorf("bases %q; want main green at %s (stderr %q)", got, fixMainTestGreen, errs.String())
	}
	if want := "main-green " + fixMainTestGreen; !strings.Contains(w.logged(t), want) {
		t.Errorf("events.tsv holds %q; want a %s line", w.logged(t), want)
	}
	if _, err := os.Stat(w.story); err == nil {
		t.Error("the cleared red's story is still on the board")
	}
}

// leadBasesTestHung is a gh that starts a child, writes the child's pid beside itself, and waits on it,
// as the gh shim waits on the real gh: a kill of the gh alone leaves the child running. With no argument it
// does nothing.
const leadBasesTestHung = `#!/bin/sh
[ $# -gt 0 ] || exit 0
sleep 30 &
echo $! > "$(dirname "$0")/child"
wait
`

// If the entries' gh were not in a group of its own that a read's bound kills whole, a gh that hangs
// past LEAD_PRS_WAIT would leave what it started running after every heads pass, where bash's within
// killed it: this goes red. It runs each registered entry, with its real gh, on a hung gh stub.
func TestLeadBasesHungGhGroup(t *testing.T) {
	for _, tc := range []struct {
		entry, stdin string
		args         []string
	}{
		{"_lead-nwo", leadBasesTestMemory(prqueue.Memory{}, ""), []string{"1", "."}},
		{"_open-story-prs", leadBasesTestMemory(prqueue.Memory{Repos: ". o/proj\n"}, "s\x1f"), []string{"1", "3"}},
		{"_lead-bases", leadBasesTestMemory(prqueue.Memory{Repos: ". o/proj\n", BaseOf: "o/proj main\n"}, ""), []string{"30", "3", "1", "60", "bases"}},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			fx := leadBasesTestSetup(t)
			// A real clone, as the registered _lead-nwo reads its origin with the real git.
			for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/o/proj.git"}} {
				if out, err := exec.Command("git", append([]string{"-C", fx.proj}, a...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v %s", a, err, out)
				}
			}
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, "gh"), leadBasesTestHung)
			// macOS checks a new script on its first run, for seconds on a busy machine: run it once here,
			// with no argument, so the read's 1 s is not spent on the check.
			if err := exec.Command(filepath.Join(bin, "gh")).Run(); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":/usr/bin:/bin")
			args := tc.args
			if tc.entry == "_lead-bases" {
				args = append(args[:4:4], fx.bases)
			}
			var out, errb bytes.Buffer
			c := &call{args: args, stdin: strings.NewReader(tc.stdin), stdout: &out, stderr: &errb, store: store.Files{},
				frame: frame{home: fx.home, project: fx.proj, board: filepath.Join(fx.proj, "docs")}}
			start := time.Now()
			entries[tc.entry].run(c)
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("a hung gh held %s for %s; want about its 1 s bound", tc.entry, took)
			}
			b, err := os.ReadFile(filepath.Join(bin, "child"))
			if err != nil {
				t.Fatalf("the stub never ran: %v (stderr %q)", err, errb.String())
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			for until := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(until); {
				time.Sleep(50 * time.Millisecond)
			}
			if err := syscall.Kill(pid, 0); err == nil {
				t.Errorf("%s: the child of the hung gh, pid %d, still runs past the read's bound", tc.entry, pid)
			}
		})
	}
}

// If the heads pass read a base red on a run a person cancelled after a newer run of that workflow passed
// on the same commit, wait --lead and next would call main red and start a fix-main run (issue 3088);
// if it read green with no newer run, a red main would go unseen. Each goes red.
func TestLeadBasesNewestRunDecides(t *testing.T) {
	commit := "api --paginate repos/o/proj/commits/" + leadBasesTestSHA
	check := func(id, conclusion string) string {
		return `{"id": ` + id + `, "name": "promote", "status": "completed", "conclusion": "` + conclusion +
			`", "html_url": "https://github.com/o/proj/actions/runs/` + id + `/job/1"}`
	}
	run := func(id, event string) string {
		return `{"id": ` + id + `, "path": ".github/workflows/promote.yml", "event": "` + event + `", "head_sha": "` + leadBasesTestSHA +
			`", "status": "completed", "run_attempt": 1}`
	}
	for _, tc := range []struct{ name, checks, want string }{
		{"a newer run passed", `{"total_count": 2, "check_runs": [` + check("2", "success") + ", " + check("1", "cancelled") + `]}`, " green "},
		{"no newer run", `{"total_count": 1, "check_runs": [` + check("1", "cancelled") + `]}`, " red "},
	} {
		fx := leadBasesTestSetup(t)
		answers := maps.Clone(leadBasesTestAnswers)
		answers[commit+"/check-runs?per_page=100"] = tc.checks
		answers["api --paginate repos/o/proj/actions/runs?head_sha="+leadBasesTestSHA+"&per_page=100"] =
			`{"total_count": 2, "workflow_runs": [` + run("2", "workflow_dispatch") + ", " + run("1", "push") + `]}`
		code, _, errs := leadBasesTestRun(t, fx, &leadBasesTestHost{answers: answers}, leadBasesBases,
			leadBasesTestMemory(prqueue.Memory{}, ""), "30", "3", "30", "60", fx.bases)
		got, _ := os.ReadFile(fx.bases)
		if code != 0 || !strings.HasPrefix(string(got), "o/proj main "+leadBasesTestSHA+tc.want) {
			t.Errorf("%s: exit %d, bases %q (stderr %q); want main%sthere", tc.name, code, got, errs, tc.want)
		}
	}
}
