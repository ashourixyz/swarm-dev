package epicguard

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixtures: cases.json holds each case's git, worktree, stub gh answers and reader calls, written
// by hand; expected.json holds what bash's board_read and merge_read answered on each, which the
// -reader-record run writes from stageBashTag's bin/.
const (
	readerCasesJSON    = "testdata/reader/cases.json"
	readerExpectedJSON = "testdata/reader/expected.json"
	readerDefaultBase  = "main"
	readerGHRepo       = "o/r"
	readerPRNumber     = "7"
	readerHeadSHA      = "0123456789abcdef0123456789abcdef01234567"
	readerWaitSeconds  = 10
	readerGitlinkSHA   = "1111111111111111111111111111111111111111"
	readerTestBound    = time.Minute
	readerNoRemote     = "./no-such-remote"
	readerKindBoard    = "board"
	readerKindMerge    = "merge"
	// How a call ended: the bash reader's exit 0, 1 (absent, from base and head only) or any other.
	readerOK     = "ok"
	readerAbsent = "absent"
	readerFail   = "fail"
)

// readerRecord makes TestReaderCases run the bash on each case first and write expected.json from it.
// Run it only to add a case, and read the diff:
// go test ./internal/epicguard/ -run TestReaderCases -reader-record
var readerRecord = flag.Bool("reader-record", false, "record expected.json from bash's board_read and merge_read")

// readerCase is one case. A board case has the base's files at origin/<base> (Tree, Gitlinks as
// submodule entries), the worktree's files (Worktree, Dirs, Links from a path to its target) and
// board_changes' lines (Changes). A merge case has the stub gh's answers (Gh, in order for each API
// path, the last one again after that), the --board route (Board) and the project's origin (Origin's
// branches, or NoOrigin for an origin that is no repository). Calls are "base <path>", "head
// <path>", "from <path>" and "ref", asked of one reader in order.
type readerCase struct {
	Name     string            `json:"name"`
	Why      string            `json:"why"`
	Kind     string            `json:"kind"`
	Base     string            `json:"base,omitempty"`
	Tree     map[string]string `json:"tree,omitempty"`
	Gitlinks []string          `json:"gitlinks,omitempty"`
	Worktree map[string]string `json:"worktree,omitempty"`
	Dirs     []string          `json:"dirs,omitempty"`
	Links    map[string]string `json:"links,omitempty"`
	Changes  string            `json:"changes,omitempty"`
	Board    bool              `json:"board,omitempty"`
	Gh       []readerGhAnswer  `json:"gh,omitempty"`
	Origin   []string          `json:"origin,omitempty"`
	NoOrigin bool              `json:"no_origin,omitempty"`
	Calls    []string          `json:"calls"`
}

// readerGhAnswer is one answer of the stub gh, to a run whose last argument is Path.
type readerGhAnswer struct {
	Path string `json:"path"`
	Out  string `json:"out,omitempty"`
	Err  string `json:"err,omitempty"`
	Exit int    `json:"exit,omitempty"`
}

// readerAnswer is one call's answer: how it ended, and its output, the bytes for base and head and
// the text a caller's $( ) keeps for from and ref.
type readerAnswer struct {
	Call string `json:"call"`
	End  string `json:"end"`
	Out  string `json:"out"`
}

// readerRun is a case's answers, and each run of the stub gh, its arguments in order.
type readerRun struct {
	Answers []readerAnswer `json:"answers"`
	Gh      []string       `json:"gh"`
}

// readerAPI is the four methods the guard reads a PR through.
type readerAPI interface {
	Base(path string) ([]byte, error)
	Head(path string) ([]byte, error)
	From(path string) (string, error)
	Ref() (string, error)
}

func (c readerCase) base() string {
	if c.Base == "" {
		return readerDefaultBase
	}
	return c.Base
}

// asks reports whether one of the case's calls is verb.
func (c readerCase) asks(verb string) bool {
	return slices.ContainsFunc(c.Calls, func(call string) bool { return strings.HasPrefix(call+" ", verb+" ") })
}

// readerReadCases reads cases.json, failing on an empty list, a name used twice or a kind it does
// not know.
func readerReadCases(t *testing.T) []readerCase {
	t.Helper()
	b, err := os.ReadFile(readerCasesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []readerCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", readerCasesJSON, err)
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		if c.Name == "" || seen[c.Name] || (c.Kind != readerKindBoard && c.Kind != readerKindMerge) {
			t.Fatalf("%s: case %q has no name, a name used twice or kind %q", readerCasesJSON, c.Name, c.Kind)
		}
		seen[c.Name] = true
	}
	if len(f.Cases) == 0 {
		t.Fatalf("%s has no cases", readerCasesJSON)
	}
	return f.Cases
}

// readerGit runs git in dir with stdin on its stdin, failing the test when git fails.
func readerGit(t *testing.T, dir, stdin string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), readerTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// readerWrite writes name under dir, making its folders.
func readerWrite(t *testing.T, dir, name, body string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readerImport commits files and gitlinks to ref in the repo at dir, with one fast-import.
func readerImport(t *testing.T, dir, ref string, files map[string]string, gitlinks []string) {
	t.Helper()
	var fi strings.Builder
	fmt.Fprintf(&fi, "commit %s\ncommitter t <t@example.com> 0 +0000\ndata 0\n", ref)
	for _, p := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&fi, "M 100644 inline %s\ndata %d\n%s\n", p, len(files[p]), files[p])
	}
	for _, p := range gitlinks {
		fmt.Fprintf(&fi, "M 160000 %s %s\n", readerGitlinkSHA, p)
	}
	readerGit(t, dir, fi.String(), "fast-import", "--quiet")
}

// readerStub is the stub gh: it logs its arguments to gh.log, and answers a run with the answer under
// gh/ for its last argument that it has not given yet, or the last one for it once all are given.
const readerStub = `#!/bin/bash
d="${0%/*}/.."
key="${!#}"
printf '%s\n' "$*" >> "${d}/gh.log"
seen=0; [[ ! -f "${d}/gh.keys" ]] || seen="$(grep -cxF -- "${key}" "${d}/gh.keys" || true)"
printf '%s\n' "${key}" >> "${d}/gh.keys"
pick=""; i=0
for r in "${d}"/gh/*/; do
  [[ "$(cat "${r}path")" == "${key}" ]] || continue
  pick="${r}"; [[ ${i} -lt ${seen} ]] || break; i=$((i + 1))
done
[[ -n "${pick}" ]] || { echo "gh stub: no answer for ${key}" >&2; exit 99; }
cat "${pick}out"; cat "${pick}err" >&2; exit "$(cat "${pick}exit")"
`

// readerSetup makes the case's folder d and puts the stub gh first on PATH: wt/ is a board case's
// worktree, a git repo with the base at refs/remotes/origin/main when a call reads the base; project/
// is a merge case's clone when a call asks ref, its origin origin.git/ beside it. Git starts only
// where a call reads it, as each start is slow on a loaded machine.
func readerSetup(t *testing.T, c readerCase) string {
	t.Helper()
	d := t.TempDir()
	readerWrite(t, d, "bin/gh", readerStub)
	if err := os.Chmod(filepath.Join(d, "bin", "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, a := range c.Gh {
		dir := filepath.Join("gh", fmt.Sprintf("%02d", i))
		readerWrite(t, d, filepath.Join(dir, "path"), a.Path)
		readerWrite(t, d, filepath.Join(dir, "out"), a.Out)
		readerWrite(t, d, filepath.Join(dir, "err"), a.Err)
		readerWrite(t, d, filepath.Join(dir, "exit"), strconv.Itoa(a.Exit))
	}
	t.Setenv("PATH", filepath.Join(d, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	if c.Kind == readerKindBoard {
		wt := filepath.Join(d, "wt")
		if err := os.MkdirAll(wt, 0o755); err != nil {
			t.Fatal(err)
		}
		if c.asks("base") {
			readerGit(t, d, "", "init", "-q", "--template=", "-b", "main", wt)
			readerImport(t, wt, "refs/remotes/origin/main", c.Tree, c.Gitlinks)
		}
		for p, body := range c.Worktree {
			readerWrite(t, wt, p, body)
		}
		for _, p := range c.Dirs {
			if err := os.MkdirAll(filepath.Join(wt, filepath.FromSlash(p)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for p, to := range c.Links {
			full := filepath.Join(wt, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(to, full); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	if !c.asks("ref") {
		return d
	}
	project, url := filepath.Join(d, "project"), readerNoRemote
	readerGit(t, d, "", "init", "-q", "--template=", "-b", "main", project)
	if !c.NoOrigin {
		url = "../origin.git"
		readerGit(t, d, "", "init", "-q", "--bare", "--template=", filepath.Join(d, "origin.git"))
		for _, b := range c.Origin {
			readerImport(t, filepath.Join(d, "origin.git"), "refs/heads/"+b, map[string]string{"f": b}, nil)
		}
	}
	readerGit(t, project, "", "remote", "add", "origin", url)
	return d
}

// readerGhLog is each run of the stub gh in d, its arguments.
func readerGhLog(t *testing.T, d string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d, "gh.log"))
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// readerAsk asks r one call and gives its answer, as the bash reader's exit and output read.
func readerAsk(r readerAPI, call string) readerAnswer {
	verb, path, _ := strings.Cut(call, " ")
	var out []byte
	var err error
	switch verb {
	case "base":
		out, err = r.Base(path)
	case "head":
		out, err = r.Head(path)
	case "from":
		var s string
		s, err = r.From(path)
		out = []byte(s)
	default:
		var s string
		if s, err = r.Ref(); err != nil {
			// merge_read ref prints why it failed.
			s = err.Error()
		}
		out = []byte(s)
	}
	a := readerAnswer{Call: call, End: readerOK, Out: string(out)}
	switch {
	case err == nil:
	case errors.Is(err, ErrReaderAbsent) && (verb == "base" || verb == "head"):
		a.End, a.Out = readerAbsent, ""
	default:
		a.End = readerFail
		if verb != "ref" {
			a.Out = ""
		}
	}
	return a
}

// readerGoRun runs the Go reader on the case's calls, over the real git, store and gh, the stub gh
// first on PATH.
func readerGoRun(t *testing.T, c readerCase) readerRun {
	t.Helper()
	d := readerSetup(t, c)
	var r readerAPI = BoardPRReader{Repo: git.Repo{}, Store: store.Files{}, Worktree: filepath.Join(d, "wt"),
		BaseBranch: c.base(), Changes: c.Changes}
	if c.Kind == readerKindMerge {
		r = &MergeReader{Host: gh.Host{}, Repo: git.Repo{}, ProjectDir: filepath.Join(d, "project"),
			GHRepo: readerGHRepo, PR: readerPRNumber, BaseBranch: c.base(), HeadSHA: readerHeadSHA,
			Board: c.Board, Wait: readerWaitSeconds}
	}
	run := readerRun{Answers: []readerAnswer{}}
	for _, call := range c.Calls {
		run.Answers = append(run.Answers, readerAsk(r, call))
	}
	run.Gh = readerGhLog(t, d)
	return run
}

// readerGitEnv makes every git the test starts, the reader's and the bash's too, read no user or
// system config, so no setting of this machine's can change a case.
func readerGitEnv(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// TestReaderCases goes red when the Go readers answer a case otherwise than bash's board_read and
// merge_read did: another end (ok, absent or failed), other bytes or text, or another run of gh, in
// order. So it catches a failed read taken for absent (a git error, a folder or a symlink to nothing
// at the head, a 404 at the head of a path the PR keeps, a file list that cannot be read), and absent
// taken for failed. It catches a rule dropped: the rename's R, the first rename wins, the gone list,
// the compare against the files API, each transient rule (read again, three reads, URL words out,
// any case, whole words), the kept list, the base quoted whole. Each case's git is real, made from
// cases.json, and its gh the stub, through the real adapters.
func TestReaderCases(t *testing.T) {
	readerGitEnv(t)
	cases := readerReadCases(t)
	if *readerRecord {
		readerRecordAll(t, cases)
	}
	b, err := os.ReadFile(readerExpectedJSON)
	if err != nil {
		t.Fatalf("%v; run go test ./internal/epicguard/ -run TestReaderCases -reader-record", err)
	}
	var expected map[string]readerRun
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("%s: %v", readerExpectedJSON, err)
	}
	if len(expected) != len(cases) {
		t.Errorf("%s has %d answers for %d cases", readerExpectedJSON, len(expected), len(cases))
	}
	for _, c := range cases {
		want, ok := expected[c.Name]
		if !ok {
			t.Errorf("%s: no recorded answer in %s", c.Name, readerExpectedJSON)
			continue
		}
		got := readerGoRun(t, c)
		if !slices.Equal(got.Answers, want.Answers) || !slices.Equal(got.Gh, want.Gh) {
			t.Errorf("%s (%s):\n got %q\n     gh %q\nwant %q\n     gh %q", c.Name, c.Why, got.Answers, got.Gh, want.Answers, want.Gh)
		}
	}
}

// readerRecorder sources merge.sh as swarm.sh does, with swarm.sh's json and lifecycle.sh's board_read
// (lifecycle.sh whole reads the config at its source), sets
// board_pr's and merge_pr's locals from the case's folder ($2), and asks <kind>_read each call after
// $3, writing call i's stdout to out.<i> and its exit status to rc.<i>.
const readerRecorder = `set -euo pipefail
root="$1"; d="$2"; kind="$3"; shift 3
die() { echo "swarm: $*" >&2; exit 1; }
eval "$(grep '^json() ' "${root}/bin/swarm.sh")"
PROJECT_DIR="${d}/project"
# shellcheck source=/dev/null
source "${root}/bin/lib/merge.sh"
eval "$(sed -n '/^board_read() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep '^BOARD_PR_LOCAL_WAIT=' "${root}/bin/lib/lifecycle.sh")"
wt="${d}/wt"; base="$(cat "${d}/base")"; changes="$(cat "${d}/changes")"
repo=o/r; n=7; head="$(cat "${d}/head")"; only="$(cat "${d}/only")"; flist="${d}/flist"; : > "${flist}"
SWARM_BASE_MOVED_WAIT="$(cat "${d}/wait")"; SWARM_MERGE_READ_WAIT=0
i=0
for c in "$@"; do
  rc=0
  if [[ "${c}" == *" "* ]]; then "${kind}_read" "${c%% *}" "${c#* }" > "${d}/out.${i}" || rc=$?
  else "${kind}_read" "${c}" > "${d}/out.${i}" || rc=$?; fi
  printf '%s' "${rc}" > "${d}/rc.${i}"
  i=$((i + 1))
done`

// readerBash runs the bash reader on one case and reads its answers as readerAsk gives the Go's.
func readerBash(t *testing.T, root string, c readerCase) readerRun {
	t.Helper()
	d := readerSetup(t, c)
	only := ""
	if c.Board {
		only = "--board"
	}
	for name, v := range map[string]string{"base": c.base(), "changes": c.Changes, "head": readerHeadSHA,
		"only": only, "wait": strconv.Itoa(readerWaitSeconds)} {
		readerWrite(t, d, name, v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), readerTestBound)
	defer cancel()
	args := append([]string{"-c", readerRecorder, "recorder", root, d, c.Kind}, c.Calls...)
	if out, err := exec.CommandContext(ctx, "bash", args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: the recorder failed: %v\n%s", c.Name, err, out)
	}
	run := readerRun{Answers: []readerAnswer{}}
	for i, call := range c.Calls {
		out, err := os.ReadFile(filepath.Join(d, "out."+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		rc, err := os.ReadFile(filepath.Join(d, "rc."+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		verb, _, _ := strings.Cut(call, " ")
		a := readerAnswer{Call: call, End: readerFail, Out: string(out)}
		if verb == "from" || verb == "ref" {
			a.Out = readerSubst(a.Out)
		}
		switch {
		case string(rc) == "0":
			a.End = readerOK
		case string(rc) == "1" && (verb == "base" || verb == "head"):
			a.End = readerAbsent
		}
		run.Answers = append(run.Answers, a)
	}
	run.Gh = readerGhLog(t, d)
	return run
}

// readerRecordAll runs the bash on every case and writes expected.json.
func readerRecordAll(t *testing.T, cases []readerCase) {
	t.Helper()
	root := stageBashRoot(t)
	expected := map[string]readerRun{}
	for _, c := range cases {
		expected[c.Name] = readerBash(t, root, c)
	}
	b, err := json.MarshalIndent(expected, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readerExpectedJSON, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readerFakeRepo answers every git run with res, and keeps the call.
type readerFakeRepo struct {
	iface.Repo
	res  iface.GitResult
	call iface.GitCall
}

func (f *readerFakeRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	f.call = call
	return f.res, nil
}

// A fetch that runs past Wait names it, as merge_read ref's line does, with no prompt for a
// credential and Wait as within bounds it, 1 second at least. If Ref drops GIT_TERMINAL_PROMPT=0, a
// fetch can wait on a password prompt; if it loses the floor, a Wait of 0 is a bound Repo.Run refuses:
// either goes red.
func TestReaderFetchBound(t *testing.T) {
	for _, tc := range []struct {
		wait  int
		bound time.Duration
	}{{7, 7 * time.Second}, {0, time.Second}} {
		repo := &readerFakeRepo{res: iface.GitResult{Code: -9, TimedOut: true}}
		r := &MergeReader{Repo: repo, ProjectDir: "/p", BaseBranch: "main", Wait: tc.wait}
		_, err := r.Ref()
		want := fmt.Sprintf("cannot fetch origin/main (the fetch timed out after %ds)", tc.wait)
		if err == nil || err.Error() != want {
			t.Errorf("Wait %d: Ref() error = %v; want %q", tc.wait, err, want)
		}
		if repo.call.Bound != tc.bound || !slices.Equal(repo.call.Env, []string{"GIT_TERMINAL_PROMPT=0"}) || repo.call.Dir != "/p" {
			t.Errorf("Wait %d: the fetch ran as %+v; want bound %s, no prompt, in /p", tc.wait, repo.call, tc.bound)
		}
	}
}

// readerHostFunc is a CodeHost that answers each run with its func.
type readerHostFunc func(ctx context.Context, args ...string) iface.GhResult

func (f readerHostFunc) Run(ctx context.Context, args ...string) iface.GhResult {
	return f(ctx, args...)
}

// The file list naps ReadWait before it reads again after a transient error, and never reads again
// a read the deadline cut short. If the nap goes, the reads come back to back; if a cut-short read
// is read again, the list runs past Wait: either goes red.
func TestReaderListNap(t *testing.T) {
	transient := iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad Gateway (HTTP 502)\n")}
	listed := iface.GhResult{Stdout: []byte(`{"files": [{"filename": "a.md", "status": "renamed", "previous_filename": "o.md"}]}`)}
	for _, tc := range []struct {
		name  string
		first iface.GhResult
		from  string
		end   string
		reads int
		naps  []time.Duration
	}{
		{"a transient error, then the list", transient, "o.md", readerOK, 2, []time.Duration{3 * time.Second}},
		{"a read cut short", iface.GhResult{Exit: -1, CutShort: true, Stderr: []byte("timeout\n")}, "", readerFail, 1, nil},
	} {
		reads := 0
		var naps []time.Duration
		r := &MergeReader{GHRepo: "o/r", PR: "7", BaseBranch: "main", HeadSHA: "h", Wait: 60, ReadWait: 3 * time.Second,
			Sleep: func(d time.Duration) { naps = append(naps, d) },
			Host: readerHostFunc(func(context.Context, ...string) iface.GhResult {
				reads++
				if reads == 1 {
					return tc.first
				}
				return listed
			})}
		a := readerAsk(r, "from a.md")
		if a.Out != tc.from || a.End != tc.end || reads != tc.reads || !slices.Equal(naps, tc.naps) {
			t.Errorf("%s: from a.md = %q (%s) after %d reads, naps %v; want %q (%s), %d reads, naps %v",
				tc.name, a.Out, a.End, reads, naps, tc.from, tc.end, tc.reads, tc.naps)
		}
	}
}

// readerFakeStore stats and lstats every path with statErr, and fails every read with readErr.
type readerFakeStore struct {
	iface.Store
	statErr, readErr error
}

func (f readerFakeStore) Stat(string) (fs.FileInfo, error)  { return nil, f.statErr }
func (f readerFakeStore) Lstat(string) (fs.FileInfo, error) { return nil, f.statErr }
func (f readerFakeStore) ReadFile(string) ([]byte, error)   { return nil, f.readErr }

// A head file that cannot be looked up or opened is a failed read, never absent: one behind a folder
// the reader may not enter, one that stats but the reader may not open, and one gone between the stat
// and the read, as cat failing exits 2 after [[ -e ]] passed. Only a lookup that finds nothing is
// absent. If Head reads a lookup or read error as absent, an epic it cannot read reads as deleted;
// if it reads not found as a failure, every new epic is refused: either goes red.
func TestReaderHeadUnreadable(t *testing.T) {
	pathErr := func(op string, cause error) error { return &fs.PathError{Op: op, Path: "/wt/x.md", Err: cause} }
	for _, tc := range []struct {
		name             string
		statErr, readErr error
		end              string
	}{
		{"a folder above it the reader may not enter", pathErr("lstat", fs.ErrPermission), nil, readerFail},
		{"a lookup that finds nothing", pathErr("lstat", fs.ErrNotExist), nil, readerAbsent},
		{"a file the reader may not open", nil, pathErr("open", fs.ErrPermission), readerFail},
		{"a file gone between the stat and the read", nil, pathErr("open", fs.ErrNotExist), readerFail},
	} {
		r := BoardPRReader{Store: readerFakeStore{statErr: tc.statErr, readErr: tc.readErr}, Worktree: "/wt"}
		if a := readerAsk(r, "head x.md"); a.End != tc.end {
			t.Errorf("%s: head x.md ended %s; want %s", tc.name, a.End, tc.end)
		}
	}
}

// The stage gate reads a reader's absent as its own: a board PR that deletes an epic passes the gate,
// which skips an epic the head does not have. If ErrReaderAbsent stops wrapping errStageAbsent,
// StageGate reads every missing epic as a failed read and refuses the PR, and this goes red.
func TestReaderStageGateAbsent(t *testing.T) {
	r := BoardPRReader{Store: store.Files{}, Worktree: t.TempDir(), BaseBranch: readerDefaultBase}
	g := StageGate{Reader: r, BoardRel: "board/"}
	if line, err := g.Check("board/epics/gone.md", ""); line != "" || err != nil {
		t.Errorf("StageGate.Check(board/epics/gone.md) = %q, %v; want no refusal and no error", line, err)
	}
}
