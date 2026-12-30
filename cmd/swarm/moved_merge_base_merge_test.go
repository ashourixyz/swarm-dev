package main

import (
	"bufio"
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

// swarm.sh merge and watch as the command itself, a child process, over a GitHub of this process: PR 7 of
// o/r, story s's, green on its head, whose base gains commits while merge runs. The child's gh is a script
// that hands its arguments to movedMergeBaseHub and prints what it answers. internal/merge's tests hold
// each step's rules (Rounds, BaseMoved, BaseUpdate, BaseCI); these hold merge's wiring of them: which head
// is merged, what is read before it, and what events.tsv and the user are told.

// The PR's head and its later ones, main's head at each, main's merge of the PR, and main before it.
var (
	movedMergeBaseH1  = strings.Repeat("1", 40)
	movedMergeBaseH2  = strings.Repeat("2", 40)
	movedMergeBaseH3  = strings.Repeat("3", 40)
	movedMergeBaseH4  = strings.Repeat("4", 40)
	movedMergeBaseH5  = strings.Repeat("5", 40)
	movedMergeBaseB1  = strings.Repeat("b", 40)
	movedMergeBaseB2  = strings.Repeat("d", 40)
	movedMergeBaseB3  = strings.Repeat("e", 40)
	movedMergeBaseOid = strings.Repeat("a", 40)
	movedMergeBaseTip = strings.Repeat("7", 40)
)

const movedMergeBaseURL = "https://github.com/o/r/pull/7"

// movedMergeBaseGh is the child's gh: it sends its argument count and arguments, each ended with a NUL, to
// the hub's port, reads `<exit><TAB><stderr line>` and prints the rest as its stdout.
const movedMergeBaseGh = `#!/bin/bash
exec 3<>/dev/tcp/127.0.0.1/%d || exit 1
printf '%%s\0' "$#" "$@" >&3
IFS=$'\t' read -r code err <&3
[ -z "$err" ] || printf '%%s\n' "$err" >&2
cat <&3
exit "${code:-1}"
`

// movedMergeBaseHub is GitHub for one project. answers holds what each read gives, by a short name (route
// has them); <name>.<n> is the nth read's alone, and a value that starts with movedMergeBaseFail fails the
// read with the rest of it on stderr. after runs once, when the named read has been answered.
type movedMergeBaseHub struct {
	t          *testing.T
	root, proj string
	home       string // the child's SWARMDEV_HOME

	mu      sync.Mutex
	prs     map[string]*movedMergeBasePR
	answers map[string]string
	reads   map[string]int
	after   map[string]func()
	log     []string
	hung    chan struct{} // closed when a read of a name in hang starts, which then never answers
	hang    string
	hangAt  int           // the read of hang that hangs; 0 is every one
	held    time.Duration // how long the last call that hung was left to
}

type movedMergeBasePR struct {
	state, head, merged string
	origin              string // a bare repo whose story/s is the PR's head, for a merge that pushes
}

// The start of an answer that fails the read, with the rest on stderr, and of one gh prints a hint beside.
const (
	movedMergeBaseFail = "FAIL "
	movedMergeBaseHint = "HINT "
)

// movedMergeBaseElsewhere is the outcome of a merge whose PR something else merged.
const movedMergeBaseElsewhere = "merged elsewhere"

// newMovedMergeBaseHub is GitHub and a project of its board under root, story s in review with PR 7.
func newMovedMergeBaseHub(t *testing.T, root string) *movedMergeBaseHub {
	t.Helper()
	h1, oid, tip := movedMergeBaseH1, movedMergeBaseOid, movedMergeBaseTip
	h := &movedMergeBaseHub{t: t, root: root, home: movedMergeBaseHome(t, root), proj: filepath.Join(root, "proj"), reads: map[string]int{}, after: map[string]func(){},
		hung: make(chan struct{}), prs: map[string]*movedMergeBasePR{"7": {state: "OPEN", head: h1}},
		answers: map[string]string{
			"origin": `{"nameWithOwner":"o/r"}`, "repo": `{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`,
			"queue": `{"data":{"repository":{"mergeQueue":null}}}`, "files": `[{"filename":"docs/stories/s.md","status":"modified"}]`,
			"rules": "[]", "mergeable": "MERGEABLE", "main": tip, "update": "{}", "cross": "false",
			"behind": movedMergeBaseGain(0), "compare": `{"status":"ahead","behind_by":0}`,
			"workflows": `[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]`, "workflows." + h1: "[]",
			"workflow":     "name: ci\non:\n  pull_request:\n    types: [closed]\n  push:\n    branches: [main]\n",
			"checks." + h1: movedMergeBaseRuns(movedMergeBaseGreen), "checks." + oid: movedMergeBaseRuns(movedMergeBaseGreen), "checks." + tip: movedMergeBaseRuns(),
			"runs." + oid: `{"total_count":1,"workflow_runs":[{"name":"ci","status":"completed","conclusion":"success","html_url":"u","path":".github/workflows/ci.yml","head_sha":"` + oid + `"}]}`,
		}}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go h.serve(conn)
		}
	}()
	refsGit(t, root, "init", "-q", h.proj)
	refsGit(t, h.proj, "remote", "add", "origin", filepath.Join(root, "origin.git"))
	refsGit(t, root, "init", "-q", "--bare", filepath.Join(root, "origin.git"))
	h.config()
	h.story("docs", "s", movedMergeBaseURL)
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(root, "bin/gh"), fmt.Sprintf(movedMergeBaseGh, listener.Addr().(*net.TCPAddr).Port))
	writeExecutable(t, filepath.Join(root, "bin/herdr"), "#!/bin/sh\n"+
		`[ "$1 $2" != "agent list" ] || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"idle","pane_id":"w:c"}]}}'`+"\n")
	writeExecutable(t, filepath.Join(root, "bin/claude"), "#!/bin/sh\n")
	return h
}

// config writes the project's settings, merge = agent and lines.
func (h *movedMergeBaseHub) config(lines ...string) {
	droppedCmdTestWrite(h.t, h.proj, ".claude/swarm/config", movedMergeBaseText(append([]string{"merge = agent"}, lines...)...))
}

// story writes the story slug, in review with url, on the board at rel.
func (h *movedMergeBaseHub) story(rel, slug, url string, fields ...string) {
	droppedCmdTestWrite(h.t, h.proj, filepath.Join(rel, "stories", slug+".md"),
		movedMergeBaseText(slices.Concat([]string{"---", "status: review", "prs: " + url}, fields, []string{"---", "", "# " + slug})...))
}

const (
	movedMergeBaseGreen   = `{"name":"test","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/test"}`
	movedMergeBaseRed     = `{"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/runs/test"}`
	movedMergeBasePending = `{"name":"test","status":"in_progress","conclusion":null,"html_url":"https://github.com/o/r/runs/test"}`
	movedMergeBaseLint    = `{"name":"lint","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/lint"}`
	movedMergeBaseNoRuns  = `{"total_count":0,"workflow_runs":[]}`
	movedMergeBaseOnPR    = "name: ci\non:\n  pull_request:\n    types: [opened, synchronize]\n"
)

// movedMergeBaseRuns is a head's check runs as gh gives them.
func movedMergeBaseRuns(runs ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(runs), strings.Join(runs, ","))
}

// movedMergeBaseQueue is main with a merge queue.
const movedMergeBaseQueue = `{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}`

// movedMergeBaseQueued is merge's read of PR 7 in the queue, at the head it has when it is read.
func movedMergeBaseQueued(state, fields string) string {
	return `{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"` + state + `","headRefOid":"<head>",` + fields + `,"timelineItems":{"nodes":[]}}}}}`
}

// movedMergeBaseGain is a compare that says main has n commits the head lacks, changing paths.
func movedMergeBaseGain(n int, paths ...string) string {
	var files []string
	for _, p := range paths {
		files = append(files, `{"filename":"`+p+`","status":"modified","sha":"`+p+`"}`)
	}
	return fmt.Sprintf(`{"ahead_by":%d,"files":[%s]}`, n, strings.Join(files, ","))
}

// moves has main gain file after old's CI ran, and GitHub's merge of main, now at second, into the PR's
// branch at old make next: green, and up to date with main until a case says otherwise.
func (h *movedMergeBaseHub) moves(old, next, second, file string) {
	h.answers["behind."+old] = movedMergeBaseGain(1, file)
	h.answers["update-head."+old] = next
	h.answers["commit."+next] = `{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"` + old + `"},{"sha":"` + second + `"}]}`
	h.answers["compare."+old+"..."+next] = movedMergeBaseGain(1, file)
	h.answers["compare."+old+"..."+second] = movedMergeBaseGain(1, file)
	h.answers["compare."+second+"..."+old] = movedMergeBaseGain(1, "bin/pr.sh")
	h.answers["basehead"] = `{"commit":{"sha":"` + second + `"}}`
	h.answers["checks."+next] = movedMergeBaseRuns(movedMergeBaseGreen)
}

// moved is main gaining bin/x.sh, and GitHub's merge of it making H3.
func (h *movedMergeBaseHub) moved() {
	h.moves(movedMergeBaseH1, movedMergeBaseH3, movedMergeBaseB1, "bin/x.sh")
}

// noRun has each head's pull_request workflow without a run.
func (h *movedMergeBaseHub) noRun(heads ...string) {
	for _, sha := range heads {
		h.answers["runs."+sha], h.answers["workflow."+sha] = movedMergeBaseNoRuns, movedMergeBaseOnPR
	}
}

// serve answers one gh call.
func (h *movedMergeBaseHub) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	in := bufio.NewReader(conn)
	next := func() string {
		s, _ := in.ReadString(0) // a gh killed part way sends less, and nothing reads its answer
		return strings.TrimSuffix(s, "\x00")
	}
	n, _ := strconv.Atoi(next())
	args := make([]string, n)
	for i := range args {
		args[i] = next()
	}
	h.mu.Lock()
	h.log = append(h.log, strings.Join(args, " "))
	out, hangs := h.route(args)
	h.mu.Unlock()
	if hangs {
		start := time.Now()
		_, _ = io.Copy(io.Discard, conn) // until the caller kills its gh
		h.mu.Lock()
		h.held = time.Since(start)
		h.mu.Unlock()
		return
	}
	if why, failed := strings.CutPrefix(out, movedMergeBaseFail); failed {
		_, _ = fmt.Fprintf(conn, "1\t%s\n", why)
		return
	}
	hint := ""
	if text, ok := strings.CutPrefix(out, movedMergeBaseHint); ok {
		hint, out = "hint: gh is running under an agent", text
	}
	_, _ = fmt.Fprintf(conn, "0\t%s\n%s\n", hint, out)
}

// read is the answer named by the first of names there is one for, else a 404, and whether it hangs.
func (h *movedMergeBaseHub) read(names ...string) (string, bool) {
	h.reads[names[0]]++
	n := h.reads[names[0]]
	out := movedMergeBaseFail + "gh: Not Found (HTTP 404)"
	for _, name := range append([]string{names[0] + "." + strconv.Itoa(n)}, names...) {
		if a, ok := h.answers[name]; ok {
			out = a
			break
		}
	}
	if f := h.after[names[0]]; f != nil {
		delete(h.after, names[0])
		f()
	}
	if h.hang != names[0] || h.hangAt > n {
		return out, false
	}
	if h.hangAt == 0 || h.hangAt == n {
		close(h.hung)
	}
	return out, true
}

// movedMergeBasePath splits a REST path of a repo: the repo, then the rest.
var movedMergeBasePath = regexp.MustCompile(`^repos/([^/]+/[^/]+)/(.*)$`)

// route answers one call: the arguments' own answer for a write, or the read its path names.
func (h *movedMergeBaseHub) route(args []string) (string, bool) {
	flag := func(name string) string {
		if i := slices.Index(args, name); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	all := strings.Join(args, " ")
	switch args[0] + " " + args[1] {
	case "pr view":
		return h.view(filepath.Base(args[2]), flag("-q")), false
	case "pr merge":
		pr := h.prs[args[2]]
		if flag("--match-head-commit") != h.at(pr) {
			return movedMergeBaseFail + "GraphQL: Head branch was modified. Review and try the merge again.", false
		}
		if !slices.Contains(args, "--auto") {
			pr.state, pr.merged = "MERGED", movedMergeBaseOid
		}
		if f := h.after["merge"]; f != nil {
			f()
		}
		return "", false
	case "repo view":
		if flag("-q") != "" { // watch's read of a story's repo
			return "o/r", false
		}
		if strings.Contains(all, "nameWithOwner") {
			return h.read("origin")
		}
		return h.read("repo")
	case "pr list":
		return "[]", false
	case "pr diff":
		return "", false
	case "api rate_limit":
		return h.answers["rate_limit"], false
	case "api graphql":
		switch {
		case strings.Contains(all, "reviewThreads"):
			return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + h.at(h.prs["7"]) + `","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}`, false
		case strings.Contains(all, "mergeQueue(branch"):
			return h.read("queue")
		case strings.Contains(all, "statusCheckRollup"):
			return h.read("graphql") // a 404, so merge and wait-pr read by REST
		}
		out, hangs := h.read("queued")
		if strings.Contains(out, `"state":"MERGED"`) { // the queue has merged the PR
			h.prs["7"].state, h.prs["7"].merged = "MERGED", movedMergeBaseOid
		}
		return strings.ReplaceAll(out, "<head>", h.at(h.prs["7"])), hangs
	}
	for _, a := range args {
		if m := movedMergeBasePath.FindStringSubmatch(a); m != nil {
			return h.rest(m[2], args, flag)
		}
	}
	h.t.Errorf("the hub has no answer for gh %s", all)
	return movedMergeBaseFail + "no such call", false
}

// at is the PR's head.
func (h *movedMergeBaseHub) at(pr *movedMergeBasePR) string {
	if pr.origin != "" {
		return refsGit(h.t, pr.origin, "rev-parse", "story/s")
	}
	return pr.head
}

// view is gh pr view of PR n: every field, or wait-pr's six words.
func (h *movedMergeBaseHub) view(n, filter string) string {
	pr := h.prs[n]
	if filter != "" {
		return strings.Join([]string{h.at(pr), h.answers["mergeable"], "main", pr.state, "1", "story/s"}, " ")
	}
	merged := "null"
	if pr.merged != "" {
		merged = `{"oid":"` + pr.merged + `"}`
	}
	return fmt.Sprintf(`{"state":%q,"headRefOid":%q,"baseRefName":"main","mergeCommit":%s,"changedFiles":1,"body":null,"commits":[{}],`+
		`"mergeable":%q,"headRefName":"story/s","isCrossRepository":%s,"isDraft":false,"reviewDecision":""}`,
		pr.state, h.at(pr), merged, h.answers["mergeable"], h.answers["cross"])
}

// rest answers a REST path of the PR's repo.
func (h *movedMergeBaseHub) rest(path string, args []string, flag func(string) string) (string, bool) {
	path, query, _ := strings.Cut(path, "?")
	words := strings.Split(path, "/")
	at := func(i int) string {
		if i < len(words) {
			return words[i]
		}
		return ""
	}
	ref := query[strings.LastIndex(query, "=")+1:]
	switch words[0] {
	case "pulls":
		return h.pulls(at(1), at(2), args, flag)
	case "issues":
		return `{"closed_by":null}`, false
	case "commits":
		switch {
		case at(2) == "check-runs" && flag("-q") != "": // watch's count: one run, which has finished
			return "1 0", false
		case at(2) == "check-runs":
			return h.read("checks."+words[1], "checks")
		case at(2) == "status":
			return `{"total_count":0,"statuses":[]}`, false
		case at(1) == "refs":
			return movedMergeBaseFail + "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)", false
		case at(1) == "main":
			return h.read("main")
		}
		return h.read("commit." + words[1])
	case "compare":
		switch base, head, _ := strings.Cut(at(1), "..."); {
		case head == "main":
			return h.read("behind."+base, "behind")
		case base == "main":
			return `{"files":` + h.answers["files"] + `}`, false
		}
		return h.read("compare."+at(1), "compare")
	case "branches":
		if at(2) == "protection" {
			return movedMergeBaseFail + "gh: Branch not protected (HTTP 404)", false
		}
		return h.read("basehead")
	case "rules":
		return h.read("rules")
	case "contents":
		if at(3) == "" {
			return h.read("workflows."+ref, "workflows")
		}
		return h.read("workflow."+ref, "workflow")
	case "actions":
		if at(1) == "workflows" {
			return `{"total_count":0,"workflows":[]}`, false
		}
		sha, _, _ := strings.Cut(strings.TrimPrefix(query, "head_sha="), "&")
		return h.read("runs."+sha, "runs")
	}
	h.t.Errorf("the hub has no answer for gh %s", strings.Join(args, " "))
	return movedMergeBaseFail + "no such path", false
}

// pulls answers a path under pulls/<n>, n empty for the repo's list.
func (h *movedMergeBaseHub) pulls(n, what string, args []string, flag func(string) string) (string, bool) {
	switch what {
	case "files":
		return h.read("files")
	case "commits":
		pr := h.prs[n]
		commits := h.at(pr) + " 1"
		if pr.origin != "" {
			commits = refsGit(h.t, pr.origin, "log", "--reverse", "--format=%H %P", "main..story/s")
		}
		var out []string
		if flag("--jq") == ".[].sha" {
			h.reads["scan"]++
		}
		for _, c := range strings.Split(commits, "\n") {
			words := strings.Fields(c)
			if flag("--jq") == ".[].sha" {
				out = append(out, words[0])
			} else {
				out = append(out, words[0]+" "+strconv.Itoa(len(words)-1))
			}
		}
		return strings.Join(out, "\n"), false
	case "update-branch":
		pr := h.prs[n]
		old := strings.TrimPrefix(flag("-f"), "expected_head_sha=")
		if next := h.answers["update-head."+old]; next != "" {
			pr.head = next
		}
		return h.read("update."+old, "update")
	case "":
		if n == "" {
			return h.read("list")
		}
		return h.answers["mergeable"], false
	}
	h.t.Errorf("the hub has no answer for gh %s", strings.Join(args, " "))
	return movedMergeBaseFail + "no such path", false
}

// movedMergeBaseHome makes <root>/plugin, the plugin's folder with no bin/gh-shim, so each gh call starts
// the stub and not this test binary too, as the shim.
func movedMergeBaseHome(t *testing.T, root string) string {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "plugin")
	for _, dir := range []string{"", "bin"} {
		files, err := os.ReadDir(filepath.Join(repo, dir))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if name := f.Name(); name != ".git" && name != "bin" && name != "gh-shim" {
				if err := os.Symlink(filepath.Join(repo, dir, name), filepath.Join(home, dir, name)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return home
}

// command is the child: this test binary run as `swarm.sh args` in the project, outside herdr, its waits
// with no nap and 60 s of CI. It takes the hub's lock, so what the case set is there for each gh call.
func (h *movedMergeBaseHub) command(env []string, args ...string) *exec.Cmd {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = h.proj
	cmd.Env = append(mainEnv(h.root, "PATH="+h.root+"/bin:"+os.Getenv("PATH"), "SWARMDEV_HOME="+h.home, "SWARMDEV_BIN="+os.Args[0],
		"SWARM_MERGE_POLL=0", "SWARM_MERGE_READ_WAIT=0", "SWARM_MERGE_CI_GRACE=0", "SWARM_MERGE_CI_SECONDS=60", "SWARM_WAIT_PR_RETRY=0"), env...)
	return cmd
}

// events is each events.tsv line of command: its outcome, without the key=value tail.
func (h *movedMergeBaseHub) events(command string) []string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.proj, ".swarm/events.tsv"))
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for l := range strings.Lines(string(data)) {
		if f := strings.Split(strings.TrimSuffix(l, "\n"), "\t"); f[1] == command {
			outcome, _, _ := strings.Cut(f[4], " ~~ ")
			out = append(out, outcome)
		}
	}
	return out
}

// calls is how many calls the hub had that hold text; first is the first one's place in the log, from 1.
func (h *movedMergeBaseHub) calls(text string) (n, first, last int) {
	for i, c := range h.log {
		if strings.Contains(c, text) {
			if n++; n == 1 {
				first = i + 1
			}
			last = i + 1
		}
	}
	return n, first, last
}

// movedMergeBaseMerge is one merge: what GitHub is set to, the run, and what it must do. merges is the one
// head it merges, "" for none, and events are its merge lines' outcomes, a refusal by the text it starts with.
type movedMergeBaseMerge struct {
	name   string
	set    func(h *movedMergeBaseHub)
	env    []string
	args   []string // [merge's] arguments, the PR's URL when there are none
	merges string
	says   []string
	not    string // what it must not say
	events []string
	check  func(t *testing.T, h *movedMergeBaseHub)
}

// The words a case's refusals share.
const (
	movedMergeBasePull   = "the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree"
	movedMergeBaseFirst  = "pull the branch first (it holds GitHub's merge 3333333), then merge origin/main in, push, and merge the new head"
	movedMergeBaseWho    = movedMergeBaseURL + "'s head 3333333 (1111111 with main merged in)"
	movedMergeBaseIsNow  = "base merged: " + movedMergeBaseURL + " is now 3333333 (1111111 with main merged in); waiting up to 60s for its CI"
	movedMergeBaseWhy    = "cannot tell whether main moved past 1111111's CI: "
	movedMergeBaseConflt = movedMergeBaseFail + "gh: merge conflict between base and head (HTTP 422)"
)

func movedMergeBaseThen(head string) string {
	return "wait-pr --head " + head + " " + movedMergeBaseURL + ", then merge --head " + head + " " + movedMergeBaseURL + "; " + movedMergeBasePull
}

// movedMergeBaseFrom is the outcome of GitHub's merge of main into old.
func movedMergeBaseFrom(next, old string) string { return "base-merged " + next + " from " + old }

// movedMergeBaseIn is main gained, merged in, and the new head merged, with set over it.
func movedMergeBaseIn(name string, set func(h *movedMergeBaseHub)) movedMergeBaseMerge {
	return movedMergeBaseMerge{name: name, set: func(h *movedMergeBaseHub) {
		h.moved()
		if set != nil {
			set(h)
		}
	}, merges: movedMergeBaseH3, says: []string{movedMergeBaseIsNow}, events: []string{movedMergeBaseFrom(movedMergeBaseH3, movedMergeBaseH1), "ok"}}
}

// movedMergeBaseStops is main gained and merged in, then a refusal whose events.tsv line starts with cause.
func movedMergeBaseStops(name string, set func(h *movedMergeBaseHub), cause string, says ...string) movedMergeBaseMerge {
	m := movedMergeBaseIn(name, set)
	m.merges, m.says, m.events[1] = "", says, cause+":"
	return m
}

// movedMergeBaseGained is a base that gained commits before merge looked: what they change says whether
// main is merged in first, and a compare that cannot say refuses.
func movedMergeBaseGained() []movedMergeBaseMerge {
	h1 := movedMergeBaseH1
	// board has the board at rel and main gain paths.
	board := func(dir string, paths ...string) func(h *movedMergeBaseHub) {
		return func(h *movedMergeBaseHub) {
			if dir != "docs" {
				h.config("board_dir = " + dir)
				h.story(dir, "s", movedMergeBaseURL)
			}
			h.answers["behind."+h1] = movedMergeBaseGain(1, paths...)
		}
	}
	asIs := func(name string, set func(h *movedMergeBaseHub), args ...string) movedMergeBaseMerge {
		return movedMergeBaseMerge{name: name, set: set, args: args, merges: h1, not: "base merged:", events: []string{"ok"}}
	}
	noCompare := func(m movedMergeBaseMerge) movedMergeBaseMerge {
		m.check = func(t *testing.T, h *movedMergeBaseHub) {
			if n, _, _ := h.calls("/compare/" + h1 + "...main"); n != 0 {
				t.Errorf("%d reads of what main gained, want none", n)
			}
		}
		return m
	}
	other := movedMergeBaseIn("a PR in another repo: its stories/ file is code", board("docs", "docs/stories/t.md"))
	other.args = []string{"https://github.com/o/other/pull/7"}
	other.says = []string{"base merged: https://github.com/o/other/pull/7 is now 3333333"}
	other.check = func(t *testing.T, h *movedMergeBaseHub) {
		want := "api -X PUT -f expected_head_sha=" + h1 + " repos/o/other/pulls/7/update-branch"
		if n, _, _ := h.calls(want); n != 1 {
			t.Errorf("%d calls of %s, want one", n, want)
		}
	}
	set := other.set
	other.set = func(h *movedMergeBaseHub) { set(h); h.story("docs", "s", other.args[0]) }
	cases := []movedMergeBaseMerge{
		other,
		asIs("main gained only board files, gh's hint beside the board's repo's name", func(h *movedMergeBaseHub) {
			board("docs", "docs/stories/t.md", "docs/epics/e.md", "docs/retros/v1.0.0.md")(h)
			h.answers["origin"] = movedMergeBaseHint + h.answers["origin"]
		}),
		asIs("the board at the project's root", board(".", "retros/v1.0.0.md", "Board.base", "stories/a.md")),
		asIs("a board folder named with a *", board("notes*", "notes*/retros/v1.0.0.md", "notes*/Board.base")),
		{name: "a compare that fails is read three times", set: func(h *movedMergeBaseHub) {
			h.answers["behind."+h1] = movedMergeBaseFail + "gh: HTTP 502"
		}, says: []string{movedMergeBaseWhy + "gh api repos/o/r/compare/" + h1 + "...main: gh: HTTP 502"},
			events: []string{movedMergeBaseWhy}, check: func(t *testing.T, h *movedMergeBaseHub) {
				if n, _, _ := h.calls("/compare/" + h1 + "...main"); n != 3 {
					t.Errorf("%d reads of what main gained, want 3", n)
				}
			}},
		movedMergeBaseIn("a compare that fails once is read again", func(h *movedMergeBaseHub) {
			h.answers["behind."+h1+".1"] = movedMergeBaseFail + "gh: HTTP 502"
		}),
		{name: "a compare that hangs is cut at its wait", set: func(h *movedMergeBaseHub) { h.hang = "behind." + h1 },
			env: []string{"SWARM_BASE_MOVED_WAIT=1"}, says: []string{movedMergeBaseWhy + "the compare took over 1s"}, events: []string{movedMergeBaseWhy},
			check: func(t *testing.T, h *movedMergeBaseHub) {
				if h.held > 30*time.Second { // the default is 60 s
					t.Errorf("the compare was cut after %s, want about 1s", h.held)
				}
			}},
		{name: "main gained only board files, and gh cannot read the board's repo", set: func(h *movedMergeBaseHub) {
			board("docs", "docs/stories/t.md")(h)
			h.answers["origin"] = movedMergeBaseFail + "GraphQL: Could not resolve to a Repository"
		}, says: []string{movedMergeBaseWhy + "its 1 commits change only board paths, and gh repo view failed (GraphQL: Could not resolve to a Repository): " +
			"merge cannot go ahead until the head has main in it, and then nothing is left to check: merge origin/main in, push, and merge the new head"},
			events: []string{movedMergeBaseWhy}},
		noCompare(asIs("a merge queue tests the combination itself", func(h *movedMergeBaseHub) {
			h.moved()
			h.answers["queue"] = movedMergeBaseQueue
			h.answers["basehead"] = `{"commit":{"sha":"` + movedMergeBaseOid + `"}}`
			h.answers["queued"] = movedMergeBaseQueued("MERGED", `"isInMergeQueue":false,"mergeQueueEntry":null,"mergeCommit":{"oid":"`+movedMergeBaseOid+`"}`)
		})),
		noCompare(asIs("--board", func(h *movedMergeBaseHub) {
			h.moved()
			if err := os.Remove(filepath.Join(h.proj, "docs/stories/s.md")); err != nil {
				h.t.Fatal(err)
			}
		}, "--board", movedMergeBaseURL)),
	}
	for _, c := range []struct{ dir, path string }{{"docs", "docs/retros/x.sh"}, {"docs", "docs/stories.md"}, {"docs", "docs/stories/README.md"},
		{".", "retros/x.sh"}, {".", "Board.base.py"}, {"notes*", "notes-x/retros/v1.0.0.md"}, {"notes*", "notes-other/Board.base"}} {
		cases = append(cases, movedMergeBaseIn("the board at "+c.dir+", and "+c.path+" is code", board(c.dir, c.path)))
	}
	return cases
}

// movedMergeBaseWaits is what merge does once GitHub has merged main in: its wait on the new head, main
// again after it, and each way that ends.
func movedMergeBaseWaits() []movedMergeBaseMerge {
	h1, h3, h4, h5 := movedMergeBaseH1, movedMergeBaseH3, movedMergeBaseH4, movedMergeBaseH5
	in, stops := movedMergeBaseIn, movedMergeBaseStops
	runs, green, red, pending := movedMergeBaseRuns, movedMergeBaseGreen, movedMergeBaseRed, movedMergeBasePending
	from := movedMergeBaseFrom
	// twice has main move again, with file, once H3 is made.
	twice := func(h *movedMergeBaseHub, file string) { h.moves(h3, h4, movedMergeBaseB2, file) }
	// afterGreen says H3's last check read comes before the compare of it with main, and that before then.
	afterGreen := func(t *testing.T, h *movedMergeBaseHub, then string) {
		_, _, green := h.calls("commits/" + h3 + "/check-runs")
		_, compare, _ := h.calls("compare/" + h3 + "...main")
		if _, next, _ := h.calls(then); green >= compare || compare >= next {
			t.Errorf("H3's last check read is call %d, its compare with main %d and %q %d; want that order", green, compare, then, next)
		}
	}
	reads := func(t *testing.T, h *movedMergeBaseHub, sha string, want int) {
		if n, _, _ := h.calls("commits/" + sha + "/check-runs"); n != want {
			t.Errorf("%d reads of %s's checks, want %d", n, sha[:7], want)
		}
	}
	earlier := func(set func(h *movedMergeBaseHub)) func(h *movedMergeBaseHub) {
		return func(h *movedMergeBaseHub) { // an earlier merge run made H3, the PR's head now
			h.prs["7"].head, h.answers["checks."+h3] = h3, runs(green)
			droppedCmdTestWrite(h.t, h.proj, ".swarm/events.tsv", "2026-10-28T00:00:00Z\tmerge\ts\t-\t"+from(h3, h1)+"\n")
			set(h)
		}
	}
	landed := func(h *movedMergeBaseHub) { // another run merges the PR while this one waits on H3
		h.answers["behind."+h3] = movedMergeBaseGain(1, "bin/pr.sh")
		h.after["checks."+h3] = func() { h.prs["7"].state = "MERGED" }
	}
	pushed := func(h *movedMergeBaseHub) { h.after["checks."+h3] = func() { h.prs["7"].head = h5 } }
	elsewhere := func(name string, set func(h *movedMergeBaseHub)) movedMergeBaseMerge {
		m := in(name, func(h *movedMergeBaseHub) { landed(h); set(h) })
		m.merges, m.says = "", []string{"already merged: " + movedMergeBaseURL + " merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling"}
		m.not, m.events[1] = "--admin may not merge", movedMergeBaseElsewhere
		return m
	}
	held := func(name string, set func(h *movedMergeBaseHub), state string) movedMergeBaseMerge { // another merge takes the lock during the wait
		lock := ".swarm/merge-o-r-main.lock"
		m := stops(name, func(h *movedMergeBaseHub) {
			set(h)
			h.after["checks."+h3] = func() { droppedCmdTestWrite(h.t, h.proj, lock+"/pid", strconv.Itoa(os.Getpid())+"\n") }
		}, "another swarm.sh merge into main of o/r has held <proj>/"+lock+" (pid "+strconv.Itoa(os.Getpid())+") for 1s; nothing was merged",
			"nothing was merged: GitHub's merge of main made 3333333, "+state+": once that merge is done, "+movedMergeBaseThen(h3))
		m.env = []string{"SWARM_MERGE_LOCK_WAIT=1"}
		return m
	}
	lint := func(set func(h *movedMergeBaseHub)) func(h *movedMergeBaseHub) { // main requires lint, which ran on H1
		return func(h *movedMergeBaseHub) {
			h.config("merge_admin = on")
			h.answers["rules"] = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"lint"}]}}]`
			h.answers["checks."+h1] = runs(green, movedMergeBaseLint)
			set(h)
		}
	}
	nothing := func(*movedMergeBaseHub) {}

	first := in("a moved base is merged in, waited on and compared again, and the new head merged", func(h *movedMergeBaseHub) {
		h.answers["checks."+h3+".1"] = runs(pending)
	})
	first.check = func(t *testing.T, h *movedMergeBaseHub) {
		reads(t, h, h3, 2)
		afterGreen(t, h, "pr merge")
	}
	cached := in("the wait on the new head keeps nothing in the poll cache", func(h *movedMergeBaseHub) { h.answers["checks."+h3+".1"] = runs(pending) })
	cached.env = []string{"SWARM_MERGE_POLL=3", "SWARM_WAIT_PR_RETRY=3"}
	cached.check = func(t *testing.T, h *movedMergeBaseHub) {
		if _, err := os.Stat(filepath.Join(h.proj, ".swarm/poll-cache")); err == nil {
			t.Error("merge's wait made .swarm/poll-cache")
		}
	}
	second := in("a base that moves again is merged in and waited on again", func(h *movedMergeBaseHub) {
		twice(h, "bin/y.sh")
		h.answers["basehead.1"] = `{"commit":{"sha":"` + movedMergeBaseB1 + `"}}`
		h.answers["checks."+h3+".1"] = runs(pending)
	})
	second.merges, second.events = h4, []string{from(h3, h1), from(h4, h3), "ok"}
	second.check = func(t *testing.T, h *movedMergeBaseHub) {
		reads(t, h, h3, 2)
		reads(t, h, h4, 1)
		afterGreen(t, h, "expected_head_sha="+h3)
	}
	still := stops("a base that moves on every round", func(h *movedMergeBaseHub) {
		twice(h, "bin/y.sh")
		h.moves(h4, h5, movedMergeBaseB3, "bin/z.sh")
		h.answers["behind."+h5] = movedMergeBaseGain(1, "bin/w.sh")
	}, "", "base merged, still moving: main gained code 5555555 lacks again after 3 rounds of merging it into "+movedMergeBaseURL+
		" and waiting for CI (MERGE_BASE_ROUNDS); 5555555 is green on main as it was: once main is quiet, "+movedMergeBaseThen(h5))
	still.events = []string{from(h3, h1), from(h4, h3), from(h5, h4), "base merged, still moving:"}
	newWorkflow := in("a workflow main gained with no run on the new head, main moved since: that head is merged into again", func(h *movedMergeBaseHub) {
		h.noRun(h3)
		twice(h, ".github/workflows/ci.yml")
	})
	newWorkflow.merges, newWorkflow.events = h4, second.events
	grace := in("no check runs on the first read, within the grace", func(h *movedMergeBaseHub) { h.answers["checks."+h3+".1"] = runs() })
	grace.env = []string{"SWARM_MERGE_CI_GRACE=30"}
	admin := in("merge_admin = on, the required check green on the new head too", lint(func(h *movedMergeBaseHub) {
		h.answers["checks."+h3] = runs(green, movedMergeBaseLint)
	}))
	admin.check = func(t *testing.T, h *movedMergeBaseHub) {
		if n, _, _ := h.calls("--match-head-commit " + h3 + " --admin"); n != 1 {
			t.Errorf("%d merges of H3 with --admin, want one", n)
		}
	}
	limited := in("a spent rate limit is waited out to its reset", func(h *movedMergeBaseHub) {
		for i := range 4 {
			h.answers["checks."+h3+"."+strconv.Itoa(i+1)] = movedMergeBaseFail + "gh: API rate limit exceeded for user ID 1. (HTTP 403)"
		}
		h.answers["rate_limit"] = strconv.FormatInt(time.Now().Unix()+1, 10) + " soon"
	})
	limited.says = append(limited.says, "rate limited: GitHub's API budget resets at soon; waiting until then")
	late := stops("a new head still pending at the deadline", func(h *movedMergeBaseHub) { h.answers["checks."+h3] = runs(pending) },
		"base merged, timed out", "base merged, timed out: "+movedMergeBaseWho+": timed out after ", ", still pending: test (in_progress): "+movedMergeBaseThen(h3))
	late.env = []string{"SWARM_MERGE_CI_SECONDS=2", "SWARM_MERGE_POLL=1"}
	told := elsewhere("a PR merged elsewhere during the wait: its story's conductor is told, and that CI on main was not waited for", func(h *movedMergeBaseHub) {
		h.story("docs", "s", movedMergeBaseURL, "epic: e")
		droppedCmdTestWrite(h.t, h.proj, "docs/epics/e.md", "---\nstatus: active\n---\n")
		droppedCmdTestWrite(h.t, h.proj, ".swarm/state/e", "w:c conduct-e\n")
	})
	told.check = func(t *testing.T, h *movedMergeBaseHub) {
		note, err := os.ReadFile(filepath.Join(h.proj, ".swarm/inbox/conduct-e.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"The PR " + movedMergeBaseURL + " of story s just merged",
			"this run did not make the merge, so it did not wait for CI on main; start none of the stories waiting on it until CI on main is green"} {
			if !strings.Contains(string(note), want) {
				t.Errorf("the conductor's note does not say %q:\n%s", want, note)
			}
		}
		if got := h.events("reconcile"); len(got) != 1 {
			t.Errorf("reconcile lines %q, want one", got)
		}
	}
	workflow := movedMergeBaseMerge{name: "merge --head on a head an earlier merge made waits on its pull_request workflows", set: earlier(func(h *movedMergeBaseHub) { h.noRun(h3) }),
		args: []string{"--head", h3, movedMergeBaseURL}, says: []string{"the head 3333333 is not green: .github/workflows/ci.yml (no run on 3333333)"},
		events: []string{from(h3, h1), "the head 3333333 is not green:"}}
	conflict := movedMergeBaseMerge{name: "a conflict on a head an earlier merge made: pull it first", set: earlier(func(h *movedMergeBaseHub) {
		h.answers["behind."+h3], h.answers["update."+h3] = movedMergeBaseGain(1, "bin/y.sh"), movedMergeBaseConflt
	}), says: []string{"a conflict (HTTP 422: merge conflict between base and head), which only the builder can resolve: " + movedMergeBaseFirst},
		events: []string{from(h3, h1), "the base main moved past 3333333's CI (1 commits it lacks), and GitHub cannot merge it in"}}
	return []movedMergeBaseMerge{first, cached, second, still, newWorkflow, grace, admin, limited, late, told, workflow, conflict,
		elsewhere("merge_admin = on, a PR merged elsewhere during the wait", func(h *movedMergeBaseHub) { h.config("merge_admin = on") }),
		stops("a conflict on the second round: pull GitHub's first merge", func(h *movedMergeBaseHub) {
			h.answers["behind."+h3], h.answers["update."+h3] = movedMergeBaseGain(1, "bin/y.sh"), movedMergeBaseConflt
		}, "the base main moved past 3333333's CI (1 commits it lacks), and GitHub cannot merge it in, a conflict (HTTP 422",
			"which only the builder can resolve: "+movedMergeBaseFirst),
		stops("a compare that fails after main was merged in", func(h *movedMergeBaseHub) { h.answers["behind."+h3] = movedMergeBaseFail + "gh: HTTP 502" },
			"cannot tell whether main moved past 3333333's CI", movedMergeBasePull),
		stops("a push during the wait, the new head green", pushed, "base merged, head moved", "base merged, head moved: "+movedMergeBaseURL+
			"'s head moved from 3333333, GitHub's merge of main, to 5555555 while merge waited on its CI: review the new head as for any new head", movedMergeBasePull),
		stops("a push during the wait, the new head red: the push is named", func(h *movedMergeBaseHub) { h.answers["checks."+h3] = runs(red); pushed(h) },
			"base merged, head moved", "to 5555555 while merge waited on its CI", movedMergeBasePull),
		held("the lock held by another merge after the wait", nothing, "which is green"),
		held("the lock held after a wait that ended on no workflow run", func(h *movedMergeBaseHub) { twice(h, ".github/workflows/ci.yml"); h.noRun(h3) },
			"whose wait ended on no workflow run"),
		stops("merge_admin = on, a check main requires with no run on the new head", lint(nothing), "--admin may not merge 3333333 into main",
			"--admin may not merge 3333333 into main: lint (required, absent); "+movedMergeBasePull),
		stops("a red new head", func(h *movedMergeBaseHub) { h.answers["checks."+h3] = runs(red) }, "base merged, red", "base merged, red: "+movedMergeBaseWho+
			" is red: test (failure) https://github.com/o/r/runs/test; "+movedMergeBasePull+", then fixes it and pushes"),
		stops("no check runs on the new head", func(h *movedMergeBaseHub) { h.answers["checks."+h3] = runs() }, "base merged, no check runs",
			"base merged, no check runs: "+movedMergeBaseWho+": no check runs on 3333333 after ", "(no check runs): "+movedMergeBaseThen(h3)),
		stops("a pull_request workflow with no run on the new head", func(h *movedMergeBaseHub) { h.noRun(h3) }, "base merged, no workflow run",
			"base merged, no workflow run: "+movedMergeBaseWho+": .github/workflows/ci.yml: a pull_request into main runs it, but it has no run on 3333333 after ", movedMergeBasePull),
		stops("a new head that conflicts with main", func(h *movedMergeBaseHub) { h.answers["mergeable"] = "CONFLICTING" }, "base merged, conflict",
			"base merged, conflict: "+movedMergeBaseWho+" conflicts with main: "+movedMergeBaseFirst),
		stops("CI on the new head gh cannot read", func(h *movedMergeBaseHub) { delete(h.answers, "checks."+h3) }, "base merged, unread",
			"base merged, unread: "+movedMergeBaseWho+": error ", movedMergeBasePull),
	}
}

// TestMovedMergeBaseMerge runs each merge. One that merges the head it was given over a base that moved,
// skips a read, waits on the wrong head, or ends otherwise turns its case red.
func TestMovedMergeBaseMerge(t *testing.T) {
	for _, tc := range slices.Concat(movedMergeBaseGained(), movedMergeBaseWaits()) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newMovedMergeBaseHub(t, movedMergeBaseRoot(t))
			tc.set(h)
			tc.run(t, h)
		})
	}
}

// movedMergeBaseRoot is a new folder, its symlinks resolved, as the command names it.
func movedMergeBaseRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// run runs the merge over h and checks its exit, words, merged head and events.
func (m movedMergeBaseMerge) run(t *testing.T, h *movedMergeBaseHub) {
	t.Helper()
	args := m.args
	if len(args) == 0 {
		args = []string{movedMergeBaseURL}
	}
	cmd := h.command(m.env, append([]string{"merge"}, args...)...)
	text, _ := cmd.CombinedOutput() // its exit is checked below
	h.mu.Lock()
	defer h.mu.Unlock()
	out, want := string(text), 0
	if m.merges == "" && m.events[len(m.events)-1] != movedMergeBaseElsewhere {
		want = 1
	}
	if got := cmd.ProcessState.ExitCode(); got != want {
		t.Errorf("exit %d, want %d", got, want)
	}
	for _, want := range m.says {
		if !strings.Contains(out, want) {
			t.Errorf("does not say %q", want)
		}
	}
	if m.not != "" && strings.Contains(out, m.not) {
		t.Errorf("says %q", m.not)
	}
	var merged []string
	for _, c := range h.log {
		if _, head, ok := strings.Cut(c, " --match-head-commit "); ok && strings.HasPrefix(c, "pr merge ") {
			merged = append(merged, strings.TrimSuffix(head, " --admin"))
		}
	}
	if got := strings.Join(merged, " "); got != m.merges {
		t.Errorf("merged the heads %q, want %q", got, m.merges)
	}
	got := h.events("merge")
	if !slices.EqualFunc(got, m.events, func(got, want string) bool {
		if want == "ok" {
			return got == want
		}
		return strings.HasPrefix(got, strings.ReplaceAll(want, "<proj>", h.proj))
	}) {
		t.Errorf("events.tsv's merge lines are %q, want %q", got, m.events)
	}
	if m.check != nil {
		m.check(t, h)
	}
	if t.Failed() {
		t.Logf("the merge printed\n%s\nand called gh\n%s", out, strings.Join(h.log, "\n"))
	}
}

// TestMovedMergeBaseNextPR is two PRs green on the same main: the first merges and changes bin/a.sh, so the
// second's head is not merged as it is: main is merged into it, and that head merges. If merge took the
// second's green for main's, or worked on another PR's number or story, this goes red.
func TestMovedMergeBaseNextPR(t *testing.T) {
	t.Parallel()
	h := newMovedMergeBaseHub(t, movedMergeBaseRoot(t))
	h1, h2, h3, url := movedMergeBaseH1, movedMergeBaseH2, movedMergeBaseH3, "https://github.com/o/r/pull/8"
	h.story("docs", "b", url)
	h.prs["8"] = &movedMergeBasePR{state: "OPEN", head: h2}
	h.answers["checks."+h2], h.answers["workflows."+h2] = movedMergeBaseRuns(movedMergeBaseGreen), "[]"
	h.after["merge"] = func() { h.moves(h2, h3, movedMergeBaseB1, "bin/a.sh"); delete(h.after, "merge") }
	movedMergeBaseMerge{merges: h1, not: "base merged:", events: []string{"ok"}}.run(t, h)
	h.log = nil
	movedMergeBaseMerge{args: []string{url}, merges: h3, says: []string{"base merged: " + url + " is now 3333333 (2222222 with main merged in)"},
		events: []string{"ok", movedMergeBaseFrom(h3, h2), "ok"}, check: func(t *testing.T, h *movedMergeBaseHub) {
			for _, want := range []string{"api -X PUT -f expected_head_sha=" + h2 + " repos/o/r/pulls/8/update-branch", "pr merge 8 --repo o/r --squash --match-head-commit " + h3} {
				if !slices.Contains(h.log, want) {
					t.Errorf("no call %q", want)
				}
			}
		}}.run(t, h)
}

// TestMovedMergeBaseUnion is a conflict GitHub will not merge main in over, only in a list file both sides
// added a row to, on a real origin: merge keeps both rows in a signed commit it pushes to the PR's branch,
// has that head's merges scanned for dropped lines, and merges it. With a merge queue on main it asks GitHub
// for no merge of main, and enqueues the resolved head. A fork's PR goes to the builder, and nothing is
// pushed. internal/merge's TestUnion* hold which conflicts merge resolves.
func TestMovedMergeBaseUnion(t *testing.T) {
	for _, tc := range []struct {
		name        string
		fork, queue bool
	}{{name: "both sides added rows"}, {name: "both sides added rows, with a merge queue", queue: true}, {name: "a fork's PR", fork: true}} {
		w := baseUnionTestSetup(t)
		droppedCmdTestWrite(t, w.origin, "hooks/post-receive", "#!/bin/sh\nwhile read -r _ new _; do git update-ref refs/pull/7/head \"$new\"; done\n")
		if err := os.Chmod(filepath.Join(w.origin, "hooks/post-receive"), 0o755); err != nil {
			t.Fatal(err)
		}
		clone := filepath.Join(w.root, "r")
		refsGit(t, clone, "config", "user.name", "Swarm Test")
		refsGit(t, clone, "config", "user.email", "swarm@example.com")
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			movedMergeBaseUnionRun(t, newMovedMergeBaseHub(t, w.root), w, tc.fork, tc.queue)
			if refs := refsGit(t, clone, "for-each-ref", "refs/swarm"); refs != "" {
				t.Errorf("merge left the refs %q in the clone", refs)
			}
		})
	}
}

func movedMergeBaseUnionRun(t *testing.T, h *movedMergeBaseHub, w baseUnionTestWorld, fork, queue bool) {
	const list, trailer = "docs/port/x.tsv", "Co-Authored-By: Test Bot <bot@example.com>"
	h.prs["7"].origin, h.answers["cross"] = w.origin, strconv.FormatBool(fork)
	h.answers["checks"], h.answers["workflows"] = movedMergeBaseRuns(movedMergeBaseGreen), "[]"
	h.answers["behind."+w.head], h.answers["update"] = movedMergeBaseGain(1, list), movedMergeBaseConflt
	droppedCmdTestWrite(t, h.proj, ".claude/swarm/brief.md", "# Brief\n\nEnd every commit with "+trailer+".\n")
	main, short := refsGit(t, w.origin, "rev-parse", "main"), w.head[:7]
	if fork {
		movedMergeBaseMerge{says: []string{"not resolved: " + movedMergeBaseURL + "'s conflict with main: the PR's branch is in a fork, not o/r, so merge does not push to it",
			"the base main moved past " + short + "'s CI (1 commits it lacks), and GitHub cannot merge it in, a conflict (HTTP 422: merge conflict between base and head), " +
				"which only the builder can resolve: merge origin/main in, push, and merge the new head"},
			events: []string{"the base main moved past " + short}}.run(t, h)
		if at := refsGit(t, w.origin, "rev-parse", "story/s"); at != w.head {
			t.Errorf("origin's story/s moved to %s", at)
		}
		return
	}
	if queue {
		h.answers["queue"] = movedMergeBaseQueue
		h.answers["queued.1"] = movedMergeBaseQueued("OPEN", `"isInMergeQueue":false,"autoMergeRequest":{"enabledAt":"x"},"mergeStateStatus":"DIRTY","mergeQueueEntry":null`)
		h.answers["queued.2"] = movedMergeBaseQueued("OPEN", `"isInMergeQueue":true,"mergeQueueEntry":{"state":"QUEUED","headCommit":null}`)
		h.answers["queued"] = movedMergeBaseQueued("MERGED", `"isInMergeQueue":false,"mergeQueueEntry":null,"mergeCommit":{"oid":"`+movedMergeBaseOid+`"}`)
	}
	text, err := h.command(nil, "merge", movedMergeBaseURL).CombinedOutput()
	at := refsGit(t, w.origin, "rev-parse", "story/s")
	if err != nil || at == w.head {
		t.Fatalf("%v, story/s at %s:\n%s", err, at, text)
	}
	how, asked := "--squash --match-head-commit ", 1
	merged := "base merged: " + movedMergeBaseURL + " is now " + at[:7] + " (" + short + " with main merged in)"
	if queue {
		how, asked = "--auto --match-head-commit ", 0
		merged = "merged: #7 through the merge queue (head " + at[:7] + ", merge commit " + movedMergeBaseOid[:7] + ")"
	}
	for _, want := range []string{"resolved: " + movedMergeBaseURL + "'s conflict with main was only in " + list +
		", where both sides only added lines: merge kept both sides (ours, then theirs) in " + at[:7] + ", a signed commit it pushed to story/s", merged} {
		if !strings.Contains(string(text), want) {
			t.Errorf("does not say %q:\n%s", want, text)
		}
	}
	if got, want := h.events("merge"), []string{"base-resolved " + at, movedMergeBaseFrom(at, w.head), "ok"}; !slices.Equal(got, want) {
		t.Errorf("events.tsv's merge lines are %q, want %q", got, want)
	}
	for what, c := range map[string]struct{ got, want string }{
		"parents": {refsGit(t, w.origin, "log", "-1", "--format=%P", at), w.head + " " + main},
		"list":    {refsGit(t, w.origin, "show", at+":"+list), "a\np\nm"},
		"trailer": {refsGit(t, w.origin, "log", "-1", "--format=%(trailers)", at), trailer},
	} {
		if c.got != c.want {
			t.Errorf("the resolved commit's %s: %q, want %q", what, c.got, c.want)
		}
	}
	if !strings.Contains(refsGit(t, w.origin, "cat-file", "commit", at), "\ngpgsig ") {
		t.Error("the resolved commit is not signed")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if n, _, _ := h.calls("/update-branch"); n != asked {
		t.Errorf("%d requests to merge main in, want %d", n, asked)
	}
	if n, _, _ := h.calls(how + at); n != 1 || h.reads["scan"] != 1 {
		t.Errorf("%d merges of the resolved head and %d scans of its merges, want one of each", n, h.reads["scan"])
	}
}

// TestMovedMergeBaseWatch: the head GitHub made by merging main in is no new work, so watch says neither
// that its checks finished nor that its PR opened, and notes no red head of it for the ladder, and polls
// on; its conflict and a builder's later push are said as for any head. If watch stopped reading
// events.tsv's base-merged lines, each of merge's rounds would wake a conductor: this goes red.
func TestMovedMergeBaseWatch(t *testing.T) {
	h3, h4 := movedMergeBaseH3, movedMergeBaseH4
	for _, tc := range []struct {
		name, head, mergeable, ladder string
		args                          []string
		want                          string // what it prints before it exits 0; "" when it polls on
	}{
		{name: "checks finished on a base-merged head", head: h3, args: []string{"r"}},
		{name: "a conductor's watch on a base-merged head, with a ladder", head: h3, ladder: "escalate_ladder = sonnet,opus", args: []string{"--epic", "e"}},
		{name: "a base-merged head that conflicts", head: h3, mergeable: "CONFLICTING", args: []string{"r"}, want: "o/r #7 story/s CONFLICTS with its base\n"},
		{name: "a builder's later push", head: h4, args: []string{"r"}, want: "o/r #7 story/s checks finished on 4444444\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newMovedMergeBaseHub(t, movedMergeBaseRoot(t))
			h.config(tc.ladder)
			h.story("docs", "s", movedMergeBaseURL, "kind: code", "epic: e", "repo: r")
			droppedCmdTestWrite(t, h.proj, "docs/epics/e.md", "---\nstatus: active\n---\n")
			droppedCmdTestWrite(t, h.proj, ".swarm/events.tsv", "2026-10-28T00:00:00Z\tmerge\ts\t-\t"+movedMergeBaseFrom(h3, movedMergeBaseH1)+"\n")
			refsGit(t, h.root, "init", "-q", "r")
			refsGit(t, filepath.Join(h.root, "r"), "remote", "add", "origin", "https://github.com/o/r")
			h.answers["list"] = fmt.Sprintf("7 %s story/s %d", tc.head, time.Now().Unix())
			if tc.mergeable != "" {
				h.answers["mergeable"] = tc.mergeable
			}
			h.hang, h.hangAt = "list", 3 // by the third poll two whole ones have said nothing
			got := h.watch(append([]string{"watch"}, tc.args...)...)
			if got != tc.want {
				t.Errorf("watch printed %q, want %q (\"\" is polling on)", got, tc.want)
			}
			if notes, err := os.ReadFile(filepath.Join(h.proj, ".swarm/red-heads.tsv")); err == nil && strings.Contains(string(notes), h3) {
				t.Errorf("the ladder's red heads hold the base-merged one: %s", notes)
			}
		})
	}
}

// watch runs watch and gives what it prints on stdout: until it exits 0, or until its poll hangs (hang), when it is
// stopped. Any other end fails the test.
func (h *movedMergeBaseHub) watch(args ...string) string {
	h.t.Helper()
	cmd := h.command([]string{"SWARM_SLEEP_SCALE=0.002"}, args...)
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Start(); err != nil {
		h.t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			h.t.Errorf("watch: %v\n%s", err, errs.String())
		}
	case <-h.hung:
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			h.t.Error(err)
		}
		h.t.Logf("watch stopped: %v", <-done)
	case <-time.After(2 * time.Minute):
		_ = cmd.Process.Kill()
		h.t.Logf("watch stopped: %v", <-done)
		h.t.Errorf("watch neither ended nor polled three times in 2 minutes: %s%s", out.String(), errs.String())
	}
	return out.String()
}
