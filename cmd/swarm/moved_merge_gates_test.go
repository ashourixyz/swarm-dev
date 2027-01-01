package main

// These tests hold merge's gates and holds at their wiring: each runs this test binary as the real
// command (merge, status, conduct, wait --lead) in a project of its own, against a gh this process
// answers. The rules behind each gate have their own tests in internal/merge, internal/epicguard,
// internal/release and internal/prqueue; a case here is one that goes red when a command stops asking a
// rule, asks it at another step, or drops what it says. They took the place of five bash tests, whose
// fixtures' names (the keys of fx) they keep.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

// The commits the fixtures name: the PR's head, its merge commit, and main's head before the merge.
var (
	movedMergeGatesHead = strings.Repeat("1", 40)
	movedMergeGatesM    = strings.Repeat("a", 40)
	movedMergeGatesTip  = strings.Repeat("7", 40)
)

const (
	movedMergeGatesURL    = "https://github.com/o/r/pull/7"
	movedMergeGatesOwn    = "redscaresu/swarm-dev" // the repo the fixture's plugin.json names as its own
	movedMergeGatesOwnURL = "https://github.com/" + movedMergeGatesOwn + "/pull/7"
	movedMergeGatesGreen  = `{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"}]}`
	movedMergeGatesDone   = "merge s ok|main-ci s ok|reconcile s ok (finished)" // events.tsv of a merge that went through
)

// movedMergeGatesSoon is long past the second a bounded read gets, and short of its default bound.
const movedMergeGatesSoon = 20 * time.Second

// movedMergeGatesGh is the gh on PATH: it hands its arguments to the test over a loopback socket and
// prints the answer, all in bash's own builtins, so a call costs one process.
const movedMergeGatesGh = `#!/bin/bash
exec 3<>/dev/tcp/127.0.0.1/%d || exit 97
printf '%%s\0' "$#" "$@" >&3
IFS= read -r -d '' code <&3 || exit 98
IFS= read -r -d '' err <&3; IFS= read -r -d '' out <&3
[ -z "$err" ] || printf '%%s\n' "$err" >&2
[ -z "$out" ] || printf '%%s\n' "$out"
exit "$code"
`

// movedMergeGatesFix is one project with its plugin folder and the gh its commands call.
type movedMergeGatesFix struct {
	t                *testing.T
	root, proj, home string
	bin              string   // the folder of its gh, claude and herdr
	extra            []string // environment added to each command

	mu      sync.Mutex
	fx      map[string]string // gh's answers, by name
	reads   map[string]int    // how often each was read
	log     []string          // each gh call
	onCall  func(line string) // runs before gh answers a call
	onMerge func()            // runs as gh merges the PR
}

// movedMergeGatesNew makes the project: a git repo whose origin is a bare repo beside it, merge = agent,
// story s in review with movedMergeGatesURL, and a gh that calls its head and its merge green.
func movedMergeGatesNew(t *testing.T, config ...string) *movedMergeGatesFix {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &movedMergeGatesFix{t: t, root: root, proj: root + "/proj", home: root + "/plugin", bin: root + "/bin"}
	for _, d := range []string{"plugin/bin", "proj/.swarm/state", "proj/docs/epics", "proj/docs/stories"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.stubs()
	for _, name := range []string{"bin/swarm.sh", "bin/binary.sh", "scripts"} {
		tree, err := filepath.Abs("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(tree, f.home+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	f.write("plugin/.claude-plugin/plugin.json", `{"name":"swarm-dev","version":"1.2.0","repository":"https://github.com/`+movedMergeGatesOwn+`"}`)
	f.write("claude/settings.json", `{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}`)
	f.write("claude/plugins/installed_plugins.json", `{"version":2,"plugins":{"swarm-dev@swarm-dev":[{"scope":"user","installPath":"x","version":"1.2.0"}]}}`)
	f.write("proj/.claude/swarm/config", strings.Join(append([]string{"merge = agent"}, config...), "\n")+"\n")
	f.git(root, "init", "-q", "--bare", "-b", "main", root+"/origin.git")
	f.git(f.proj, "init", "-q", "-b", "main")
	f.git(f.proj, "remote", "add", "origin", root+"/origin.git")
	f.fresh()
	t.Cleanup(f.waitForClosers)
	return f
}

// movedMergeGatesCloserEnd is how long waitForClosers gives a waiter to end on its own.
const movedMergeGatesCloserEnd = 30 * time.Second

// waitForClosers is the cleanup that holds the temp folder until each waiter a merge started detached
// (.swarm/closing/<name>.pid, the step that closes a review agent's pane) has ended: it and the stubs it
// runs, one at a time, write in the project, so a folder removed under it fails the test's own cleanup
// with "directory not empty". The fixture's poll is short, so a waiter ends within a few polls of the
// pane's close. One that runs past its bound is sent a TERM and fails the test: the project has a
// waiter this fixture does not end. A pid file the waiter removed itself is a waiter that has ended.
func (f *movedMergeGatesFix) waitForClosers() {
	files, _ := filepath.Glob(f.proj + "/.swarm/closing/*.pid")
	for _, file := range files {
		data, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		pid, perr := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || perr != nil {
			f.t.Errorf("waiter pid file %s: %v %v", file, err, perr)
			continue
		}
		if !movedMergeGatesGone(pid, movedMergeGatesCloserEnd) {
			_ = syscall.Kill(pid, syscall.SIGTERM)
			f.t.Errorf("the waiter %s (pid %d) still runs %s after its merge", file, pid, movedMergeGatesCloserEnd)
		}
	}
}

// movedMergeGatesGone waits up to limit for process pid to end and says whether it did.
func movedMergeGatesGone(pid int, limit time.Duration) bool {
	for until := time.Now().Add(limit); bridgeAlive(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			return false
		}
	}
	return true
}

// stubs puts a gh that f answers in f.bin, a claude that logs its calls, and a herdr with no agent.
func (f *movedMergeGatesFix) stubs() {
	f.t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = ln.Close() })
	go f.serve(ln)
	if err := os.MkdirAll(f.bin, 0o755); err != nil {
		f.t.Fatal(err)
	}
	writeExecutable(f.t, f.bin+"/gh", fmt.Sprintf(movedMergeGatesGh, ln.Addr().(*net.TCPAddr).Port))
	writeExecutable(f.t, f.bin+"/claude", "#!/bin/sh\n[ \"$1\" != --version ] || { echo 2.1.200; exit; }\necho \"$*\" >> '"+f.root+"/claude.log'\n")
	writeExecutable(f.t, f.bin+"/herdr", "#!/bin/sh\n[ \"$1 $2\" = 'agent list' ] && echo '{\"result\":{\"agents\":[]}}'\n")
}

// fresh gives gh its first answers, empties its log and events.tsv, and puts story s in review with
// movedMergeGatesURL and lines.
func (f *movedMergeGatesFix) fresh(lines ...string) {
	f.t.Helper()
	f.mu.Lock()
	f.reads, f.log, f.onMerge = map[string]int{}, nil, nil
	f.fx = map[string]string{
		"state": "OPEN", "head": movedMergeGatesHead, "base": "main", "mergecommit": "null", "nfiles": "1", "headref": "story/s",
		"files":  `[{"filename":"docs/stories/s.md","status":"modified"}]`,
		"origin": `{"nameWithOwner":"o/r"}`, "rules": "[]", "branch.404": "Branch not protected",
		"mq":                               `{"data":{"repository":{"mergeQueue":null}}}`,
		"repo":                             `{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`,
		movedMergeGatesM + ".checks":       movedMergeGatesGreen,
		movedMergeGatesM + ".runs":         movedMergeGatesRun("ci", "push", movedMergeGatesM, "completed", `"success"`),
		movedMergeGatesTip + ".checks":     `{"total_count":0,"check_runs":[]}`,
		"commit.main":                      movedMergeGatesTip,
		"workflows":                        movedMergeGatesListing("ci"),
		"wf.ci.yml":                        "name: ci\non:\n  pull_request:\n    types: [closed]\n  push:\n    branches: [main]\n",
		"workflows." + movedMergeGatesHead: "[]",
		movedMergeGatesHead + ".checks":    movedMergeGatesGreen,
	}
	f.mu.Unlock()
	_ = os.Remove(f.proj + "/.swarm/events.tsv")
	_ = os.RemoveAll(f.proj + "/.swarm/repo-names") // a case may give the origin another name
	_ = os.RemoveAll(f.proj + "/.swarm/board-state")
	f.story("s", append([]string{"status: review", "prs: " + movedMergeGatesURL}, lines...)...)
}

// movedMergeGatesRun is Actions' answer with one run of workflow name on sha.
func movedMergeGatesRun(name, event, sha, status, conclusion string) string {
	return fmt.Sprintf(`{"total_count":1,"workflow_runs":[{"id":1,"name":%q,"path":".github/workflows/%s.yml","event":%q,"head_sha":%q,"status":%q,"conclusion":%s,"html_url":"u"}]}`,
		name, name, event, sha, status, conclusion)
}

// movedMergeGatesListing is .github/workflows holding <name>.yml.
func movedMergeGatesListing(name string) string {
	return fmt.Sprintf(`[{"name":"%s.yml","path":".github/workflows/%s.yml","type":"file"}]`, name, name)
}

// write makes rel under the root hold text.
func (f *movedMergeGatesFix) write(rel, text string) {
	f.t.Helper()
	nextTestWrite(f.t, filepath.Join(f.root, rel), text)
}

// read is rel's text under the root, "" when it is not there.
func (f *movedMergeGatesFix) read(rel string) string {
	b, _ := os.ReadFile(filepath.Join(f.root, rel))
	return string(b)
}

// story writes a story of the project's board.
func (f *movedMergeGatesFix) story(slug string, lines ...string) {
	f.t.Helper()
	f.write("proj/docs/stories/"+slug+".md", movedMergeGatesItem(lines...)+"\n# "+slug+"\n")
}

// movedMergeGatesItem is a board file's front matter.
func movedMergeGatesItem(lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n"
}

// set gives gh the answers kv, a name and its text in turn.
func (f *movedMergeGatesFix) set(kv ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := 0; i < len(kv); i += 2 {
		f.fx[kv[i]] = kv[i+1]
	}
}

// calls are gh's calls that hold every one of parts.
func (f *movedMergeGatesFix) calls(parts ...string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var got []string
	for _, c := range f.log {
		if !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(c, p) }) {
			got = append(got, c)
		}
	}
	return got
}

// environ is the environment of a command or a git the test starts: nothing of the caller's but PATH,
// with the stubs first on it, waits with no nap in them, and no desktop notification.
func (f *movedMergeGatesFix) environ() []string {
	return append([]string{"PATH=" + f.bin + ":" + os.Getenv("PATH"), "HOME=" + f.root, "CLAUDE_CONFIG_DIR=" + f.root + "/claude",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		runMainEnv + "=1", envHome + "=" + f.home, envDispatched + "=1", "SWARMDEV_BIN=" + os.Args[0],
		mergeEnvPlugin + "=swarm-dev@swarm-dev", mergeEnvMarket + "=swarm-dev", mainWorkflowCacheVar + "=", ghEnvSharedCache + "=",
		mergePollVar + "=0", "SWARM_CLOSE_IDLE_POLL=0.1", mergeReadWaitVar + "=0", mergeGraceVar + "=0", mergeCISecondsVar + "=60", mergeReleaseWait + "=0", "SWARM_SLEEP_SCALE=0.01",
		"SWARM_NOTIFY=off"}, f.extra...)
}

// git runs git in dir and gives what it printed.
func (f *movedMergeGatesFix) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = f.environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %q in %s: %v: %s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// run runs a command of swarm.sh in the project and gives its exit code and all it printed.
func (f *movedMergeGatesFix) run(args ...string) (int, string) {
	f.t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = f.proj, f.environ(), childWait
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		f.t.Fatalf("swarm.sh %q: %v", args, err)
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

// events are events.tsv's lines, each its command, target and outcome with no key=value tail, joined by |.
func (f *movedMergeGatesFix) events() string {
	var got []string
	for _, l := range strings.Split(f.read("proj/.swarm/events.tsv"), "\n") {
		if c := strings.Split(l, "\t"); len(c) > 4 {
			outcome, _, _ := strings.Cut(c[4], " ~~ ")
			got = append(got, c[1]+" "+c[2]+" "+outcome)
		}
	}
	return strings.Join(got, "|")
}

// hold is the hold= field of the last merge line in events.tsv, "" when it has none.
func (f *movedMergeGatesFix) hold() string {
	got := ""
	for _, l := range strings.Split(f.read("proj/.swarm/events.tsv"), "\n") {
		if c := strings.Split(l, "\t"); len(c) > 4 && c[1] == "merge" {
			_, tail, _ := strings.Cut(c[4], " ~~ ")
			_, got, _ = strings.Cut(" "+tail, " hold=")
			got, _, _ = strings.Cut(got, " ")
		}
	}
	return got
}

// refused runs merge with args and fails unless it exits 1 saying each of says, merges nothing and logs
// one merge line. It gives what merge printed.
func (f *movedMergeGatesFix) refused(args []string, says ...string) string {
	f.t.Helper()
	code, out := f.run(append([]string{"merge"}, args...)...)
	if merges := f.calls("pr merge "); code != 1 || len(merges) != 0 {
		f.t.Errorf("merge %q: exit %d, merges %q; want 1 and none:\n%s", args, code, merges, out)
	}
	for _, s := range says {
		if !strings.Contains(out, s) {
			f.t.Errorf("merge %q does not say %q:\n%s", args, s, out)
		}
	}
	if n := strings.Count("|"+f.events(), "|merge "); n != 1 {
		f.t.Errorf("merge %q logged %d merge lines, want 1: %s", args, n, f.events())
	}
	return out
}

// merged runs merge with args and fails unless it exits 0 having merged the PR. It gives what merge printed.
func (f *movedMergeGatesFix) merged(args ...string) string {
	f.t.Helper()
	code, out := f.run(append([]string{"merge"}, args...)...)
	if merges := f.calls("pr merge "); code != 0 || len(merges) != 1 {
		f.t.Errorf("merge %q: exit %d, merges %q; want 0 and one:\n%s", args, code, merges, out)
	}
	return out
}

// locked runs do under the lock the gh server's goroutines read f under.
func (f *movedMergeGatesFix) locked(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	do()
}

// serve answers each gh call until ln closes.
func (f *movedMergeGatesFix) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			r := bufio.NewReader(c)
			word := func() string { s, _ := r.ReadString(0); return strings.TrimSuffix(s, "\x00") }
			n, _ := strconv.Atoi(word())
			args := make([]string, n)
			for i := range args {
				args[i] = word()
			}
			out, errs, code := f.answer(args)
			if code == movedMergeGatesHangs {
				_, _ = io.Copy(io.Discard, r) // until the command kills its gh
				return
			}
			_, _ = fmt.Fprintf(c, "%d\x00%s\x00%s\x00", code, errs, out)
		}()
	}
}

// movedMergeGatesHangs is the exit code of a gh that never answers.
const movedMergeGatesHangs = -1

// answer is gh's stdout, stderr and exit code for args. Any stderr but a hint fails the call.
// fails, `<words>|<error>`, fails each call that holds those words.
func (f *movedMergeGatesFix) answer(args []string) (out, errs string, code int) {
	line := strings.Join(args, " ")
	f.mu.Lock()
	before := f.onCall
	f.mu.Unlock()
	if before != nil {
		before(line)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, line)
	if h := f.fx["hang"]; h != "" && strings.Contains(line, h) {
		return "", "", movedMergeGatesHangs
	}
	if call, why, ok := strings.Cut(f.fx["fails"], "|"); ok && strings.Contains(line, call) {
		return "", why, 1
	}
	switch strings.Join(args[:min(2, len(args))], " ") {
	case "pr view":
		out = fmt.Sprintf(`{"state":%q,"headRefOid":%q,"baseRefName":%q,"mergeCommit":%s,"changedFiles":%s,"body":null,"commits":[{}],"mergeable":"MERGEABLE","headRefName":%q,"isCrossRepository":false,"isDraft":%t,"reviewDecision":%q}`,
			f.of(args, "state"), f.of(args, "head"), f.fx["base"], f.fx["mergecommit"], f.fx["nfiles"], f.fx["headref"], f.fx["draft"] == "true", f.fx["review"])
	case "pr ready":
		f.fx["draft"] = "false"
	case "pr merge":
		errs = f.merge(line)
	case "pr list":
		out = "[]"
	case "pr diff":
		out = f.fx["diff"]
	case "run rerun", "run view":
		out, errs = f.serveKey(strings.Join(args[:3], " "))
	case "repo view":
		out = f.fx["repo"]
		if strings.Contains(line, "nameWithOwner") {
			out = f.fx["origin"]
		}
	case "api rate_limit":
	default:
		out, errs = f.api(line, args)
	}
	if i := slices.IndexFunc(args, func(a string) bool { return a == "--jq" || a == "-q" }); i >= 0 && errs == "" && out != "" {
		out, errs = movedMergeGatesJQ(args[i+1], out)
	}
	if errs != "" {
		return out, errs, 1
	}
	if strings.Contains(line, "/commits?") {
		errs = f.fx["hint"]
	}
	return out, errs, 0
}

// of is gh's answer name for the PR args name by its number or URL: <name>.<n>, else name.
func (f *movedMergeGatesFix) of(args []string, name string) string {
	if s, ok := f.fx[name+"."+args[2][strings.LastIndex(args[2], "/")+1:]]; ok {
		return s
	}
	return f.fx[name]
}

// movedMergeGatesJQ is what gh's --jq prints of doc, by the jq on PATH.
func movedMergeGatesJQ(filter, doc string) (out, errs string) {
	cmd := exec.Command("jq", "-r", filter)
	cmd.Stdin = strings.NewReader(doc)
	b, err := cmd.Output()
	if err != nil {
		return "", "jq " + filter + ": " + err.Error()
	}
	return strings.TrimSuffix(string(b), "\n"), ""
}

// merge is gh's merge of the PR: refused at a head that is not the PR's, or while review is REVIEW_REQUIRED; --auto puts the PR in the queue,
// and anything else merges it at movedMergeGatesM.
func (f *movedMergeGatesFix) merge(line string) (errs string) {
	switch {
	case strings.Contains(line, "--disable-auto"):
		return ""
	case !strings.Contains(line+" ", "--match-head-commit "+f.fx["head"]+" "):
		return "GraphQL: Head branch was modified. Review and try the merge again."
	case strings.Contains(line, "--auto"):
		return ""
	case f.fx["review"] == "REVIEW_REQUIRED":
		return "GraphQL: At least 1 approving review is required by reviewers with write access. (REVIEW_REQUIRED)"
	}
	f.mergedAt()
	if f.onMerge != nil {
		f.onMerge()
	}
	return ""
}

// mergedAt makes the PR merged, its commit movedMergeGatesM.
func (f *movedMergeGatesFix) mergedAt() {
	f.fx["state"], f.fx["mergecommit"] = "MERGED", `{"oid":"`+movedMergeGatesM+`"}`
}

// serveKey is the answer named key: <key>.<n> on its nth read when there is one, else key. With
// <key>.fail, or <key>.<n>.fail for one read, that text is the error; with none of them it is a 404.
func (f *movedMergeGatesFix) serveKey(key string) (out, errs string) {
	f.reads[key]++
	n := key + "." + strconv.Itoa(f.reads[key])
	for _, k := range []string{key + ".fail", n + ".fail"} {
		if s, ok := f.fx[k]; ok {
			return "", s
		}
	}
	for _, k := range []string{n, key} {
		if s, ok := f.fx[k]; ok {
			return s, ""
		}
	}
	why := f.fx[key+".404"]
	if why == "" {
		why = "Not Found"
	}
	return "", "gh: " + why + " (HTTP 404)"
}

// first is the first of keys gh has an answer or a failure for, else the last.
func (f *movedMergeGatesFix) first(keys ...string) string {
	for _, k := range keys {
		for _, end := range []string{"", ".fail", ".404", ".1.fail"} {
			if _, ok := f.fx[k+end]; ok {
				return k
			}
		}
	}
	return keys[len(keys)-1]
}

// api answers gh api.
func (f *movedMergeGatesFix) api(line string, args []string) (out, errs string) {
	path := ""
	for _, a := range args {
		if strings.HasPrefix(a, "repos/") {
			path = a
		}
	}
	base, query, _ := strings.Cut(path, "?")
	_, ref, _ := strings.Cut(query, "ref=")
	last := base[strings.LastIndex(base, "/")+1:]
	in := func(s string) bool { return strings.Contains(line, s) }
	switch {
	case path == "":
		return f.graphql(in, args)
	case in("/issues/"):
		return `{"closed_by":null}`, ""
	case last == "update-branch":
		f.fx["head"] = f.fx["update-head"]
		return `{"message":"Updating pull request branch."}`, ""
	case in("/pulls/") && last == "commits":
		if f.first("prcommits", "") == "" {
			return `[{"sha":"` + f.fx["head"] + `","parents":[{"sha":"` + strings.Repeat("0", 40) + `"}]}]`, ""
		}
		return f.serveKey("prcommits")
	case in("/pulls/") && last == "files":
		if out, errs = f.serveKey("files"); in("--slurp") {
			out = "[" + out + "]"
		}
		return out, errs
	case last == "check-runs":
		return f.serveKey(movedMergeGatesSHA(base) + ".checks")
	case last == "status" || last == "statuses":
		if k := movedMergeGatesSHA(base) + ".status"; f.first(k, "") != "" {
			return f.serveKey(k)
		}
		return `{"total_count":0,"statuses":[]}`, ""
	case in("event=merge_group"):
		return f.serveKey("mgruns")
	case strings.HasSuffix(base, "/actions/runs"):
		_, sha, _ := strings.Cut(query, "head_sha=")
		sha, _, _ = strings.Cut(sha, "&")
		return f.serveKey(sha + ".runs")
	case strings.HasSuffix(base, "/actions/workflows"):
		return `{"total_count":0,"workflows":[]}`, ""
	case in("/rules/branches/"):
		return f.serveKey("rules")
	case in("/git/ref/tags/"):
		return f.serveKey("tagref")
	case in("/releases/tags/"):
		return f.serveKey("release")
	case in("/git/ref/heads/"):
		return f.serveKey("preref")
	case strings.HasSuffix(base, "/branches/main"):
		return f.serveKey("basehead")
	case in("/branches/"):
		return f.serveKey("branch")
	case in("/compare/"):
		return f.compare(last)
	case strings.HasSuffix(base, "/contents/.github/workflows"):
		return f.serveKey(f.first("workflows."+ref, "workflows"))
	case in("/contents/"):
		return f.serveKey(f.first("wf."+last+"."+ref, "wf."+last))
	case in("/commits/refs/pull/"):
		return "", "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)"
	case in("/commits/main"):
		return `{"sha":"` + f.fx["commit.main"] + `"}`, ""
	case in("/commits/"):
		if out = f.fx["commit."+last]; out == "" {
			out = `{"files":[{"filename":"bin/x"}]}`
		}
		return out, ""
	case strings.Count(base, "/") == 2:
		return f.serveKey("repo." + strings.TrimPrefix(base, "repos/"))
	}
	return "", "stub: no answer for gh " + line
}

// movedMergeGatesSHA is the commit in repos/<o>/<r>/commits/<sha>/...
func movedMergeGatesSHA(path string) string {
	_, sha, _ := strings.Cut(path, "/commits/")
	sha, _, _ = strings.Cut(sha, "/")
	return sha
}

// compare answers compare/<from>...<to>: what main gained past a commit is nothing, and what a commit
// has past a branch is the PR's files, unless a case says otherwise.
func (f *movedMergeGatesFix) compare(pair string) (out, errs string) {
	from, _, _ := strings.Cut(pair, "...")
	if f.first("compare."+pair, "") != "" {
		return f.serveKey("compare." + pair)
	}
	if len(from) == len(movedMergeGatesHead) {
		return `{"ahead_by":0,"behind_by":0,"status":"ahead","files":[]}`, ""
	}
	if f.first("compare", "") != "" {
		return f.serveKey("compare")
	}
	out, errs = f.serveKey("files")
	return `{"files":` + out + `}`, errs
}

// graphql answers gh api graphql.
func (f *movedMergeGatesFix) graphql(in func(string) bool, args []string) (out, errs string) {
	switch {
	case in("reviewThreads"):
		return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + f.fx["head"] + `","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}`, ""
	case in("statusCheckRollup"):
		return f.rollup(args)
	case in("entries(first"):
		return f.serveKey("entries")
	case in("mergeQueue(branch"):
		return f.serveKey("mq")
	case in("mutation("):
		return `{"data":{}}`, ""
	case in("query=query{rateLimit{remaining resetAt}}"): // ghrate.SpentMark's ask
		return f.serveKey("ratelimit")
	}
	if out, errs = f.serveKey("queue"); strings.Contains(out, `"state":"MERGED"`) {
		f.mergedAt()
	}
	return out, errs
}

// rollup answers a commit's checks in one query, made from the answers REST's reads give, once a case
// sets gq to the budget left of 5000 and its reset, `<remaining> <reset time>`; else it is a 404, so the
// caller reads by REST.
func (f *movedMergeGatesFix) rollup(args []string) (out, errs string) {
	gq, ok := f.fx["gq"]
	if !ok {
		return f.serveKey("poll")
	}
	sha := f.fx["head"]
	for _, a := range args {
		if s, ok := strings.CutPrefix(a, "h="); ok {
			sha = s
		}
	}
	var rest struct {
		Checks []struct {
			Name, Status string
			Conclusion   *string
			URL          string `json:"html_url"`
		} `json:"check_runs"`
		Statuses []struct {
			Context, State string
			URL            string `json:"target_url"`
		}
		Runs []struct {
			ID                        int
			Event, Path, Status, HTML string
			Conclusion                *string
		} `json:"workflow_runs"`
	}
	for _, end := range []string{".checks", ".status", ".runs"} {
		if f.first(sha+end, "") == "" {
			continue
		}
		if out, errs = f.serveKey(sha + end); errs != "" {
			return "", errs
		}
		if err := json.Unmarshal([]byte(out), &rest); err != nil {
			return "", "stub: " + sha + end + ": " + err.Error()
		}
	}
	up := func(s *string) any {
		if s == nil {
			return nil
		}
		return strings.ToUpper(*s)
	}
	nodes, suites := []any{}, []any{}
	for i, c := range rest.Checks {
		nodes = append(nodes, map[string]any{"__typename": "CheckRun", "databaseId": len(rest.Checks) - i, "name": c.Name,
			"status": strings.ToUpper(c.Status), "conclusion": up(c.Conclusion), "permalink": c.URL})
	}
	for _, s := range rest.Statuses {
		nodes = append(nodes, map[string]any{"__typename": "StatusContext", "context": s.Context, "state": strings.ToUpper(s.State), "targetUrl": s.URL})
	}
	for _, w := range rest.Runs {
		suites = append(suites, map[string]any{"status": strings.ToUpper(w.Status), "conclusion": up(w.Conclusion),
			"workflowRun": map[string]any{"databaseId": w.ID, "event": w.Event, "url": "u", "file": map[string]any{"path": w.Path}}})
	}
	commit := map[string]any{"oid": sha,
		"statusCheckRollup": map[string]any{"contexts": map[string]any{"totalCount": len(nodes), "nodes": nodes}},
		"checkSuites":       map[string]any{"totalCount": len(suites), "nodes": suites}}
	left, reset, _ := strings.Cut(gq, " ")
	files, _ := strconv.Atoi(f.fx["nfiles"])
	doc, err := json.Marshal(map[string]any{"data": map[string]any{
		"rateLimit": map[string]any{"remaining": json.Number(left), "limit": 5000, "resetAt": reset},
		"repository": map[string]any{"object": commit, "pullRequest": map[string]any{"headRefOid": f.fx["head"], "mergeable": "MERGEABLE",
			"baseRefName": f.fx["base"], "state": f.fx["state"], "changedFiles": files, "headRefName": f.fx["headref"],
			"commits": map[string]any{"nodes": []any{map[string]any{"commit": commit}}}}}}})
	if err != nil {
		return "", "stub: " + err.Error()
	}
	return string(doc), ""
}

// movedMergeGatesCase is one merge of a fresh project's PR: what is set up, and what merge must do.
type movedMergeGatesCase struct {
	name   string
	config string // a line after merge = agent
	setup  func(f *movedMergeGatesFix)
	args   []string // merge's arguments, movedMergeGatesURL unless given
	env    []string
	says   []string       // merge refuses, saying each; nil: it merges
	events string         // events.tsv of a merge, movedMergeGatesDone unless given or args has --board
	hold   string         // a refusal's hold= field
	calls  map[string]int // how many gh calls hold each text
}

// movedMergeGatesRunCases runs each case in a project of its own, side by side.
func movedMergeGatesRunCases(t *testing.T, cases []movedMergeGatesCase) {
	t.Parallel()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, c.config)
			f.extra = c.env
			if c.setup != nil {
				c.setup(f)
			}
			f.check(c)
		})
	}
}

// check runs c's merge over what f holds and fails unless it did what c says. It gives what merge printed.
func (f *movedMergeGatesFix) check(c movedMergeGatesCase) string {
	f.t.Helper()
	args, want := c.args, c.events
	if args == nil {
		args = []string{movedMergeGatesURL}
	}
	if want == "" {
		want = movedMergeGatesDone
	}
	var out string
	if c.says == nil {
		if out = f.merged(args...); !slices.Contains(args, "--board") && f.events() != want {
			f.t.Errorf("%s: events %q, want %q:\n%s", c.name, f.events(), want, out)
		}
	} else if out = f.refused(args, c.says...); f.hold() != c.hold {
		f.t.Errorf("%s: hold=%q in events.tsv, want %q", c.name, f.hold(), c.hold)
	}
	for part, n := range c.calls {
		if got := f.calls(part); len(got) != n {
			f.t.Errorf("%s: %d gh calls with %q, want %d", c.name, len(got), part, n)
		}
	}
	return out
}

// movedMergeGatesFiles is gh's list of the files paths, each modified.
func movedMergeGatesFiles(paths ...string) string {
	var l []string
	for _, p := range paths {
		l = append(l, fmt.Sprintf(`{"filename":%q,"status":"modified"}`, p))
	}
	return "[" + strings.Join(l, ",") + "]"
}

// changes makes the PR change story s's file and paths.
func (f *movedMergeGatesFix) changes(paths ...string) {
	f.set("files", movedMergeGatesFiles(append([]string{"docs/stories/s.md"}, paths...)...), "nfiles", strconv.Itoa(len(paths)+1))
}

// own puts story s in review, with lines, in the plugin's own repo, its PR at url.
func (f *movedMergeGatesFix) own(url string, lines ...string) {
	f.t.Helper()
	f.set("origin", `{"nameWithOwner":"`+movedMergeGatesOwn+`"}`)
	f.story("s", append([]string{"status: review", "prs: " + url}, lines...)...)
}

// granted puts story s, its PR at url, under an epic of an agreed HLD that grants merge.
func (f *movedMergeGatesFix) granted(url string) {
	f.t.Helper()
	f.own(url, "epic: g")
	if url == movedMergeGatesURL {
		f.set("origin", `{"nameWithOwner":"o/r"}`)
	}
	epic := movedMergeGatesItem("status: active", "hld: h")
	f.write("proj/docs/hld/h.md", movedMergeGatesItem("status: agreed", "grants: [merge]"))
	f.write("proj/docs/epics/g.md", epic)
	f.set("wf.g.md", epic)
}

// movedMergeGatesCheck is gh's one check run name with a status and a conclusion.
func movedMergeGatesCheck(name, status, conclusion string) string {
	return fmt.Sprintf(`{"total_count":1,"check_runs":[{"name":%q,"status":%q,"conclusion":%s,"html_url":"u"}]}`, name, status, conclusion)
}

// If merge stopped asking the protected-path hold, asked it before the story lookup or the head's checks,
// read the files anywhere but at the pinned head, let a list it cannot read pass, lost the bound on that
// read, took the plugin's own repo for another, or dropped the grant's hold, the held event or the lifted
// line, a PR that changes merge's own guards would merge unseen: the case named for it goes red.
func TestMovedMergeGatesProtected(t *testing.T) {
	const pinned, unread = "repos/o/r/compare/main...1111111", "held: s (its files at 1111111 could not be read"
	url := movedMergeGatesURL
	held := func(p string) []string {
		return []string{"held: s changes " + p + ", which only the user merges; the user merges it"}
	}
	changes := func(paths ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.changes(paths...) }
	}
	own := func(url, path string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.own(url); f.changes(path) }
	}
	granted := func(url, path string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.granted(url); f.changes(path) }
	}
	and := func(path string, kv ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.changes(path); f.set(kv...) }
	}
	noRepo := func(path string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.write("plugin/.claude-plugin/plugin.json", `{"name":"swarm-dev","version":"1.2.0"}`)
			f.changes(path)
		}
	}
	const mixed = "https://github.com/RedScaresu/Swarm-Dev/pull/7"
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "a protected path", setup: changes("hooks/x.sh"), says: held("hooks/x.sh"), hold: "protected", calls: map[string]int{pinned: 1}},
		{name: "a protected path in other letters", setup: changes(".GitHub/x.yml"), says: held(".GitHub/x.yml"), hold: "protected"},
		{name: "a rename out of a protected path", setup: and("bin/x.sh", "compare",
			`{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"bin/x.sh","status":"renamed","previous_filename":"hooks/x.sh"}]}`),
			says: held("hooks/x.sh"), hold: "protected"},
		{name: "a removal from a protected path", setup: and("hooks/x.sh", "files",
			`[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"hooks/x.sh","status":"removed"}]`),
			says: held("hooks/x.sh"), hold: "protected"},
		{name: "names like a protected path's", setup: changes("bin/x.sh", "sub/Makefile", "docs/hooks/x.md")},
		{name: "the pinned head's files, not the PR's later ones", setup: and("bin/x.sh", "compare",
			`{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"hooks/x.sh","status":"added"}]}`), says: held("hooks/x.sh"), hold: "protected"},
		{name: "files unread: a 502 each time", setup: and("bin/x.sh", "compare.fail", "gh: HTTP 502"),
			says: []string{unread, "so whether it changes a path only the user merges is unknown); the user merges it"}, hold: "protected", calls: map[string]int{pinned: 3}},
		{name: "files unread once", setup: and("bin/x.sh", "compare", `{"files":`+movedMergeGatesFiles("docs/stories/s.md", "bin/x.sh")+`}`, "compare.1.fail", "gh: HTTP 502"),
			calls: map[string]int{pinned: 2}},
		{name: "files unread: a 404", setup: and("bin/x.sh", "compare.404", "Not Found"), says: []string{unread, "HTTP 404"}, hold: "protected", calls: map[string]int{pinned: 1}},
		{name: "files unread: gh hangs", setup: and("bin/x.sh", "hang", "/compare/main..."), env: []string{mergeMovedWaitVar + "=2"},
			says: []string{unread + ": the compare took over 2s"}, hold: "protected"},
		{name: "fewer files than the PR changes", setup: and("bin/x.sh", "nfiles", "3"),
			says: []string{unread + ": the compare of main with 1111111 lists 2 of the 3 files the PR changes"}, hold: "protected"},
		{name: "301 files", setup: and("bin/x.sh", "nfiles", "301"),
			says: []string{unread + ": the compare of main with 1111111 lists at most 300 files, and the PR changes 301, so it cannot list them all"}, hold: "protected", calls: map[string]int{pinned: 0}},
		{name: "no file", setup: and("bin/x.sh", "nfiles", "0", "files", "[]"), says: []string{unread + ": the PR changes no file"}, hold: "protected"},
		{name: "no story lists the PR", setup: func(f *movedMergeGatesFix) { f.changes("hooks/x.sh"); f.dropStory() },
			says: []string{"no story or epic lists " + url + " on its prs: line: run swarm.sh review"}, calls: map[string]int{pinned: 0}},
		{name: "the story is not in review", setup: func(f *movedMergeGatesFix) {
			f.changes("hooks/x.sh")
			f.story("s", "status: ready", "prs: "+url)
		}, says: []string{"s is ready, not review"}, calls: map[string]int{pinned: 0}},
		{name: "a red head", setup: and("hooks/x.sh", movedMergeGatesHead+".checks", movedMergeGatesCheck("test", "completed", `"failure"`)),
			says: []string{"the head 1111111 is not green"}, calls: map[string]int{pinned: 0}},
		{name: "a --board PR", args: []string{"--board", url}, calls: map[string]int{pinned: 0}},
		{name: "own repo", setup: own(movedMergeGatesOwnURL, "internal/merge/x.go"), args: []string{movedMergeGatesOwnURL}, says: held("internal/merge/x.go"), hold: "protected"},
		{name: "own repo, its URL in other letters", setup: own(mixed, ".claude-plugin/x.json"), args: []string{mixed}, says: held(".claude-plugin/x.json"), hold: "protected"},
		{name: "own repo's paths in another repo", setup: changes("internal/merge/x.go", ".claude-plugin/plugin.json")},
		{name: "own repo unknown", setup: noRepo("internal/merge/x.go"), says: []string{"held: s changes internal/merge/x.go, which only the user merges " +
			"(plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo); the user merges it"}, hold: "protected"},
		{name: "own repo unknown, no such path", setup: noRepo("bin/x.sh")},
		{name: "granted: the grant leaves it out", config: "merge = human", setup: granted(url, "hooks/x.sh"),
			says: []string{url + " waits on the user's merge (merge = human, and the PR changes hooks/x.sh, which only the user merges)"}},
		{name: "granted: in other letters the hold takes it", config: "merge = human", setup: granted(url, "Hooks/x.sh"), says: held("Hooks/x.sh"), hold: "protected"},
		{name: "granted: another path", config: "merge = human", setup: granted(url, "bin/x.sh"), calls: map[string]int{pinned: 2}},
		{name: "granted, own repo: in other letters", config: "merge = human", setup: granted(movedMergeGatesOwnURL, "Internal/Merge/x.go"),
			args: []string{movedMergeGatesOwnURL}, says: held("Internal/Merge/x.go"), hold: "protected"},
		{name: "granted, merge_protected = on", config: "merge = human\nmerge_protected = on", setup: granted(url, "Hooks/x.sh"),
			events: "merge s protected path: Hooks/x.sh, merged under merge_protected = on|" + movedMergeGatesDone},
		{name: "granted, merge_protected = code, own repo", config: "merge = human\nmerge_protected = code", setup: granted(movedMergeGatesOwnURL, "Internal/Merge/x.go"),
			args: []string{movedMergeGatesOwnURL}, events: "merge s protected path: Internal/Merge/x.go, merged under merge_protected = code|" + movedMergeGatesDone},
		{name: "granted, merge_protected = code, a hook", config: "merge = human\nmerge_protected = code", setup: granted(url, "Hooks/x.sh"), says: held("Hooks/x.sh"), hold: "protected"},
	})
}

// dropStory takes story s off the board.
func (f *movedMergeGatesFix) dropStory() {
	f.t.Helper()
	if err := os.Remove(f.proj + "/docs/stories/s.md"); err != nil {
		f.t.Fatal(err)
	}
}

// If merge stopped waiting for each workflow a pull_request into the base runs, read none of the head's
// runs, or dropped the not waited on: line, a head whose CI never started would merge as green: red here.
func TestMovedMergeGatesHeadWorkflows(t *testing.T) {
	runs := "actions/runs?head_sha=" + movedMergeGatesHead
	wf := func(run string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.prWorkflow(run) }
	}
	const notGreen = "the head 1111111 is not green: .github/workflows/pr.yml "
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "no run", setup: wf(""), says: []string{notGreen + "(no run on 1111111)"}},
		{name: "no run, --board", setup: wf(""), args: []string{"--board", movedMergeGatesURL}, says: []string{notGreen + "(no run on 1111111)"}},
		{name: "still running", setup: wf(movedMergeGatesRun("pr", "pull_request", movedMergeGatesHead, "in_progress", "null")), says: []string{notGreen + "(in_progress)"}},
		{name: "ran green", setup: wf(movedMergeGatesRun("pr", "pull_request", movedMergeGatesHead, "completed", `"success"`)), calls: map[string]int{runs: 1}},
	})
	t.Run("triggers not read", func(t *testing.T) {
		t.Parallel()
		f := movedMergeGatesNew(t)
		f.set("workflows."+movedMergeGatesHead, movedMergeGatesListing("bad"), "wf.bad.yml", "on: {pull_request: {branches: [main]}}\n")
		if out := f.check(movedMergeGatesCase{name: "triggers not read"}); !strings.Contains(out, "\nnot waited on: .github/workflows/bad.yml (triggers not read: ") {
			t.Errorf("merge prints no not waited on: line for bad.yml:\n%s", out)
		}
	})
}

// prWorkflow makes pr.yml, which every pull_request into main runs, the head's one workflow, with run as
// its runs on the head, none when it is "".
func (f *movedMergeGatesFix) prWorkflow(run string) {
	if run == "" {
		run = `{"total_count":0,"workflow_runs":[]}`
	}
	f.set("workflows."+movedMergeGatesHead, movedMergeGatesListing("pr"), "wf.pr.yml", "name: pr\non:\n  pull_request:\n    branches: [main]\n",
		movedMergeGatesHead+".runs", run)
}

// movedMergeGatesNet is gh's error for a read that timed out on the network.
const movedMergeGatesNet = `Get "https://api.github.com/repos/o/r/x": read tcp 10.0.0.2:50001->140.82.112.6:443: read: operation timed out`

// If merge read a head's checks or a PR's commits once when the network fails, called an unread head red,
// or read again after an HTTP error or for a red check with a network word in its name, a blip would
// refuse a green PR, or a red one be polled as unread: the case named for it goes red.
func TestMovedMergeGatesNetworkReads(t *testing.T) {
	checks, commits := movedMergeGatesHead+"/check-runs", "/pulls/7/commits"
	set := func(kv ...string) func(*movedMergeGatesFix) { return func(f *movedMergeGatesFix) { f.set(kv...) } }
	const net = movedMergeGatesNet
	cases := []movedMergeGatesCase{
		{name: "checks time out once", setup: set(movedMergeGatesHead+".checks.1.fail", net), calls: map[string]int{checks: 2}},
		{name: "a red check named timeout-check", setup: set(movedMergeGatesHead+".checks", movedMergeGatesCheck("timeout-check", "completed", `"failure"`)),
			says: []string{"merge: the head 1111111 is not green: timeout-check (failure)"}, calls: map[string]int{checks: 1}},
		{name: "commits time out once", setup: set("prcommits", `[{"sha":"`+movedMergeGatesHead+`","parents":[{"sha":"b"}]}]`, "prcommits.1.fail", net), calls: map[string]int{commits: 2}},
		{name: "commits time out each time", setup: set("prcommits.fail", net), says: []string{"merge: held: s (dropped base lines unchecked: gh cannot list " + movedMergeGatesURL +
			"'s commits: the read failed on the network after 3 tries: " + net + "); "}, hold: "dropped-lines", calls: map[string]int{commits: 3}},
		{name: "the workflows inside the GraphQL read time out once", setup: set("gq", movedMergeGatesBudget(), "workflows."+movedMergeGatesHead+".1.fail", net),
			calls: map[string]int{"statusCheckRollup": 1, "workflows?ref=" + movedMergeGatesHead: 2, checks: 1}},
	}
	for _, e := range []string{"Not Found (HTTP 404)", "API rate limit exceeded for user ID 1. (HTTP 403)", "Gateway Timeout (HTTP 504)"} {
		cases = append(cases, movedMergeGatesCase{name: "checks fail with " + e, setup: set(movedMergeGatesHead+".checks.fail", "gh: "+e),
			says: []string{"merge: the head 1111111 is not green: error gh api ", "gh: " + e}, calls: map[string]int{checks: 1}})
	}
	movedMergeGatesRunCases(t, cases)
	t.Run("checks time out each time", func(t *testing.T) {
		t.Parallel()
		f := movedMergeGatesNew(t)
		f.set(movedMergeGatesHead+".checks.fail", net)
		if out := f.check(movedMergeGatesCase{says: []string{"merge: cannot tell whether the head 1111111 is green: the read failed on the network after 3 tries: error gh api ",
			"read: operation timed out; run swarm.sh merge again"}, calls: map[string]int{checks: 3}}); strings.Contains(out, "is not green") {
			t.Errorf("merge calls a head it could not read red:\n%s", out)
		}
	})
}

// movedMergeGatesGraphQL keeps reads on GraphQL with that budget: under auto, the default, they leave one that
// is 10 points behind REST's.
const movedMergeGatesGraphQL = "gh_api = graphql"

// movedMergeGatesBudget is a GraphQL budget far from spent, its reset an hour off.
func movedMergeGatesBudget() string {
	return "4000 " + time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
}

// If merge stopped printing the minor note before the merge, or printed it for a fix: true, port: true or
// tests-only PR, or in another repo, the user would learn of a forced minor only at the release, or be
// told of one that is not: red here.
func TestMovedMergeGatesMinorNote(t *testing.T) {
	t.Parallel()
	const note = "note: s has no fix: true or port: true, so the next release after it is a minor"
	for _, c := range []struct {
		name, line string
		setup      func(f *movedMergeGatesFix)
		foreign    bool
		want       bool
	}{
		{name: "neither flag", line: "kind: code", want: true},
		{name: "port: true", line: "port: true"},
		{name: "fix: true with a comment", line: "fix: true # a fix"},
		{name: "port: yes", line: "port: yes", want: true},
		{name: "tests only", line: "kind: code", setup: func(f *movedMergeGatesFix) { f.changes("tests/a_test.sh") }},
		{name: "another repo", line: "kind: code", foreign: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			url := movedMergeGatesOwnURL
			if c.foreign {
				url = movedMergeGatesURL
			} else {
				f.own(url, c.line)
			}
			f.changes("bin/x.sh")
			if c.setup != nil {
				c.setup(f)
			}
			out := f.merged(url)
			at, merged := strings.Index(out, note), strings.Index(out, "merged: ")
			if got := at >= 0; got != c.want || at > merged {
				t.Errorf("the note at %d and merged: at %d, want the note %v and first:\n%s", at, merged, c.want, out)
			}
		})
	}
}

// commitFiles writes files, a path under the repo and its text in turn, in the repo dir and commits all of it.
// It gives the commit.
func (f *movedMergeGatesFix) commitFiles(dir string, files ...string) string {
	f.t.Helper()
	for i := 0; i < len(files); i += 2 {
		f.write(dir+"/"+files[i], files[i+1])
	}
	f.git(f.root+"/"+dir, "add", "-A")
	f.git(f.root+"/"+dir, "commit", "-q", "--allow-empty", "-m", "c")
	return f.git(f.root+"/"+dir, "rev-parse", "HEAD")
}

// prHead makes sha PR 7's head, green, on GitHub's repo bare too, with gh listing the commits the work repo
// dir has past main as the PR's.
func (f *movedMergeGatesFix) prHead(dir, bare, sha string) {
	f.t.Helper()
	f.git(f.root+"/"+dir, "push", "-q", "-f", bare, sha+":refs/pull/7/head")
	var list []string
	for _, l := range strings.Split(f.git(f.root+"/"+dir, "rev-list", "--reverse", "--parents", "main.."+sha), "\n") {
		c := strings.Fields(l)
		list = append(list, fmt.Sprintf(`{"sha":%q,"parents":[{"sha":"%s"}]}`, c[0], strings.Join(c[1:], `"},{"sha":"`)))
	}
	f.set("head", sha, sha+".checks", movedMergeGatesGreen, "prcommits", "["+strings.Join(list, ",")+"]")
}

// movedMergeGatesHeld is what the item's protected: state records, one entry a line, each entry's time taken out.
func movedMergeGatesHeld(state string) string {
	_, line, _ := strings.Cut(state, "protected: ")
	line, _, _ = strings.Cut(line, "\n")
	var got []string
	for _, e := range strings.Split(line, " | ") {
		if c := strings.SplitN(e, " ", 4); len(c) == 4 {
			got = append(got, c[0]+" "+c[1]+" "+c[3])
		}
	}
	return strings.Join(got, "\n")
}

// movedMergeGatesState is story s's board-state file under the root.
const movedMergeGatesState = "proj/.swarm/board-state/stories/s"

// If merge stopped running dropped-lines over the PR's own merges of the base, handed it another repo, head
// or story, read gh's stderr as the list, or did not record the hold on the item and drop it once a head
// passes, a base line a builder's merge lost would reach main unseen, or a mended PR stay held: red here.
func TestMovedMergeGatesDroppedLines(t *testing.T) {
	t.Parallel()
	const url, state, pipe = movedMergeGatesURL, movedMergeGatesState, "x | y.md"
	const tail = "; the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"
	f := movedMergeGatesNew(t)
	w, bare := f.root+"/w", f.root+"/o/r.git"
	f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w", "f", "one\ntwo\nthree\nfour\nfive\n", pipe, "a\nb\nc\n")
	for _, b := range []string{"drop", "clean", "pipe"} {
		f.git(w, "branch", b)
	}
	f.commitFiles("w", "f", "one\ntwo\nthree-main\nmain-added\nfour\nfive\n", pipe, "a\nb-main\nmain-row\nc\n")
	f.git(w, "push", "-q", bare, "main")
	f.git(f.root, "clone", "-q", bare, f.root+"/r")
	// remerge is branch with own in file, then main merged in with file resolved to merged.
	remerge := func(branch, file, own, merged string) string {
		f.git(w, "checkout", "-q", branch)
		f.commitFiles("w", file, own)
		f.conflict(w)
		return f.commitFiles("w", file, merged)
	}
	drop := remerge("drop", "f", "one\ntwo\nthree-pr\nfour\nfive\n", "one\ntwo\nthree-pr\nthree-main\nfour\nfive\n")
	clean := remerge("clean", "f", "one\ntwo\nthree-pr\nfour\nfive\n", "one\ntwo\nthree-pr\nthree-main\nmain-added\nfour\nfive\n")
	piped := remerge("pipe", pipe, "a\nb-pr\nc\n", "a\nb-pr\nb-main\nc\n")
	refused := func(name string, args []string, says string) string {
		t.Helper()
		return f.check(movedMergeGatesCase{name: name, args: args, says: []string{says}, hold: "dropped-lines"})
	}
	// passes merges sha and gives what the item's state recorded as gh merged it, before reconcile clears it.
	passes := func(name, sha string) string {
		t.Helper()
		at := "the merge did not run"
		f.prHead("w", bare, sha)
		f.locked(func() { f.onMerge = func() { at = movedMergeGatesHeld(f.read(state)) } })
		if f.merged(url); len(f.calls("/pulls/7/commits")) == 0 {
			t.Errorf("%s: merge read no commit of the PR", name)
		}
		return at
	}
	recorded := func(name, want string) {
		t.Helper()
		if got := movedMergeGatesHeld(f.read(state)); got != want {
			t.Errorf("%s: s's protected: state records %q, want %q", name, got, want)
		}
	}
	const one = "merge: held: s (dropped base lines: 1, first f: main-added)" + tail

	f.prHead("w", bare, drop)
	refused("a dropped line", nil, one)
	recorded("a dropped line", url+" "+drop+" dropped base lines: 1, first f: main-added")
	if got := passes("the head redone", clean); got != "" {
		t.Errorf("the head redone: s still recorded %q as it merged", got)
	}

	f.fresh()
	f.write("proj/.claude/swarm/config", "merge = human\n")
	f.granted(url)
	f.prHead("w", bare, drop)
	refused("under a merge grant", nil, one)
	if got := passes("the head redone under a grant", clean); got != "" {
		t.Errorf("the head redone under a grant: s still recorded %q as it merged", got)
	}
	f.write("proj/.claude/swarm/config", "merge = agent\n")

	// A git too old for the check holds the PR unchecked.
	f.fresh()
	f.prHead("w", bare, drop)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	const old = "dropped base lines unchecked: git 2.35.0 is below 2.36, the first with git show --remerge-diff, which the scan of " + url + "'s merges reads: update git"
	writeExecutable(t, f.bin+"/git", "#!/bin/sh\ncase \"$1\" in version|--version) echo 'git version 2.35.0' ;; *) exec '"+real+"' \"$@\" ;; esac\n")
	refused("git 2.35", nil, "merge: held: s ("+old+"); the user checks the merge by hand and merges it, or runs swarm.sh merge again")
	recorded("git 2.35", url+" "+drop+" "+old)
	if err := os.Remove(f.bin + "/git"); err != nil {
		t.Fatal(err)
	}

	// gh's hint on stderr is no part of the list it prints.
	f.fresh()
	f.set("hint", "hint: gh is running under an agent")
	passes("gh's hint beside the list", clean)
	f.fresh()
	f.prHead("w", bare, drop)
	f.set("prcommits.fail", "hint: gh is running under an agent\ngh: HTTP 502")
	refused("gh fails under its hint", nil, "merge: held: s (dropped base lines unchecked: gh cannot list "+url+"'s commits: gh: HTTP 502); ")

	// The PR's list lacks the pinned head, and GitHub's ref is another commit than the pinned head.
	f.fresh()
	f.prHead("w", bare, f.git(w, "rev-parse", drop+"^1"))
	stale := ""
	f.locked(func() { stale = f.fx["prcommits"] })
	f.prHead("w", bare, drop)
	f.set("prcommits", stale)
	refused("a stale list", nil, "merge: held: s (dropped base lines unchecked: gh's list of "+url+"'s commits does not hold its head "+drop[:7]+" yet); ")
	f.fresh()
	f.prHead("w", bare, drop)
	f.git(w, "push", "-q", "-f", bare, clean+":refs/pull/7/head")
	out := f.check(movedMergeGatesCase{name: "a moved head", says: []string{"merge: the head of " + url + " on GitHub (refs/pull/7/head) is " + clean[:7] + ", not " + drop[:7] +
		", the head merge checked for dropped base lines: review the new head"}})
	if strings.Contains(out, "held:") {
		t.Errorf("a moved head is held:\n%s", out)
	}
	recorded("a moved head", "")

	// A | in a file's name is recorded as ¦, beside the item's other PR.
	f.fresh()
	u8 := strings.TrimSuffix(url, "7") + "8"
	f.story("s", "status: review", "prs: "+url+" "+u8)
	f.write(state, "protected: "+u8+" "+movedMergeGatesHead+" 1 changes hooks/x.sh\n")
	f.prHead("w", bare, piped)
	refused("a | in a file's name", nil, "merge: held: s (dropped base lines: 1, first "+pipe+": main-row)"+tail)
	recorded("a | in a file's name", u8+" "+movedMergeGatesHead+" changes hooks/x.sh\n"+url+" "+piped+" dropped base lines: 1, first x ¦ y.md: main-row")

	// A --board PR has no item to record on.
	f.fresh()
	f.dropStory()
	f.prHead("w", bare, drop)
	refused("--board", []string{"--board", url}, "merge: held: "+url+" (dropped base lines: 1, first f: main-added)"+tail)
	recorded("--board", "")

	// A story's PR deletes its own story file, a line main gained in it with it: no drop, but in a repo that
	// is not the board's, or with no story, it is one.
	f.git(w, "checkout", "-q", "main")
	f.commitFiles("w", "docs/stories/s.md", "status: ready\nx\n")
	f.git(w, "checkout", "-q", "-b", "ownstory")
	f.commitFiles("w", "ownwork", "w\n")
	f.git(w, "checkout", "-q", "main")
	f.commitFiles("w", "docs/stories/s.md", "status: ready\nfix: true\nx\n")
	f.git(w, "push", "-q", bare, "main")
	f.git(w, "checkout", "-q", "ownstory")
	f.git(w, "merge", "-q", "--no-ff", "--no-commit", "main")
	f.git(w, "rm", "-q", "-f", "docs/stories/s.md")
	owns := f.commitFiles("w")
	const fixLine = "(dropped base lines: 1, first docs/stories/s.md: fix: true)" + tail
	f.fresh()
	passes("the story's own file", owns)
	f.fresh()
	f.set("origin", `{"nameWithOwner":"o/board"}`)
	f.prHead("w", bare, owns)
	refused("the story's own file, in another repo than the board's", nil, "merge: held: s "+fixLine)
	f.fresh()
	f.dropStory()
	f.prHead("w", bare, owns)
	refused("a story's file, --board", []string{"--board", url}, "merge: held: "+url+" "+fixLine)
}

// conflict merges main into the branch dir has out and leaves the merge open, conflicts and all.
func (f *movedMergeGatesFix) conflict(dir string) {
	f.t.Helper()
	cmd := exec.Command("git", "-C", dir, "merge", "-q", "--no-ff", "--no-commit", "main")
	cmd.Env = f.environ()
	_ = cmd.Run() // a conflict exits 1
}

// If merge stopped asking the stage gate for a --board or a story PR, read the epics or tags from anything
// but origin's main as it is now, let lead_epics lift the gate, fetched when no epic needs it, or lost the
// fetch's bound or its refusal, an epic would go active above the open stage, or a merge hang: red here.
func TestMovedMergeGatesStage(t *testing.T) {
	t.Parallel()
	const url = movedMergeGatesURL
	f := movedMergeGatesNew(t)
	epic := func(status, stage string) string {
		return movedMergeGatesItem("status: "+status, "stage: "+stage, "hld: hs")
	}
	draft, active := epic("draft", "v0.31.0"), epic("active", "v0.31.0")
	w := f.root + "/w"
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w", "docs/epics/s30.md", epic("active", "v0.30.0"), "docs/epics/s31.md", draft)
	f.git(w, "tag", "v0.29.1")
	f.git(w, "push", "-q", f.root+"/origin.git", "main", "v0.29.1")
	// sets is a PR that takes epic s31 from was to now, under an agreed HLD that grants epics.
	sets := func(was, now string) {
		f.fresh()
		hld := movedMergeGatesItem("status: agreed", "grants: [epics]")
		f.set("wf.hs.md", hld, "wf.s31.md.main", was, "wf.s31.md."+movedMergeGatesHead, now, "files", movedMergeGatesFiles("docs/epics/s31.md"))
	}
	const above = "s31 goes active at stage v0.31.0, above what main allows (newest tag v0.29.1, below v0.30.0, and no v0.31.0 epic active there); " +
		"commit it as status: draft: next's stage step sets it active once v0.30.0 is tagged"
	board := []string{"--board", url}
	for _, config := range []string{"merge = agent\n", "merge = agent\nlead_epics = on\n"} {
		f.write("proj/.claude/swarm/config", config)
		sets(draft, active)
		f.dropStory()
		f.refused(board, "swarm: merge: --board: "+above+"\n")
	}
	f.write("proj/.claude/swarm/config", "merge = agent\n")
	sets(draft, active)
	f.changes("docs/epics/s31.md")
	f.refused([]string{url}, "swarm: merge: "+above+"\n")

	f.commitFiles("w", "docs/epics/s31x.md", active)
	f.git(w, "push", "-q", f.root+"/origin.git", "main")
	sets(draft, active)
	f.dropStory()
	f.merged(board...) // a second v0.31.0 epic beside the one main gained

	f.git(f.proj, "remote", "set-url", "origin", f.root+"/none.git")
	sets(movedMergeGatesItem("status: draft", "hld: hs"), movedMergeGatesItem("status: active", "hld: hs"))
	f.dropStory()
	f.merged(board...) // no stage:, so nothing is fetched
	sets(draft, active)
	f.dropStory()
	f.refused(board, "--board: cannot fetch origin/main (fatal: ", "), so whether "+url+" sets an epic active above the stage main allows is unknown")

	// ssh's command is a sleep, and GIT_SSH_VARIANT skips git's probe of it.
	f.git(f.proj, "remote", "set-url", "origin", "ssh://stall.invalid/x.git")
	f.extra = []string{"GIT_SSH_VARIANT=simple", "GIT_SSH_COMMAND=exec sleep 60; :", mergeMovedWaitVar + "=3"}
	sets(draft, active)
	f.dropStory()
	start := time.Now()
	f.refused(board, "--board: cannot fetch origin/main (the fetch timed out after 3s)")
	if took := time.Since(start); took > movedMergeGatesSoon {
		t.Errorf("merge over a hung fetch took %v, want about 3 s", took)
	}
}

// If merge stopped checking a port story's changed tests/ files against its touches on the base, checked
// them for a PR the patch gate lets through, or refused where the diff or the touches cannot be read, the
// next patch would be refused after the merge, or a good PR held for good: red here.
func TestMovedMergeGatesUnlistedTests(t *testing.T) {
	t.Parallel()
	const url, port = movedMergeGatesOwnURL, "kind: code\nport: true"
	f := movedMergeGatesNew(t)
	w, bare := f.root+"/w", f.root+"/"+movedMergeGatesOwn+".git"
	f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w")
	f.git(f.proj, "remote", "set-url", "origin", bare)
	// board is main with story s's lines on it; pr a branch off it that changes files and deletes the story,
	// PR 7's head; green a fresh merge of that head, story s in review with line.
	board := func(lines string, files ...string) {
		f.git(w, "checkout", "-q", "main")
		f.commitFiles("w", append([]string{"docs/stories/s.md", movedMergeGatesItem(lines)}, files...)...)
		f.git(w, "push", "-q", "-f", bare, "main")
	}
	head := ""
	pr := func(files ...string) {
		f.git(w, "checkout", "-q", "-B", "story/s")
		f.git(w, "rm", "-q", "docs/stories/s.md")
		for _, p := range files {
			f.write("w/"+p, "pr\n")
		}
		head = f.commitFiles("w")
		f.git(w, "push", "-q", "-f", bare, head+":refs/pull/7/head")
	}
	green := func(line string) {
		f.fresh()
		f.own(url, line)
		f.set("head", head, head+".checks", movedMergeGatesGreen, "workflows."+head, "[]")
	}
	// passes merges and fails unless merge says why of the touches, or nothing when why is "".
	passes := func(name, why string, args ...string) {
		t.Helper()
		out := f.merged(append(args, url)...)
		want := 0
		if why != "" {
			want, why = 1, "warning: merge: cannot tell whether the story's touches list each tests/ file "+url+" changes ("+why
		}
		if strings.Count(out, "warning:") != want || !strings.Contains(out, why) || want == 0 && strings.Contains(out, "touches") {
			t.Errorf("%s: want %d warning, %q:\n%s", name, want, why, out)
		}
	}
	const refusal = "merge: #7 changes tests/b_test.sh, tests/c_test.sh, not in docs/stories/s.md's touches on main, so merge --release would refuse the next patch: " +
		"add each to the story's touches in a board PR, merge main into the PR's branch, and run swarm.sh merge again"

	board(port + "\ntouches: [bin/x, tests/a_test.sh]")
	pr("bin/x", "tests/a_test.sh", "tests/b_test.sh", "tests/c_test.sh")
	green("port: true")
	f.refused([]string{url}, refusal)
	if refs := f.git(f.proj, "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("the check left its fetched refs: %s", refs)
	}
	green("port: true")
	f.set("mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ"}}}}`)
	f.refused([]string{url}, refusal)

	board(port + "\ntouches: [bin/x, tests/a_test.sh, tests/b_test.sh, tests/c_test.sh:case c]")
	pr("bin/x", "tests/a_test.sh", "tests/b_test.sh", "tests/c_test.sh")
	green("port: true")
	passes("touches that name them all", "")

	board(port + "\ntouches: [bin/x]")
	pr("tests/b_test.sh")
	green("port: true")
	passes("a tests-only PR", "")

	pr2 := func() { board(port + "\ntouches: [bin/x]"); pr("bin/x", "tests/b_test.sh") }
	pr2()
	green("port: true")
	f.dropStory()
	passes("a --board PR", "", "--board")
	board("kind: code\nfix: true\ntouches: [bin/x]")
	pr("bin/x", "tests/b_test.sh")
	green("fix: true")
	passes("a fix: true story", "")

	pr2()
	fix := strings.Repeat("4", 40)
	green("port: true")
	f.dropStory()
	f.write("proj/.swarm/events.tsv", "2026-10-18T09:00:00Z\tmain-red\t"+fix+"\t-\t"+movedMergeGatesOwn+" main test (failure)\n")
	f.story("fix-main-"+fix[:7], "status: review", "prs: "+url, "kind: code")
	f.set("headref", "story/fix-main-"+fix[:7])
	passes("a fix-main build", "")

	sha := head
	head = movedMergeGatesHead
	green("port: true")
	passes("a head origin has not", url+"'s head on ")
	head = sha
	f.git(w, "checkout", "-q", "main")
	f.git(w, "rm", "-q", "docs/stories/s.md")
	f.commitFiles("w")
	f.git(w, "push", "-q", "-f", bare, "main")
	green("port: true")
	passes("no story file on the base", "git cannot read docs/stories/s.md at ")
	board(port+"\ntouches: [bin/x]", "bin/x", "main\n")
	green("port: true")
	passes("a conflict with the base", "it conflicts with the base in bin/x)")

	other := f.root + "/o/r.git"
	f.git(f.root, "init", "-q", "--bare", other)
	f.git(f.proj, "remote", "set-url", "origin", other)
	green("port: true")
	passes("a project of another repo", f.proj+"'s origin is "+other+" (o/r), not "+movedMergeGatesOwn+")")
}

// If merge under merge = agent stopped holding a costs: money story, status stopped listing it as the
// user's, or the briefs conduct and /plan-epic give stopped saying so, a PR that spends money would merge
// unseen, or a conductor wait on or hand over a PR that is the user's: red here.
func TestMovedMergeGatesCosts(t *testing.T) {
	t.Parallel()
	const url = movedMergeGatesURL
	f := movedMergeGatesNew(t)
	f.fresh("costs: money")
	f.check(movedMergeGatesCase{name: "costs: money", says: []string{"held: s costs money"}, hold: "money"})
	if _, out := f.run("status"); !strings.Contains(out, "awaiting your merge (costs money): s "+url+"\n") {
		t.Errorf("status does not list s as awaiting your merge (costs money):\n%s", out)
	}

	f.write("proj/docs/epics/e.md", movedMergeGatesItem("status: active")+"\n# e\n")
	f.extra = []string{mergeHerdrEnv + "=1"} // conduct writes the brief, then herdr refuses its workspace
	both := []string{"costs: money", "and its review agent leaves the PR there", "as it does every PR merge holds",
		"If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it"}
	for arg, says := range map[string][]string{"--backlog": both, "e": append([]string{"Never finish the epic while a story",
		"run `swarm.sh review <epic> <every PR URL still waiting>`"}, both...)} {
		_, out := f.run("conduct", arg)
		brief := f.read("proj/.swarm/briefs/conduct-" + strings.TrimPrefix(arg, "--") + ".md")
		for _, s := range says {
			if !strings.Contains(brief, s) {
				t.Errorf("the brief conduct %s writes does not say %q; conduct printed:\n%s", arg, s, out)
			}
		}
		if s := "and `swarm.sh close <slug>`, never `swarm.sh merge`"; strings.Contains(brief, s) {
			t.Errorf("the brief conduct %s writes has the conductor hand such a PR over: %q", arg, s)
		}
	}

	plan, err := os.ReadFile("../../commands/plan-epic.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range [][2]string{{"**0. Size**", "**1. Survey**"}, {"**2. Decompose**", "**3. Verify**"}, {"one `critic`", "**Then report**"}} {
		_, text, ok := strings.Cut(string(plan), part[0])
		text, _, end := strings.Cut(text, part[1])
		if !ok || !end || !strings.Contains(text, "costs: money") {
			t.Errorf("commands/plan-epic.md does not name costs: money between %q and %q", part[0], part[1])
		}
	}
}

// The commits a release's fixtures name beside movedMergeGatesM: a later tag's, and a merge group's.
var (
	movedMergeGatesLater = strings.Repeat("2", 40)
	movedMergeGatesGroup = strings.Repeat("b", 40)
)

// movedMergeGatesUpdated is claude's log once a release has updated the plugin.
const movedMergeGatesUpdated = "plugin marketplace update swarm-dev\nplugin update swarm-dev@swarm-dev\n"

// movedMergeGatesQueued is GitHub's answer for the PR in the queue: its state, whether it is in the queue,
// and why it left, "" when it did not.
func movedMergeGatesQueued(state string, in bool, reason string) string {
	commit, entry, left := "null", "null", ""
	if state == "MERGED" {
		commit = `{"oid":"` + movedMergeGatesM + `"}`
	}
	if in {
		entry = `{"state":"AWAITING_CHECKS","headCommit":{"oid":"` + movedMergeGatesGroup + `"}}`
	}
	if reason != "" {
		left = fmt.Sprintf(`{"reason":%q,"createdAt":%q}`, reason, time.Now().Add(time.Minute).UTC().Format(time.RFC3339))
	}
	return fmt.Sprintf(`{"data":{"repository":{"pullRequest":{"id":"PR_7","state":%q,"headRefOid":%q,"isInMergeQueue":%v,"autoMergeRequest":null,"mergeCommit":%s,"mergeQueueEntry":%s,"timelineItems":{"nodes":[%s]}}}}}`,
		state, movedMergeGatesHead, in, commit, entry, left)
}

// releaseOrigin puts main on the project's origin with a done retro for v1.3.0, tagged v1.2.0.
func (f *movedMergeGatesFix) releaseOrigin() {
	f.t.Helper()
	f.commitFiles("proj", ".gitignore", ".swarm/\n", "docs/retros/v1.3.0.md", "---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n\n# Retro: v1.3.0\n")
	f.git(f.proj, "tag", "v1.2.0")
	f.git(f.proj, "push", "-q", "origin", "HEAD:refs/heads/main", "v1.2.0")
}

// release makes the PR a bump of 1.2.0 to 1.3.0 on a base whose merge queue is empty: GitHub reads it in
// the queue once, then merged at movedMergeGatesM. v1.3.0's tag, its ten files and prerelease are at tag.
func (f *movedMergeGatesFix) release(origin, tag string) {
	f.t.Helper()
	f.fresh()
	f.dropStory()
	_ = os.Remove(f.root + "/claude.log")
	var assets []string
	for _, a := range strings.Fields("SHA256SUMS THIRD-PARTY-LICENSES ghshim-darwin-amd64 ghshim-darwin-arm64 ghshim-linux-amd64 ghshim-linux-arm64 swarm-darwin-amd64 swarm-darwin-arm64 swarm-linux-amd64 swarm-linux-arm64") {
		assets = append(assets, `{"name":"`+a+`","state":"uploaded"}`)
	}
	at := `{"object":{"sha":"` + tag + `"}}`
	f.set("origin", `{"nameWithOwner":"`+origin+`"}`, "files", movedMergeGatesFiles(".claude-plugin/plugin.json"),
		"wf.plugin.json", `{"name":"x","version":"1.2.0"}`, "wf.plugin.json."+movedMergeGatesHead, `{"name":"x","version":"1.3.0"}`,
		"commit."+movedMergeGatesM, `{"files":[{"filename":".claude-plugin/plugin.json"}],"parents":[{"sha":"`+f.git(f.root+"/origin.git", "rev-parse", "main")+`"}]}`,
		"mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}`, "entries", movedMergeGatesEntries(),
		"queue.1", movedMergeGatesQueued("OPEN", true, ""), "queue.2", movedMergeGatesQueued("MERGED", false, ""),
		"compare", `{"status":"behind","files":`+movedMergeGatesFiles(".claude-plugin/plugin.json")+`}`, "tagref", at, "preref", at, "release", `{"assets":[`+strings.Join(assets, ",")+`],"draft":false}`)
}

// movedMergeGatesEntries is the merge queue holding the PRs numbered.
func movedMergeGatesEntries(numbers ...string) string {
	var l []string
	for _, n := range numbers {
		l = append(l, `{"pullRequest":{"number":`+n+`}}`)
	}
	return fmt.Sprintf(`{"data":{"repository":{"mergeQueue":{"entries":{"totalCount":%d,"nodes":[%s]}}}}}`, len(l), strings.Join(l, ","))
}

// unlocked fails if a merge left its lock.
func (f *movedMergeGatesFix) unlocked() {
	f.t.Helper()
	if locks, _ := filepath.Glob(f.proj + "/.swarm/merge-*.lock"); len(locks) != 0 {
		f.t.Errorf("merge left its lock: %q", locks)
	}
}

// If merge --release joined a queue that holds another PR or that it cannot read, merged past the queue,
// took a tag on another commit than its own merge for the release, passed the exact-tag rule to the direct
// path, or ran a dequeued release's checks again, the tag would name another PR's push, or a plugin be
// updated to a release that is not out: the case named for it goes red.
func TestMovedMergeGatesReleaseQueue(t *testing.T) {
	t.Parallel()
	const own, through = movedMergeGatesOwnURL, "merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa)"
	f := movedMergeGatesNew(t)
	f.releaseOrigin()
	// The version an update would leave: a move of the agents would log here.
	upgraded := f.root + "/upgrade.log"
	closeTestWrite(t, f.root+"/claude/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh", "#!/bin/sh\necho \"$*\" >> '"+upgraded+"'\n")
	enqueue := "pr merge 7 --repo " + movedMergeGatesOwn + " --auto --match-head-commit " + movedMergeGatesHead
	// ran is merge with args: its exit code, its output, the plugin's updates and that it freed its lock.
	ran := func(name string, code int, updates string, args []string, says ...string) string {
		t.Helper()
		got, out := f.run(append([]string{"merge"}, args...)...)
		if log := f.read("claude.log"); got != code || log != updates {
			t.Errorf("%s: exit %d and claude calls %q, want %d and %q:\n%s", name, got, log, code, updates, out)
		}
		for _, s := range says {
			if !strings.Contains(out, s) {
				t.Errorf("%s: merge does not say %q:\n%s", name, s, out)
			}
		}
		f.unlocked()
		return out
	}

	f.release(movedMergeGatesOwn, movedMergeGatesM)
	ran("an empty queue", 0, movedMergeGatesUpdated, []string{"--release", own}, through)
	log := f.calls()
	entries := slices.IndexFunc(log, func(c string) bool { return strings.Contains(c, "entries(first") })
	joined := slices.Index(log, enqueue)
	if merges := f.calls("pr merge "); entries < 0 || joined < entries || len(merges) != 1 || len(f.calls("git/ref/tags/v1.3.0")) == 0 {
		t.Errorf("an empty queue: read its entries at call %d, joined at %d, merges %q; want the read, then %q alone, then v1.3.0's tag read", entries, joined, merges, enqueue)
	}

	f.release(movedMergeGatesOwn, movedMergeGatesM)
	f.set("entries", movedMergeGatesEntries("7"))
	ran("a queue with the release alone", 0, movedMergeGatesUpdated, []string{"--release", own}, through)

	f.release("o/r", movedMergeGatesM)
	f.set("entries", movedMergeGatesEntries("7", "12"))
	f.refused([]string{"--release", "--upgrade", movedMergeGatesURL}, "--release: the merge queue on main holds #12, so #7 was not enqueued: a PR queued with the release could land in its push and take its tag; "+
		"run swarm.sh merge --release --upgrade "+movedMergeGatesURL+" again once they have landed")
	f.unlocked()
	f.release("o/r", movedMergeGatesM)
	f.set("entries.fail", "gh: HTTP 502")
	f.refused([]string{"--release", movedMergeGatesURL}, "--release: cannot read the merge queue on main (gh: HTTP 502), so #7 was not enqueued")

	// The same later tag: another push's through the queue, the release's own on the direct path.
	const other = "warning: v1.3.0's tag is on 2222222, not on aaaaaaa, the release's own merge commit through the merge queue, so the plugin was not updated and no agent was moved"
	f.release(movedMergeGatesOwn, movedMergeGatesLater)
	ran("a later tag through the queue", 0, "", []string{"--release", "--upgrade", own}, through, other)
	if _, err := os.Stat(upgraded); err == nil {
		t.Errorf("a later tag through the queue: the agents were moved: %s", f.read("upgrade.log"))
	}
	f.release(movedMergeGatesOwn, movedMergeGatesLater)
	f.set("mq", `{"data":{"repository":{"mergeQueue":null}}}`)
	if out := ran("a later tag, direct", 0, movedMergeGatesUpdated, []string{"--release", own}); strings.Contains(out, "through the merge queue") {
		t.Errorf("a later tag, direct: merged through a queue the base does not have:\n%s", out)
	}

	f.release(movedMergeGatesOwn, movedMergeGatesM)
	f.set("queue.2", movedMergeGatesQueued("OPEN", false, "MERGE_QUEUE_STATUS_CHECK_FAILED"), movedMergeGatesGroup+".checks", movedMergeGatesCheck("lint", "completed", `"failure"`))
	ran("dequeued on a red check", 1, "", []string{"--release", own}, "dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): lint (failure) u")
	if n := len(f.calls("run rerun")); n != 0 {
		t.Errorf("dequeued on a red check: %d reruns, want none", n)
	}
}

// If a merge stopped waiting on merge's lock while a release is in the queue, a story's PR could join the
// queue beside it and land in its push, under its tag: the story's merge would enqueue before the release
// has merged, and this goes red.
func TestMovedMergeGatesReleaseHoldsTheLock(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	f.releaseOrigin()
	f.release("o/r", movedMergeGatesM)
	// story is another merge in the same project, its gh with answers of its own.
	story := &movedMergeGatesFix{t: t, root: f.root, proj: f.proj, home: f.home, bin: f.root + "/bin2"}
	story.stubs()
	story.fresh("prs: https://github.com/o/r/pull/8")
	story.story("s", "status: review", "prs: https://github.com/o/r/pull/8")
	story.set("mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}`, "queue", movedMergeGatesQueued("MERGED", false, ""))

	// The release's first read in the queue waits until the story's merge has asked whether main has a
	// queue, its last question before the lock, and then 3 s more, or until it enqueues.
	queued, asked, joined := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once, ask, join sync.Once
	var mu sync.Mutex
	var order []string
	note := func(what string) { mu.Lock(); defer mu.Unlock(); order = append(order, what) }
	releaseCall := func(line string) {
		if !strings.Contains(line, "pullRequest(number") || strings.Contains(line, "reviewThreads") || strings.Contains(line, "statusCheckRollup") {
			return
		}
		once.Do(func() {
			close(queued)
			select {
			case <-asked:
				select {
				case <-joined:
				case <-time.After(3 * time.Second):
				}
			case <-time.After(childWait):
				t.Errorf("the story's merge did not reach the lock in %v", childWait)
			}
		})
		note("release read")
	}
	storyCall := func(line string) {
		switch {
		case strings.Contains(line, "mergeQueue(branch"):
			ask.Do(func() { close(asked) })
		case strings.HasPrefix(line, "pr merge "):
			note("story enqueued")
			join.Do(func() { close(joined) })
		}
	}
	f.locked(func() { f.onCall = releaseCall })
	story.locked(func() { story.onCall = storyCall })
	done := make(chan string, 1)
	go func() {
		code, out := f.run("merge", "--release", movedMergeGatesURL)
		done <- fmt.Sprintf("exit %d\n%s", code, out)
	}()
	select {
	case <-queued:
	case out := <-done:
		t.Fatalf("the release ended before it was in the queue: %s", out)
	}
	code, out := story.run("merge", "https://github.com/o/r/pull/8")
	release := <-done
	mu.Lock()
	defer mu.Unlock()
	if code != 0 || !strings.HasPrefix(release, "exit 0\n") || !strings.Contains(release, "merged: #7 through the merge queue") {
		t.Errorf("the story's merge: exit %d\n%s\nthe release's: %s", code, out, release)
	}
	if len(order) < 3 || order[len(order)-1] != "story enqueued" || slices.Contains(order[:len(order)-1], "story enqueued") {
		t.Errorf("the story's merge joined the queue before the release had merged: %q", order)
	}
}

// both runs one merge twice from the same set-up, its head's checks read by GraphQL and then, the query
// failing, by REST, and fails unless both print and exit the same but for the line that says so. It gives
// what the GraphQL run printed, its gh calls and the REST run's lines on the failed query.
func (f *movedMergeGatesFix) both(name string, setup func(f *movedMergeGatesFix)) (out string, calls []string, said string) {
	f.t.Helper()
	run := func(gq bool) string {
		f.fresh()
		setup(f)
		if gq {
			f.set("gq", movedMergeGatesBudget())
		}
		code, out := f.run("merge", movedMergeGatesURL)
		return fmt.Sprintf("%sexit %d\n", out, code)
	}
	out = run(true)
	calls = f.calls()
	var rest []string
	for _, l := range strings.SplitAfter(run(false), "\n") {
		if strings.Contains(l, "the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds") {
			said += l
		} else {
			rest = append(rest, l)
		}
	}
	if r := strings.Join(rest, ""); out != r {
		f.t.Errorf("%s: by GraphQL merge prints\n%s\nand by REST\n%s", name, out, r)
	}
	return out, calls, said
}

// movedMergeGatesHas counts calls that hold every one of parts.
func movedMergeGatesHas(calls []string, parts ...string) int {
	return len((&movedMergeGatesFix{log: calls}).calls(parts...))
}

const movedMergeGatesFellBack = "the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds\n"

// If merge read a head's checks by REST when GraphQL answers, or its verdict or its words differed between
// the two, or the fallback were said twice or not at all, a green head could be refused by one road and
// merged by the other: red here.
func TestMovedMergeGatesGraphQL(t *testing.T) {
	t.Parallel()
	head := movedMergeGatesHead
	set := func(kv ...string) func(*movedMergeGatesFix) { return func(f *movedMergeGatesFix) { f.set(kv...) } }
	const notGreen = "merge: the head 1111111 is not green: "
	for _, c := range []struct {
		name  string
		setup func(f *movedMergeGatesFix)
		says  string
	}{
		{"green", set(), "exit 0\n"},
		{"red", set(head+".checks", movedMergeGatesCheck("test", "completed", `"failure"`)), notGreen + "test (failure) u"},
		{"pending", set(head+".checks", movedMergeGatesCheck("test", "in_progress", "null")), notGreen + "test (in_progress)"},
		{"no check runs", set(head+".checks", `{"total_count":0,"check_runs":[]}`), notGreen + "no check runs"},
		{"a red status", set(head+".status", `{"total_count":1,"statuses":[{"context":"ci/ext","state":"failure","target_url":"https://ci.example/1"}]}`), notGreen + "ci/ext (failure) https://ci.example/1"},
		{"a workflow still running", func(f *movedMergeGatesFix) {
			f.prWorkflow(movedMergeGatesRun("pr", "pull_request", head, "in_progress", "null"))
		}, notGreen + ".github/workflows/pr.yml (in_progress)"},
		{"a workflow with no run", func(f *movedMergeGatesFix) { f.prWorkflow("") }, notGreen + ".github/workflows/pr.yml (no run on 1111111)"},
		{"a workflow that ran green", func(f *movedMergeGatesFix) {
			f.prWorkflow(movedMergeGatesRun("pr", "pull_request", head, "completed", `"success"`))
		}, "exit 0\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, movedMergeGatesGraphQL)
			out, calls, said := f.both(c.name, c.setup)
			if !strings.Contains(out, c.says) {
				t.Errorf("merge does not say %q:\n%s", c.says, out)
			}
			if g, r := movedMergeGatesHas(calls, "statusCheckRollup"), movedMergeGatesHas(calls, "commits/"+head+"/")+movedMergeGatesHas(calls, "head_sha="+head); g != 1 || r != 0 {
				t.Errorf("by GraphQL: %d GraphQL reads of the head and %d by REST, want 1 and 0: %q", g, r, calls)
			}
			if want := "swarm: merge: " + movedMergeGatesFellBack; said != want || len(f.calls("commits/"+head+"/check-runs")) == 0 {
				t.Errorf("with the query failing merge says %q, want %q once, and the head's checks read by REST", said, want)
			}
		})
	}
}

// If merge stopped keeping the budget GraphQL's reply names, reading by REST while it is nearly spent, or
// going back once it has reset, or read a head again by REST after an HTTP error inside the GraphQL read, a
// board's merges would run its budget out, or stay on REST for good: red here.
func TestMovedMergeGatesGraphQLBudget(t *testing.T) {
	t.Parallel()
	head, now := movedMergeGatesHead, time.Now()
	left := func(points int, reset time.Time) string {
		return fmt.Sprintf("graphql %d 5000 %d\n", points, reset.Unix())
	}
	hour := now.Add(time.Hour)
	for _, c := range []struct {
		name, kept  string // .swarm/gh-rate before the merge
		setup       func(f *movedMergeGatesFix)
		says, after string // the merge's refusal, "" when it merges; .swarm/gh-rate after it, "" unchecked
		gq, rest    int
		once        string
	}{
		{name: "the reply's budget is kept beside REST's", kept: "4500 5000 77\n",
			setup: func(f *movedMergeGatesFix) { f.set("gq", "1234 "+hour.UTC().Format(time.RFC3339)) }, after: "4500 5000 77\n" + left(1234, hour), gq: 1},
		{name: "nearly spent", kept: left(50, hour), rest: 2,
			once: "swarm: merge: GitHub's GraphQL budget is nearly spent (50 of 5000 points left), so polls read by REST until it resets at"},
		{name: "nearly spent, since reset", kept: left(50, now.Add(-time.Minute)), gq: 1},
		{name: "the workflows fail by HTTP", gq: 1, setup: func(f *movedMergeGatesFix) { f.prWorkflow(""); f.set("workflows."+head+".1.fail", "gh: HTTP 502") },
			says: "is not green: error gh api repos/o/r/contents/.github/workflows?ref=" + head + ": gh: HTTP 502"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			f.set("gq", movedMergeGatesBudget())
			if c.setup != nil {
				c.setup(f)
			}
			f.write("proj/.swarm/gh-rate", c.kept)
			var out string
			if c.says == "" {
				out = f.merged(movedMergeGatesURL)
			} else {
				out = f.refused([]string{movedMergeGatesURL}, c.says)
			}
			if g, r := len(f.calls("statusCheckRollup")), len(f.calls("commits/"+head+"/")); g != c.gq || r != c.rest {
				t.Errorf("%d GraphQL reads of the head and %d by REST, want %d and %d", g, r, c.gq, c.rest)
			}
			if got := f.read("proj/.swarm/gh-rate"); c.after != "" && got != c.after {
				t.Errorf("gh-rate = %q, want %q", got, c.after)
			}
			if c.once != "" && strings.Count(out, c.once) != 1 {
				t.Errorf("merge does not say %q once:\n%s", c.once, out)
			}
		})
	}
}

// If merge's wait for green on a head it made by merging the base in polled by REST while GraphQL answers,
// or merged the old head, or its fallback were said other than once by merge and once by that wait, red here.
func TestMovedMergeGatesGraphQLMovedBase(t *testing.T) {
	t.Parallel()
	head, next, base := movedMergeGatesHead, strings.Repeat("3", 40), movedMergeGatesGroup
	f := movedMergeGatesNew(t, movedMergeGatesGraphQL)
	const gained = `[{"filename":"bin/x.sh","status":"modified","sha":"bbbbbbb"}]`
	out, calls, said := f.both("a moved base", func(f *movedMergeGatesFix) {
		f.set("compare."+head+"...main", `{"ahead_by":1,"files":`+gained+`}`, "update-head", next,
			"commit."+next, `{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"`+head+`"},{"sha":"`+base+`"}]}`,
			"compare."+head+"..."+next, `{"files":`+gained+`}`, "compare."+head+"..."+base, `{"files":`+gained+`}`,
			"compare."+base+"..."+head, `{"files":[{"filename":"bin/pr.sh","status":"modified","sha":"p1"}]}`, "basehead", `{"commit":{"sha":"`+base+`"}}`,
			next+".checks", movedMergeGatesGreen, next+".checks.1", movedMergeGatesCheck("test", "in_progress", "null"))
	})
	if !strings.Contains(out, "exit 0\n") || movedMergeGatesHas(calls, "pr merge 7 --repo o/r --squash --match-head-commit "+next) != 1 {
		t.Errorf("merge did not merge the new head %s:\n%s", next, out)
	}
	if g, r := movedMergeGatesHas(calls, "statusCheckRollup"), movedMergeGatesHas(calls, "commits/"+next+"/"); g != 3 || r != 0 {
		t.Errorf("%d GraphQL reads and %d of the new head by REST, want 3 (the head, and two polls of the new one) and 0", g, r)
	}
	if want := "swarm: merge: " + movedMergeGatesFellBack + "swarm: wait-pr: " + movedMergeGatesFellBack; said != want {
		t.Errorf("with the query failing it says %q, want %q", said, want)
	}
}

// lead runs wait --lead over a project that has seen nothing yet, unless it has a seen file, and gives its
// exit code and its lines.
func (f *movedMergeGatesFix) lead(timeout string, env ...string) (int, string) {
	f.t.Helper()
	if f.read("proj/.swarm/lead/seen") == "" {
		f.write("proj/.swarm/lead/seen", "")
	}
	was := f.extra
	defer func() { f.extra = was }()
	f.extra = append([]string{mergeHerdrEnv + "=1", "HERDR_PANE_ID=w:me", leadEnvDrive + "=off", leadEnvPoll + "=1", leadEnvHeadsEvery + "=1", "SWARM_SLEEP_SCALE=1"}, env...)
	return f.run("wait", "--lead", timeout)
}

// kinds are gh's calls by what each reads, joined by |.
func (f *movedMergeGatesFix) kinds() string {
	var got []string
	for _, c := range f.calls() {
		w := strings.Fields(c)
		kind := strings.Join(w[:2], " ")
		if kind == "pr view" {
			kind += " " + w[2]
		}
		for _, k := range [][2]string{{"check-runs", "check-runs"}, {"/status?", "status"}, {"/commits/refs/pull/", "merge ref"}, {"/contents/.github/workflows", "workflows"},
			{"reviewThreads", "threads"}, {"isInMergeQueue", "queue read"}, {".default_branch", "default branch"}} {
			if strings.Contains(c, k[0]) {
				kind = k[1]
			}
		}
		got = append(got, kind)
	}
	return strings.Join(got, "|")
}

// mergeRows are status's rows on PRs that wait on the user's merge, which it prints with no gh call, each less
// the age and the ready: word it must end with. A held PR's age is known, as the merge that held it has just
// run. swarm.sh waits lists the same PRs, one to a row, each with swarm.sh ready's answer: its gh calls are
// dropped from the log, so a test counts only those of the command it runs.
func (f *movedMergeGatesFix) mergeRows() string {
	f.t.Helper()
	rows := func(cmd string, end *regexp.Regexp) (got, calls []string) {
		n := 0
		f.locked(func() { n = len(f.log) })
		_, out := f.run(cmd)
		f.locked(func() { calls, f.log = slices.Clone(f.log[n:]), f.log[:n] })
		_, list, _ := strings.Cut("\n"+out, "\nWaiting on you\n")
		list, _, _ = strings.Cut(list, "\n\n")
		for _, l := range strings.Split(list, "\n") {
			l = strings.TrimPrefix(strings.TrimSpace(l), "not ready: ")
			if !strings.HasPrefix(l, "awaiting your merge") {
				continue
			}
			age := end.FindString(l)
			held := strings.Contains(l, "(protected path)") || strings.Contains(l, "(review required)")
			if age == "" || held && !strings.HasPrefix(age, ", waiting ") || cmd == waitsEntry && strings.HasSuffix(age, waitsReady) {
				f.t.Errorf("%s's row %q does not end with how long it has waited and its ready: word", cmd, l)
			}
			got = append(got, strings.TrimSuffix(l, age))
		}
		return got, calls
	}
	got, calls := rows("status", movedMergeGatesAge)
	if len(calls) != 0 {
		f.t.Errorf("status calls gh: %q", calls)
	}
	var want []string
	for _, l := range got {
		what, urls, _ := strings.Cut(l, " https://")
		for _, u := range strings.Split(urls, " https://") {
			want = append(want, what+" https://"+u)
		}
	}
	if alone, _ := rows(waitsEntry, movedMergeGatesAnswer); !slices.Equal(alone, want) {
		f.t.Errorf("waits lists\n%s\nwant status's PRs\n%s", strings.Join(alone, "\n"), strings.Join(want, "\n"))
	}
	return strings.Join(got, "\n")
}

// movedMergeGatesAge ends each of status's rows, and movedMergeGatesAnswer each of waits'.
var (
	movedMergeGatesAge    = regexp.MustCompile(`, (waiting [0-9]+ (min|h|d)|age not known) \(ready: not checked\)$`)
	movedMergeGatesAnswer = regexp.MustCompile(`, (waiting [0-9]+ (min|h|d)|age not known)(, ready: [0-9a-f]{7}| \(.+\))$`)
)

// If merge recorded a hold on no item or at no head, status or wait --lead read it wrong, named it twice for
// a story and its epic, or kept it past a push or a merge that passes the hold, the user would not be told
// of the PR only they can merge, or be told of one that is no longer theirs: red here.
func TestMovedMergeGatesHeldPRs(t *testing.T) {
	t.Parallel()
	const u7, tagged = movedMergeGatesURL, "awaiting your merge (protected path): "
	pr := func(n string) string { return strings.TrimSuffix(u7, "7") + n }
	const exit = "; exit: the user merges it)"
	line := "merge: s " + u7 + " (held: changes hooks/x.sh" + exit
	// board is story s in review with PRs 7 and 8, and story r with PR 9; hold has swarm.sh merge hold url,
	// a PR of item's, for path.
	board := func(t *testing.T) *movedMergeGatesFix {
		t.Parallel()
		f := movedMergeGatesNew(t)
		f.story("s", "status: review", "prs: "+u7+" "+pr("8"))
		f.story("r", "status: review", "prs: "+pr("9"))
		return f
	}
	hold := func(f *movedMergeGatesFix, item, url string) {
		f.t.Helper()
		f.set("files", movedMergeGatesFiles("hooks/x.sh"), "nfiles", "1")
		_ = os.Remove(f.proj + "/.swarm/events.tsv")
		f.refused([]string{url}, "held: "+item+" ")
	}
	is := func(t *testing.T, what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n%s\nwant\n%s", what, got, want)
		}
	}
	// woken is wait --lead's merge: lines, which it must wake on.
	woken := func(f *movedMergeGatesFix, env ...string) string {
		f.t.Helper()
		code, out := f.lead("20000", env...)
		if code != 0 {
			f.t.Errorf("wait --lead: exit %d, want 0:\n%s", code, out)
		}
		var got []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "merge: ") {
				got = append(got, l)
			}
		}
		return strings.Join(got, "\n")
	}
	// quiet fails if a pass of wait --lead has anything new.
	quiet := func(f *movedMergeGatesFix, what string) {
		f.t.Helper()
		if code, out := f.lead("0"); code != 1 || out != "" {
			f.t.Errorf("%s: wait --lead 0 exits %d and prints %q, want 1 and nothing", what, code, out)
		}
	}

	t.Run("one held PR", func(t *testing.T) {
		f := board(t)
		hold(f, "s", u7)
		is(t, "status", f.mergeRows(), tagged+"s "+u7+"\nawaiting your merge: s "+pr("8"))
		f.locked(func() { f.log = nil })
		is(t, "wait --lead", woken(f), line)
		// The last threads read is the queue's, of PR 7's line just before it prints. PRs 8 and 9 wait on no one.
		is(t, "wait --lead's gh calls", f.kinds(), "pr view 7|check-runs|status|merge ref|workflows|threads|repo view|pr list|queue read|default branch|threads")
		// Its epic lists it too: one line, under the story, for one read of its head; then it is no news.
		f.write("proj/docs/epics/e.md", movedMergeGatesItem("status: review", "prs: "+u7)+"\n# e\n")
		f.write("proj/.swarm/lead/seen", "")
		f.locked(func() { f.log = nil })
		if rows := f.mergeRows(); !strings.Contains(rows, tagged+"epic e "+u7) {
			t.Errorf("status does not tag the epic's row:\n%s", rows)
		}
		is(t, "wait --lead with its epic listing it too", woken(f), line)
		if n := len(f.calls("pr view 7 ")); n != 1 {
			t.Errorf("wait --lead read PR 7's head %d times, want once", n)
		}
		f.locked(func() { f.log = nil })
		code, out := f.lead("3000", leadEnvHeadsEvery+"=3600")
		is(t, "a run that has seen the line", fmt.Sprintf("%d|%s", code, out), "1|timeout: nothing new in 1 min, exit: swarm.sh wait --lead\n")
		is(t, "its gh calls over three polls, one heads pass's", f.kinds(), "pr view 7|threads|repo view|pr list|queue read|default branch")
	})
	t.Run("the epic's own held PR", func(t *testing.T) {
		f := board(t)
		f.write("proj/docs/epics/e.md", movedMergeGatesItem("status: review", "prs: "+u7+" "+pr("11"))+"\n# e\n")
		hold(f, "s", u7)
		hold(f, "e", pr("11"))
		is(t, "wait --lead", woken(f), line+"\nmerge: e "+pr("11")+" (held: changes hooks/x.sh"+exit)
		// A push to it makes its hold stale, and leaves the story's.
		f.set("head.11", movedMergeGatesLater)
		f.write("proj/.swarm/lead/seen", "")
		f.agedHolds()
		is(t, "wait --lead past a push to the epic's PR", woken(f), line)
		if rows := f.mergeRows(); !strings.Contains(rows, "awaiting your merge: epic e "+pr("11")) {
			t.Errorf("status still tags the epic's PR past a push:\n%s", rows)
		}
	})
	t.Run("a push past the hold, then a hold there", func(t *testing.T) {
		f := board(t)
		hold(f, "s", u7)
		f.agedHolds()
		is(t, "wait --lead at the held head", woken(f), line)
		f.set("head.7", movedMergeGatesLater, movedMergeGatesLater+".checks", movedMergeGatesGreen, "workflows."+movedMergeGatesLater, "[]")
		f.write("proj/.swarm/lead/seen", "")
		quiet(f, "at a new head")
		is(t, "status at a new head", f.mergeRows(), "awaiting your merge: s "+u7+" "+pr("8"))
		time.Sleep(time.Second) // a hold's time is in whole seconds, and it must be past the pass's
		hold(f, "s", u7)
		is(t, "status on a hold newer than the pass", f.mergeRows(), tagged+"s "+u7+"\nawaiting your merge: s "+pr("8"))
	})
	t.Run("files it cannot read", func(t *testing.T) {
		f := board(t)
		f.set("nfiles", "301")
		f.refused([]string{u7}, "held: s (its files at 1111111 could not be read")
		is(t, "status", f.mergeRows(), tagged+"s "+u7+"\nawaiting your merge: s "+pr("8"))
		is(t, "wait --lead", woken(f), "merge: s "+u7+" (held: its files could not be read: the compare of main with 1111111 lists at most 300 files, and the PR changes 301, so it cannot list them all"+exit)
	})
	t.Run("another PR in its place", func(t *testing.T) {
		f := board(t)
		quiet(f, "with no hold")
		hold(f, "s", u7)
		f.story("s", "status: review", "prs: "+pr("10")+" "+pr("8"))
		is(t, "status", f.mergeRows(), "awaiting your merge: s "+pr("10")+" "+pr("8"))
		quiet(f, "with the held PR off the story")
	})
	t.Run("a head read that hangs", func(t *testing.T) {
		f := board(t)
		hold(f, "s", u7)
		f.locked(func() { f.log = nil })
		var once sync.Once
		f.locked(func() {
			f.onCall = func(l string) {
				if strings.HasPrefix(l, "pr view 7 ") {
					hang := ""
					once.Do(func() { hang = l })
					f.set("hang", hang)
				}
			}
		})
		start := time.Now()
		is(t, "wait --lead", woken(f, leadEnvPRsWait+"=2"), line)
		if took := time.Since(start); took > movedMergeGatesSoon {
			t.Errorf("wait --lead took %v over a head read it is to cut off after 2 s", took)
		}
		if n := len(f.calls("pr view 7 ")); n != 2 {
			t.Errorf("wait --lead read PR 7's head %d times, want the read it cut off and one more", n)
		}
	})
	t.Run("both PRs, then one passes", func(t *testing.T) {
		f := board(t)
		hold(f, "s", u7)
		hold(f, "s", pr("8"))
		is(t, "status", f.mergeRows(), tagged+"s "+u7+" "+pr("8"))
		is(t, "wait --lead", woken(f), "merge: s "+u7+" "+pr("8")+" (held: changes hooks/x.sh"+exit)
		f.set("files", movedMergeGatesFiles("bin/x.sh"), "repo", `{"squashMergeAllowed":false,"mergeCommitAllowed":false,"rebaseMergeAllowed":false}`)
		_ = os.Remove(f.proj + "/.swarm/events.tsv")
		f.refused([]string{u7}, "allows no merge method")
		is(t, "status once PR 7 passes the hold", f.mergeRows(), tagged+"s "+pr("8")+"\nawaiting your merge: s "+u7)
	})
	for _, c := range [][4]string{
		{"dropped base lines", "2, first docs/x.md: row", "the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand", ""},
		{"dropped base lines unchecked", "git 2.37 has no merge-tree", "the user checks the merge by hand and merges it, or runs swarm.sh merge again", "costs: money"},
	} {
		t.Run(c[0], func(t *testing.T) {
			f := board(t)
			f.story("s", "status: review", "prs: "+u7+" "+pr("8"), c[3])
			at := " " + movedMergeGatesHead + " " + strconv.FormatInt(time.Now().Unix(), 10) + " "
			f.write(movedMergeGatesState, "protected: "+u7+at+c[0]+": "+c[1]+" | "+pr("8")+at+"hooks/x.sh\n")
			row := "awaiting your merge "
			if c[3] != "" {
				row += "(costs money) "
			}
			is(t, "status", f.mergeRows(), row+"(protected path): s "+pr("8")+"\n"+row+"(dropped base lines): s "+u7)
			is(t, "wait --lead", woken(f), "merge: s "+pr("8")+" (held: changes hooks/x.sh"+exit+"\nmerge: s "+u7+" (held: "+c[0]+": "+c[1]+"; exit: "+c[2]+")")
		})
	}
}

// If a merge GitHub refuses for a required review left no record on the story, or status, wait --lead or
// their rows did not read it as one, no one would tell the user of the PR only they can merge; if the
// record stood past a push, or its line printed again at one head, the lead would act on old news: red here.
func TestMovedMergeGatesReviewRequired(t *testing.T) {
	t.Parallel()
	const what, row = "the repo requires an approving review", "awaiting your merge (review required): s " + movedMergeGatesURL
	const line = "merge: s " + movedMergeGatesURL + " (held: " + what + "; exit: the user merges it)\n"
	for _, setting := range []string{"agent", "human"} {
		t.Run("merge = "+setting, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, "merge_protected = on")
			f.write("proj/.claude/swarm/config", "merge = "+setting+"\nmerge_protected = on\n")
			f.granted(movedMergeGatesURL)
			f.set("review", "REVIEW_REQUIRED", "headref", "story/s")
			// held merges the PR at head, which GitHub refuses, and checks the record it leaves and status's row.
			held := func(head string) {
				t.Helper()
				code, out := f.run("merge", movedMergeGatesURL)
				if code != 1 || f.hold() != "review" || !strings.Contains(out, "held: "+movedMergeGatesURL+" ("+what+"); the user merges it") {
					t.Errorf("merge: exit %d, hold %q, want 1 and review:\n%s", code, f.hold(), out)
				}
				record := movedMergeGatesEpoch.ReplaceAllString(f.read(movedMergeGatesState), " <time> ")
				if want := "protected: " + movedMergeGatesURL + " " + head + " <time> " + what + "\n"; !strings.HasPrefix(record, want) {
					t.Errorf("the story's record is %q, want it to start %q", record, want)
				}
				if got := f.mergeRows(); got != row {
					t.Errorf("status's rows are %q, want %q", got, row)
				}
			}
			// polled is one poll of wait --lead: its exit code and all it printed.
			polled := func(rule string, wantCode int, want string) {
				t.Helper()
				if code, out := f.lead("0"); code != wantCode || out != want {
					t.Errorf("%s: wait --lead 0 exits %d and prints %q, want %d and %q", rule, code, out, wantCode, want)
				}
			}
			held(movedMergeGatesHead)
			f.agedHolds()
			polled("the hold gives its merge: line", 0, line)
			polled("and none on the next poll", 1, "")
			if setting == "human" {
				return // a stale hold there leaves the untagged merge: line, as for any PR of the user's
			}
			f.set("head", movedMergeGatesLater, movedMergeGatesLater+".checks", movedMergeGatesGreen, "workflows."+movedMergeGatesLater, "[]")
			polled("a new head no merge has tried gives none", 1, "")
			time.Sleep(time.Second) // a hold's time is in whole seconds, and it must be past the pass's
			held(movedMergeGatesLater)
			polled("a hold at the new head gives it again", 0, line)
			polled("once", 1, "")
		})
	}
}

// movedMergeGatesEpoch is a time in a board-state file, in whole seconds.
var movedMergeGatesEpoch = regexp.MustCompile(` [0-9]{10} `)

// agedHolds makes each recorded hold a minute old, so a pass that reads the PR's head next is past it.
func (f *movedMergeGatesFix) agedHolds() {
	f.t.Helper()
	files, _ := filepath.Glob(f.proj + "/.swarm/board-state/*/*")
	for _, p := range files {
		rel, _ := filepath.Rel(f.root, p)
		f.write(rel, movedMergeGatesEpoch.ReplaceAllStringFunc(f.read(rel), func(at string) string {
			n, _ := strconv.ParseInt(strings.TrimSpace(at), 10, 64)
			return fmt.Sprintf(" %d ", n-60)
		}))
	}
}
