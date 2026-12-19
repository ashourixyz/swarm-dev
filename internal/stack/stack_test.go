package stack

// Each case runs Start and Brief over a fixture of its own: a project cloned from a local bare origin
// with real git, and each parent's PR read answered from the case. What it printed, the event it
// recorded and what the fixture holds after are checked against testdata/recorded.json, which
// TestStackRecord wrote from bash's stack_start and stack_brief over the same fixtures, with the same
// answers from a binary_run stub.

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// stackTestRecordFile holds what bash did in each case, recorded with -stack-record.
const stackTestRecordFile = "testdata/recorded.json"

// stackTestRecordFrom, when set, names the repo root of a tree whose bin/lib/build.sh still has
// stack_start: TestStackRecord then runs it over each case's fixture and writes stackTestRecordFile.
var stackTestRecordFrom = flag.String("stack-record", "", "record "+stackTestRecordFile+" from this repo root's bin/lib/build.sh")

const (
	stackTestChild   = "child"
	stackTestBase    = "main"
	stackTestRootTag = "<root>"
	stackTestBound   = time.Minute
	stackTestPR      = "https://github.com/o/svc/pull/"
)

// stackTestAnswer is what the PR read gives one parent: its open PR and branch, none (no open PR), or
// an error's text.
type stackTestAnswer struct {
	url, branch, err string
	none             bool
}

// stackTestPRs is each parent's PR number, whose PR is on story/<p> unless a case answers otherwise.
var stackTestPRs = map[string]string{"a": "1", "b": "2", "c": "3", "d": "4", "e": "5"}

// stackTestCase is one start: its parents, the answers that differ from a parent's PR on story/<p>,
// sign_commits, and whether story/child is there already.
type stackTestCase struct {
	name        string
	parents     []string
	answers     map[string]stackTestAnswer
	sign        bool
	branchThere bool
}

// The fixture's parents: a and d add a file each, b and c change x.txt each their own way, a2 is a's
// newer PR on story/a-v2, and e has no history in common with main.
var stackTestCases = []stackTestCase{
	{name: "two parents merged", parents: []string{"a", "b"}},
	{name: "one left out on a conflict", parents: []string{"a", "b", "c", "d"}},
	{name: "a merge failing with no conflict", parents: []string{"a", "e"}},
	{name: "a parent with no open PR", parents: []string{"a", "b"}, answers: map[string]stackTestAnswer{"b": {none: true}}},
	{name: "a parent whose PRs cannot be told apart", parents: []string{"a", "b"},
		answers: map[string]stackTestAnswer{"b": {err: "b's open PRs " + stackTestPR + "2 and " + stackTestPR + "7 were opened in the same second, so which is current cannot be told"}}},
	{name: "a branch git cannot fetch", parents: []string{"a", "b"}, answers: map[string]stackTestAnswer{"b": {url: stackTestPR + "2", branch: "story/gone"}}},
	{name: "sign_commits on", parents: []string{"a", "b"}, sign: true},
	{name: "the parent's open PR on another branch", parents: []string{"a", "b"}, answers: map[string]stackTestAnswer{"a": {url: stackTestPR + "9", branch: "story/a-v2"}}},
	{name: "story/child there already", parents: []string{"a", "b"}, branchThere: true},
}

// answer is what the PR read gives parent p.
func (c stackTestCase) answer(p string) stackTestAnswer {
	if a, ok := c.answers[p]; ok {
		return a
	}
	return stackTestAnswer{url: stackTestPR + stackTestPRs[p], branch: stackBranch + p}
}

// stackTestDriver runs stack_start and stack_brief from $1's bin/lib/build.sh over the fixture at $2,
// with sign_commits $3 and the parents $4, as build_story does under set -e. Its stubs write what
// set_status, record_event, die and binary_run's _stack-allow set were given to $2/out, what reached
// stderr to $2/err, and answer
// binary_run's _reader parent-branch from $2/parents/<p>, as the binary's form answers: the PR and its
// branch, nothing for no open PR, or one line on stderr.
const stackTestDriver = `home="$1" dir="$2" out="$2/out"
(
  set -euo pipefail
  source "${home}/bin/lib/build.sh"
  CFG_sign_commits="$3"
  binary_run() {
    local kind rest
    case "$1 $2" in
      "_reader parent-branch")
        read -r kind rest < "${dir}/parents/$4"
        case "${kind}" in
          ok) echo "${rest}" ;;
          none) return 1 ;;
          *) echo "swarm: _reader parent-branch: ${rest}" >&2; return 1 ;;
        esac ;;
      "_stack-allow set") shift 2; echo "allow: $*" >> "${out}" ;;
      *) return 9 ;;
    esac
  }
  set_status() { echo "status: $2" >> "${out}"; }
  record_event() { echo "event: $*" >> "${out}"; }
  die() { echo "die: $*" >> "${out}"; exit 1; }
  stack_start "${dir}/child.md" "${dir}/svc" "${dir}/svc-wt/child" "$4"
  {
    echo "prs: ${STACK_PRS}"; echo "merged: ${STACK_MERGED}"
    while IFS= read -r l; do [[ -z "${l}" ]] || echo "left: ${l}"; done <<< "${STACK_LEFT}"
    echo "on: ${STACK_ON}"; stack_brief main
  } >> "${out}"
) 2> "${dir}/err"
echo "exit: $?" >> "${out}"
`

// stackTestRecorded is the recording: which bash made it, and each case's lines.
type stackTestRecorded struct {
	Recorded string              `json:"recorded"`
	Cases    map[string][]string `json:"cases"`
}

func TestStackRecord(t *testing.T) {
	if *stackTestRecordFrom == "" {
		t.Skip("set -stack-record <repo root> to record " + stackTestRecordFile)
	}
	home, err := filepath.Abs(*stackTestRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	rec := stackTestRecorded{Cases: map[string][]string{}}
	for _, c := range stackTestCases {
		dir := stackTestFixture(t, c)
		for _, p := range c.parents {
			a, line := c.answer(p), "ok "
			switch {
			case a.none:
				line = "none"
			case a.err != "":
				line = "err " + a.err
			default:
				line += a.url + " " + a.branch
			}
			stackTestWrite(t, filepath.Join(dir, "parents", p), line+"\n")
		}
		sign := "false"
		if c.sign {
			sign = "true"
		}
		stackTestRun(t, "", "bash", "-c", stackTestDriver, "_", home, dir, sign, strings.Join(c.parents, " "))
		out, err := os.ReadFile(filepath.Join(dir, "out"))
		if err != nil {
			t.Fatal(err)
		}
		lines := stackTestLines(dir, string(out))
		stderr, err := os.ReadFile(filepath.Join(dir, "err"))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range stackTestLines(dir, string(stderr)) {
			lines = append(lines, "stderr: "+l)
		}
		rec.Cases[c.name] = append(lines, stackTestState(t, dir)...)
	}
	version := stackTestRun(t, "", "bash", "-c", `echo "${BASH_VERSION}"`)
	rec.Recorded = "bash " + strings.TrimSpace(version) + "'s stack_start and stack_brief from bin/lib/build.sh, over TestStackRecord's fixtures"
	data, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	stackTestWrite(t, stackTestRecordFile, string(data)+"\n")
}

// TestStartMatchesTheBash catches a Start or Brief that does what stack_start and stack_brief did not:
// a worktree that tracks its parent's branch, a conflicted merge left in place, a failed merge that
// leaves its worktree or branch, a parent with no PR that is not sent back to blocked, an unsigned
// merge under sign_commits, or a start on story/<p> when the parent's open PR is on another branch.
func TestStartMatchesTheBash(t *testing.T) {
	data, err := os.ReadFile(stackTestRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec stackTestRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	for _, c := range stackTestCases {
		t.Run(c.name, func(t *testing.T) {
			want, ok := rec.Cases[c.name]
			if !ok {
				t.Fatalf("%s has no recorded case %q: record it again with -stack-record", stackTestRecordFile, c.name)
			}
			dir := stackTestFixture(t, c)
			got := append(stackTestStart(t, c, dir), stackTestState(t, dir)...)
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("Start gave\n%s\nwant (bash)\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// stackTestStart runs Start and Brief as the driver runs the bash, and gives the same lines.
func stackTestStart(t *testing.T, c stackTestCase, dir string) []string {
	t.Helper()
	project := filepath.Join(dir, "project")
	d := Deps{
		Repo: git.Repo{},
		Parent: func(src, p string) (unblock.Parent, error) {
			if src != filepath.Join(dir, "svc") {
				t.Errorf("the PR read of %s ran in %s", p, src)
			}
			a := c.answer(p)
			switch {
			case a.none:
				return unblock.Parent{}, unblock.ErrNoOpenPR
			case a.err != "":
				return unblock.Parent{}, errors.New(a.err)
			}
			return unblock.Parent{URL: a.url, Branch: a.branch}, nil
		},
		Events:     events.New(store.Files{}, project, project, io.Discard),
		Now:        func() time.Time { return time.Unix(0, 0) },
		NetBound:   stackTestBound,
		LocalBound: stackTestBound,
		Sign:       c.sign,
	}
	s, err := d.Start(stackTestChild, filepath.Join(dir, "svc"), filepath.Join(dir, "svc-wt", stackTestChild), c.parents)
	var out []string
	var r Refusal
	if errors.As(err, &r) {
		if r.Blocked {
			out = append(out, "status: blocked")
		}
		if r.Text != "" {
			out = append(out, "die: "+r.Text)
		}
		out = append(out, "exit: "+strconv.Itoa(r.Code))
		for _, l := range stackTestLines(dir, r.Stderr) {
			out = append(out, "stderr: "+l)
		}
		return out
	}
	if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(project, events.LogFile))
	for _, l := range stackTestLines(dir, string(log)) {
		cols := strings.Split(l, "\t")
		out = append(out, "event: "+cols[1]+" "+cols[2]+" "+cols[4])
	}
	out = append(out, "allow: "+stackTestChild+" "+strings.Join(s.Branches, " "),
		"prs: "+strings.Join(s.PRs, " "), "merged: "+strings.Join(s.Merged, " "))
	for _, l := range s.Left {
		out = append(out, "left: "+l)
	}
	out = append(out, "on: "+s.On())
	return append(append(out, stackTestLines(dir, s.Brief(stackTestBase))...), "exit: 0")
}

// stackTestFixture is a case's fixture: origin, a bare repo whose main has base.txt and x.txt and
// whose story/<p> branches are the parents above, and svc, a clone of origin's main alone with
// origin's usual fetch refspec, so Start's fetch is what brings each parent's branch. With sign, svc
// signs with a throwaway SSH key, and only a merge with -S is signed.
func stackTestFixture(t *testing.T, c stackTestCase) string {
	t.Helper()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"} {
		t.Setenv(k, v)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(dir, "seed")
	stackTestRun(t, "", "git", "init", "-q", "-b", stackTestBase, seed)
	stackTestCommit(t, seed, "base", "base.txt", "base\n", "x.txt", "x\n")
	for _, b := range []struct{ name, file, body string }{
		{"a", "a.txt", "a\n"}, {"b", "x.txt", "x b\n"}, {"c", "x.txt", "x c\n"}, {"d", "d.txt", "d\n"}, {"a-v2", "a2.txt", "a2\n"},
	} {
		stackTestRun(t, seed, "git", "checkout", "-q", "-b", stackBranch+b.name, stackTestBase)
		stackTestCommit(t, seed, b.name, b.file, b.body)
	}
	stackTestRun(t, seed, "git", "checkout", "-q", "--orphan", "story/e")
	stackTestRun(t, seed, "git", "rm", "-rqf", ".")
	stackTestCommit(t, seed, "e", "e.txt", "e\n")
	origin := filepath.Join(dir, "origin.git")
	stackTestRun(t, "", "git", "clone", "-q", "--bare", seed, origin)
	svc := filepath.Join(dir, "svc")
	stackTestRun(t, "", "git", "clone", "-q", "--single-branch", "-b", stackTestBase, origin, svc)
	stackTestRun(t, svc, "git", "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	if c.branchThere {
		stackTestRun(t, svc, "git", "branch", stackBranch+stackTestChild)
	}
	if c.sign {
		key := filepath.Join(dir, "signkey")
		stackTestRun(t, "", "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "stack-test", "-f", key)
		stackTestRun(t, svc, "git", "config", "gpg.format", "ssh")
		stackTestRun(t, svc, "git", "config", "user.signingkey", key)
	}
	if err := os.MkdirAll(filepath.Join(dir, "parents"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// stackTestState is what the fixture holds after the start: whether the worktree and branch are
// there, the branch's upstream, and in the worktree its files, its first-parent subjects, whether HEAD is
// signed, and whether a merge is left in progress or anything uncommitted.
func stackTestState(t *testing.T, dir string) []string {
	t.Helper()
	svc, wt := filepath.Join(dir, "svc"), filepath.Join(dir, "svc-wt", stackTestChild)
	branch := strings.TrimSpace(stackTestRun(t, svc, "git", "for-each-ref",
		"--format=%(refname:short), upstream %(if)%(upstream)%(then)%(upstream:short)%(else)none%(end)", "refs/heads/"+stackBranch+stackTestChild))
	out := []string{"branch: " + stackTestOr(branch, "none")}
	if _, err := os.Stat(wt); err != nil {
		return append(out, "worktree: none")
	}
	head := stackTestRun(t, wt, "git", "cat-file", "commit", "HEAD")
	_, merging := stackTestTry(wt, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	return append(out,
		"files: "+strings.Join(strings.Fields(stackTestRun(t, wt, "git", "ls-files")), " "),
		"log: "+strings.Join(strings.Split(strings.TrimSpace(stackTestRun(t, wt, "git", "log", "--first-parent", "--format=%s")), "\n"), " | "),
		"signed: "+stackTestYes(strings.Contains(head, "\ngpgsig ")),
		"merging: "+stackTestYes(merging == nil),
		"uncommitted: "+stackTestOr(strings.TrimSpace(stackTestRun(t, wt, "git", "status", "--porcelain")), "none"))
}

// stackTestOr is s, or none for an empty s.
func stackTestOr(s, none string) string {
	if s == "" {
		return none
	}
	return s
}

// stackTestCommit writes each file and body pair in dir and commits them as subject.
func stackTestCommit(t *testing.T, dir, subject string, pairs ...string) {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		stackTestWrite(t, filepath.Join(dir, pairs[i]), pairs[i+1])
		stackTestRun(t, dir, "git", "add", pairs[i])
	}
	stackTestRun(t, dir, "git", "commit", "-q", "-m", subject)
}

// stackTestRun runs a program in dir (the test's own for "") and gives its stdout, failing the test
// when it fails.
func stackTestRun(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, ee.Stderr)
		}
		t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	return string(out)
}

// stackTestTry runs git in dir and gives its stdout and how it ended.
func stackTestTry(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}

// stackTestWrite writes body to path.
func stackTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stackTestLines is text a line each, with the fixture's folder as stackTestRootTag; none for no text.
func stackTestLines(dir, text string) []string {
	text = strings.TrimRight(strings.ReplaceAll(text, dir, stackTestRootTag), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// stackTestYes is yes or no.
func stackTestYes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
