package fixmain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// clearTestFile holds what bash's functions gave for each case below.
const clearTestFile = "testdata/clear/recorded.json"

// clearTestFrom, when set, names the root of a tree whose bin/lib still has clear_red_main, green_mains
// and main_red_run: TestClearRecord then runs them over each case, with that tree's own _ci-gate, and
// writes clearTestFile.
var clearTestFrom = flag.String("fixmain-clear-record", "", "record "+clearTestFile+" from this repo root's bin/lib")

const (
	clearTestKey   = "o/r main"
	clearTestWhy   = "CI on main is green"
	clearTestHeld  = 3 // _board-lock take's exit for a lock still held
	clearTestFails = 4 // its exit for any other failure
	// clearTestBoard is board_paths' lines, the newline $( ) drops at their end.
	clearTestBoard = "docs/stories/\ndocs/epics/\n"
)

// Shas: a and b are reds, c and d heads.
var clearTestA, clearTestB, clearTestC, clearTestD = redsTestSHA("a"), redsTestSHA("b"), redsTestSHA("c"), redsTestSHA("d")

// clearTestAnswer is gh's answer to one call, found by the call's last argument.
type clearTestAnswer struct {
	path, out, err string
	exit           int
}

// clearTestCase is one call: fn is the bash function and args its arguments. events is events.tsv, and
// meanwhile the lines added to it as the lock is taken. nwo is lead_nwo's exit, lock _board-lock take's.
type clearTestCase struct {
	name, fn          string
	args              []string
	events, meanwhile string
	gh                []clearTestAnswer
	nwo, lock         int
}

// clearTestCheck is a check run on a head: a conclusion, or a status that has none yet.
func clearTestCheck(name, state string) string {
	status, conclusion := "completed", `"`+state+`"`
	if state == "in_progress" {
		status, conclusion = state, "null"
	}
	return fmt.Sprintf(`{"name":%q,"status":%q,"conclusion":%s,"html_url":"https://ci.example/%s"}`, name, status, conclusion, name[:1])
}

// clearTestCI is the reads of sha's CI: a commit that changes file, on parent, whose history has each red.
func clearTestCI(sha, file, parent string, checks ...string) []clearTestAnswer {
	at := "repos/o/r/commits/" + sha
	out := []clearTestAnswer{
		{path: at, out: fmt.Sprintf(`{"files":[{"filename":%q}],"parents":[{"sha":%q}]}`, file, parent)},
		{path: "repos/o/r/actions/runs?head_sha=" + sha + "&per_page=100", out: `{"total_count":0,"workflow_runs":[]}`},
		{path: at + "/check-runs?per_page=100", out: fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(checks), strings.Join(checks, ","))},
		{path: at + "/status?per_page=100", out: `{"total_count":0,"statuses":[]}`},
	}
	for _, red := range []string{clearTestA, clearTestB} {
		out = append(out, clearTestAnswer{path: "repos/o/r/compare/" + red + "..." + sha, out: `{"behind_by":0}`})
	}
	return out
}

// clearTestHead is the read of base's head.
func clearTestHead(base, sha string) clearTestAnswer {
	return clearTestAnswer{path: "repos/o/r/commits/" + base, out: sha + "\n"}
}

// clearTestRules is the reads of what base requires.
func clearTestRules(base string, required ...string) []clearTestAnswer {
	var checks []string
	for _, r := range required {
		checks = append(checks, fmt.Sprintf(`{"context":%q}`, r))
	}
	base = strings.ReplaceAll(base, "/", "%2F")
	return []clearTestAnswer{
		{path: "repos/o/r/rules/branches/" + base + "?per_page=100",
			out: `[{"type":"required_status_checks","parameters":{"required_status_checks":[` + strings.Join(checks, ",") + `]}}]`},
		{path: "repos/o/r/branches/" + base + "/protection", err: "gh: Branch not protected (HTTP 404)\n", exit: 1},
	}
}

func clearTestGhs(answers ...[]clearTestAnswer) []clearTestAnswer { return slices.Concat(answers...) }

// clearTestRedOn is a main-red of key at sha on checks.
func clearTestRedOn(sha, key, checks string) string {
	return redsTestRow("main-red", sha, key+" "+checks)
}

func clearTestCases() []clearTestCase {
	const red = "test (linux) (failure); lint (timed_out)"
	pass := []string{clearTestCheck("test (linux)", "success"), clearTestCheck("lint", "success")}
	fixed := clearTestGhs(clearTestRules("main"), clearTestCI(clearTestC, "a.go", clearTestA, pass...))
	a, b := clearTestRedOn(clearTestA, clearTestKey, red), clearTestRedOn(clearTestB, clearTestKey, red)
	clears := func(name string, c clearTestCase) clearTestCase {
		c.name, c.fn = "clear: "+name, "clear_red_main"
		if c.args == nil {
			c.args = []string{clearTestKey, clearTestC, clearTestWhy}
		}
		return c
	}
	greens := func(name string, c clearTestCase) clearTestCase {
		c.name, c.fn = "greens: "+name, "green_mains"
		return c
	}
	// A run on main at a, its head there, where main requires required and a has checks.
	runs := func(name string, required []string, checks ...string) clearTestCase {
		return clearTestCase{name: "run: " + name, fn: "main_red_run", args: []string{".", "main", clearTestA},
			gh: clearTestGhs([]clearTestAnswer{clearTestHead("main", clearTestA)}, clearTestRules("main", required...),
				clearTestCI(clearTestA, "a.go", clearTestD, checks...))}
	}
	card, test, lint := clearTestCheck("scorecard", "failure"), clearTestCheck("test", "failure"), clearTestCheck("lint", "in_progress")
	with := func(c clearTestCase, set func(c *clearTestCase)) clearTestCase { set(&c); return c }
	unread := func(path string) func(c *clearTestCase) {
		return func(c *clearTestCase) {
			c.gh = slices.DeleteFunc(c.gh, func(a clearTestAnswer) bool { return strings.HasPrefix(a.path, path) })
		}
	}
	other := clearTestRedOn(clearTestB, "o/r release/v1", "test (failure)")
	return []clearTestCase{
		clears("main-green and the retire", clearTestCase{events: a, gh: fixed}),
		clears("the newest red of the key", clearTestCase{events: a + b + other, gh: fixed}),
		clears("a key with no red", clearTestCase{events: other, gh: fixed}),
		clears("a key is text, not a pattern", clearTestCase{events: a, gh: fixed, args: []string{"o/r m.in", clearTestC, clearTestWhy}}),
		clears("a red main-green cleared already", clearTestCase{events: a + redsTestGreen(clearTestKey, "a"), gh: fixed}),
		clears("a check that went red has no run that passed", clearTestCase{events: a,
			gh: clearTestGhs(clearTestRules("main"), clearTestCI(clearTestC, "a.go", clearTestA, pass[0]))}),
		clears("CI cannot be read", clearTestCase{events: a}),
		clears("a board-only commit is judged by its parent", clearTestCase{events: a,
			gh: clearTestGhs(clearTestRules("main"), clearTestCI(clearTestC, "docs/epics/e.md", clearTestD, pass...), clearTestCI(clearTestD, "a.go", clearTestA, pass[0]))}),
		clears("a red logged meanwhile", clearTestCase{events: a, gh: fixed, meanwhile: b}),
		clears("the red cleared meanwhile", clearTestCase{events: a, gh: fixed, meanwhile: redsTestGreen(clearTestKey, "a")}),
		clears("another base's red logged meanwhile", clearTestCase{events: a, gh: fixed, meanwhile: other}),
		clears("a base with a slash", clearTestCase{events: other, args: []string{"o/r release/v1", clearTestC, "green"},
			gh: clearTestGhs(clearTestRules("release/v1"), clearTestCI(clearTestC, "a.go", clearTestB, clearTestCheck("test", "success")))}),
		clears("the lock is held", clearTestCase{events: a, gh: fixed, lock: clearTestHeld}),
		clears("the lock cannot be taken", clearTestCase{events: a, gh: fixed, lock: clearTestFails}),

		greens("no red", clearTestCase{}),
		greens("a head unread, one that is no sha, and one cleared", clearTestCase{
			events: clearTestRedOn(clearTestA, "o/r gone", red) + clearTestRedOn(clearTestA, "o/r odd", red) + b,
			gh:     clearTestGhs([]clearTestAnswer{clearTestHead("odd", "null"), clearTestHead("main", clearTestC)}, fixed)}),
		greens("a clear that fails stops it", clearTestCase{events: a + other, lock: clearTestHeld,
			gh: clearTestGhs([]clearTestAnswer{clearTestHead("main", clearTestC), clearTestHead("release/v1", clearTestC)}, fixed)}),

		{name: "run: a short sha", fn: "main_red_run", args: []string{".", "main", clearTestA[:7]}},
		{name: "run: no base", fn: "main_red_run", args: []string{".", "", clearTestA}},
		{name: "run: a base with a space", fn: "main_red_run", args: []string{".", "ma in", clearTestA}},
		{name: "run: a base git refuses", fn: "main_red_run", args: []string{".", "main~1", clearTestA}},
		{name: "run: gh cannot name the repo", fn: "main_red_run", args: []string{"svc", "main", clearTestA}, nwo: 1},
		{name: "run: no clone", fn: "main_red_run", args: []string{"svc", "main", clearTestA}, nwo: 2},
		with(runs("the head cannot be read", nil, test), unread("repos/o/r/commits/main")),
		with(runs("the base has moved", nil, test), func(c *clearTestCase) { c.gh[0] = clearTestHead("main", clearTestC) }),
		runs("CI is green now", nil, clearTestCheck("test", "success")),
		runs("CI is pending now", nil, lint),
		with(runs("CI cannot be read", nil, test), unread("repos/o/r/commits/"+clearTestA+"/check-runs")),
		runs("red on a check the base does not require", []string{"test"}, clearTestCheck("test", "success"), card),
		runs("two required checks have no run", []string{"test", "lint"}, card),
		runs("a required check is red and one has no run", []string{"test", "lint"}, test, card),
		runs("a required check still runs", []string{"lint"}, lint, card),
		runs("a required check is red and one still runs", []string{"test", "lint"}, lint, test),
		runs("a required check is red", []string{"test"}, test, card),
		runs("the base requires none", nil, clearTestCheck("test (linux)", "failure"), card),
		runs("the base requires none, and one still runs", nil, test, lint),
		with(runs("what the base requires cannot be read", []string{"lint"}, lint, card), unread("repos/o/r/rules/")),
		with(runs("ci_gate fixed cannot read the commit", []string{"lint"}, lint, card), func(c *clearTestCase) {
			i := slices.IndexFunc(c.gh, func(a clearTestAnswer) bool { return a.path == "repos/o/r/commits/"+clearTestA })
			// Its error reads as a running check's line does.
			c.gh[i] = clearTestAnswer{path: c.gh[i].path, err: "gh: a read (queued)\n", exit: 1}
		}),
		with(runs("another repo of the board", nil, test), func(c *clearTestCase) { c.args[0] = "svc" }),
	}
}

// clearTestRecorded is what one case gave: its stdout, what it died with, and in order each gh call, each
// take and release of the lock, each event, each retire and each call of fix_main. The project's
// folder is @ in each.
type clearTestRecorded struct {
	Name  string   `json:"name"`
	Out   string   `json:"out"`
	Died  string   `json:"died"`
	Trace []string `json:"trace"`
}

// clearTestDriver runs one case's function, cut from the tree at $1, over the project $2. The steps the
// Go takes as funcs are stubs that log what they were given: lead_nwo, retire_fixes, fix_main and
// record_event. state_lock and state_unlock are bash's own, over a _board-lock that logs.
const clearTestDriver = `set -euo pipefail
root="$1"; PROJECT_DIR="$2"; GATE="$3"; NWO_RC="$4"; LOCK_RC="$5"; shift 5
EVENTS_LOG="${PROJECT_DIR}/events"; TRACE="${PROJECT_DIR}/trace"; lib="${root}/bin/lib"
eval "$(grep -hE '^(EVENT_SEP|EVENT_OUTCOME_AWK|BASE_HEAD_WAIT|BASE_CI_WAIT|CI_CONCLUSIONS|LEAD_REF_BAD|STATE_LOCK_WAIT|BOARD_LOCK_HELD_EXIT|BOARD_LOCK_HELD)=|^fix_lock\(\) ' "${lib}"/*.sh)"
cut_fn() { sed -n "/^$1() {/,/^}/p" "${lib}/$2"; }
for f in red_mains clear_red_main green_mains within; do eval "$(cut_fn "${f}" merge.sh)"; done
for f in state_lock state_unlock; do eval "$(cut_fn "${f}" board.sh)"; done
eval "$(cut_fn main_red_run lifecycle.sh)"
say() { local IFS='|'; printf '%s\n' "$*" >> "${TRACE}"; }
die() { printf '%s\n' "$*" >&2; exit 1; }
gate_bin() { echo "${GATE}"; }
board_paths() { printf '` + "docs/stories/\\ndocs/epics/\\n" + `'; }
lead_nwo() { LEAD_NWO=o/r; return "${NWO_RC}"; }
record_event() { say event "$@"; }
retire_fixes() { [[ "$2" == - ]] || die "retire_fixes got $2"; say retire "$1" "$3"; echo "retired: fix-main-x ($3)"; }
fix_main() { [[ -z "${MERGE_TARGET}${5:-}" ]] || die "fix_main got a merge"; say write "$@" "${FIX_MAIN_REPO}"; }
binary_run() {
  case "$2" in
    take) say take "$3" "$4"; cat "${PROJECT_DIR}/meanwhile" >> "${EVENTS_LOG}"; return "${LOCK_RC}" ;;
    release) say release "$3" ;;
  esac
}
"$@"
`

// clearTestGhStub is the stub gh's start: it logs its call, and the case its script goes on with finds
// the answer by the last argument.
const clearTestGhStub = `#!/usr/bin/env bash
(IFS=' '; printf 'gh|%s\n' "$*") >> "${FX}/trace"
for last; do :; done
case "${last}" in
`

func clearTestBash(t *testing.T, root, gate string, c clearTestCase) clearTestRecorded {
	t.Helper()
	fx := t.TempDir()
	stub := clearTestGhStub
	for i, a := range c.gh {
		n := fmt.Sprintf("%s/%d", fx, i)
		logsTestWrite(t, n+".out", a.out, 0o644)
		logsTestWrite(t, n+".err", a.err, 0o644)
		stub += fmt.Sprintf("'%s') cat '%s.out'; cat '%s.err' >&2; exit %d ;;\n", a.path, n, n, a.exit)
	}
	logsTestWrite(t, fx+"/gh", stub+"esac\necho 'gh: Not Found (HTTP 404)' >&2; exit 1\n", 0o755)
	logsTestWrite(t, fx+"/events", c.events, 0o644)
	logsTestWrite(t, fx+"/meanwhile", c.meanwhile, 0o644)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", clearTestDriver, "bash", root, fx, gate,
		fmt.Sprint(c.nwo), fmt.Sprint(c.lock), c.fn}, c.args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "SWARM") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "LC_ALL=en_US.UTF-8", "FX="+fx, "PATH="+fx+":"+os.Getenv("PATH"))
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	// What it died with is one line of die's, never an error of bash's or of a program's.
	if died := regexp.MustCompile(`^(_fix-main|board state): .*\n$`).MatchString(stderr.String()); died != (cmd.ProcessState.ExitCode() != 0) || !died && stderr.Len() > 0 {
		t.Fatalf("%s: bash exited %d with %q on stderr", c.name, cmd.ProcessState.ExitCode(), stderr.String())
	}
	at := func(s string) string { return strings.ReplaceAll(s, fx, "@") }
	return clearTestRecorded{Name: c.name, Out: at(out.String()), Died: at(strings.TrimSuffix(stderr.String(), "\n")),
		Trace: logsTestLines(clearTestAt(t, fx+"/trace", at))}
}

// clearTestAt rewrites the file at path through at, when there is one.
func clearTestAt(t *testing.T, path string, at func(string) string) string {
	t.Helper()
	if b, err := os.ReadFile(path); err == nil {
		logsTestWrite(t, path, at(string(b)), 0o644)
	}
	return path
}

func TestClearRecord(t *testing.T) {
	root := *clearTestFrom
	if root == "" {
		t.Skip("set -fixmain-clear-record <repo root> to record " + clearTestFile)
	}
	gate := filepath.Join(t.TempDir(), "swarm")
	build := exec.Command("go", "build", "-o", gate, "./cmd/swarm")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	var rec []clearTestRecorded
	for _, c := range clearTestCases() {
		rec = append(rec, clearTestBash(t, root, gate, c))
	}
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(clearTestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	logsTestWrite(t, clearTestFile, string(out)+"\n", 0o644)
}

// clearTestWorld is one case's Clear, over fakes that log as clearTestDriver's stubs do.
type clearTestWorld struct {
	Clear
	t     *testing.T
	c     clearTestCase
	dir   string
	out   bytes.Buffer
	trace []string
	// late, when set, is the path whose read answers only once its context has ended.
	late string
	// note is the note of the red handed to Write.
	note string
	// refuse, when set, starts the call gh refuses with "no".
	refuse string
}

func (w *clearTestWorld) say(words ...string) {
	w.trace = append(w.trace, strings.ReplaceAll(strings.Join(words, "|"), w.dir, "@"))
}

// Run is gh. Each call is bounded: the read of a head by HeadWait, and any other by CIWait.
func (w *clearTestWorld) Run(ctx context.Context, args ...string) iface.GhResult {
	w.say("gh", strings.Join(args, " "))
	want := w.CIWait
	if slices.Contains(args, ".sha") {
		want = w.HeadWait
	}
	// The context runs on the real clock: 20 s of slack, for a loaded machine.
	if at, ok := ctx.Deadline(); !ok || time.Until(at) > want || time.Until(at) < want-20*time.Second {
		w.t.Errorf("gh %v is bounded by %v (a deadline: %v); want %v", args, time.Until(at), ok, want)
	}
	if w.refuse != "" && strings.HasPrefix(strings.Join(args, " "), w.refuse) {
		return iface.GhResult{Stderr: []byte("no\n"), Exit: 1}
	}
	last := args[len(args)-1]
	if last == w.late {
		<-ctx.Done()
	}
	i := slices.IndexFunc(w.c.gh, func(a clearTestAnswer) bool { return a.path == last })
	if i < 0 {
		return iface.GhResult{Stderr: []byte("gh: Not Found (HTTP 404)\n"), Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(w.c.gh[i].out), Stderr: []byte(w.c.gh[i].err), Exit: w.c.gh[i].exit}
}

func (w *clearTestWorld) lock(path string, wait time.Duration) (func() error, error) {
	w.say("take", path, fmt.Sprint(wait.Seconds()))
	logsTestWrite(w.t, w.dir+"/events", w.c.events+w.c.meanwhile, 0o644)
	switch w.c.lock {
	case clearTestHeld:
		return nil, fmt.Errorf("%w: %s", frontmatter.ErrLockHeld, path)
	case clearTestFails:
		return nil, errors.New("no such folder")
	}
	return func() error { w.say("release", path); return nil }, nil
}

func newClearTestWorld(t *testing.T, c clearTestCase) *clearTestWorld {
	t.Helper()
	w := &clearTestWorld{t: t, c: c, dir: t.TempDir()}
	logsTestWrite(t, w.dir+"/events", c.events, 0o644)
	reds := Reds{Items: frontmatter.Writer{Reader: frontmatter.Reader{Store: store.Files{}}}, Events: w.dir + "/events"}
	w.Clear = Clear{
		Host: w, Store: store.Files{}, Project: w.dir, BoardPaths: clearTestBoard, Stdout: &w.out,
		Gate: merge.Deps{Store: store.Files{}, Getenv: func(string) string { return "" }, Now: time.Now,
			Sleep: func(time.Duration) {}, Pid: 1},
		HeadWait: 30 * time.Second, CIWait: 60 * time.Second, LockWait: 10 * time.Second,
		Lock: w.lock, RedMains: reds.RedMains,
		Retire: func(key, why string) ([]string, error) {
			w.say("retire", key, why)
			return []string{"retired: fix-main-x (" + why + ")"}, nil
		},
		Nwo: func(string) (string, int) { return "o/r", c.nwo },
		Write: func(red WriteRed) error {
			w.say("write", red.Repo, red.SHA, red.Base, red.Checks, red.FixRepo)
			w.note = red.Note
			return nil
		},
		Record: func(command, target, outcome string) { w.say("event", command, target, outcome) },
	}
	return w
}

// call runs the case's function.
func (w *clearTestWorld) call() error {
	switch a := w.c.args; w.c.fn {
	case "clear_red_main":
		return w.ClearRed(a[0], a[1], a[2])
	case "green_mains":
		return w.GreenMains()
	default:
		return w.Clear.Run(a[0], a[1], a[2])
	}
}

// If a rule of the three functions moved (which red a key has, what ci_gate fixed is asked, what is read
// again under the lock, what is logged and retired, which heads GreenMains reads, or what Run says,
// dies with or hands to fix_main), its case would differ from the bash's, in what it printed or in
// the order of its steps.
func TestClearAsBash(t *testing.T) {
	data, err := os.ReadFile(clearTestFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec []clearTestRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	cases := clearTestCases()
	if len(rec) != len(cases) {
		t.Fatalf("%s holds %d cases; want %d: record it again", clearTestFile, len(rec), len(cases))
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, want := newClearTestWorld(t, c), rec[i]
			if want.Name != c.name {
				t.Fatalf("case %d is recorded as %q: record it again", i, want.Name)
			}
			died := ""
			if err := w.call(); err != nil {
				died = strings.ReplaceAll(err.Error(), w.dir, "@")
			}
			if died != want.Died {
				t.Errorf("died with %q; want bash's %q", died, want.Died)
			}
			if got := w.out.String(); got != want.Out {
				t.Errorf("printed %q; want bash's %q", got, want.Out)
			}
			if !slices.Equal(w.trace, want.Trace) {
				t.Errorf("did\n%s\nwant bash's\n%s", strings.Join(w.trace, "\n"), strings.Join(want.Trace, "\n"))
			}
		})
	}
}

// clearTestNamed is the case called name.
func clearTestNamed(t *testing.T, name string) clearTestCase {
	t.Helper()
	cases := clearTestCases()
	i := slices.IndexFunc(cases, func(c clearTestCase) bool { return c.name == name })
	if i < 0 {
		t.Fatalf("no case %q", name)
	}
	return cases[i]
}

// If a ci_gate that answered past BASE_CI_WAIT counted, a green that bash's within had killed would
// clear a red main.
func TestClearGateCut(t *testing.T) {
	status := func(sha string) string { return "repos/o/r/commits/" + sha + "/status?per_page=100" }
	w := newClearTestWorld(t, clearTestNamed(t, "clear: main-green and the retire"))
	w.CIWait, w.late = 100*time.Millisecond, status(clearTestC)
	if err := w.call(); err != nil || w.out.Len() > 0 || slices.ContainsFunc(w.trace, func(s string) bool { return !strings.HasPrefix(s, "gh|") }) {
		t.Errorf("ClearRed with a cut read printed %q, err %v, and did %q; want only its reads", w.out.String(), err, w.trace)
	}
	w = newClearTestWorld(t, clearTestNamed(t, "run: a required check is red"))
	w.CIWait, w.late = 100*time.Millisecond, status(clearTestA)
	want := "_fix-main: CI on main at aaaaaaa could not be read (exit 142); no fix-main story written"
	if err := w.call(); err == nil || err.Error() != want {
		t.Errorf("Run with a cut read: %v; want %q", err, want)
	}
}

// If an error beneath a clear were dropped, a red main that stays red, or a fix that stays on the board,
// would go unsaid; and a lock kept after one would stop the next fix_main.
func TestClearErrors(t *testing.T) {
	boom := errors.New("boom")
	c := clearTestNamed(t, "clear: main-green and the retire")
	w := newClearTestWorld(t, c)
	w.Retire = func(string, string) ([]string, error) { return []string{"retired: one"}, boom }
	if err := w.call(); !errors.Is(err, boom) || w.out.String() != "retired: one\n" {
		t.Errorf("a retire that fails gave %v and printed %q; want its error and what it retired", err, w.out.String())
	}
	if last := w.trace[len(w.trace)-1]; !strings.HasPrefix(last, "release|") {
		t.Errorf("after a retire that fails the last step is %q; want the lock's release", last)
	}

	w = newClearTestWorld(t, c)
	w.RedMains = func() ([]string, error) { return nil, boom }
	if err := w.call(); !errors.Is(err, boom) || len(w.trace) > 0 {
		t.Errorf("a log that cannot be read gave %v and did %q; want its error alone", err, w.trace)
	}
	if err := w.GreenMains(); !errors.Is(err, boom) {
		t.Errorf("GreenMains on a log that cannot be read gave %v; want its error", err)
	}

	w = newClearTestWorld(t, c)
	logsTestWrite(t, w.dir+clearSwarm, "", 0o644) // a file where the lock's folder goes
	if err := w.call(); err == nil || slices.ContainsFunc(w.trace, func(s string) bool { return !strings.HasPrefix(s, "gh|") }) {
		t.Errorf("with no .swarm to lock in, gave %v and did %q; want an error and only its reads", err, w.trace)
	}

	w = newClearTestWorld(t, clearTestNamed(t, "run: a required check is red"))
	w.Write = func(WriteRed) error { return boom }
	if err := w.call(); !errors.Is(err, boom) {
		t.Errorf("Run with a Write that fails gave %v; want its error", err)
	}
}

// If a run cancelled on main's head counted after a newer run of its workflow passed there, the red it
// logged would never clear, and its fix-main story would hold every merge; if it cleared with no newer
// run, or while that run still goes, a red main would read as fixed. Each goes red. Where no check is
// required the runs decide too, and where one is, the checks alone.
func TestClearRedOnceANewerRunOfTheWorkflowPassed(t *testing.T) {
	run := func(id int, event, status, conclusion string) string {
		return fmt.Sprintf(`{"id":%d,"name":"Promote","path":".github/workflows/promote.yml","event":%q,"head_sha":%q,"run_attempt":1,"status":%q,"conclusion":%s,"html_url":"r"}`,
			id, event, clearTestA, status, conclusion)
	}
	check := func(id int, conclusion string) string {
		return fmt.Sprintf(`{"id":%d,"name":"promote","status":"completed","conclusion":%q,"html_url":"https://github.com/o/r/actions/runs/%d/job/1"}`, id, conclusion, id)
	}
	old, oldCheck := run(1, "push", "completed", `"cancelled"`), check(1, "cancelled")
	for _, c := range []struct {
		name         string
		required     []string
		runs, checks []string
		clears       bool
	}{
		{"a newer run passed", nil, []string{old, run(2, "workflow_dispatch", "completed", `"success"`)}, []string{oldCheck, check(2, "success")}, true},
		{"a newer run passed the required check", []string{"promote"}, []string{old, run(2, "workflow_dispatch", "completed", `"success"`)}, []string{oldCheck, check(2, "success")}, true},
		{"the newer run of the required check still goes", []string{"promote"}, []string{old, run(2, "workflow_dispatch", "in_progress", "null")}, []string{oldCheck, check(2, "success")}, false},
		{"the newer run still goes", nil, []string{old, run(2, "workflow_dispatch", "in_progress", "null")}, []string{oldCheck, check(2, "success")}, false},
		{"no newer run", nil, []string{old}, []string{oldCheck}, false},
	} {
		ci := clearTestCI(clearTestA, "a.go", clearTestD, c.checks...)
		for i := range ci {
			if strings.HasPrefix(ci[i].path, "repos/o/r/actions/runs?") {
				ci[i].out = fmt.Sprintf(`{"total_count":%d,"workflow_runs":[%s]}`, len(c.runs), strings.Join(c.runs, ","))
			}
		}
		w := newClearTestWorld(t, clearTestCase{events: clearTestRedOn(clearTestA, clearTestKey, "promote (cancelled)"),
			gh: clearTestGhs(clearTestRules("main", c.required...), ci)})
		err := w.ClearRed(clearTestKey, clearTestA, clearTestWhy)
		if got := slices.Contains(w.trace, "event|main-green|"+clearTestA+"|"+clearTestKey+" "+clearTestA); err != nil || got != c.clears {
			t.Errorf("%s: cleared %v, %v, after %q; want %v", c.name, got, err, w.trace, c.clears)
		}
	}
}

// clearTestUpdate is a failed Dependabot update on clearTestA: its check run, and its workflow run at path.
func clearTestUpdate(path string) (check, run string) {
	return `{"id":1,"name":"Dependabot","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/7/job/1"}`,
		fmt.Sprintf(`{"id":7,"name":"npm in /. - Update #7","path":%q,"event":"dynamic","head_sha":%q,"run_attempt":1,"status":"completed","conclusion":"failure","html_url":"r"}`, path, clearTestA)
}

// clearTestWithRuns is ci with runs as its commit's workflow runs.
func clearTestWithRuns(ci []clearTestAnswer, runs ...string) []clearTestAnswer {
	for i := range ci {
		if strings.HasPrefix(ci[i].path, "repos/o/r/actions/runs?") {
			ci[i].out = fmt.Sprintf(`{"total_count":%d,"workflow_runs":[%s]}`, len(runs), strings.Join(runs, ","))
		}
	}
	return ci
}

const (
	clearTestUpdatePath = "dynamic/dependabot/dependabot-updates"
	clearTestOwnPath    = ".github/workflows/dependabot.yml"
)

// A red logged for a Dependabot update, before updates were left out of a base's CI or when one could not be told,
// names a check that no later head passes. If it did not clear on a green head, its fix-main story would hold
// every merge for good; if a repo's own job of that name, or another red check of the commit, cleared with no run
// that passed, a red main would read as fixed. Each goes red.
func TestClearRedOfADependabotUpdate(t *testing.T) {
	const update = "Dependabot (failure); npm in /. - Update #7 (failure)"
	for _, c := range []struct {
		name, path, checks string
		clears             bool
	}{
		{"an update's red", clearTestUpdatePath, update, true},
		{"an update's red beside another check's", clearTestUpdatePath, update + "; lint (failure)", false},
		{"a repo's own job of that name", clearTestOwnPath, "Dependabot (failure)", false},
	} {
		check, run := clearTestUpdate(c.path)
		w := newClearTestWorld(t, clearTestCase{events: clearTestRedOn(clearTestA, clearTestKey, c.checks),
			gh: clearTestGhs(clearTestRules("main"), clearTestCI(clearTestC, "a.go", clearTestA, clearTestCheck("test", "success")),
				clearTestWithRuns(clearTestCI(clearTestA, "a.go", clearTestD, check, clearTestCheck("lint", "failure")), run))})
		err := w.ClearRed(clearTestKey, clearTestC, clearTestWhy)
		if got := slices.Contains(w.trace, "event|main-green|"+clearTestC+"|"+clearTestKey+" "+clearTestA); err != nil || got != c.clears {
			t.Errorf("%s: cleared %v, %v, after %q; want %v", c.name, got, err, w.trace, c.clears)
		}
	}
}

// If the fix-main run read a base red on a Dependabot update that merge reads green, it would write a story for a
// red that is none, and that story would hold every merge; if it took a repo's own job of that name for an
// update, a red main would get no story. Each goes red.
func TestRunWritesNoFixForADependabotUpdate(t *testing.T) {
	for path, writes := range map[string]bool{clearTestUpdatePath: false, clearTestOwnPath: true} {
		check, run := clearTestUpdate(path)
		w := newClearTestWorld(t, clearTestCase{gh: clearTestGhs([]clearTestAnswer{clearTestHead("main", clearTestA)}, clearTestRules("main"),
			clearTestWithRuns(clearTestCI(clearTestA, "a.go", clearTestD, clearTestCheck("test", "success"), check), run))})
		err := w.Clear.Run(".", "main", clearTestA)
		wrote := slices.ContainsFunc(w.trace, func(l string) bool { return strings.HasPrefix(l, "write|") })
		if err != nil || wrote != writes || strings.Contains(w.out.String(), "reads green now") == writes {
			t.Errorf("a run at %s: wrote %v, %v, saying %q; want %v", path, wrote, err, w.out.String(), writes)
		}
	}
}
