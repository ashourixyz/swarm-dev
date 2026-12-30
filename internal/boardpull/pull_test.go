package boardpull

// The Go runs each pull case over a fixture of its own: a project cloned from a local bare origin, an
// upstream clone that pushes the incoming commits, and the case's edits here; real git; and the key
// rules answering as bash's answered in the recording. Its error, stdout, events lines, HEAD, status
// and every file of the project after each run are checked against testdata/pull/recorded.json, which
// TestPullRecord wrote from bash's pull_board_repo over the same fixtures, keys_only, key_moves,
// keys_meet_base and board_story logging each answer they gave.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// pullRecordFile holds what bash did in each pull case, recorded with -boardpull-pull-record.
const pullRecordFile = "testdata/pull/recorded.json"

// pullRecordFrom, when set, names the repo root of a tree whose bin/lib/lifecycle.sh still has
// pull_board_repo: TestPullRecord then runs it over each case's fixture and writes pullRecordFile.
var pullRecordFrom = flag.String("boardpull-pull-record", "", "record "+pullRecordFile+" from this repo root's bin/swarm.sh")

const (
	pullTestNet    = time.Minute      // PULL_WAIT
	pullTestLocal  = 10 * time.Minute // PULL_LOCAL_WAIT
	pullTestShort  = 5 * time.Second  // the bound case's PULL_LOCAL_WAIT, past every local call but the hooked merge
	pullTestBash   = 5 * time.Minute  // one bash run, or the binary's build
	pullTestDate   = "2026-01-01T00:00:00Z"
	pullTestBase   = "main"
	pullTestEvents = ".swarm/events.tsv"
	// pullTestLastLine is bin/swarm.sh's last line, which the loader cuts so sourcing it runs nothing.
	pullTestLastLine = `main "$@"; exit`
	// pullTestAgentLists is the one file outside bin/ the bash frame reads as it is sourced.
	pullTestAgentLists = "internal/agentenv/lists.txt"
	pullTestStory      = "---\nstatus: ready\nepic: e\ndepends_on: []\n---\n\n# A\n\nbody\n"
)

// pullFx is one case's fixture: the project, its origin and the upstream clone that pushes to it.
type pullFx struct{ root, project, origin, up, board string }

// pullCase is one case: whether the board is at the project's root, whether its local git calls get
// the short bound, and its steps, each followed by one run of the pull.
type pullCase struct {
	name  string
	root  bool
	short bool
	steps []func(t *testing.T, f pullFx)
}

// pullAnswer is one call of a key rule bash made and what it gave.
type pullAnswer struct {
	Func, Path, Given, Out string
	RC                     int
}

// pullRun is what one run of the pull gave and left.
type pullRun struct {
	RC         int               `json:"rc"`
	Why        string            `json:"why"`
	Stdout     string            `json:"stdout"`
	Events     []string          `json:"events"`
	Head       string            `json:"head"`
	Status     string            `json:"status"`
	Files      map[string]string `json:"files"`
	BoardRel   string            `json:"board_rel"`
	BoardPaths []string          `json:"board_paths"`
	Answers    []pullAnswer      `json:"answers"`
}

// pullRecorded is pullRecordFile: what bash ran, and each case's runs by name.
type pullRecorded struct {
	Recorded string               `json:"recorded"`
	Cases    map[string][]pullRun `json:"cases"`
}

// pullStory is a.md with its status and depends_on as given.
func pullStory(status, deps string) string {
	return strings.Replace(strings.Replace(pullTestStory, "status: ready", "status: "+status, 1), "depends_on: []", "depends_on: "+deps, 1)
}

// pullStep writes each file in files, a path from the project's root to its text.
func pullStep(files map[string]string) func(*testing.T, pullFx) {
	return func(t *testing.T, f pullFx) { f.write(t, f.project, files) }
}

// pullPush is a step that commits files in the upstream clone and pushes them to origin.
func pullPush(files map[string]string) func(*testing.T, pullFx) {
	return func(t *testing.T, f pullFx) {
		f.write(t, f.up, files)
		pullGit(t, f.up, "add", "-A")
		pullGit(t, f.up, "commit", "-q", "-m", "upstream")
		pullGit(t, f.up, "push", "-q", "origin", pullTestBase)
	}
}

// pullBoth is a step of each of steps in turn.
func pullBoth(steps ...func(*testing.T, pullFx)) func(*testing.T, pullFx) {
	return func(t *testing.T, f pullFx) {
		for _, s := range steps {
			s(t, f)
		}
	}
}

func (f pullFx) write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		pullWrite(t, dir+"/"+strings.ReplaceAll(p, "<board>", f.board), text)
	}
}

// pullBody is a.md with another body.
var pullBody = strings.Replace(pullTestStory, "body", "a new body", 1)

// pullCases are pull_board_repo's ways through and each stop.
var pullCases = []pullCase{
	{name: "a fetch that fails", steps: []func(*testing.T, pullFx){func(t *testing.T, f pullFx) {
		pullGit(t, f.project, "remote", "set-url", "origin", f.root+"/missing.git")
	}}},
	{name: "nothing to pull", steps: []func(*testing.T, pullFx){pullStep(map[string]string{"<board>stories/a.md": pullBody})}},
	{name: "local commits", steps: []func(*testing.T, pullFx){pullBoth(pullPush(map[string]string{"README.md": "up\n"}),
		func(t *testing.T, f pullFx) {
			pullWrite(t, f.project+"/local.txt", "local\n")
			pullGit(t, f.project, "add", "-A")
			pullGit(t, f.project, "commit", "-q", "-m", "local")
		})}},
	{name: "a changed board file and a changed file outside the board", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody, "README.md": "up\n"}),
		pullStep(map[string]string{"<board>stories/a.md": pullBody + "mine\n", "README.md": "mine\n"}))}},
	{name: "the same stop twice and then another", steps: []func(*testing.T, pullFx){
		pullBoth(pullPush(map[string]string{"<board>stories/a.md": pullBody, "README.md": "up\n"}),
			pullStep(map[string]string{"<board>stories/a.md": pullBody + "mine\n"})),
		func(*testing.T, pullFx) {},
		pullStep(map[string]string{"README.md": "mine\n"}),
	}},
	{name: "a keys-only edit moved to state", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]")}))}},
	{name: "a keys-only edit whose upstream changes depends_on", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullStory("ready", "[b]")}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]")}))}},
	{name: "a dropped status", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullStory("blocked", "[]")}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]")}))}},
	{name: "an untracked board file with upstream's bytes removed", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/new.md": "new\n"}),
		pullStep(map[string]string{"<board>stories/new.md": "new\n"}))}},
	{name: "a merge git refuses, an untracked file with other bytes kept", steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody, "<board>stories/new.md": "new\n", "<board>stories/other.md": "theirs\n"}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]"), "<board>stories/new.md": "new\n",
			"<board>stories/other.md": "mine\n"}))}},
	{name: "a merge past its bound", short: true, steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody, "<board>stories/new.md": "new\n"}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]"), "<board>stories/new.md": "new\n"}),
		func(t *testing.T, f pullFx) {
			pullWrite(t, f.project+"/.git/hooks/post-merge", "#!/bin/sh\nsleep 30\n")
			if err := os.Chmod(f.project+"/.git/hooks/post-merge", 0o700); err != nil {
				t.Fatal(err)
			}
		})}},
	{name: "a board at the root", root: true, steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody, "README.md": "up\n"}),
		pullStep(map[string]string{"<board>stories/a.md": pullBody + "mine\n", "README.md": "mine\n"}))}},
	{name: "a keys-only edit moved to state on a board at the root", root: true, steps: []func(*testing.T, pullFx){pullBoth(
		pullPush(map[string]string{"<board>stories/a.md": pullBody}),
		pullStep(map[string]string{"<board>stories/a.md": pullStory("building", "[]")}))}},
}

// TestPull runs Pull over each case's fixture and checks each run against bash's.
func TestPull(t *testing.T) {
	b, err := os.ReadFile(pullRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec pullRecorded
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	pullGitEnv(t)
	for _, c := range pullCases {
		t.Run(c.name, func(t *testing.T) {
			want, ok := rec.Cases[c.name]
			if !ok || len(want) != len(c.steps) {
				t.Fatalf("%s has %d recorded runs for %d steps; record it again", pullRecordFile, len(want), len(c.steps))
			}
			f := pullBuild(t, c)
			for i, step := range c.steps {
				step(t, f)
				got := pullGo(t, f, c, want[i])
				if diff := pullDiff(want[i], got); diff != "" {
					t.Errorf("run %d: %s", i+1, diff)
				}
			}
		})
	}
}

// pullCutRepo is a git each of whose runs is cut at its bound, and keeps the calls it got.
type pullCutRepo struct {
	iface.Repo
	calls []iface.GitCall
}

func (r *pullCutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, call)
	return iface.GitResult{TimedOut: true}, nil
}

// TestPullFetchPastItsBound holds a fetch cut at its bound to ending the pull as one that failed, with no git
// after it, and the fetch to the network's bound: under a local call's it could hold reconcile's lock for longer.
func TestPullFetchPastItsBound(t *testing.T) {
	repo := &pullCutRepo{}
	err := Pull(PullIn{Repo: repo, Store: store.Files{}, Stdout: io.Discard, Stderr: io.Discard,
		NetBound: pullTestNet, LocalBound: pullTestLocal, Project: t.TempDir()})
	if err == nil || err.Error() != "cannot fetch; pull it by hand" {
		t.Errorf("Pull = %v; want that it cannot fetch", err)
	}
	if len(repo.calls) != 1 || repo.calls[0].Args[0] != "fetch" || repo.calls[0].Bound != pullTestNet {
		t.Errorf("git calls %+v; want the fetch alone, bound to %s", repo.calls, pullTestNet)
	}
}

// TestPullStopMovesNoKey holds a stop on one file to moving no other file's keys first: the story whose edit is
// only to swarm.sh's keys keeps it, with no state, so it reads as it did once the user has cleared the stop.
func TestPullStopMovesNoKey(t *testing.T) {
	pullGitEnv(t)
	f := pullBuild(t, pullCase{})
	const story = "docs/stories/a.md"
	edited := pullStory("building", "[]")
	pullPush(map[string]string{story: pullBody, "README.md": "up\n"})(t, f)
	pullStep(map[string]string{story: edited, "README.md": "mine\n"})(t, f)
	got := pullGo(t, f, pullCase{}, pullRun{BoardRel: f.board, Answers: []pullAnswer{{Func: "keys_only", Path: story},
		{Func: "keys_meet_base", Path: story, RC: 1}, {Func: "key_moves", Path: story, Given: "given"},
		{Func: "key_moves", Path: story, Out: "status\tbuilding\n"}, {Func: "board_story", Path: "README.md", RC: 1}}})
	if want := "files outside the board are changed here: README.md; "; got.RC != 1 || !strings.HasPrefix(got.Why, want) {
		t.Errorf("the pull gave %d, %q; want 1 and %q", got.RC, got.Why, want)
	}
	state, moved := got.Files[".swarm/board-state/stories/a"]
	if got.Files[story] != edited || moved || got.Stdout != "" {
		t.Errorf("the story is %q, its state %q, stdout %q; want its edit, no state and nothing said", got.Files[story], state, got.Stdout)
	}
}

// pullGo runs Pull over f, its key rules answering as want's, and gives what it did.
func pullGo(t *testing.T, f pullFx, c pullCase, want pullRun) pullRun {
	t.Helper()
	files := store.Files{}
	local := pullTestLocal
	if c.short {
		local = pullTestShort
	}
	appender := events.New(files, f.project, f.root, io.Discard)
	writer := frontmatter.Writer{Reader: frontmatter.Reader{Store: files, Board: f.boardDir(), ProjectDir: f.project}, Lock: pullLock, Wait: time.Second}
	var stdout bytes.Buffer
	answer := func(fn, p, given string) pullAnswer {
		for _, a := range want.Answers {
			if a.Func == fn && a.Path == p && a.Given == given {
				return a
			}
		}
		t.Errorf("bash's %s was never asked about %q %q", fn, p, given)
		return pullAnswer{RC: 1}
	}
	in := PullIn{
		Repo: git.Repo{Group: true}, Store: files, Stdout: &stdout, Stderr: io.Discard,
		NetBound: pullTestNet, LocalBound: local, Project: f.project, BoardRel: want.BoardRel, BoardPaths: want.BoardPaths,
		KeysOnly: func(p string) bool { return answer("keys_only", p, "").RC == 0 },
		KeyMoves: func(p string, given bool) ([]PullMove, error) {
			a := answer("key_moves", p, map[bool]string{true: "given"}[given])
			if a.RC != 0 {
				return nil, errors.New("key_moves failed")
			}
			var moves []PullMove
			for _, l := range strings.Split(a.Out, "\n") {
				if l == "" {
					continue
				}
				m := strings.SplitN(l, "\t", 3)
				moves = append(moves, PullMove{Key: m[0], Value: m[1], Incoming: strings.Join(m[2:], "")})
			}
			return moves, nil
		},
		KeysMeetBase: func(p string) (bool, error) {
			rc := answer("keys_meet_base", p, "").RC
			if rc > 1 {
				return false, errors.New("keys_meet_base cannot tell")
			}
			return rc == 0, nil
		},
		BoardStory: func(p string) string { return strings.TrimSuffix(answer("board_story", p, "").Out, "\n") },
		OnBoard:    merge.OnBoard,
		StateSet:   writer.Set,
		Record: func(command, target, outcome string, fields ...string) {
			_ = appender.Append(time.Unix(0, 0), command, target, outcome, fields...)
		},
	}
	got := pullRun{BoardRel: want.BoardRel, BoardPaths: want.BoardPaths, Answers: want.Answers}
	if err := Pull(in); err != nil {
		got.RC, got.Why = 1, err.Error()
	}
	got.Stdout = stdout.String()
	f.after(t, &got)
	return got
}

// pullLock is a Lock for the test's state writes: the folder made with mkdir(2), removed to let go.
func pullLock(path string, _ time.Duration) (func() error, error) {
	if err := os.Mkdir(path, 0o700); err != nil {
		return nil, err
	}
	return func() error { return os.Remove(path) }, nil
}

// pullDiff names each part of got that is not want's, or gives "".
func pullDiff(want, got pullRun) string {
	var d []string
	check := func(name string, w, g any) {
		wj, _ := json.Marshal(w)
		gj, _ := json.Marshal(g)
		if !bytes.Equal(wj, gj) {
			d = append(d, name+": want "+string(wj)+", got "+string(gj))
		}
	}
	check("rc", want.RC, got.RC)
	check("why", want.Why, got.Why)
	check("stdout", want.Stdout, got.Stdout)
	check("events", want.Events, got.Events)
	check("head", want.Head, got.Head)
	check("status", want.Status, got.Status)
	check("files", want.Files, got.Files)
	return strings.Join(d, "\n")
}

// after fills run with what f holds now: the events lines' command, target and outcome, HEAD, the
// status, and every file but .git's and events.tsv.
func (f pullFx) after(t *testing.T, run *pullRun) {
	t.Helper()
	run.Events = []string{}
	if b, err := os.ReadFile(f.project + "/" + pullTestEvents); err == nil {
		for _, l := range pullLines(string(b)) {
			c := strings.Split(l, "\t")
			run.Events = append(run.Events, strings.Join([]string{c[1], c[2], c[4]}, "\t"))
		}
	}
	run.Head = strings.TrimSpace(pullGit(t, f.project, "rev-parse", "HEAD"))
	run.Status = pullGit(t, f.project, "status", "--porcelain")
	run.Files = map[string]string{}
	err := filepath.WalkDir(f.project, func(p string, d os.DirEntry, err error) error {
		rel, _ := filepath.Rel(f.project, p)
		switch {
		case err != nil:
			return err
		case rel == ".git" || rel == pullTestEvents:
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case d.Type().IsRegular():
			b, err := os.ReadFile(p)
			run.Files[rel] = string(b)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// boardDir is BOARD: the project, or its docs folder.
func (f pullFx) boardDir() string { return strings.TrimSuffix(f.project+"/"+f.board, "/") }

// pullBuild makes c's fixture: origin.git; the project with its config, .gitignore, README.md and
// board, committed and pushed to origin's main; and the upstream clone of origin.
func pullBuild(t *testing.T, c pullCase) pullFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := pullFx{root: root, project: root + "/project", origin: root + "/origin.git", up: root + "/up", board: "docs/"}
	config := "board_dir = docs\n"
	if c.root {
		f.board, config = "", "board_dir = .\n"
	}
	pullGit(t, root, "init", "-q", "--bare", f.origin)
	pullGit(t, root, "init", "-q", f.project)
	f.write(t, f.project, map[string]string{".claude/swarm/config": config, ".gitignore": ".swarm/\n", "README.md": "readme\n",
		"<board>stories/a.md": pullTestStory, "<board>epics/e.md": "---\nstatus: active\n---\n\n# E\n"})
	pullGit(t, f.project, "add", "-A")
	pullGit(t, f.project, "commit", "-q", "-m", "base")
	pullGit(t, f.project, "remote", "add", "origin", f.origin)
	pullGit(t, f.project, "push", "-q", "-u", "origin", pullTestBase)
	pullGit(t, root, "clone", "-q", f.origin, f.up)
	return f
}

// pullGitEnv gives git a config of the test's own, no GIT_ variable from outside, and fixed names and
// dates, so each commit's hash is the same in the recording and the test.
func pullGitEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	pullWrite(t, cfg, "[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = "+pullTestBase+"\n[core]\n\tautocrlf = false\n")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "GIT_AUTHOR_DATE": pullTestDate,
		"GIT_COMMITTER_DATE": pullTestDate, "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
}

// pullGit runs git -C dir args and gives its stdout, failing the test when git fails.
func pullGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out)
}

func pullWrite(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pullDriver sources the loader, wraps each key rule so it logs its call and answer to FX_KEYS (NUL
// ends each field: the rule, its two arguments, its status, its output), writes board_rel and
// board_paths to FX_FRAME, then runs pull_board_repo as reconcile does, left of ||, and writes
// PULL_WHY to FX_WHY.
const pullDriver = `source "$1" || exit 9
pull_call() {
  local f="$1" out rc=0; shift
  out="$("pull_orig_${f}" "$@")" || rc=$?
  printf '%s\0%s\0%s\0%s\0%s\0' "${f}" "${1-}" "${2-}" "${rc}" "${out}" >> "${FX_KEYS}"
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
  return "${rc}"
}
for f in keys_only key_moves keys_meet_base board_story; do
  eval "pull_orig_${f}() $(declare -f "${f}" | tail -n +2)"
  eval "${f}() { pull_call ${f} \"\$@\"; }"
done
{ board_rel; echo; board_paths; } > "${FX_FRAME}"
rc=0; pull_board_repo || rc=$?
printf '%s' "${PULL_WHY}" > "${FX_WHY}"
exit "${rc}"`

// TestPullRecord records pullRecordFile from the bash at -boardpull-pull-record: pull_board_repo,
// run through pullDriver over each case's fixture, built as TestPull builds it.
func TestPullRecord(t *testing.T) {
	if *pullRecordFrom == "" {
		t.Skip("set -boardpull-pull-record <repo root> to record " + pullRecordFile)
	}
	from, err := filepath.Abs(*pullRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	pullGitEnv(t)
	tmp := t.TempDir()
	bin := pullBinary(t, from, tmp)
	loader := pullLoader(t, from, tmp+"/loader")
	rec := pullRecorded{Cases: map[string][]pullRun{}}
	for _, c := range pullCases {
		f := pullBuild(t, c)
		for _, step := range c.steps {
			step(t, f)
			rec.Cases[c.name] = append(rec.Cases[c.name], pullBash(t, f, c, loader, bin))
		}
	}
	version := pullBashOut(t, `printf '%s' "${BASH_VERSION}"`)
	rec.Recorded = "bash " + version + "'s pull_board_repo from bin/lib/lifecycle.sh, over TestPullRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	pullWrite(t, pullRecordFile, string(out)+"\n")
}

// pullBash runs pull_board_repo over f through pullDriver and gives its run.
func pullBash(t *testing.T, f pullFx, c pullCase, loader, bin string) pullRun {
	t.Helper()
	keys, frame, why := f.root+"/keys", f.root+"/frame", f.root+"/why"
	for _, p := range []string{keys, frame, why} {
		_ = os.Remove(p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pullTestBash)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", pullDriver, "_", loader)
	cmd.Dir = f.project
	cmd.Env = append(pullBashEnv(), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "FX_KEYS="+keys, "FX_FRAME="+frame, "FX_WHY="+why)
	if c.short {
		cmd.Env = append(cmd.Env, "SWARM_PULL_LOCAL_WAIT="+strconv.Itoa(int(pullTestShort.Seconds())))
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := pullRun{}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() > 1 {
			t.Fatalf("%s: bash: %v\n%s", c.name, err, stderr.String())
		}
		run.RC = exit.ExitCode()
	}
	run.Stdout = stdout.String()
	b, err := os.ReadFile(why)
	if err != nil {
		t.Fatal(err)
	}
	run.Why = string(b)
	if b, err = os.ReadFile(frame); err != nil {
		t.Fatal(err)
	}
	rel, paths, _ := strings.Cut(string(b), "\n")
	run.BoardRel, run.BoardPaths = rel, slices.DeleteFunc(strings.Split(paths, "\n"), func(s string) bool { return s == "" })
	run.Answers = pullAnswers(t, keys)
	f.after(t, &run)
	return run
}

// pullAnswers reads the key rules' log at p, each answer once: a rule asked the same twice must have
// given the same.
func pullAnswers(t *testing.T, p string) []pullAnswer {
	t.Helper()
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []pullAnswer{}
	}
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(string(b), "\x00")
	var out []pullAnswer
	for i := 0; i+5 <= len(fields); i += 5 {
		rc, err := strconv.Atoi(fields[i+3])
		if err != nil {
			t.Fatal(err)
		}
		a := pullAnswer{Func: fields[i], Path: fields[i+1], Given: fields[i+2], RC: rc, Out: fields[i+4]}
		j := slices.IndexFunc(out, func(o pullAnswer) bool { return o.Func == a.Func && o.Path == a.Path && o.Given == a.Given })
		switch {
		case j < 0:
			out = append(out, a)
		case out[j] != a:
			t.Fatalf("%s gave %+v, then %+v", a.Func, out[j], a)
		}
	}
	return out
}

// pullBashEnv is the environment less the pane's SWARM_, SWARMDEV_ and HERDR_ settings.
func pullBashEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM_") || strings.HasPrefix(kv, "SWARMDEV_") || strings.HasPrefix(kv, "HERDR_")
	})
}

// pullBashOut runs bash -c script and gives its stdout.
func pullBashOut(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("bash", "-c", script).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// pullBinary is a swarm binary for bash's state_set to run: SWARMDEV_BIN when set, else one built from
// the tree at from into dir.
func pullBinary(t *testing.T, from, dir string) string {
	t.Helper()
	if p := os.Getenv("SWARMDEV_BIN"); p != "" {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), pullTestBash)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", dir+"/swarm", "./cmd/swarm")
	cmd.Dir = from
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return dir + "/swarm"
}

// pullLoader writes from's bin/swarm.sh less its last line to dir/bin/swarm.sh, beside copies of the
// bin/ folders it sources and reads and of the agents' environment lists, and gives its path.
func pullLoader(t *testing.T, from, dir string) string {
	t.Helper()
	src, err := os.ReadFile(from + "/bin/swarm.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSuffix(string(src), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != pullTestLastLine {
		t.Fatalf("bin/swarm.sh no longer ends in %s, so the loader cannot cut it", pullTestLastLine)
	}
	pullWrite(t, dir+"/bin/swarm.sh", text[:cut+1])
	for _, d := range []string{"lib", "settings", "readonly", "ported"} {
		entries, err := os.ReadDir(from + "/bin/" + d)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			b, err := os.ReadFile(from + "/bin/" + d + "/" + e.Name())
			if err != nil {
				t.Fatal(err)
			}
			pullWrite(t, dir+"/bin/"+d+"/"+e.Name(), string(b))
		}
	}
	b, err := os.ReadFile(from + "/" + pullTestAgentLists)
	if err != nil {
		t.Fatal(err)
	}
	pullWrite(t, dir+"/"+pullTestAgentLists, string(b))
	return dir + "/bin/swarm.sh"
}
