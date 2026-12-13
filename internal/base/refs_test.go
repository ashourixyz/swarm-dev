package base

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// refsRecordFile holds what bash's ref_in and fetch_branch gave for each case below, and the git calls
// each made, recorded with -base-refs-record.
const refsRecordFile = "testdata/refs/recorded.json"

// refsRecordFrom, when set, names the repo root of a tree whose bin/lib/merge.sh still has ref_in and
// fetch_branch: TestRefsRecord then runs them over a git stub for each case and writes refsRecordFile.
// It is how that file was recorded while the bash was there, and how a release that still has the bash
// records it again once the bash is gone.
var refsRecordFrom = flag.String("base-refs-record", "", "record "+refsRecordFile+" from this repo root's bin/lib")

// refsRecordBound is how long the recording's bash may run.
const refsRecordBound = 30 * time.Second

// refsTestBranch and refsTestRef are what each case asks about.
const (
	refsTestBranch = "story/p"
	refsTestRef    = "origin/story/p"
)

// What a git run in a case does, as the stub acts it and as refsResult gives it to the Go. A number is
// that exit. refsKill is a run killed by SIGKILL. refsCutRun is a run cut at its bound, which bash's
// within ends with 142. refsNoGit is a git that does not start: no git on PATH.
const (
	refsKill   = "kill"
	refsCutRun = "142"
	refsNoGit  = "no git"
)

// refsKillCode is iface.GitResult's Code for a git SIGKILL ended: minus the signal.
const refsKillCode = -9

// refsCase is one run of ref_in or fetch_branch: what each git read does (by its subcommand; one not
// named exits 0).
type refsCase struct {
	name string
	git  map[string]string
}

// refsInCases are ref_in's: merge-base --is-ancestor's every kind of end.
var refsInCases = []refsCase{
	{"in the branch", map[string]string{"merge-base": "0"}},
	{"not in the branch", map[string]string{"merge-base": "1"}},
	{"a missing ref", map[string]string{"merge-base": "128"}},
	{"killed", map[string]string{"merge-base": refsKill}},
	{"cut at its bound", map[string]string{"merge-base": refsCutRun}},
	{"git does not start", map[string]string{"merge-base": refsNoGit}},
}

// refsFetchCases are fetch_branch's: the fetch's every kind of end, and after a failed one ls-remote's.
var refsFetchCases = []refsCase{
	{"fetched", map[string]string{"fetch": "0"}},
	{"origin has no such branch", map[string]string{"fetch": "128", "ls-remote": "2"}},
	{"ls-remote fails", map[string]string{"fetch": "128", "ls-remote": "128"}},
	{"origin has the branch, but it will not fetch", map[string]string{"fetch": "1", "ls-remote": "0"}},
	{"ls-remote killed", map[string]string{"fetch": "128", "ls-remote": refsKill}},
	{"ls-remote cut at its bound", map[string]string{"fetch": "128", "ls-remote": refsCutRun}},
	{"a killed fetch asks ls-remote", map[string]string{"fetch": refsKill, "ls-remote": "2"}},
	{"a cut fetch asks ls-remote", map[string]string{"fetch": refsCutRun, "ls-remote": "2"}},
	{"git does not start", map[string]string{"fetch": refsNoGit, "ls-remote": refsNoGit}},
}

// refsStub is the git the recording puts on PATH: it logs its arguments past -C <dir>, then ends as
// REFS_<subcommand> says.
const refsStub = `#!/bin/bash
shift 2
echo "$*" >> "${REFS_LOG}"
case "$1" in
  fetch) o="${REFS_FETCH:-0}" ;;
  ls-remote) o="${REFS_LS_REMOTE:-0}" ;;
  merge-base) o="${REFS_MERGE_BASE:-0}" ;;
  *) o=0 ;;
esac
[[ "${o}" != kill ]] || kill -KILL $$
exit "${o}"
`

// refsDriver runs one bash function from $1's bin/lib/merge.sh with PATH set to $2 and the rest of its
// arguments, and prints its status. merge.sh sourced alone warns of the frame it lacks, so its stderr
// is dropped.
const refsDriver = `source "$1/bin/lib/merge.sh" 2>/dev/null
declare -F ref_in fetch_branch > /dev/null || exit 8
PATH="$2"
rc=0; "${@:3}" || rc=$?
echo "${rc}"
`

// refsRecorded is the recording: which bash made it, and each case's status and git calls.
type refsRecorded struct {
	Recorded string             `json:"recorded"`
	RefIn    []refsRecordedCase `json:"ref_in"`
	Fetch    []refsRecordedCase `json:"fetch_branch"`
}

type refsRecordedCase struct {
	Name  string   `json:"name"`
	RC    int      `json:"rc"`
	Calls []string `json:"calls"`
}

func TestRefsRecord(t *testing.T) {
	if *refsRecordFrom == "" {
		t.Skip("set -base-refs-record <repo root> to record " + refsRecordFile)
	}
	root, err := filepath.Abs(*refsRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	rec := refsRecorded{
		RefIn: refsRecordAll(t, root, refsInCases, "ref_in", testDir, refsTestRef, refsTestBranch),
		Fetch: refsRecordAll(t, root, refsFetchCases, "fetch_branch", testDir, refsTestBranch),
	}
	version, _ := refsBash(t, nil, `echo "${BASH_VERSION}"`)
	rec.Recorded = "bash " + strings.TrimSpace(version) + "'s ref_in and fetch_branch from bin/lib/merge.sh, over the git stub TestRefsRecord writes"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(refsRecordFile, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// refsRecordAll runs the bash function over each case's stub, and gives what it returned and the git
// calls it made.
func refsRecordAll(t *testing.T, root string, cases []refsCase, call ...string) []refsRecordedCase {
	t.Helper()
	var got []refsRecordedCase
	for _, c := range cases {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if c.git["fetch"] != refsNoGit && c.git["merge-base"] != refsNoGit {
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(refsStub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		log := filepath.Join(dir, "log")
		env := []string{"REFS_LOG=" + log, "REFS_FETCH=" + c.git["fetch"],
			"REFS_LS_REMOTE=" + c.git["ls-remote"], "REFS_MERGE_BASE=" + c.git["merge-base"]}
		out, _ := refsBash(t, env, refsDriver, append([]string{root, bin}, call...)...)
		rc, err := strconv.Atoi(strings.TrimSpace(out))
		if err != nil {
			t.Fatalf("%s: the driver printed %q", c.name, out)
		}
		calls := []string{}
		if b, err := os.ReadFile(log); err == nil {
			calls = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		}
		got = append(got, refsRecordedCase{Name: c.name, RC: rc, Calls: calls})
	}
	return got
}

// refsBash runs script under bash with args and env added to the test's own, and gives its stdout and
// stderr. Only a bash that does not start or exits non-zero fails the test: a killed child's job line
// lands on stderr.
func refsBash(t *testing.T, env []string, script string, args ...string) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), refsRecordBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", append([]string{"-c", script, "bash"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v, stderr %q", err, stderr.String())
	}
	return stdout.String(), stderr.String()
}

// refsLoad reads the recording, failing when it lacks a case below or holds one they no longer have.
func refsLoad(t *testing.T) refsRecorded {
	t.Helper()
	data, err := os.ReadFile(refsRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec refsRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	for _, set := range []struct {
		cases []refsCase
		got   []refsRecordedCase
	}{{refsInCases, rec.RefIn}, {refsFetchCases, rec.Fetch}} {
		var want, got []string
		for _, c := range set.cases {
			want = append(want, c.name)
		}
		for _, c := range set.got {
			got = append(got, c.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s holds cases %q; want %q: record it again", refsRecordFile, got, want)
		}
	}
	return rec
}

// refsRepo is a Repo double: it answers each git call by its subcommand from git, as the stub acts
// it, and logs each call's arguments, bound and env. A git that does not start logs nothing, as the
// recording's stub, never run, logged nothing.
type refsRepo struct {
	git    map[string]string
	calls  []string
	bounds []time.Duration
	envs   [][]string
	dirs   []string
}

func (r *refsRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	got, err := refsResult(r.git[call.Args[0]])
	if err != nil {
		return got, err
	}
	r.calls = append(r.calls, strings.Join(call.Args, " "))
	r.bounds = append(r.bounds, call.Bound)
	r.envs = append(r.envs, call.Env)
	r.dirs = append(r.dirs, call.Dir)
	return got, nil
}
func (*refsRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (*refsRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (*refsRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// refsResult is the GitResult (or start error) the real Repo gives for a git that ends as how says.
func refsResult(how string) (iface.GitResult, error) {
	switch how {
	case "":
		return iface.GitResult{}, nil
	case refsKill:
		return iface.GitResult{Code: refsKillCode}, nil
	case refsCutRun:
		return iface.GitResult{Code: refsKillCode, TimedOut: true}, nil
	case refsNoGit:
		return iface.GitResult{}, errors.New(`exec: "git": executable file not found in $PATH`)
	}
	code, err := strconv.Atoi(how)
	if err != nil {
		panic("refs test: bad git outcome " + how)
	}
	return iface.GitResult{Code: code}, nil
}

// refsTime is a Reads whose Bound gives each of lefts in turn (false once they run out, or for a
// non-positive one), and whose Cut logs each name to cut.
func refsTime(cut *[]string, lefts ...time.Duration) Reads {
	return Reads{
		Bound: func() (time.Duration, bool) {
			if len(lefts) == 0 {
				return 0, false
			}
			d := lefts[0]
			lefts = lefts[1:]
			return d, d > 0
		},
		Cut: func(read string) { *cut = append(*cut, read) },
	}
}

// If RefIn read a missing ref (exit 128) as not in the branch, read a kill (a Code below 0) as an exit
// at or below 1 as a literal (( rc <= 1 )) would, took a cut run or a git that did not start for an
// answer, or asked git anything but bash's merge-base, a row goes red against what bash gave.
func TestRefInRecorded(t *testing.T) {
	rec := refsLoad(t)
	for i, c := range refsInCases {
		want := rec.RefIn[i]
		repo := &refsRepo{git: c.git}
		got := Refs{Repo: repo, Dir: testDir}.RefIn(refsTestRef, refsTestBranch, RefReadWait)
		if got != want.RC || !slices.Equal(repo.calls, want.Calls) {
			t.Errorf("%s: RefIn gave %d with calls %q; bash gave %d with %q", c.name, got, repo.calls, want.RC, want.Calls)
		}
	}
}

// If FetchBranch read ls-remote's exit 128, a cut or a kill as origin having no such branch, stopped
// after a fetch that was cut or killed while time was left, or ran git differently from bash, a row
// goes red against what bash gave.
func TestFetchBranchRecorded(t *testing.T) {
	rec := refsLoad(t)
	for i, c := range refsFetchCases {
		want := rec.Fetch[i]
		repo := &refsRepo{git: c.git}
		var cut []string
		got := Refs{Repo: repo, Dir: testDir}.FetchBranch(refsTestBranch, refsTime(&cut, time.Minute, time.Minute))
		if got != want.RC || !slices.Equal(repo.calls, want.Calls) {
			t.Errorf("%s: FetchBranch gave %d with calls %q; bash gave %d with %q", c.name, got, repo.calls, want.RC, want.Calls)
		}
	}
}

// If a read started with no time left, a second read reused the first read's bound instead of asking
// Bound again, a read cut or never started went unnamed to Cut, a read that ran to its end was named,
// or a nil Cut panicked, a row goes red.
func TestFetchBranchBounds(t *testing.T) {
	failedFetch := map[string]string{"fetch": "128", "ls-remote": "2"}
	for _, tc := range []struct {
		name   string
		git    map[string]string
		lefts  []time.Duration
		want   int
		bounds []time.Duration
		cut    []string
	}{
		{"no time after the fetch: no ls-remote", failedFetch, []time.Duration{5 * time.Second}, FetchFailed,
			[]time.Duration{5 * time.Second}, []string{ReadLsRemote}},
		{"no time at all: neither read starts", failedFetch, nil, FetchFailed, nil, []string{ReadFetch, ReadLsRemote}},
		{"a bound that counts down: ls-remote gets what is left", failedFetch,
			[]time.Duration{10 * time.Second, 4 * time.Second}, FetchNoBranch, []time.Duration{10 * time.Second, 4 * time.Second}, nil},
		{"a fetch cut while time is left asks ls-remote", map[string]string{"fetch": refsCutRun, "ls-remote": "2"},
			[]time.Duration{10 * time.Second, 3 * time.Second}, FetchNoBranch, []time.Duration{10 * time.Second, 3 * time.Second}, []string{ReadFetch}},
		{"ls-remote cut", map[string]string{"fetch": "128", "ls-remote": refsCutRun},
			[]time.Duration{10 * time.Second, 3 * time.Second}, FetchFailed, []time.Duration{10 * time.Second, 3 * time.Second}, []string{ReadLsRemote}},
		{"a fetch that lands asks nothing more", map[string]string{"fetch": "0"},
			[]time.Duration{10 * time.Second, 3 * time.Second}, FetchOK, []time.Duration{10 * time.Second}, nil},
	} {
		repo := &refsRepo{git: tc.git}
		var cut []string
		got := Refs{Repo: repo, Dir: testDir}.FetchBranch(refsTestBranch, refsTime(&cut, tc.lefts...))
		if got != tc.want || !slices.Equal(repo.bounds, tc.bounds) || !slices.Equal(cut, tc.cut) {
			t.Errorf("%s: gave %d, bounds %v, cut %q; want %d, %v, %q", tc.name, got, repo.bounds, cut, tc.want, tc.bounds, tc.cut)
		}
	}
	reads := refsTime(new([]string))
	reads.Cut = nil
	if got := (Refs{Repo: &refsRepo{}, Dir: testDir}).FetchBranch(refsTestBranch, reads); got != FetchFailed {
		t.Errorf("no time and no Cut: gave %d, want %d", got, FetchFailed)
	}
}

// If RefIn or FetchBranch dropped the caller's env, ran git in another folder, or RefIn ran under
// another bound than its caller's, this goes red.
func TestRefsEnv(t *testing.T) {
	env := []string{"GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"}
	repo := &refsRepo{git: map[string]string{"fetch": "128", "ls-remote": "2"}}
	refs := Refs{Repo: repo, Dir: testDir, Env: env}
	refs.RefIn(refsTestRef, refsTestBranch, 7*time.Second)
	refs.FetchBranch(refsTestBranch, refsTime(new([]string), time.Minute, time.Minute))
	if len(repo.envs) != 3 {
		t.Fatalf("calls %q; want merge-base, fetch and ls-remote", repo.calls)
	}
	for i, got := range repo.envs {
		if !slices.Equal(got, env) || repo.dirs[i] != testDir {
			t.Errorf("call %q ran in %q with env %q; want %q with %q", repo.calls[i], repo.dirs[i], got, testDir, env)
		}
	}
	if repo.bounds[0] != 7*time.Second {
		t.Errorf("RefIn ran under %v; want its caller's 7s", repo.bounds[0])
	}
}
