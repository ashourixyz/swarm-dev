package boardpull

// The Go runs each case over a fixture of its own: a clone of a local bare origin with real git, the
// case's item committed and pushed, the upstream's change pushed past it, and the item's uncommitted
// edit and board state. What KeysOnly, KeyMoves (plain and given) and KeysMeetBase give there, and
// BoardStory over a list of paths, are checked against testdata/keys/recorded.json, which
// TestKeysRecord wrote from bash's keys_only, key_moves, keys_meet_base and board_story over the same
// fixtures. It reaches inside the bash, so docs/port/tests.tsv lists it.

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

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// keysRecordFile holds what bash gave in each case, recorded with -boardpull-keys-record.
const keysRecordFile = "testdata/keys/recorded.json"

// keysRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has the key rules:
// TestKeysRecord then runs them over each case's fixture and writes keysRecordFile.
var keysRecordFrom = flag.String("boardpull-keys-record", "", "record "+keysRecordFile+" from this repo root's bin/swarm.sh")

const (
	keysTestBound    = 10 * time.Minute
	keysTestBashWait = 2 * time.Minute
	keysTestGoBuild  = 5 * time.Minute
	keysTestBase     = "main"
	keysTestUpBranch = "keys-up"
	// keysTestLastLine is bin/swarm.sh's last line, which the loader cuts so sourcing it runs nothing.
	keysTestLastLine = `main "$@"; exit`
	keysTestURL1     = "https://github.com/o/r/pull/1"
	keysTestURL2     = "https://github.com/o/r/pull/2"
)

// keysCase is one fixture: the item's path from the project's root, its committed text, the upstream's
// text (empty for none, as the upstream leaves it; gone for an upstream that removes it), the
// uncommitted edit, and its board state file (empty for none).
type keysCase struct {
	name, path, head, up, file, state string
	gone                              bool
}

// keysTestText is a story's text with fm as its front matter.
func keysTestText(fm string) string { return "---\n" + fm + "---\n\n# A story\n\nThe body.\n" }

// keysFM0 is a ready story's front matter.
const keysFM0 = "kind: code\nstatus: ready\ndepends_on: [a]\n"

const (
	keysTestStory = "board/stories/s.md"
	keysTestEpic  = "board/epics/e.md"
)

var keysCases = []keysCase{
	{name: "a keys-only edit to a story", path: keysTestStory, head: keysTestText(keysFM0),
		file: keysTestText("kind: code\nstatus: building\ndepends_on: [a]\nprs: " + keysTestURL1 + "\n")},
	{name: "a keys-only edit to an epic", path: keysTestEpic, head: "---\nstatus: active\n---\n\n# An epic\n",
		file: "---\nstatus: active\nheld_by: lead\n---\n\n# An epic\n"},
	{name: "an edit to the body", path: keysTestStory, head: keysTestText(keysFM0),
		file: strings.Replace(keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n"), "The body.", "The body, edited.", 1)},
	{name: "a key line after the front matter", path: keysTestStory, head: keysTestText(keysFM0),
		file: keysTestText(keysFM0) + "status: building\n"},
	{name: "a value in state newer than the file's", path: keysTestStory, head: keysTestText(keysFM0),
		file:  keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n"),
		state: "status: review\nstatus@base: building\n"},
	{name: "the upstream changing status, prs and depends_on", path: keysTestStory, head: keysTestText(keysFM0),
		up:   keysTestText("kind: code\nstatus: building\ndepends_on: [a, b]\nprs: " + keysTestURL2 + "\n"),
		file: keysTestText("kind: code\nstatus: review\ndepends_on: [a]\nprs: " + keysTestURL1 + "\nheld_by: lead\n")},
	{name: "a moved key set upstream to the same value", path: keysTestStory, head: keysTestText(keysFM0),
		up: keysTestText(keysFM0 + "held_by: lead\n"), file: keysTestText(keysFM0 + "held_by: lead\n")},
	{name: "a moved key set upstream to another value", path: keysTestStory, head: keysTestText(keysFM0),
		up: keysTestText(keysFM0 + "held_by: user\n"), file: keysTestText(keysFM0 + "held_by: lead\n")},
	{name: "given with done over review", path: keysTestStory, head: keysTestText(keysFM0),
		up:   keysTestText("kind: code\nstatus: done\ndepends_on: [a]\nprs: " + keysTestURL2 + "\n"),
		file: keysTestText("kind: code\nstatus: review\ndepends_on: [a]\nprs: " + keysTestURL1 + "\n")},
	{name: "given with done over ready", path: keysTestStory, head: keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n"),
		up:   keysTestText("kind: code\nstatus: done\ndepends_on: [a]\nprs: " + keysTestURL2 + "\n"),
		file: keysTestText("kind: code\nstatus: ready\ndepends_on: [a]\nprs: " + keysTestURL1 + "\n")},
	{name: "an empty value in the file", path: keysTestStory, head: keysTestText(keysFM0 + "prs: " + keysTestURL1 + "\n"),
		up: keysTestText(keysFM0 + "prs: " + keysTestURL2 + "\n"), file: keysTestText(keysFM0 + "prs:\n")},
	{name: "an empty value upstream", path: keysTestStory, head: keysTestText(keysFM0 + "prs: " + keysTestURL1 + "\n"),
		up: keysTestText(keysFM0 + "prs:\n"), file: keysTestText(keysFM0 + "prs: " + keysTestURL2 + "\n")},
	{name: "the upstream removing the file", path: keysTestStory, head: keysTestText(keysFM0), gone: true,
		file: keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n")},
	{name: "a last line without its newline", path: keysTestStory, head: keysTestText(keysFM0),
		file: strings.TrimSuffix(keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n"), "\n")},
	{name: "a moved value with a tab", path: keysTestStory, head: keysTestText(keysFM0),
		up: keysTestText(keysFM0 + "held_by: lead\n"), file: keysTestText(keysFM0 + "held_by: \tlead\n")},
}

// keysStoryPaths are BoardStory's cases: a story, an epic, the README, a nested path, a name with a
// space, two stories (a pull-failed list), a path off the board and a story's name with another suffix.
var keysStoryPaths = []string{
	keysTestStory, keysTestEpic, "board/stories/README.md", "board/stories/sub/s.md", "board/stories/a b.md",
	keysTestStory + " board/stories/t.md", "docs/s.md", "board/stories/s.txt",
}

// keysRun is what one case gave, as bash printed it: each rule's exit, and key_moves' lines.
type keysRun struct {
	Name    string `json:"name"`
	Only    int    `json:"keys_only"`
	Moves   string `json:"key_moves"`
	MovesRC int    `json:"key_moves_rc"`
	Given   string `json:"key_moves_given"`
	GivenRC int    `json:"key_moves_given_rc"`
	Meet    int    `json:"keys_meet_base"`
}

// keysStoryRun is board_story's answer for one path.
type keysStoryRun struct {
	Path string `json:"path"`
	Slug string `json:"slug"`
}

// keysRecorded is the recording: which bash made it, each case's run and board_story's answers.
type keysRecorded struct {
	Recorded string         `json:"recorded"`
	Runs     []keysRun      `json:"runs"`
	Stories  []keysStoryRun `json:"stories"`
}

// keysFx is one case's fixture.
type keysFx struct{ root, project string }

// TestKeys runs each case through the Go and checks it against what bash gave in it. It goes red when
// a rule reads another line as a key line, moves another key or value, gives way on another status,
// or meets the base where bash did not.
func TestKeys(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := keysLoad(t)
	keysGitEnv(t)
	for i, c := range keysCases {
		t.Run(c.name, func(t *testing.T) {
			if got, want := keysGo(keysBuild(t, c), c), rec.Runs[i]; got != want {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Errorf("the Go gave\n%s\nbash gave\n%s", g, w)
			}
		})
	}
	k := Keys{Project: "/p", Board: "/p/board"}
	for _, want := range rec.Stories {
		if got := k.BoardStory(want.Path); got != want.Slug {
			t.Errorf("BoardStory(%q) = %q; bash gave %q", want.Path, got, want.Slug)
		}
	}
}

// keysGo runs the rules over c's fixture and gives their answers as bash printed them.
func keysGo(f keysFx, c keysCase) keysRun {
	k := Keys{Repo: git.Repo{}, Store: store.Files{}, Bound: keysTestBound, Project: f.project, Board: f.project + "/board"}
	run := keysRun{Name: c.name, Only: 1, Meet: 2}
	if k.KeysOnly(c.path) {
		run.Only = 0
	}
	run.Moves, run.MovesRC = keysLines4(k.KeyMoves(c.path, false))
	run.Given, run.GivenRC = keysLines4(k.KeyMoves(c.path, true))
	if meet, err := k.KeysMeetBase(c.path); err == nil {
		run.Meet = 1
		if meet {
			run.Meet = 0
		}
	}
	return run
}

// keysLines4 is moves as key_moves printed them, a line each (with the incoming value when there is
// one), and its exit.
func keysLines4(moves []KeyMove, err error) (string, int) {
	if err != nil {
		return "", 1
	}
	var b strings.Builder
	for _, m := range moves {
		b.WriteString(m.Key + "\t" + m.Value)
		if m.Incoming != "" {
			b.WriteString("\t" + m.Incoming)
		}
		b.WriteString("\n")
	}
	return b.String(), 0
}

// keysLoad reads the recording, failing when it lacks a case above or holds one they no longer have.
func keysLoad(t *testing.T) keysRecorded {
	t.Helper()
	data, err := os.ReadFile(keysRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec keysRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range keysCases {
		want = append(want, c.name)
	}
	for _, r := range rec.Runs {
		got = append(got, r.Name)
	}
	want = append(want, keysStoryPaths...)
	for _, s := range rec.Stories {
		got = append(got, s.Path)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", keysRecordFile, got, want)
	}
	return rec
}

// keysGitEnv points git at a config of the test's own, with no system config, no GIT_ setting from
// the caller and messages in English, for the rest of t.
func keysGitEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	keysWrite(t, cfg, "[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = "+keysTestBase+"\n[core]\n\tautocrlf = false\n")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
}

// keysBuild makes c's fixture: origin.git, and the project cloned from it with its config and c's
// item committed and pushed; then the upstream's change pushed to origin's main past the project's,
// and the item's edit and state.
func keysBuild(t *testing.T, c keysCase) keysFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := keysFx{root: root, project: root + "/project"}
	origin := root + "/origin.git"
	keysGit(t, root, "init", "-q", "--bare", origin)
	keysGit(t, root, "clone", "-q", origin, f.project)
	keysWrite(t, f.project+"/.claude/swarm/config", "board_dir = board\n")
	keysWrite(t, f.project+"/board/stories/README.md", "# stories\n")
	keysWrite(t, f.project+"/"+c.path, c.head)
	keysGit(t, f.project, "add", "-A")
	keysGit(t, f.project, "commit", "-q", "-m", "base")
	keysGit(t, f.project, "push", "-q", "-u", "origin", keysTestBase)
	if c.up != "" || c.gone {
		keysGit(t, f.project, "checkout", "-q", "-b", keysTestUpBranch)
		if c.gone {
			keysGit(t, f.project, "rm", "-q", c.path)
		} else {
			keysWrite(t, f.project+"/"+c.path, c.up)
			keysGit(t, f.project, "add", c.path)
		}
		keysGit(t, f.project, "commit", "-q", "-m", "upstream")
		keysGit(t, f.project, "push", "-q", "origin", keysTestUpBranch+":"+keysTestBase)
		keysGit(t, f.project, "checkout", "-q", keysTestBase)
		keysGit(t, f.project, "branch", "-q", "-D", keysTestUpBranch)
		keysGit(t, f.project, "fetch", "-q")
	}
	keysWrite(t, f.project+"/"+c.path, c.file)
	if c.state != "" {
		dir, name := filepath.Split(strings.TrimPrefix(c.path, "board/"))
		keysWrite(t, f.project+"/.swarm/board-state/"+dir+strings.TrimSuffix(name, keysItem), c.state)
	}
	return f
}

// keysDriver runs the four rules over $2 after sourcing the loader at $1, printing each exit and
// key_moves' lines, each part ended by a NUL.
const keysDriver = `source "$1" > /dev/null || exit 9
rc=0; keys_only "$2" || rc=$?; printf '%s\0' "${rc}"
rc=0; key_moves "$2" || rc=$?; printf '\0%s\0' "${rc}"
rc=0; key_moves "$2" given || rc=$?; printf '\0%s\0' "${rc}"
rc=0; keys_meet_base "$2" || rc=$?; printf '%s\0' "${rc}"`

// keysStoryDriver prints board_story's answer for each path after $1, each ended by a NUL.
const keysStoryDriver = `source "$1" > /dev/null || exit 9
shift; for p; do board_story "${p}"; printf '\0'; done`

// TestKeysRecord records keysRecordFile from the bash at -boardpull-keys-record: each case's fixture,
// built as TestKeys builds it, with the rules run over it through keysDriver, and board_story's paths
// through keysStoryDriver.
func TestKeysRecord(t *testing.T) {
	if *keysRecordFrom == "" {
		t.Skip("set -boardpull-keys-record <repo root> to record " + keysRecordFile)
	}
	from, err := filepath.Abs(*keysRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	keysGitEnv(t)
	tmp := t.TempDir()
	env := append(keysBashEnv(), "SWARMDEV_BIN="+keysBinary(t, from, tmp))
	loader := keysLoader(t, from, tmp+"/loader")
	var rec keysRecorded
	for _, c := range keysCases {
		f := keysBuild(t, c)
		parts := strings.Split(keysBash(t, f, env, keysDriver, loader, c.path), "\x00")
		if len(parts) != 7 {
			t.Fatalf("%s: the driver printed %q", c.name, parts)
		}
		rec.Runs = append(rec.Runs, keysRun{Name: c.name, Only: keysAtoi(t, parts[0]), Moves: parts[1],
			MovesRC: keysAtoi(t, parts[2]), Given: parts[3], GivenRC: keysAtoi(t, parts[4]), Meet: keysAtoi(t, parts[5])})
	}
	f := keysBuild(t, keysCases[0])
	slugs := strings.Split(keysBash(t, f, env, keysStoryDriver, append([]string{loader}, keysStoryPaths...)...), "\x00")
	for i, p := range keysStoryPaths {
		rec.Stories = append(rec.Stories, keysStoryRun{Path: p, Slug: strings.TrimSuffix(slugs[i], "\n")})
	}
	version, _ := exec.Command("bash", "-c", `printf '%s' "${BASH_VERSION}"`).Output()
	rec.Recorded = "bash " + string(version) + "'s keys_only, key_moves, keys_meet_base and board_story from bin/swarm.sh, over TestKeysRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	keysWrite(t, keysRecordFile, string(out)+"\n")
}

// keysBash runs bash -c script with args in f's project, and gives its stdout. The project is
// SWARM_PROJECT, so swarm.sh reaches only the fixture.
func keysBash(t *testing.T, f keysFx, env []string, script string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), keysTestBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "_"}, args...)...)
	cmd.Dir = f.project
	cmd.Env = append(env, "SWARM_PROJECT="+f.project)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	return stdout.String()
}

// keysBashEnv is the test's environment without any SWARM_, SWARMDEV_ or HERDR_ setting.
func keysBashEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "SWARMDEV_") && !strings.HasPrefix(kv, "HERDR_") {
			env = append(env, kv)
		}
	}
	return env
}

// keysBinary is a swarm binary for bash's helpers to run: SWARMDEV_BIN when set, else one built from
// the tree at from into dir.
func keysBinary(t *testing.T, from, dir string) string {
	t.Helper()
	if p := os.Getenv("SWARMDEV_BIN"); p != "" {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), keysTestGoBuild)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", dir+"/swarm", "./cmd/swarm")
	cmd.Dir = from
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return dir + "/swarm"
}

// keysLoader writes from's bin/swarm.sh less its last line to dir/bin/swarm.sh, with a symlink beside
// it to each other entry of from's bin/, and dir/internal to from's internal/, and gives its path.
func keysLoader(t *testing.T, from, dir string) string {
	t.Helper()
	src, err := os.ReadFile(from + "/bin/swarm.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSuffix(string(src), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != keysTestLastLine {
		t.Fatalf("bin/swarm.sh no longer ends in %s, so the loader cannot cut it", keysTestLastLine)
	}
	keysWrite(t, dir+"/bin/swarm.sh", text[:cut+1])
	entries, err := os.ReadDir(from + "/bin")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "swarm.sh" {
			keysSymlink(t, from+"/bin/"+e.Name(), dir+"/bin/"+e.Name())
		}
	}
	keysSymlink(t, from+"/internal", dir+"/internal")
	return dir + "/bin/swarm.sh"
}

func keysAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// keysGit runs git -C dir args, failing the test when git fails.
func keysGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git -C %s %s: %v\n%s", dir, strings.Join(args, " "), err, out)
	}
}

func keysWrite(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func keysSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// keysRepo is a Repo double: each git show ends as ends says for its revision (a zero GitResult for
// one not named), or does not start when noStart names it; it logs each call's revision and bound.
type keysRepo struct {
	ends    map[string]iface.GitResult
	noStart string
	calls   []string
}

func (r *keysRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	rev, _, _ := strings.Cut(call.Args[1], ":")
	r.calls = append(r.calls, rev+" "+call.Bound.String())
	if rev == r.noStart {
		return iface.GitResult{}, errors.New("exec: no git")
	}
	return r.ends[rev], nil
}

const keysRanOther = "boardpull: the key rules ran something other than git through Run"

func (*keysRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(keysRanOther) }
func (*keysRepo) LookPath(string) (string, error)                        { panic(keysRanOther) }
func (*keysRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(keysRanOther) }

// If a read of HEAD that fails, or a read of the upstream cut at its bound or killed, passed as a
// read that went through (moving keys, or meeting no base, unchecked), if git failing on its own
// upstream (no such file) or not starting stopped the rules, if a call ran under another bound, or
// if the upstream's stderr reached Stderr or HEAD's did not, a row goes red.
func TestKeysDoubles(t *testing.T) {
	const bound = 7 * time.Second
	project := t.TempDir()
	keysWrite(t, project+"/"+keysTestStory, keysTestText("kind: code\nstatus: building\ndepends_on: [a]\n"))
	head := iface.GitResult{Stdout: keysTestText(keysFM0), Stderr: "head says\n"}
	killed := iface.GitResult{Code: -9, Stderr: "killed\n"}
	cut := iface.GitResult{Code: -9, TimedOut: true}
	none := iface.GitResult{Code: 128, Stderr: "fatal: no such path\n"}
	for _, tc := range []struct {
		name          string
		up, headEnd   iface.GitResult
		noStart       string
		moves         string
		movesFail     bool
		meet, meetErr bool
		stderr        string
	}{
		{name: "through", up: head, headEnd: head, moves: "status\tbuilding\n", stderr: "head says\nhead says\nhead says\n"},
		{name: "no upstream file", up: none, headEnd: head, moves: "status\tbuilding\n", stderr: "head says\n"},
		{name: "upstream read does not start", noStart: keysUpstream, headEnd: head, moves: "status\tbuilding\n", stderr: "head says\n"},
		{name: "upstream read killed", up: killed, headEnd: head, movesFail: true, meetErr: true, stderr: "head says\n"},
		{name: "upstream read cut", up: cut, headEnd: head, movesFail: true, meetErr: true, stderr: "head says\n"},
		{name: "HEAD read fails", up: head, headEnd: none, movesFail: true, meetErr: true,
			stderr: "fatal: no such path\nfatal: no such path\n"},
		{name: "HEAD read cut", up: head, headEnd: iface.GitResult{Stdout: "---\n", TimedOut: true}, movesFail: true, meetErr: true},
		{name: "HEAD read does not start", up: head, noStart: keysHead, movesFail: true, meetErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs bytes.Buffer
			repo := &keysRepo{ends: map[string]iface.GitResult{keysHead: tc.headEnd, keysUpstream: tc.up}, noStart: tc.noStart}
			k := Keys{Repo: repo, Store: store.Files{}, Bound: bound, Project: project, Board: project + "/board", Stderr: &errs}
			moves, rc := keysLines4(k.KeyMoves(keysTestStory, false))
			if moves != tc.moves || (rc != 0) != tc.movesFail {
				t.Errorf("KeyMoves gave %q, exit %d; want %q, failing %v", moves, rc, tc.moves, tc.movesFail)
			}
			meet, err := k.KeysMeetBase(keysTestStory)
			if meet != tc.meet || (err != nil) != tc.meetErr {
				t.Errorf("KeysMeetBase gave %v, %v; want %v, failing %v", meet, err, tc.meet, tc.meetErr)
			}
			if errs.String() != tc.stderr {
				t.Errorf("Stderr got %q; want %q", errs.String(), tc.stderr)
			}
			for _, c := range repo.calls {
				if !strings.HasSuffix(c, " "+bound.String()) {
					t.Errorf("a call ran as %q, not under %s", c, bound)
				}
			}
		})
	}
}
