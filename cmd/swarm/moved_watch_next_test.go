package main

// These tests run watch, wait-pr, next, status and tell as processes of their own, through main(), over one
// fixture project: what two watches share of each poll's reads, the queued: lines watch and next give, how
// next reads many repos at once and keeps their answers, and what it does with a read its deadline cuts.
// No test waits out a poll or a slow read. A watch's nap is held until the test lets it go, and the kept
// answers are then made as old as that nap; a slow read is one the gh or herdr stub holds until the test
// lets it go, so a next that ended first did not wait for it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	movedWatchNextRoot  = "MOVED_WATCH_NEXT_ROOT" // the fixture's root, for the stubs
	movedWatchNextWho   = "MOVED_WATCH_NEXT_WHO"  // which watch a gh call or a nap is of
	movedWatchNextBound = 3 * time.Minute         // each wait for a process, on a loaded machine
	movedWatchNextTick  = 20 * time.Millisecond
	// The report deadlines: one no fast read reaches, and one for next's first read. limit gives the one
	// between them.
	movedWatchNextFar   = "600"
	movedWatchNextFirst = "3"
	// The sleep scales of a watch: a 30 s poll, whose reads are shared for 29 s, and a 1.2 s one, too short
	// to share any.
	movedWatchNextOn  = "0.5"
	movedWatchNextOff = "0.02"
)

// The three heads the watches read.
var (
	movedWatchNextA1 = strings.Repeat("a", 40)
	movedWatchNextA2 = strings.Repeat("c", 40)
	movedWatchNextB1 = strings.Repeat("b", 40)
)

// movedWatchNextHold is hold <read>, for the gh and herdr stubs: while the file hold-<read> is there it waits,
// up to 5 minutes, logging the read's start and its end to held.log.
const movedWatchNextHold = `F="$MOVED_WATCH_NEXT_ROOT"
hold() {
  [ -e "$F/hold-$1" ] || return 0
  echo "$1 start" >> "$F/held.log"; i=0
  while [ -e "$F/hold-$1" ] && [ "$i" -lt 6000 ]; do /bin/sleep 0.05; i=$((i + 1)); done
  echo "$1 done" >> "$F/held.log"
}
`

// movedWatchNextGh is gh over the fixture's files, each filter run by jq as gh runs it: prs-<repo>.json is a
// repo's open PRs, runs-<sha>.json a head's check runs (a page a line) and status-<sha>.json its commit
// statuses. It logs "<watch> <args>" to gh.log. fail-list says which REST list reads fail (all, the first,
// or all but the third) and fail-pr fails each PR read; GraphQL fails unless gql is there. With together
// there, a repo's PR list waits until that many lists have started.
const movedWatchNextGh = `#!/bin/sh
` + movedWatchNextHold + `echo "${MOVED_WATCH_NEXT_WHO:--} $*" >> "$F/gh.log"
q=""; r=""; p=""; path=""
for a in "$@"; do
  case "$p" in -q) q="$a" ;; -R) r="${a#*/}" ;; esac
  case "$a" in repos/*) path="${a%%\?*}" ;; esac
  p="$a"
done
prs() { if [ -e "$F/prs-$1.json" ]; then cat "$F/prs-$1.json"; else echo '[]'; fi; }
refuse() { echo '{"message":"Forbidden"}'; echo "gh: Forbidden (HTTP 403)" >&2; exit 1; }
case "$1 $2" in
  "repo view") [ -n "$3" ] || exit 1; hold origin; echo "o/${3##*/}"; exit 0 ;;
  "pr view") echo "$(jq -r '.[0].headRefOid' "$F/prs-svc.json") MERGEABLE main OPEN 1"; exit 0 ;;
  "pr list")
    case " $* " in *" --author @me "*) hold mine; echo '[]'; exit 0 ;; esac
    if [ -e "$F/together" ]; then
      mkdir "$F/list-of-$r"; i=0
      while [ "$(ls -d "$F"/list-of-* | wc -l)" -lt "$(cat "$F/together")" ]; do
        [ "$i" -lt 600 ] || exit 1
        /bin/sleep 0.05; i=$((i + 1))
      done
    fi
    hold "list-$r"; prs "$r" | jq -r "$q"; exit 0 ;;
  "api graphql")
    [ -e "$F/gql" ] || { echo "stub gh: GraphQL is off" >&2; exit 1; }
    [ "$(cat "$F/gql")" != fails ] || { echo "gh: Bad Gateway (HTTP 502)" >&2; exit 1; }
    st=COMPLETED; ! grep -q in_progress "$F"/runs-*.json || st=IN_PROGRESS
    prs svc | jq -c --arg st "$st" '{data: {rateLimit: {remaining: 4990, limit: 5000, resetAt: "2099-01-01T00:00:00Z"},
      repository: {pullRequests: {totalCount: length, nodes: [.[] | {number, headRefOid, headRefName, updatedAt, mergeable,
      commits: {nodes: [{commit: {oid: .headRefOid, statusCheckRollup: {contexts: {totalCount: 1,
      nodes: [{__typename: "CheckRun", status: $st}]}}}}]}}]}}}}'
    exit 0 ;;
esac
case "$path" in
  repos/o/*/pulls)
    if [ -e "$F/fail-list" ]; then
      k=1; while ! mkdir "$F/list-call-$k" 2>/dev/null; do k=$((k + 1)); done
      case "$(cat "$F/fail-list") $k" in all*|"first 1") refuse ;; "but-third 3"|first*) ;; *) refuse ;; esac
    fi
    r="${path#repos/o/}"
    prs "${r%/pulls}" | jq '[.[] | {number, head: {ref: .headRefName, sha: .headRefOid}, updated_at: .updatedAt}]' | jq -r "$q" ;;
  repos/o/*/pulls/*) [ ! -e "$F/fail-pr" ] || { echo '{"message":"Server Error"}'; exit 1; }
    r="${path#repos/o/}"
    prs "${r%%/*}" | jq ".[] | select(.number == ${path##*/}) | {mergeable: {MERGEABLE: true, CONFLICTING: false}[.mergeable]}" | jq -r "$q" ;;
  */check-runs) hold runs; f="$F/runs-$(basename "${path%/check-runs}").json"
    if [ -n "$q" ]; then head -1 "$f" | jq -r "$q"; else cat "$f"; fi ;;
  */status) f="$F/status-$(basename "${path%/status}").json"
    if [ -e "$f" ]; then cat "$f"; else echo '{"total_count":0,"statuses":[]}'; fi ;;
  */actions/runs) sha="$*"; sha="${sha#*head_sha=}"
    echo '{"total_count":1,"workflow_runs":[{"id":1,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"'"${sha%%&*}"'","status":"completed","conclusion":"success"}]}' ;;
  */actions/workflows) echo '{"total_count":0,"workflows":[]}' ;;
  */contents/.github/workflows) echo '[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"}]' ;;
  */contents/.github/workflows/ci.yml) printf 'name: ci\non: pull_request\njobs: {}\n' ;;
  */compare/*) echo '{"files":[{"filename":"bin/swarm.sh","status":"modified"}]}' ;;
  *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
esac
`

// movedWatchNextHerdr lists the agents in the file agents ("<name> <pane>" lines), each working, and starts
// one as herdr does. It logs its calls to herdr.log.
const movedWatchNextHerdr = `#!/bin/sh
` + movedWatchNextHold + `echo "$*" >> "$F/herdr.log"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:8"}}}' ;;
  "agent start") hold start; echo "$3 w:8" >> "$F/agents" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent read") hold read ;;
  "agent list") hold agents
    jq -Rn '{result: {agents: [inputs | split(" ") | {name: .[0], agent_status: "working", pane_id: .[1]}]}}' "$F/agents" ;;
esac
`

// movedWatchNextSleep is sleep: a watch's nap logs its seconds to naps-<watch>, and its k-th returns at once when
// the file allowed is above k.
const movedWatchNextSleep = `#!/bin/sh
F="$MOVED_WATCH_NEXT_ROOT"
[ -n "$MOVED_WATCH_NEXT_WHO" ] || exec /bin/sleep "$@"
echo "$1" >> "$F/naps-$MOVED_WATCH_NEXT_WHO"
k=$(wc -l < "$F/naps-$MOVED_WATCH_NEXT_WHO")
while [ "$k" -ge "$(cat "$F/allowed")" ]; do kill -0 "$PPID" 2>/dev/null || exit 0; /bin/sleep 0.05; done
`

// movedWatchNextBin is the folder of the stubs, which every fixture at work shares: macOS scans a new program at
// its first run, for half a second or more, which each fixture's own stubs would spend of its deadlines.
var movedWatchNextBin struct {
	sync.Mutex
	dir   string
	users int
}

// movedWatchNextStubs is the stubs' folder, made and each stub run once when no fixture at work has it, and
// removed after the last test that has it.
func movedWatchNextStubs(t *testing.T) string {
	t.Helper()
	b := &movedWatchNextBin
	b.Lock()
	defer b.Unlock()
	b.users++
	t.Cleanup(func() {
		b.Lock()
		defer b.Unlock()
		if b.users--; b.users == 0 {
			_ = os.RemoveAll(b.dir)
		}
	})
	if b.users > 1 {
		return b.dir
	}
	claude, err := os.ReadFile("../../tests/claude_stub.sh")
	if err != nil {
		t.Fatal(err)
	}
	if b.dir, err = os.MkdirTemp("", "moved-watch-next-bin"); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"gh": movedWatchNextGh, "herdr": movedWatchNextHerdr, "sleep": movedWatchNextSleep, "claude": string(claude)} {
		writeExecutable(t, b.dir+"/"+name, body)
		cmd := exec.Command(b.dir+"/"+name, "--version")
		cmd.Env = append(os.Environ(), movedWatchNextRoot+"="+b.dir, movedWatchNextWho+"=")
		_ = cmd.Run() // only that it ran
	}
	return b.dir
}

// movedWatchNextFx is one fixture: a root, the stubs' folder, and the root's project proj, whose origin is o/svc.
type movedWatchNextFx struct {
	t         *testing.T
	root, bin string
	proj      string
	unshared  bool // its commands run with the machine-wide poll cache's setting unset, not empty
}

// movedWatchNextSetup makes the fixture: epic e1's stories s1 and l1 (a lead's) and epic e2's t1, with e1's
// conductor at work in a pane this project opened. Its root is removed once nothing writes there: a read
// next's deadline cut runs on in a process of its own.
func movedWatchNextSetup(t *testing.T) *movedWatchNextFx {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Fatal("these tests' gh stub runs gh's filters by jq, which is not on PATH")
	}
	dir, err := os.MkdirTemp("", "moved-watch-next")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	fx := &movedWatchNextFx{t: t, root: root, bin: movedWatchNextStubs(t), proj: root + "/proj"}
	t.Cleanup(func() {
		held, _ := filepath.Glob(root + "/hold-*")
		for _, h := range held {
			_ = os.Remove(h)
		}
		if !movedWatchNextAwait(func() bool { return os.RemoveAll(root) == nil }) {
			t.Errorf("%s could not be removed", root)
		}
	})
	for _, d := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fx.repo("proj", "svc")
	fx.write("proj/.claude/swarm/config", "")
	fx.write("proj/docs/epics/e1.md", "---\nstatus: active\n---\n")
	fx.story("s1", "status: review", "kind: code", "epic: e1", "prs: https://github.com/o/svc/pull/3")
	fx.write("agents", "conduct-e1 w:7\n")
	fx.write("proj/.swarm/state/tab", "w:7 conduct-e1\n")
	fx.write("proj/.swarm/briefs/conduct-e1.md", "")
	fx.write("allowed", "1")
	return fx
}

// movedWatchNextAwait runs done until it is true, for movedWatchNextBound at most, and says whether it was.
func movedWatchNextAwait(done func() bool) bool {
	for end := time.Now().Add(movedWatchNextBound); time.Now().Before(end); time.Sleep(movedWatchNextTick) {
		if done() {
			return true
		}
	}
	return false
}

// write writes body to the root's file name by a rename, so no stub reads it half written.
func (fx *movedWatchNextFx) write(name, body string) {
	fx.t.Helper()
	path := filepath.Join(fx.root, name)
	nextArmsWrite(fx.t, path+".tmp", body)
	if err := os.Rename(path+".tmp", path); err != nil {
		fx.t.Fatal(err)
	}
}

// remove deletes the root's files names, there or not.
func (fx *movedWatchNextFx) remove(names ...string) {
	fx.t.Helper()
	for _, n := range names {
		if err := os.RemoveAll(filepath.Join(fx.root, n)); err != nil {
			fx.t.Fatal(err)
		}
	}
}

// read is the root's file name, "" with none.
func (fx *movedWatchNextFx) read(name string) string {
	fx.t.Helper()
	b, err := os.ReadFile(filepath.Join(fx.root, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fx.t.Fatal(err)
	}
	return string(b)
}

// story writes the story slug with the front matter lines.
func (fx *movedWatchNextFx) story(slug string, lines ...string) {
	fx.t.Helper()
	fx.write("proj/docs/stories/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n")
}

// repo makes the git repo dir in the root, its origin o/<name>.
func (fx *movedWatchNextFx) repo(dir, name string) {
	fx.t.Helper()
	fx.git(".", "init", "-q", dir)
	fx.git(dir, "remote", "add", "origin", "https://github.com/o/"+name)
}

func (fx *movedWatchNextFx) git(dir string, args ...string) {
	fx.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = filepath.Join(fx.root, dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		fx.t.Fatalf("git %q: %v: %s", args, err, out)
	}
}

// movedWatchNextPR is one open PR as prs-<repo>.json holds it.
func movedWatchNextPR(n int, slug, sha, mergeable, updated string) string {
	return fmt.Sprintf(`{"number":%d,"headRefName":"story/%s","headRefOid":"%s","mergeable":"%s","isDraft":true,"updatedAt":"%s"}`, n, slug, sha, mergeable, updated)
}

// movedWatchNextAgo is min minutes and a half ago, so a reader a moment later counts min.
func movedWatchNextAgo(min int) string {
	return time.Now().UTC().Add(-time.Duration(min)*time.Minute - 30*time.Second).Format(time.RFC3339)
}

// movedWatchNextRun is one check run that passed, or was skipped, min minutes ago, and movedWatchNextPage a page of
// total runs that holds the given ones.
func movedWatchNextRun(conclusion string, min int) string {
	return fmt.Sprintf(`{"name":"test","status":"completed","conclusion":"%s","completed_at":"%s"}`, conclusion, movedWatchNextAgo(min))
}

const movedWatchNextPending = `{"name":"test","status":"in_progress","conclusion":null,"completed_at":null}`

func movedWatchNextPage(total int, runs ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`+"\n", total, strings.Join(runs, ","))
}

// env is this process's environment less what names the lead's project, herdr, GitHub login and home, with
// the stubs first on PATH and the test binary run as the swarm command, then extra.
func (fx *movedWatchNextFx) env(extra ...string) []string {
	fx.t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		fx.t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name != "SWARM_FORBID_PROJECT" && slices.ContainsFunc([]string{"SWARM", "HERDR_", "GH_", "GITHUB_", "CLAUDE"},
			func(p string) bool { return strings.HasPrefix(name, p) })
	})
	env = append(env, runMainEnv+"=1", envDispatched+"=1", envHome+"="+checkout, "SWARMDEV_BIN="+os.Args[0], "PATH="+fx.bin+":"+os.Getenv("PATH"),
		"HOME="+fx.root+"/home", "TMPDIR="+fx.root+"/tmp", nextClaudeConfigEnv+"="+fx.root+"/claude", movedWatchNextRoot+"="+fx.root, movedWatchNextWho+"=",
		mainWorkflowCacheVar+"=", ghEnvSharedCache+"=", leadEnvDrive+"=off", nextCacheEnv+"=0", "SWARM_SLEEP_SCALE=0.01", nextEnvHerdr+"="+nextHerdrOn)
	if fx.unshared {
		env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, ghEnvSharedCache+"=") })
	}
	return append(env, extra...)
}

// run runs a swarm.sh command in the project to its end, and gives its stdout, stderr and exit code.
func (fx *movedWatchNextFx) run(env []string, args ...string) (stdout, stderr string, code int) {
	fx.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), movedWatchNextBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	var out, errs strings.Builder
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = fx.proj, fx.env(env...), &out, &errs
	cmd.WaitDelay = time.Second // a process it left behind holds no pipe open
	err := cmd.Run()
	if ctx.Err() != nil || cmd.ProcessState == nil {
		fx.t.Fatalf("%q did not end: %v; stdout %q, stderr %q", args, err, out.String(), errs.String())
	}
	return out.String(), errs.String(), cmd.ProcessState.ExitCode()
}

// next is next's step, its first line past the front's lead lines, its whole stdout and its stderr.
func (fx *movedWatchNextFx) next(env ...string) (step, out, errs string) {
	fx.t.Helper()
	out, errs, _ = fx.run(env, "next")
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(line, "lead ") {
			return line, out, errs
		}
	}
	return "", out, errs
}

// limit is a report deadline that every read of a next like fx's fits in, but not one held: 4 s, and three times what
// the machine takes for that next now, its reads fast.
func (fx *movedWatchNextFx) limit(env ...string) string {
	fx.t.Helper()
	start := time.Now()
	fx.next(append(env, nextEnvSeconds+"="+movedWatchNextFar)...)
	return strconv.Itoa(4 + int(3*time.Since(start).Seconds()))
}

// movedWatchNextN is next's output with the deadline limit in it as N.
func movedWatchNextN(out, limit string) string {
	return strings.ReplaceAll(out, " "+limit+" s)", " N s)")
}

// movedWatchNextGreen is a queued: line's two-digit minutes. The checks read its tens alone, as "3Xm": a loaded
// machine can take a minute over a case.
var movedWatchNextGreen = regexp.MustCompile(` green (\d)\dm `)

// movedWatchNextLines are text's lines that hold part.
func movedWatchNextLines(text, part string) []string {
	return slices.DeleteFunc(nextLines(movedWatchNextGreen.ReplaceAllString(text, " green ${1}Xm ")), func(l string) bool { return !strings.Contains(l, part) })
}

// is checks got against want.
func (fx *movedWatchNextFx) is(what string, got, want any) {
	fx.t.Helper()
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		fx.t.Errorf("%s: %q; want %q", what, got, want)
	}
}

// calls is how many gh calls of watch who (any with "") have args that start with part.
func (fx *movedWatchNextFx) calls(who, part string) int {
	fx.t.Helper()
	n := 0
	for _, l := range nextLines(fx.read("gh.log")) {
		by, args, _ := strings.Cut(l, " ")
		if (who == "" || who == by) && strings.HasPrefix(args, part) {
			n++
		}
	}
	return n
}

// The gh reads the tests count, by how their args start.
const (
	movedWatchNextList = "api --paginate repos/o/svc/pulls?state=open"
	movedWatchNextGQL  = "api graphql "
)

func movedWatchNextRuns(sha string) string { return "api repos/o/svc/commits/" + sha + "/check-runs" }
func movedWatchNextGate(sha, read string) string {
	return "api --paginate repos/o/svc/commits/" + sha + "/" + read
}
func movedWatchNextMergeable(n string) string { return "api repos/o/svc/pulls/" + n + " " }

// movedWatchNextWatch is one watch at work, what it prints in out-<who> and err-<who>.
type movedWatchNextWatch struct {
	fx   *movedWatchNextFx
	who  string
	done chan struct{}
	cmd  *exec.Cmd
}

// watch starts watch --epic e1 as who from the root's project dir at the sleep scale, with env, held at
// its first nap.
func (fx *movedWatchNextFx) watch(who, dir, scale string, env ...string) *movedWatchNextWatch {
	fx.t.Helper()
	w := &movedWatchNextWatch{fx: fx, who: who, done: make(chan struct{}), cmd: exec.Command(os.Args[0], "watch", "--epic", "e1")}
	w.cmd.Dir = filepath.Join(fx.root, dir)
	w.cmd.Env = append(fx.env(movedWatchNextWho+"="+who, "SWARM_SLEEP_SCALE="+scale, nextEnvHerdr+"="), env...)
	w.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	for name, to := range map[string]*io.Writer{"out-": &w.cmd.Stdout, "err-": &w.cmd.Stderr} {
		f, err := os.Create(fx.root + "/" + name + who)
		if err != nil {
			fx.t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		*to = f
	}
	if err := w.cmd.Start(); err != nil {
		fx.t.Fatal(err)
	}
	go func() { _ = w.cmd.Wait(); close(w.done) }()
	fx.t.Cleanup(w.stop)
	return w
}

// stop ends the watch and every process it started.
func (w *movedWatchNextWatch) stop() {
	_ = syscall.Kill(-w.cmd.Process.Pid, syscall.SIGKILL)
	<-w.done
}

// napping waits until the watch's k-th nap, or its end, and says whether it naps.
func (w *movedWatchNextWatch) napping(k int) bool {
	w.fx.t.Helper()
	naps := false
	if !movedWatchNextAwait(func() bool {
		select {
		case <-w.done:
			return true
		default:
			naps = strings.Count(w.fx.read("naps-"+w.who), "\n") >= k
			return naps
		}
	}) {
		w.fx.t.Fatalf("watch %s neither ended nor reached nap %d; it said %q", w.who, k, w.said())
	}
	return naps
}

// nap is how many seconds the watch's last nap is.
func (w *movedWatchNextWatch) nap() float64 {
	w.fx.t.Helper()
	naps := nextLines(w.fx.read("naps-" + w.who))
	secs, err := strconv.ParseFloat(naps[len(naps)-1], 64)
	if err != nil {
		w.fx.t.Fatal(err)
	}
	return secs
}

// movedWatchNextRest is the line a watch says once when no GraphQL read answers, which its other lines are read without.
var movedWatchNextRest = regexp.MustCompile(`(?m)^swarm: watch: the GraphQL read of .* \(stub gh: GraphQL is off\), so polls read it by REST until one succeeds\n`)

// said is all the watch printed so far, less movedWatchNextRest's line.
func (w *movedWatchNextWatch) said() string {
	return movedWatchNextGreen.ReplaceAllString(w.fx.read("out-"+w.who), " green ${1}Xm ") + movedWatchNextRest.ReplaceAllString(w.fx.read("err-"+w.who), "")
}

// kept are the entries in the cache folders dir names (a glob in the root) that hold part.
func (fx *movedWatchNextFx) kept(dir, part string) int {
	fx.t.Helper()
	files, err := filepath.Glob(filepath.Join(fx.root, dir, "*.json"))
	if err != nil {
		fx.t.Fatal(err)
	}
	n := 0
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && strings.Contains(string(b), part) {
			n++
		}
	}
	return n
}

// The cache folders a watch's reads and next's are kept in: the project's, a second board's and a login's.
const (
	movedWatchNextOwn    = "proj/.swarm/poll-cache"
	movedWatchNextOther  = "proj2/.swarm/poll-cache"
	movedWatchNextShared = "shared/*/*"
	movedWatchNextReport = "proj/.swarm/report-cache"
)

var movedWatchNextAt = regexp.MustCompile(`"at": ([0-9.]+)`)

// age makes every kept answer secs older, as if that long had passed.
func (fx *movedWatchNextFx) age(secs float64) {
	fx.t.Helper()
	for _, dir := range []string{movedWatchNextOwn, movedWatchNextOther, movedWatchNextShared, movedWatchNextReport} {
		files, _ := filepath.Glob(filepath.Join(fx.root, dir, "*.json"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			m := movedWatchNextAt.FindSubmatchIndex(b)
			if err != nil || m == nil {
				fx.t.Fatalf("%s: no read time in %q, %v", f, b, err)
			}
			at, err := strconv.ParseFloat(string(b[m[2]:m[3]]), 64)
			if err != nil {
				fx.t.Fatal(err)
			}
			rel, _ := filepath.Rel(fx.root, f)
			fx.write(rel, string(b[:m[2]])+strconv.FormatFloat(at-secs, 'f', 6, 64)+string(b[m[3]:]))
		}
	}
}

// rounds lets the watches, each held at its nap number from, poll n times more, each nap as long as they asked.
func (fx *movedWatchNextFx) rounds(from, n int, ws ...*movedWatchNextWatch) {
	fx.t.Helper()
	for k := from + 1; k <= from+n; k++ {
		fx.age(ws[0].nap())
		fx.write("allowed", strconv.Itoa(k))
		for _, w := range ws {
			if !w.napping(k) {
				fx.t.Fatalf("watch %s ended before nap %d; it said %q", w.who, k, w.said())
			}
		}
	}
}

// movedWatchNextWatchFx is the setup for the shared reads: s1's PR #1 at A1 and s2's #2 at B1, each with one check run,
// pending or green, and both said opened.
func movedWatchNextWatchFx(t *testing.T) *movedWatchNextFx {
	t.Helper()
	fx := movedWatchNextSetup(t)
	fx.story("s2", "status: review", "kind: code", "epic: e1")
	fx.heads(movedWatchNextA1)
	fx.checks(movedWatchNextPending)
	fx.write("proj/.swarm/state/watch-seen", "opened o/svc#1\nopened o/svc#2\n")
	return fx
}

// heads lists PR #1 at sha and #2 at B1, updated now.
func (fx *movedWatchNextFx) heads(sha string) {
	fx.t.Helper()
	now := movedWatchNextAgo(0)
	fx.write("prs-svc.json", "["+movedWatchNextPR(1, "s1", sha, "MERGEABLE", now)+","+movedWatchNextPR(2, "s2", movedWatchNextB1, "MERGEABLE", now)+"]")
}

// checks gives each head the one check run.
func (fx *movedWatchNextFx) checks(run string) {
	fx.t.Helper()
	for _, sha := range []string{movedWatchNextA1, movedWatchNextA2, movedWatchNextB1} {
		fx.write("runs-"+sha+".json", movedWatchNextPage(1, run))
	}
}

// login writes the gh config folder dir, whose hosts.yml names login for github.com and ghe.example, a
// token beside it as gh writes one, and gives the variable that names it.
func (fx *movedWatchNextFx) login(dir, login string) string {
	fx.t.Helper()
	host := ":\n    oauth_token: gho_kept\n    user: " + login + "\n"
	fx.write(dir+"/hosts.yml", "github.com"+host+"ghe.example"+host)
	return "GH_CONFIG_DIR=" + fx.root + "/" + dir
}

// counts are the reads two watches made: the list by REST and by GraphQL, watch's check runs of A1 and
// B1, both PRs' mergeable states, and ci_gate's check runs and statuses of A1 and B1.
func (fx *movedWatchNextFx) counts() []int {
	fx.t.Helper()
	var n []int
	for _, part := range []string{movedWatchNextList, movedWatchNextGQL, movedWatchNextRuns(movedWatchNextA1), movedWatchNextRuns(movedWatchNextB1),
		movedWatchNextMergeable("1"), movedWatchNextMergeable("2"), movedWatchNextGate(movedWatchNextA1, "check-runs"), movedWatchNextGate(movedWatchNextA1, "status"),
		movedWatchNextGate(movedWatchNextB1, "check-runs"), movedWatchNextGate(movedWatchNextB1, "status")} {
		n = append(n, fx.calls("", part))
	}
	return n
}

// If two watches of one gh login each made a poll's reads for themselves, or shared one that is each watch's
// own (a PR's mergeable state, another login's, host's or token's list, a poll's before the last), a count
// here changes and this goes red. Each case is three polls of two watches after their first.
func TestMovedWatchNextTwoWatchesShareEachPollsReads(t *testing.T) {
	t.Parallel()
	const board, boards = "proj", "proj2"
	for _, c := range []struct {
		name, scale, second, gql string // second is the project of watch b; gql turns the GraphQL list on
		finished                 bool   // both heads finished and said so, not yet green for queue_minutes
		a, b                     func(*movedWatchNextFx) []string
		want                     []int
		kept                     map[string]int // the lists kept in each folder
	}{
		{name: "one board", scale: movedWatchNextOn, second: board,
			want: []int{3, 6, 3, 3, 6, 6, 0, 0, 0, 0}, kept: map[string]int{movedWatchNextOwn: 1}},
		{name: "one board, a poll too short to share", scale: movedWatchNextOff, second: board,
			want: []int{6, 6, 6, 6, 6, 6, 0, 0, 0, 0}, kept: map[string]int{movedWatchNextOwn: 0}},
		{name: "one board, finished heads", scale: movedWatchNextOn, second: board, finished: true,
			want: []int{3, 6, 0, 0, 6, 6, 3, 3, 3, 3}},
		{name: "one board, finished heads, a poll too short to share", scale: movedWatchNextOff, second: board, finished: true,
			want: []int{6, 6, 0, 0, 6, 6, 6, 6, 6, 6}},
		{name: "two boards, one login", scale: movedWatchNextOn, second: boards, a: movedWatchNextLoginA, b: movedWatchNextLoginA,
			want: []int{3, 6, 6, 6, 6, 6, 0, 0, 0, 0}, kept: map[string]int{"shared/github.com/tester-*": 1, movedWatchNextOwn: 0, movedWatchNextOther: 0}},
		{name: "two boards, two logins", scale: movedWatchNextOn, second: boards, a: movedWatchNextLoginA, b: movedWatchNextLoginB,
			want: []int{6, 6, 6, 6, 6, 6, 0, 0, 0, 0}},
		{name: "two boards, two hosts", scale: movedWatchNextOn, second: boards, a: movedWatchNextLoginA, b: movedWatchNextGHE,
			want: []int{6, 6, 6, 6, 6, 6, 0, 0, 0, 0}, kept: map[string]int{"shared/ghe.example/tester-*": 1}},
		{name: "GraphQL, two boards, one login", scale: movedWatchNextOn, second: boards, gql: "on", a: movedWatchNextLoginA, b: movedWatchNextLoginA,
			want: []int{0, 3, 0, 0, 0, 0, 0, 0, 0, 0}, kept: map[string]int{"shared/github.com/tester-*": 1}},
		{name: "GraphQL, two boards, two logins", scale: movedWatchNextOn, second: boards, gql: "on", a: movedWatchNextLoginA, b: movedWatchNextLoginB,
			want: []int{0, 6, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "GraphQL, two boards, two hosts", scale: movedWatchNextOn, second: boards, gql: "on", a: movedWatchNextLoginA, b: movedWatchNextGHE,
			want: []int{0, 6, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "GraphQL, one board, two tokens", scale: movedWatchNextOn, second: board, gql: "on", a: movedWatchNextToken("gho_a"), b: movedWatchNextToken("gho_b"),
			want: []int{0, 6, 0, 0, 0, 0, 0, 0, 0, 0}, kept: map[string]int{movedWatchNextOwn: 0, movedWatchNextShared: 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextWatchFx(t)
			if c.gql != "" {
				fx.write("gql", c.gql)
			}
			if c.finished {
				fx.checks(movedWatchNextRun("success", 0))
				fx.write("proj/.swarm/state/watch-seen", fx.read("proj/.swarm/state/watch-seen")+"done "+movedWatchNextA1+"\ndone "+movedWatchNextB1+"\n")
			}
			if c.second == boards {
				fx.board2()
			}
			var envs [2][]string
			for i, env := range []func(*movedWatchNextFx) []string{c.a, c.b} {
				if env != nil {
					envs[i] = env(fx)
				}
			}
			a, b := fx.watch("a", board, c.scale, envs[0]...), fx.watch("b", c.second, c.scale, envs[1]...)
			if !a.napping(1) || !b.napping(1) {
				t.Fatalf("a watch ended at its first poll; they said %q and %q", a.said(), b.said())
			}
			before := fx.counts()
			fx.rounds(1, 3, a, b)
			got := fx.counts()
			for i := range got {
				got[i] -= before[i]
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("reads %v; want %v (the list by REST and GraphQL, check runs, mergeable states, ci_gate's reads)", got, c.want)
			}
			// Each watch asks for a PR's mergeable state itself, every poll.
			if n := fx.calls("a", movedWatchNextMergeable("1")); c.gql == "" && n != 4 {
				t.Errorf("watch a read #1's mergeable state %d times in 4 polls; want 4", n)
			}
			for dir, want := range c.kept {
				if n := fx.kept(dir, "pulls?state=open") + fx.kept(dir, `"graphql"`); n != want {
					t.Errorf("%s keeps %d lists; want %d", dir, n, want)
				}
			}
			if n := fx.kept(movedWatchNextOwn, "repos/o/svc/pulls/"); n != 0 {
				t.Errorf("%d mergeable reads are kept; want none", n)
			}
			fx.is("the two watches said", a.said()+b.said(), "")
			if c.gql != "" && c.second == boards {
				for _, p := range []string{board, boards} {
					if got := fx.read(p + "/.swarm/gh-rate"); !strings.Contains(got, "graphql 4990 5000 ") {
						t.Errorf("%s's gh-rate %q; want the reply's budget", p, got)
					}
				}
			}
		})
	}
}

// board2 is a second board on the same repo: a copy of proj with nothing kept.
func (fx *movedWatchNextFx) board2() {
	fx.t.Helper()
	if err := os.CopyFS(fx.root+"/proj2", os.DirFS(fx.proj)); err != nil {
		fx.t.Fatal(err)
	}
}

// The environments of a watch whose list is kept in the machine-wide folder: by login, host and token.
func movedWatchNextLoginA(fx *movedWatchNextFx) []string {
	return []string{ghEnvSharedCache + "=" + fx.root + "/shared", fx.login("gh-a", "tester")}
}
func movedWatchNextLoginB(fx *movedWatchNextFx) []string {
	return []string{ghEnvSharedCache + "=" + fx.root + "/shared", fx.login("gh-b", "other")}
}
func movedWatchNextGHE(fx *movedWatchNextFx) []string {
	return append(movedWatchNextLoginA(fx), "GH_HOST=ghe.example")
}
func movedWatchNextToken(token string) func(*movedWatchNextFx) []string {
	return func(fx *movedWatchNextFx) []string { return append(movedWatchNextLoginA(fx), "GH_TOKEN="+token) }
}

// If a watch kept the login it started under, a list read after a switch would land in the last login's
// folder: this goes red.
func TestMovedWatchNextReadsUnderTheLoginOfEachPoll(t *testing.T) {
	t.Parallel()
	fx := movedWatchNextWatchFx(t)
	fx.board2()
	env := movedWatchNextLoginA(fx)
	a, b := fx.watch("a", "proj", movedWatchNextOn, env...), fx.watch("b", "proj2", movedWatchNextOn, env...)
	a.napping(1)
	b.napping(1)
	before := fx.calls("", movedWatchNextList)
	fx.login("gh-a", "other")
	fx.rounds(1, 1, a, b)
	if n := fx.calls("", movedWatchNextList) - before; n != 1 || fx.kept("shared/github.com/other-*", "pulls?state=open") != 1 {
		t.Errorf("%d list reads after the switch, %d kept for the new login; want 1 and 1", n, fx.kept("shared/github.com/other-*", "pulls?state=open"))
	}
}

// If the machine-wide folder had another default than one under the home folder, or an empty setting did not
// turn it off, a watch's list would be kept in the wrong place: this goes red.
func TestMovedWatchNextSharedFolderSetting(t *testing.T) {
	t.Parallel()
	const home = "home/.swarm/poll-cache/github.com/tester-*"
	for _, c := range []struct {
		name          string
		unset         bool
		inHome, inOwn int
	}{{"unset", true, 1, 0}, {"empty", false, 0, 1}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextWatchFx(t)
			fx.unshared = c.unset
			w := fx.watch("a", "proj", movedWatchNextOn, fx.login("gh-a", "tester"))
			w.napping(1)
			if h, own := fx.kept(home, "pulls?state=open"), fx.kept(movedWatchNextOwn, "pulls?state=open"); h != c.inHome || own != c.inOwn {
				t.Errorf("lists kept: %d in the home folder and %d in the project; want %d and %d", h, own, c.inHome, c.inOwn)
			}
			if _, err := os.Stat(fx.root + "/home/.swarm"); !c.unset && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the home folder has a .swarm (%v); want none", err)
			}
		})
	}
}

// If a failed list were kept, the other watch would take it for the poll's: this goes red. By REST the
// first read fails and the other watch reads again; by GraphQL each read fails, and each watch says once
// that it reads by REST.
func TestMovedWatchNextFailedListIsNotShared(t *testing.T) {
	t.Parallel()
	t.Run("REST", func(t *testing.T) {
		t.Parallel()
		fx := movedWatchNextWatchFx(t)
		fx.write("fail-list", "first")
		a, b := fx.watch("a", "proj", movedWatchNextOn), fx.watch("b", "proj", movedWatchNextOn)
		a.napping(1)
		b.napping(1)
		fx.is("the two watches said", a.said()+b.said(), "swarm: watch: gh cannot list o/svc's open PRs: gh: Forbidden (HTTP 403)\n")
		if n, kept := fx.calls("", movedWatchNextList), fx.kept(movedWatchNextOwn, "Forbidden"); n != 2 || kept != 0 {
			t.Errorf("%d list reads, %d failures kept; want 2 and 0", n, kept)
		}
	})
	t.Run("GraphQL", func(t *testing.T) {
		t.Parallel()
		fx := movedWatchNextWatchFx(t)
		fx.board2()
		fx.write("gql", "fails")
		env := movedWatchNextLoginA(fx)
		a, b := fx.watch("a", "proj", movedWatchNextOn, env...), fx.watch("b", "proj2", movedWatchNextOn, env...)
		a.napping(1)
		b.napping(1)
		fx.rounds(1, 2, a, b)
		const line = "swarm: watch: the GraphQL read of o/svc failed (gh: Bad Gateway (HTTP 502)), so polls read it by REST until one succeeds\n"
		fx.is("watch a said", a.said(), line)
		fx.is("watch b said", b.said(), line)
		if n, kept := fx.calls("", movedWatchNextGQL), fx.kept(movedWatchNextShared, `"graphql"`); n != 6 || kept != 0 {
			t.Errorf("%d GraphQL reads in 3 polls of two watches, %d kept; want 6 and 0", n, kept)
		}
	})
}

// If a kept answer outlived the head it is of, or the poll it is of, a watch would miss a push: this goes red.
// #1 moves to A2, green, after the first poll. By REST A1's kept check runs are still fresh then, and only
// the list has aged; by GraphQL the one reply has.
func TestMovedWatchNextMovedHeadIsReadAfresh(t *testing.T) {
	t.Parallel()
	for _, gql := range []bool{false, true} {
		t.Run(fmt.Sprintf("GraphQL %v", gql), func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextWatchFx(t)
			if gql {
				fx.write("gql", "on")
			}
			w := fx.watch("a", "proj", movedWatchNextOn, movedWatchNextLoginA(fx)...)
			w.napping(1)
			if n := fx.kept(movedWatchNextShared, "o"); n != 1 {
				t.Errorf("%d lists kept after the first poll; want 1", n)
			}
			runs := fx.kept(movedWatchNextOwn, "commits/"+movedWatchNextA1+"/check-runs")
			fx.heads(movedWatchNextA2)
			fx.checks(movedWatchNextRun("success", 0))
			if gql {
				fx.age(w.nap())
			} else {
				fx.remove("shared") // the list alone
			}
			fx.write("allowed", "2")
			if w.napping(2) {
				t.Fatal("the watch napped again; want it to say A2's checks finished")
			}
			fx.is("the watch said", w.said(), "o/svc #1 story/s1 checks finished on "+movedWatchNextA2[:7]+"\n")
			got := []int{runs, fx.calls("", movedWatchNextRuns(movedWatchNextA1)), fx.calls("", movedWatchNextRuns(movedWatchNextA2)), fx.calls("", movedWatchNextGQL)}
			want := []int{1, 1, 1, 2}
			if gql {
				want = []int{0, 0, 0, 2}
			}
			if !slices.Equal(got, want) {
				t.Errorf("A1's check runs kept, its reads, A2's and GraphQL's: %v; want %v", got, want)
			}
		})
	}
}

// If wait-pr took watch's filtered check-runs answer for its raw pages, or watch wait-pr's, the one that ran
// second would fail on the other's form: this goes red. Each prints what it prints with nothing kept.
func TestMovedWatchNextWaitPrAndWatchReadTheirOwnForms(t *testing.T) {
	t.Parallel()
	for _, order := range [][]string{{"watch", "wait-pr"}, {"wait-pr", "watch"}} {
		t.Run(strings.Join(order, ", then "), func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextWatchFx(t)
			fx.checks(movedWatchNextRun("success", 0))
			for _, first := range order {
				if first == "watch" {
					w := fx.watch("c", "proj", movedWatchNextOn)
					if w.napping(1) {
						t.Fatalf("the watch naps; it said %q", w.said())
					}
					fx.is("watch said", w.said(), "o/svc #1 story/s1 checks finished on "+movedWatchNextA1[:7]+"\n")
					continue
				}
				out, errs, code := fx.run([]string{movedWatchNextWho + "=w", mergePollVar + "=20", "SWARM_WAIT_PR_RETRY=20", mergeCISecondsVar + "=120"},
					"wait-pr", "--head", movedWatchNextA1, "https://github.com/o/svc/pull/1")
				if want := "head " + movedWatchNextA1 + "\ngreen:\n  test (success)\n"; code != 0 || out != want {
					t.Errorf("wait-pr: exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errs, want)
				}
			}
			got := []int{fx.calls("c", movedWatchNextRuns(movedWatchNextA1)), fx.calls("w", movedWatchNextGate(movedWatchNextA1, "check-runs"))}
			if !slices.Equal(got, []int{1, 1}) || fx.kept(movedWatchNextOwn, "commits/"+movedWatchNextA1+"/check-runs") != 2 {
				t.Errorf("watch's and wait-pr's check-runs reads %v; want one each, both kept", got)
			}
		})
	}
}

// movedWatchNextQueuedFx is the setup for the queued: lines: s1's PR #3 at h1 (a draft, as a story PR opens), the
// lead story l1's #4 at h2 and epic e2's t1's #5 at h5, each green for min minutes, and each head said
// finished, so only a queued: line can end a watch.
func movedWatchNextQueuedFx(t *testing.T, min int) *movedWatchNextFx {
	t.Helper()
	fx := movedWatchNextSetup(t)
	fx.story("s1", "status: ready", "kind: code", "epic: e1")
	fx.story("l1", "status: ready", "kind: lead", "epic: e1")
	fx.prs("MERGEABLE", "2026-01-01T00:00:00Z")
	for _, sha := range []string{"h1", "h2", "h5"} {
		fx.write("runs-"+sha+".json", movedWatchNextPage(2, movedWatchNextRun("success", 9999), movedWatchNextRun("skipped", min)))
	}
	fx.write("proj/.swarm/state/watch-seen", "done h1\ndone h2\ndone h5\nopened o/svc#3\nopened o/svc#4\n")
	return fx
}

// prs lists #3 with that mergeable state and time of update, and #4 and #5.
func (fx *movedWatchNextFx) prs(mergeable, updated string) {
	fx.t.Helper()
	fx.write("prs-svc.json", "["+movedWatchNextPR(3, "s1", "h1", mergeable, updated)+","+movedWatchNextPR(4, "l1", "h2", "MERGEABLE", updated)+","+
		movedWatchNextPR(5, "t1", "h5", "MERGEABLE", updated)+"]")
}

// seen adds lines to watch-seen.
func (fx *movedWatchNextFx) seen(lines string) {
	fx.t.Helper()
	fx.write("proj/.swarm/state/watch-seen", fx.read("proj/.swarm/state/watch-seen")+lines)
}

// The queued: line of #3, as watch says it and as next does, and what a watch that goes on said.
const (
	movedWatchNextQ3      = "queued: o/svc #3 story/s1 green 3Xm with no review on h1"
	movedWatchNextQN      = movedWatchNextQ3 + " (conduct-e1)"
	movedWatchNextPolling = "(still watching)"
)

// If watch or next lost a rule of which PR waits for a review, one of its rows goes red. watch is what
// `watch --epic e1` says, and next is next's queued: lines, "-" where the row does not run it.
func TestMovedWatchNextQueued(t *testing.T) {
	t.Parallel()
	const pass = "## Findings\nNone.\n"
	open := func(fx *movedWatchNextFx) { // review-s1, open in a pane this project opened, started on h1
		fx.write("proj/.swarm/reviews/s1.head", "h1\n")
		fx.write("agents", fx.read("agents")+"review-s1 w:8\n")
		fx.write("proj/.swarm/state/tab", fx.read("proj/.swarm/state/tab")+"w:8 review-s1\n")
	}
	findings := func(text string) func(*movedWatchNextFx) {
		return func(fx *movedWatchNextFx) { fx.write("proj/.swarm/reviews/s1.md", text) }
	}
	status := func(state, at string) func(*movedWatchNextFx) {
		return func(fx *movedWatchNextFx) {
			fx.write("status-h1.json", `{"total_count":1,"statuses":[{"state":"`+state+`","context":"ext","updated_at":"`+at+`"}]}`)
		}
	}
	merged := func(fx *movedWatchNextFx) {
		fx.write("proj/.swarm/events.tsv", "2026-01-01T00:00:00Z\tmerge\ts1\t-\tbase-merged h1 from h0\n")
	}
	for _, c := range []struct {
		name        string
		min         int
		set         func(*movedWatchNextFx)
		watch, next string
		unread      []string // gh reads the watch must not make
	}{
		{name: "green past queue_minutes", min: 31, watch: movedWatchNextQ3, next: movedWatchNextQN,
			unread: []string{movedWatchNextMergeable("4"), "pr list"}},
		{name: "green under queue_minutes", min: 20, watch: movedWatchNextPolling,
			unread: []string{movedWatchNextMergeable("5")}},
		{name: "queue_minutes set lower", min: 20, set: func(fx *movedWatchNextFx) { fx.write("proj/.claude/swarm/config", "queue_minutes = 10\n") },
			watch: strings.Replace(movedWatchNextQ3, "3Xm", "2Xm", 1), next: strings.Replace(movedWatchNextQN, "3Xm", "2Xm", 1)},
		{name: "a head whose conflict and queued: line were said", min: 31, set: func(fx *movedWatchNextFx) { fx.seen("conflict h1\nqueued h1\n") },
			watch: movedWatchNextPolling, unread: []string{movedWatchNextMergeable("3"), movedWatchNextGate("h1", "")}},
		{name: "a head whose queued: line was said", min: 31, set: func(fx *movedWatchNextFx) { fx.seen("queued h1\n") },
			watch: movedWatchNextPolling, unread: []string{movedWatchNextMergeable("3"), movedWatchNextGate("h1", ""), "pr list"}},
		{name: "a mergeable state that cannot be read", min: 31, set: func(fx *movedWatchNextFx) { fx.write("fail-pr", "") },
			watch: "swarm: watch: gh cannot read o/svc #3's mergeable state; reading it as UNKNOWN this poll\n" + movedWatchNextPolling, next: "-"},
		{name: "a PR updated after this clock's now", set: func(fx *movedWatchNextFx) { fx.prs("CONFLICTING", "2099-01-01T00:00:00Z") },
			watch: "o/svc #3 story/s1 CONFLICTS with its base"},
		{name: "a PR that conflicts", min: 31, set: func(fx *movedWatchNextFx) { fx.prs("CONFLICTING", "2026-01-01T00:00:00Z") },
			watch: "o/svc #3 story/s1 CONFLICTS with its base"},
		{name: "a review agent on the head", min: 31, set: open, watch: movedWatchNextPolling, unread: []string{movedWatchNextGate("h1", "")}},
		{name: "a review agent on an earlier head", min: 31, set: func(fx *movedWatchNextFx) { open(fx); fx.write("proj/.swarm/reviews/s1.head", "h0\n") },
			watch: movedWatchNextQ3, next: movedWatchNextQN},
		{name: "a review agent gone from herdr", min: 31, set: func(fx *movedWatchNextFx) { open(fx); fx.write("agents", "conduct-e1 w:7\n") },
			watch: movedWatchNextQ3, next: movedWatchNextQN},
		{name: "a review that found the head moved", min: 31, set: findings("head: h1\nhead moved: the worktree moved\n" + pass), watch: movedWatchNextQ3, next: movedWatchNextQN},
		{name: "a findings file with no Findings", min: 31, set: findings("head: h1\n"), watch: movedWatchNextQ3, next: movedWatchNextQN},
		{name: "a passing findings file", min: 31, set: findings("head: h1\n" + pass), watch: movedWatchNextPolling},
		{name: "a base merged into an unreviewed head", min: 31, set: merged, watch: movedWatchNextQ3, next: movedWatchNextQN},
		{name: "a base merged into a reviewed head", min: 31, set: func(fx *movedWatchNextFx) { merged(fx); findings("head: h0\n" + pass)(fx) },
			watch: movedWatchNextPolling},
		{name: "a failed check run", min: 31, set: func(fx *movedWatchNextFx) {
			fx.write("runs-h1.json", movedWatchNextPage(1, movedWatchNextRun("failure", 31)))
		},
			watch: movedWatchNextPolling},
		{name: "a pending commit status", min: 31, set: status("pending", "2020-01-01T00:00:00Z"), watch: movedWatchNextPolling},
		{name: "a commit status green for 10 minutes", min: 31, set: status("success", movedWatchNextAgo(10)), watch: movedWatchNextPolling},
		{name: "a check run pending on a later page", min: 31, set: func(fx *movedWatchNextFx) {
			fx.write("runs-h1.json", movedWatchNextPage(2, movedWatchNextRun("success", 31))+movedWatchNextPage(2, movedWatchNextPending))
		}, watch: movedWatchNextPolling},
		{name: "a green commit status and no check run", min: 31, set: func(fx *movedWatchNextFx) {
			fx.write("runs-h1.json", movedWatchNextPage(0))
			status("success", "2020-01-01T00:00:00Z")(fx)
		}, watch: movedWatchNextPolling},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextQueuedFx(t, c.min)
			if c.set != nil {
				c.set(fx)
			}
			seen := fx.read("proj/.swarm/state/watch-seen")
			if c.next != "-" {
				step, out, errs := fx.next()
				fx.is("next's step", step, "wait conduct-e1")
				if got := strings.Join(movedWatchNextLines(out, "queued: "), "\n"); got != c.next {
					t.Errorf("next's queued: lines %q; want %q (stderr %q)", got, c.next, errs)
				}
				fx.is("watch-seen after next", fx.read("proj/.swarm/state/watch-seen"), seen)
			}
			fx.remove("gh.log")
			w := fx.watch("a", "proj", movedWatchNextOff, nextEnvHerdr+"="+nextHerdrOn)
			polling := w.napping(1)
			said := strings.TrimSuffix(w.said(), "\n")
			if polling {
				said = strings.TrimPrefix(said+"\n"+movedWatchNextPolling, "\n")
			}
			fx.is("watch said", said, c.watch)
			for _, read := range c.unread {
				if n := fx.calls("a", read); n != 0 {
					t.Errorf("watch made %d reads %q; want none", n, read)
				}
			}
			if n := fx.calls("a", movedWatchNextList); n != 1 {
				t.Errorf("watch listed the open PRs by REST %d times in a poll; want 1", n)
			}
		})
	}
}

// If next asked GitHub again for the check runs and status a watch's poll has just read and kept, or took
// the ones kept of a PR's earlier head, this goes red. Each case is one poll of a watch that queues #3,
// then a next, both at the scale: with the reads shared, too short a poll to share any, and shared but #3's
// head moved to h6 after the poll. The queued mark the watch leaves is dropped, so next names the PR too.
func TestMovedWatchNextNextTakesTheWatchsReads(t *testing.T) {
	t.Parallel()
	const shared = "10" // answers are kept for 599 s, longer than a loaded machine takes to reach next
	for _, c := range []struct {
		name, scale, moved string
		h1, h6             int // next's reads of each head's check runs, and of its status
	}{
		{name: "shared", scale: shared},
		{name: "not shared", scale: movedWatchNextOff, h1: 1},
		{name: "a moved head", scale: shared, moved: "h6", h6: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextQueuedFx(t, 31)
			seen := fx.read("proj/.swarm/state/watch-seen")
			w := fx.watch("w", "proj", c.scale)
			if w.napping(1) {
				t.Fatalf("the watch naps; it said %q", w.said())
			}
			fx.is("the watch said", w.said(), movedWatchNextQ3+"\n")
			fx.write("proj/.swarm/state/watch-seen", seen)
			want := movedWatchNextQN
			if c.moved != "" {
				want = strings.Replace(want, "h1", c.moved, 1)
				fx.write("prs-svc.json", "["+movedWatchNextPR(3, "s1", c.moved, "MERGEABLE", movedWatchNextAgo(0))+"]")
				fx.write("runs-"+c.moved+".json", movedWatchNextPage(1, movedWatchNextRun("success", 31)))
			}
			_, out, errs := fx.next(movedWatchNextWho+"=n", "SWARM_SLEEP_SCALE="+c.scale, nextEnvSeconds+"="+movedWatchNextFar)
			if got := strings.Join(movedWatchNextLines(out, "queued: "), "\n"); got != want {
				t.Errorf("next's queued: lines %q; want %q (stderr %q)", got, want, errs)
			}
			for sha, want := range map[string]int{"h1": c.h1, "h6": c.h6} {
				runs, status := fx.calls("n", movedWatchNextGate(sha, "check-runs")), fx.calls("n", movedWatchNextGate(sha, "status"))
				if runs != want || status != want {
					t.Errorf("next made %d check-runs reads and %d status reads of %s; want %d of each", runs, status, sha, want)
				}
			}
		})
	}
}

// If watch said a failed list at each poll, or never again after one that succeeded, or read a row from
// its error, this goes red.
func TestMovedWatchNextFailedListIsSaidOnceInARow(t *testing.T) {
	t.Parallel()
	const line = "swarm: watch: gh cannot list o/svc's open PRs: gh: Forbidden (HTTP 403)\n"
	for fails, want := range map[string]string{"all": line, "but-third": line + line} {
		t.Run(fails, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextQueuedFx(t, 10)
			fx.write("fail-list", fails)
			w := fx.watch("a", "proj", movedWatchNextOff)
			w.napping(1)
			fx.rounds(1, 4, w)
			fx.is("the watch said in 5 polls", w.said(), want)
		})
	}
}

// If next lost a conductor's queued: lines, printed one it was sent, asked for a repo's list twice, or let a repo
// it cannot name stop the others, this goes red. tell's note records the head it sent, for next and watch both,
// and status, which works out next's step, judges no PR queued.
func TestMovedWatchNextQueuedForEachConductorAndRepo(t *testing.T) {
	t.Parallel()
	queued := func(fx *movedWatchNextFx, step string) (string, string) {
		fx.t.Helper()
		got, out, errs := fx.next()
		fx.is("next's step", got, step)
		return strings.Join(movedWatchNextLines(out, "queued: "), "\n"), errs
	}
	t.Run("repos", func(t *testing.T) {
		t.Parallel()
		fx := movedWatchNextQueuedFx(t, 31)
		fx.story("s4", "status: ready", "kind: code", "epic: e1", "repo: proj")
		got, _ := queued(fx, "wait conduct-e1")
		fx.is("queued: lines with a story naming the project's own repo", got, movedWatchNextQN)
		if lists := fx.lists(); !maps.Equal(lists, map[string]int{"o/svc": 1}) {
			t.Errorf("lists asked for %v; want the project's once", lists)
		}
		fx.repo("zsvc", "zsvc")
		fx.write("prs-zsvc.json", "["+movedWatchNextPR(9, "s3", "h9", "MERGEABLE", "2026-01-01T00:00:00Z")+"]")
		fx.write("runs-h9.json", movedWatchNextPage(1, movedWatchNextRun("success", 31)))
		fx.story("s2", "status: ready", "kind: code", "epic: e1", "repo: gone")
		fx.story("s3", "status: ready", "kind: code", "epic: e1", "repo: zsvc")
		got, errs := queued(fx, "wait conduct-e1")
		fx.is("queued: lines beside a repo with no folder", got, movedWatchNextQN+"\nqueued: o/zsvc #9 story/s3 green 3Xm with no review on h9 (conduct-e1)")
		if warned := movedWatchNextLines(errs, "its PRs waiting for a review are unknown"); len(warned) != 1 || !strings.HasPrefix(warned[0], "warning: watch gone: ") {
			t.Errorf("warnings %q; want one of the repo gone", warned)
		}
		fx.remove("proj/docs/stories/s2.md", "proj/docs/stories/s3.md", "proj/docs/stories/s4.md")
		fx.git("proj", "remote", "remove", "origin")
		got, errs = queued(fx, "wait conduct-e1")
		fx.is("queued: lines with no origin", got, "")
		if len(movedWatchNextLines(errs, "warning: no GitHub origin")) != 1 {
			t.Errorf("stderr %q; want the missing origin's warning", errs)
		}
	})
	t.Run("conductors", func(t *testing.T) {
		t.Parallel()
		const q5 = "queued: o/svc #5 story/t1 green 3Xm with no review on h5 (conduct-e2)"
		fx := movedWatchNextQueuedFx(t, 31)
		if _, errs, code := fx.run(nil, "status"); code != 0 || fx.calls("", "api") != 0 {
			t.Errorf("status: exit %d, %d CI reads, stderr %q; want 0 and none", code, fx.calls("", "api"), errs)
		}
		fx.write("proj/docs/epics/e2.md", "---\nstatus: active\n---\n")
		fx.story("t1", "status: ready", "kind: code", "epic: e2")
		fx.write("proj/.swarm/briefs/conduct-e2.md", "")
		fx.write("proj/.swarm/state/tab", "w:7 conduct-e1\nw:9 conduct-e2\n")
		fx.write("agents", "conduct-e1 w:7\nconduct-e2 w:9\n")
		got, _ := queued(fx, "wait conduct-e1")
		fx.is("queued: lines of two conductors", got, movedWatchNextQN+"\n"+q5)
		fx.write("proj/docs/epics/e3.md", "---\nstatus: active\n---\n")
		got, _ = queued(fx, "plan-epic e3")
		fx.is("queued: lines beside an epic to plan", got, movedWatchNextQN+"\n"+q5)
		fx.remove("proj/docs/epics/e3.md")
		fx.write("note.md", movedWatchNextQN+"\n")
		if out, errs, code := fx.run([]string{noteWakeSecsEnv + "=0"}, "tell", "conduct-e1", "note", fx.root+"/note.md"); code != 0 {
			t.Fatalf("tell: exit %d, stdout %q, stderr %q", code, out, errs)
		}
		if !slices.Contains(nextLines(fx.read("proj/.swarm/state/watch-seen")), "queued h1") {
			t.Errorf("watch-seen %q; want the head tell sent", fx.read("proj/.swarm/state/watch-seen"))
		}
		got, _ = queued(fx, "wait conduct-e1")
		fx.is("queued: lines after e1's was sent", got, q5)
		if w := fx.watch("a", "proj", movedWatchNextOff); !w.napping(1) {
			t.Errorf("watch said %q of a head tell sent; want nothing", w.said())
		}
	})
}

// movedWatchNextReposFx is the setup for next over many repos: e1 has a story in review in each of r1 to r10, beside the
// project's own repo, with the report cache on. r1 has one green PR, whose queued: line is
// movedWatchNextR1.
func movedWatchNextReposFx(t *testing.T) *movedWatchNextFx {
	t.Helper()
	fx := movedWatchNextSetup(t)
	for i := 1; i <= movedWatchNextRepos; i++ {
		n := strconv.Itoa(i)
		fx.repo("r"+n, "r"+n)
		fx.story("s"+n, "status: review", "kind: code", "epic: e1", "repo: r"+n, "prs: https://github.com/o/r"+n+"/pull/"+n)
	}
	fx.write("prs-r1.json", "["+movedWatchNextPR(1, "s1", movedWatchNextA1, "MERGEABLE", "2026-01-01T00:00:00Z")+"]")
	fx.write("runs-"+movedWatchNextA1+".json", movedWatchNextPage(1, movedWatchNextRun("success", 40)))
	return fx
}

const (
	movedWatchNextRepos = 10
	movedWatchNextR1    = "queued: o/r1 #1 story/s1 green 4Xm with no review on aaaaaaa (conduct-e1)"
	movedWatchNextCache = nextCacheEnv + "=90"
	movedWatchNextMine  = "unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list cut at N s)"
)

// lists is how often gh was asked for each repo's list since gh.log was last removed, and the log is removed.
func (fx *movedWatchNextFx) lists() map[string]int {
	fx.t.Helper()
	n := map[string]int{}
	for _, l := range nextLines(fx.read("gh.log")) {
		if f := strings.Fields(l); len(f) > 4 && f[1] == "pr" && f[2] == "list" && f[3] == "-R" && !strings.Contains(l, "--author") {
			n[f[4]]++
		}
	}
	fx.remove("gh.log")
	return n
}

// If next read its repos' lists one after another, asked for one twice, asked again within 90 s or did not ask
// after it, this goes red. In the first next each list answers only once every repo's has been asked for.
func TestMovedWatchNextReadsEveryRepoAtOnceAndKeepsTheAnswers(t *testing.T) {
	t.Parallel()
	fx := movedWatchNextReposFx(t)
	each := map[string]int{"o/svc": 1}
	for i := 1; i <= movedWatchNextRepos; i++ {
		each["o/r"+strconv.Itoa(i)] = 1
	}
	fx.write("together", strconv.Itoa(len(each)))
	for _, c := range []struct {
		name string
		age  float64
		want map[string]int
	}{{"nothing kept", 0, each}, {"answers just kept", 0, map[string]int{}}, {"answers 91 s old", 91, each}} {
		fx.age(c.age)
		step, out, errs := fx.next(movedWatchNextCache, nextEnvSeconds+"="+movedWatchNextFar)
		fx.remove("together")
		fx.is(c.name+": next's step", step, "wait conduct-e1")
		fx.is(c.name+": the queued: lines", movedWatchNextLines(out, "queued: "), []string{movedWatchNextR1})
		if strings.Contains(out, "skipped (") || strings.Contains(out, "not checked") {
			t.Errorf("%s: next cut a read: %q (stderr %q)", c.name, out, errs)
		}
		if got := fx.lists(); !maps.Equal(got, c.want) {
			t.Errorf("%s: lists asked for %v; want %v", c.name, got, c.want)
		}
	}
}

// If next waited for a list past its deadline, did not name it, let it hold another repo's lines, or lost
// its answer once it came, this goes red. Each case holds a list through a next, then lets it go and runs
// a second next once its answer is kept, which does not ask for it again.
func TestMovedWatchNextCutListIsNamedAndKept(t *testing.T) {
	t.Parallel()
	notChecked := func(repo string) string {
		return "not checked: o/" + repo + "'s open PRs waiting for a review (gh pr list cut at N s) (conduct-e1)"
	}
	const r1, r3, mine = `"-R", "o/r1"`, `"-R", "o/r3"`, `"@me"`
	for _, c := range []struct {
		name, held, keeps string
		queued, unread    []string
		asks              int // the second next's lists: the user's own, where the first ended before it asked
	}{
		{"the user's own PRs", "mine", mine, []string{movedWatchNextR1}, []string{movedWatchNextMine}, 0},
		{"r3's", "list-r3", r3, []string{movedWatchNextR1}, []string{notChecked("r3"), movedWatchNextMine}, 1},
		{"r1's, after its origin's read in one chain", "list-r1", r1, []string{}, []string{notChecked("r1"), movedWatchNextMine}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			limit := movedWatchNextReposFx(t).limit(movedWatchNextCache)
			fx := movedWatchNextReposFx(t)
			fx.write("hold-"+c.held, "")
			env := []string{movedWatchNextCache, nextEnvSeconds + "=" + limit}
			_, out, errs := fx.next(env...)
			out = movedWatchNextN(out, limit)
			fx.stillHeld(c.held)
			fx.is("queued: lines", movedWatchNextLines(out, "queued: "), c.queued)
			if got := movedWatchNextLines(out, "not checked"); !slices.Equal(got, c.unread) {
				t.Errorf("not checked: lines %q; want %q (stderr %q)", got, c.unread, errs)
			}
			fx.remove("hold-" + c.held)
			if !movedWatchNextAwait(func() bool { return fx.kept(movedWatchNextReport, c.keeps) == 1 }) {
				t.Fatalf("the cut list's answer was not kept: %s", c.keeps)
			}
			fx.remove("gh.log")
			_, out, _ = fx.next(env...)
			fx.is("the second next's queued: lines", movedWatchNextLines(out, "queued: "), []string{movedWatchNextR1})
			fx.is("the second next's not checked: lines", movedWatchNextLines(out, "not checked"), []string{})
			if n := fx.calls("", "pr list"); n != c.asks {
				t.Errorf("the second next asked gh for %d lists; want %d", n, c.asks)
			}
		})
	}
}

// stillHeld checks that the read was reached and has not ended, so the run before did not wait for it.
func (fx *movedWatchNextFx) stillHeld(read string) {
	fx.t.Helper()
	if log := nextLines(fx.read("held.log")); !slices.Contains(log, read+" start") || slices.Contains(log, read+" done") {
		fx.t.Errorf("held reads %q; want %s reached, and next ended while it was held", log, read)
	}
}

// If next waited for a read past its deadline, did not name it, printed it before the step, or started a
// conductor on a board it had not read, this goes red: each case holds one read through the whole next. b1 is a
// one-off no conductor holds, which starts the backlog's when every read is in.
func TestMovedWatchNextCutReads(t *testing.T) {
	t.Parallel()
	ready := func(slug string, lines ...string) func(*movedWatchNextFx) {
		return func(fx *movedWatchNextFx) {
			fx.story(slug, append([]string{"status: ready", "kind: code"}, lines...)...)
		}
	}
	noAgent := func(fx *movedWatchNextFx) { // n1's builder closed, with no agent since
		ready("n1", "epic: e1")(fx)
		if err := os.MkdirAll(fx.root+"/proj-wt/n1", 0o755); err != nil {
			fx.t.Fatal(err)
		}
		fx.write("proj/.swarm/state/tab", "w:7 conduct-e1\nw:9 n1\n")
		fx.write("proj/.swarm/events.tsv", "2026-10-26T10:00:00Z\tstory\tn1\t-\tok\n2026-10-26T10:30:00Z\tclose\tn1\t-\tok\n")
		fx.write("proj/.swarm/agents.tsv", "2026-10-26\tcode\tn1\tclaude\tsonnet\thigh\ts-n1\n")
	}
	notStarted := regexp.MustCompile(`(?m)^no conductor started: conduct-backlog-[a-z0-9-]+: a read it needs was cut at the report's deadline; run swarm\.sh next again$`)
	for _, c := range []struct {
		held, step, skipped string
		set                 []func(*movedWatchNextFx)
		only                bool   // skipped is the one read named
		unread              string // the not checked: line
		closed              bool   // next must say it started no conductor
	}{
		{held: "agents", step: "conduct e1", skipped: "herdr agent list", only: true, set: []func(*movedWatchNextFx){ready("r1", "epic: e1")}},
		{held: "runs", step: "wait conduct-e1", skipped: "ci_gate age", only: true,
			unread: "not checked: whether o/svc #3 story/s1 waits for a review (ci_gate age cut at N s) (conduct-e1)"},
		{held: "read", step: "wait conduct-e1", skipped: "herdr agent read", closed: true,
			set: []func(*movedWatchNextFx){ready("r1", "epic: e1"), ready("b1")}},
		{held: "origin", step: "no-agent n1", skipped: "gh repo view", closed: true, set: []func(*movedWatchNextFx){noAgent, ready("b1")},
			unread: "not checked: proj's open PRs waiting for a review (gh repo view cut at N s) (conduct-e1)"},
	} {
		t.Run(c.held, func(t *testing.T) {
			t.Parallel()
			limit := movedWatchNextFirst // herdr's agent list is the first read
			if c.held != "agents" {
				limit = movedWatchNextQueuedFx(t, 40).limit()
			}
			fx := movedWatchNextQueuedFx(t, 40)
			fx.remove("proj/docs/stories/l1.md")
			fx.story("s1", "status: review", "kind: code", "epic: e1", "prs: https://github.com/o/svc/pull/3")
			for _, set := range c.set {
				set(fx)
			}
			fx.write("hold-"+c.held, "")
			step, out, errs := fx.next(nextEnvSeconds + "=" + limit)
			out = movedWatchNextN(out, limit)
			fx.stillHeld(c.held)
			fx.is("next's step", step, c.step)
			names := strings.Split(strings.TrimPrefix(strings.Join(movedWatchNextLines(out, "skipped ("), "\n"), "skipped (over N s): "), ", ")
			if !slices.Contains(names, c.skipped) || c.only && len(names) != 1 {
				t.Errorf("reads skipped %q; want %q (stdout %q, stderr %q)", names, c.skipped, out, errs)
			}
			if c.unread != "" && !slices.Contains(nextLines(out), c.unread) {
				t.Errorf("stdout %q; want the line %q (stderr %q)", out, c.unread, errs)
			}
			if c.closed != notStarted.MatchString(out) {
				t.Errorf("stdout %q; the line for a conductor not started there: want %v", out, c.closed)
			}
			if n := len(movedWatchNextLines(fx.read("herdr.log"), "agent start")); n != 0 {
				t.Errorf("%d conductor starts; want none", n)
			}
		})
	}
}

// If next read herdr's list more than once, or a deadline that is no whole number above 0 were taken as it
// is, so its first read never ran, this goes red.
func TestMovedWatchNextDeadlineSetting(t *testing.T) {
	t.Parallel()
	for _, limit := range []string{movedWatchNextFar, "0", "abc"} {
		t.Run(limit, func(t *testing.T) {
			t.Parallel()
			fx := movedWatchNextQueuedFx(t, 31)
			step, out, errs := fx.next(nextEnvSeconds + "=" + limit)
			fx.is("next's step", step, "wait conduct-e1")
			if limit == movedWatchNextFar { // a loaded machine can need more than the 30 s of the other two
				fx.is("queued: lines", movedWatchNextLines(out, "queued: "), []string{movedWatchNextQN})
				if strings.Contains(out, "skipped (") {
					t.Errorf("next cut a read: %q (stderr %q)", out, errs)
				}
			}
			if n := len(movedWatchNextLines(fx.read("herdr.log"), "agent list")); n != 1 {
				t.Errorf("%d reads of herdr's list; want 1", n)
			}
		})
	}
}

// If the report's deadline cut a conductor's start, a pane would be left with no conductor: this goes red. The
// start is held until the deadline has passed, and must then run to its end and be logged.
func TestMovedWatchNextStartOutlivesTheDeadline(t *testing.T) {
	t.Parallel()
	limit := movedWatchNextSetup(t).limit()
	secs, err := strconv.Atoi(limit)
	if err != nil {
		t.Fatal(err)
	}
	fx := movedWatchNextSetup(t)
	fx.story("b1", "status: ready", "kind: code")
	fx.write("hold-start", "")
	go func() {
		movedWatchNextAwait(func() bool { _, err := os.Stat(fx.root + "/held.log"); return err == nil })
		time.Sleep(time.Duration(secs+1) * time.Second) // the deadline was set before the start
		_ = os.Remove(fx.root + "/hold-start")
	}()
	step, out, errs := fx.next(nextEnvSeconds + "=" + limit)
	fx.is("next's step", step, "wait conduct-e1")
	fx.is("the held start", fx.read("held.log"), "start start\nstart done\n")
	if !regexp.MustCompile(`(?m)^started: conduct-backlog-.* \(swarm\.sh conduct --backlog\)$`).MatchString(out) {
		t.Errorf("stdout %q; want the start's line (stderr %q)", out, errs)
	}
	conducts := movedWatchNextLines(fx.read("proj/.swarm/events.tsv"), "\tconduct\t--backlog\t")
	if len(conducts) != 1 || !strings.Contains(conducts[0], "\tok") {
		t.Errorf("conduct lines %q; want one, ok", conducts)
	}
}
