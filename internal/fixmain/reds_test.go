package fixmain

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	redsTestFile = "testdata/reds/recorded.json" // what bash's readers gave for each case below
	redsTestRows = "testdata/reds/rows.tsv"      // tests/events_tail_merge_test.sh's inline rows
	redsTestCut  = "../../tests/fixtures/events/v0.29.1-sample.tsv"

	redsTestKey  = "me/proj main"
	redsTestWait = 30 * time.Second
)

// redsTestFrom, when set, names the root of a tree whose bin/lib/merge.sh still has key_reds and
// red_mains: TestRedsRecord then writes redsTestRows and redsTestFile from it.
var redsTestFrom = flag.String("fixmain-reds-record", "", "record "+redsTestFile+" from this repo root's bin/lib/merge.sh")

// redsTestSHA is a whole sha of one hex digit.
func redsTestSHA(digit string) string { return strings.Repeat(digit, 40) }

// redsTestRow is one events.tsv line.
func redsTestRow(command, target, outcome string) string {
	return "T\t" + command + "\t" + target + "\t-\t" + outcome + "\n"
}

func redsTestRed(digit, key string) string {
	return redsTestRow("main-red", redsTestSHA(digit), key+" test (failure)")
}

// redsTestGreen is a main-green for key that names a red, or none for "".
func redsTestGreen(key, digit string) string {
	return redsTestRow("main-green", redsTestSHA("0"), strings.TrimSpace(key+" "+redsTestSHA(digit)))
}

func redsTestRetired(digit, why string) string {
	return redsTestRow("fix-main", Prefix+strings.Repeat(digit, 7), "retired: "+why)
}

func redsTestBy(digit string) string { return "superseded by fix-main-" + strings.Repeat(digit, 7) }

// redsTestCase is one events.tsv, read for keys.
type redsTestCase struct {
	name, events string
	keys         []string
}

func redsTestCases(t *testing.T) []redsTestCase {
	t.Helper()
	const k, k2 = "o/r main", "o/s main"
	var tail strings.Builder
	for _, f := range []string{redsTestCut, redsTestRows} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		tail.Write(b)
	}
	return []redsTestCase{
		{"events_tail_merge_test.sh's events", tail.String(), []string{k, k2, "zzbp/swarm-dev main"}},
		{"a green that names a red clears that one alone", redsTestRed("a", k) + redsTestRed("b", k) + redsTestGreen(k, "a"), []string{k}},
		{"a green that names the last red leaves the base green", redsTestRed("a", k) + redsTestRed("b", k) + redsTestGreen(k, "b"), []string{k}},
		{"a green that names no red clears each one before it", redsTestRed("a", k) + redsTestRed("b", k) + redsTestGreen(k, "") + redsTestRed("c", k), []string{k}},
		{"a red again after its green is live", redsTestRed("a", k) + redsTestGreen(k, "a") + redsTestRed("a", k), []string{k}},
		{"a key is matched whole", redsTestRed("a", "o/r main2") + redsTestRed("b", k) + redsTestGreen("o/r main2", "") + redsTestGreen("o/r mai", ""), []string{k, "o/r main2", "o/r mai"}},
		{"oldest first, a base's last red alone", redsTestRed("a", k) + redsTestRed("b", k2) + redsTestRed("c", k), []string{k, k2}},
		{"a superseded red gives way to the one that covers it, at the retired line", redsTestRed("b", k) + redsTestRed("a", k) + redsTestRed("c", k2) + redsTestRetired("a", redsTestBy("b")), []string{k, k2}},
		{"a superseded red that is not the last changes nothing", redsTestRed("a", k) + redsTestRed("b", k) + redsTestRetired("a", redsTestBy("b")) + redsTestRed("c", k2), []string{k}},
		{"a red superseded by one a green cleared stays", redsTestRed("b", k) + redsTestGreen(k, "b") + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")), []string{k}},
		{"a red superseded by one an older green cleared stays", redsTestRed("b", k) + redsTestGreen(k, "") + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")), []string{k}},
		{"a red superseded by one red again after its green gives way", redsTestRed("b", k) + redsTestGreen(k, "b") + redsTestRed("b", k) + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")), []string{k}},
		{"a red superseded by one this base never logged stays", redsTestRed("b", k2) + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")), []string{k}},
		{"a green for the covering red after the retired line", redsTestRed("b", k) + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")) + redsTestGreen(k, "b"), []string{k}},
		{"a red moved into another's story changes nothing", redsTestRed("b", k) + redsTestRed("a", k) + redsTestRetired("a", "moved into fix-main-bbbbbbb"), []string{k}},
		{"one retired line moves two bases' reds", redsTestRed("b", k2) + redsTestRed("a", k2) + redsTestRed("b", k) + redsTestRed("a", k) + redsTestRetired("a", redsTestBy("b")), []string{k, k2}},
		{"no event", "", []string{k}},
	}
}

// redsTestRecorded is what one case gave: red_mains' lines, and key_reds' for each key.
type redsTestRecorded struct {
	Name     string              `json:"name"`
	RedMains []string            `json:"red_mains"`
	KeyReds  map[string][]string `json:"key_reds"`
	Live     map[string][]string `json:"live"`
}

// redsTestDriver runs key_reds or red_mains, cut from merge.sh, over the events file $2.
const redsTestDriver = `set -euo pipefail
root="$1"; EVENTS_LOG="$2"; shift 2
eval "$(grep -E '^(EVENT_SEP|EVENT_OUTCOME_AWK)=' "${root}/bin/lib/agents.sh")"
eval "$(sed -n -e '/^key_reds() {/,/^}/p' -e '/^red_mains() {/,/^}/p' "${root}/bin/lib/merge.sh")"
"$@"
`

// redsTestInline prints the rows tests/events_tail_merge_test.sh adds to the fixture.
const redsTestInline = `set -euo pipefail
ROOT="$2"; EVENTS_FIXTURE=/dev/null
eval "$(sed -n '/^BM0=/,/^row 7 close/p' "$1/tests/events_tail_merge_test.sh")"
cat "${EVENTS}"
`

func redsTestBash(t *testing.T, script string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "bash"}, args...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestRedsRecord(t *testing.T) {
	root := *redsTestFrom
	if root == "" {
		t.Skip("set -fixmain-reds-record <repo root> to record " + redsTestFile)
	}
	if err := os.MkdirAll(filepath.Dir(redsTestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	logsTestWrite(t, redsTestRows, redsTestBash(t, redsTestInline, root, t.TempDir()), 0o644)
	var rec []redsTestRecorded
	for _, c := range redsTestCases(t) {
		events := filepath.Join(t.TempDir(), "events.tsv")
		logsTestWrite(t, events, c.events, 0o644)
		read := func(args ...string) []string {
			out := redsTestBash(t, redsTestDriver, append([]string{root, events}, args...)...)
			return strings.FieldsFunc(out, func(c rune) bool { return c == '\n' })
		}
		r := redsTestRecorded{Name: c.name, RedMains: read("red_mains"), KeyReds: map[string][]string{}, Live: map[string][]string{}}
		for _, key := range c.keys {
			r.KeyReds[key], r.Live[key] = read("key_reds", key), read("key_reds", key, "live")
		}
		rec = append(rec, r)
	}
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	logsTestWrite(t, redsTestFile, string(out)+"\n", 0o644)
}

// If a rule of KeyReds or RedMains moved (which rows a key takes, what a green clears, which red a
// superseded one gives way to, the order), its case would differ from the bash's lines. Each case is
// read again with a key=value tail on every row: an outcome read with its tail would differ there.
func TestRedsAsBash(t *testing.T) {
	data, err := os.ReadFile(redsTestFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec []redsTestRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	cases := redsTestCases(t)
	if len(rec) != len(cases) {
		t.Fatalf("%s holds %d cases; want %d: record it again", redsTestFile, len(rec), len(cases))
	}
	for i, c := range cases {
		tailed := strings.ReplaceAll(c.events, "\n", eventsoutcome.Sep+"round=2 verdict=pass\n")
		for form, events := range map[string]string{"plain": c.events, "tailed": tailed} {
			t.Run(c.name+", "+form, func(t *testing.T) {
				if rec[i].Name != c.name {
					t.Fatalf("case %d is recorded as %q: record it again", i, rec[i].Name)
				}
				r := Reds{Items: frontmatter.Writer{Reader: frontmatter.Reader{Store: store.Files{}}}, Events: filepath.Join(t.TempDir(), "events.tsv")}
				logsTestWrite(t, r.Events, events, 0o644)
				same := func(what string, got []string, err error, want []string) {
					if err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
						t.Errorf("%s gave %q, err %v; want bash's %q", what, got, err, want)
					}
				}
				got, err := r.RedMains()
				same("RedMains", got, err, rec[i].RedMains)
				for _, key := range c.keys {
					got, err := r.KeyReds(key, false)
					same("KeyReds "+key, got, err, rec[i].KeyReds[key])
					got, err = r.KeyReds(key, true)
					same("KeyReds live "+key, got, err, rec[i].Live[key])
				}
			})
		}
	}
}

// redsTestHost is gh: it names the clone's origin, or fails.
type redsTestHost struct {
	t    *testing.T
	name string // "" for a gh that fails
	runs int
}

func (h *redsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.runs++
	if at, ok := ctx.Deadline(); !ok || time.Until(at) > 30*time.Second {
		h.t.Errorf("gh %v is bounded by %v (a deadline: %v); want at most 30 s", args, time.Until(at), ok)
	}
	if h.name == "" {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(`{"nameWithOwner":"` + h.name + `"}`)}
}

// redsTestRepo is git, with each call that holds slow cut at its bound.
type redsTestRepo struct {
	git.Repo
	slow string
}

func (r redsTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if r.slow != "" && slices.Contains(call.Args, r.slow) {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// redsTestClone is a clone at dir whose main has a root commit, a and b, b on a, with x and y each on
// the root. c, on b, is on origin's main alone, and none is in no clone.
type redsTestClone struct{ dir, a, b, c, x, y, none string }

// redsTestProject is a project: the clone, or no repo at all, with a board, a log and what was done.
type redsTestProject struct {
	Reds
	redsTestClone
	t                 *testing.T
	host              *redsTestHost
	repo              *redsTestRepo
	started           map[string]bool
	startErr          error
	fetched, recorded []string
}

func redsTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: redsTestWait, Args: append([]string{
		"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)})
	if err != nil || got.Code != 0 {
		t.Fatalf("git %v: exit %d, err %v: %s", args, got.Code, err, got.Stderr)
	}
	return strings.TrimSpace(got.Stdout)
}

// newRedsTestClone makes a clone for one test's projects to copy.
func newRedsTestClone(t *testing.T) redsTestClone {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	origin, other := root+"/origin.git", root+"/other"
	c := redsTestClone{dir: root + "/proj", none: redsTestSHA("f")}
	redsTestGit(t, root, "init", "-q", "--bare", "-b", "main", origin)
	redsTestGit(t, root, "init", "-q", "-b", "main", c.dir)
	redsTestGit(t, c.dir, "remote", "add", "origin", origin)
	commit := func(in, name string) string {
		redsTestGit(t, in, "commit", "-q", "--allow-empty", "-m", name)
		return redsTestGit(t, in, "rev-parse", "HEAD")
	}
	first := commit(c.dir, "root")
	c.a, c.b = commit(c.dir, "a"), commit(c.dir, "b")
	c.x = redsTestGit(t, c.dir, "commit-tree", "-p", first, "-m", "x", first+"^{tree}")
	c.y = redsTestGit(t, c.dir, "commit-tree", "-p", first, "-m", "y", first+"^{tree}")
	redsTestGit(t, c.dir, "push", "-q", "origin", "main")
	redsTestGit(t, root, "clone", "-q", origin, other)
	c.c = commit(other, "c")
	redsTestGit(t, other, "push", "-q", "origin", "main")
	return c
}

// newRedsTestProject is a project on a copy of clone, or, with none, in a folder that is no repo, its
// shas in no clone.
func newRedsTestProject(t *testing.T, clone redsTestClone) *redsTestProject {
	t.Helper()
	dir := t.TempDir()
	if clone.dir == "" {
		clone = redsTestClone{a: redsTestSHA("a"), b: redsTestSHA("b"), c: redsTestSHA("c"), x: redsTestSHA("d"), y: redsTestSHA("e"), none: redsTestSHA("f")}
	} else if err := os.CopyFS(dir, os.DirFS(clone.dir)); err != nil {
		t.Fatal(err)
	}
	p := &redsTestProject{redsTestClone: clone, t: t, started: map[string]bool{},
		host: &redsTestHost{t: t, name: "Me/Proj"}, repo: &redsTestRepo{}}
	for _, d := range []string{dir + "/docs/stories", dir + "/.swarm/board-state/stories"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p.Reds = Reds{
		Items:     frontmatter.Writer{Reader: frontmatter.Reader{Store: store.Files{}, Board: dir + "/docs", ProjectDir: dir}},
		Events:    dir + "/.swarm/events.tsv",
		Repo:      p.repo,
		Host:      p.host,
		RefWait:   redsTestWait,
		Buildable: p.buildable,
		Started:   func(slug string) (bool, error) { return p.started[slug], p.startErr },
		Fetch: func(branch string) {
			p.fetched = append(p.fetched, branch)
			base.Refs{Repo: git.Repo{}, Dir: dir}.FetchBranch(branch, base.Reads{Bound: func() (time.Duration, bool) { return redsTestWait, true }})
		},
		Record: func(command, target, outcome string) {
			p.recorded = append(p.recorded, command+" "+target+" "+outcome)
			p.log(redsTestRow(command, target, outcome))
		},
	}
	return p
}

// buildable is buildable_story for a story with no epic. It is asked only of one on the board.
func (p *redsTestProject) buildable(file string) (bool, error) {
	if !(store.Files{}).IsFile(file) {
		p.t.Errorf("buildable was asked of %s, which is not on the board", file)
	}
	status, _, err := p.Items.GetFM(file, "status")
	kind, _, kerr := p.Items.GetFM(file, "kind")
	return string(status) == "ready\n" && string(kind) == "code\n", errors.Join(err, kerr)
}

// log appends rows to events.tsv.
func (p *redsTestProject) log(rows string) {
	p.t.Helper()
	old, err := os.ReadFile(p.Events)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		p.t.Fatal(err)
	}
	logsTestWrite(p.t, p.Events, string(old)+rows, 0o644)
}

// breakLog puts a folder where events.tsv was: it is there and cannot be read, by root either.
func (p *redsTestProject) breakLog() {
	p.t.Helper()
	if err := os.RemoveAll(p.Events); err != nil {
		p.t.Fatal(err)
	}
	if err := os.Mkdir(p.Events, 0o755); err != nil {
		p.t.Fatal(err)
	}
}

// state is the story of sha's state file.
func (p *redsTestProject) state(sha string) string {
	return p.Items.ProjectDir + "/.swarm/board-state/stories/" + Prefix + sha[:7]
}

// story writes the fix-main story of sha with front matter fm and a state file that gives it attempts.
func (p *redsTestProject) story(sha, fm string) {
	p.t.Helper()
	logsTestWrite(p.t, p.redsStory(sha[:7]), "---\n"+fm+"\n---\n# Fix main\n", 0o644)
	logsTestWrite(p.t, p.state(sha), "attempts: 1\n", 0o644)
}

const redsTestReady = "kind: code\nstatus: ready"

// red logs a red of key at each sha and writes its story.
func (p *redsTestProject) red(key string, shas ...string) {
	p.t.Helper()
	for _, sha := range shas {
		p.log(redsTestRow("main-red", sha, key+" test (failure)"))
		p.story(sha, redsTestReady)
	}
}

// want fails unless exactly the stories of kept are on the board, each with its state, and the events
// logged since are retired's, `<sha> <why>` each, as lines says too.
func (p *redsTestProject) want(lines []string, kept []string, retired ...string) {
	p.t.Helper()
	for _, sha := range []string{p.a, p.b, p.c, p.x, p.y, p.none} {
		for _, path := range []string{p.redsStory(sha[:7]), p.state(sha)} {
			if got, want := (store.Files{}).IsFile(path), slices.Contains(kept, sha); got != want {
				p.t.Errorf("%s is there: %v; want %v", path, got, want)
			}
		}
	}
	var wantLines, wantEvents []string
	for _, r := range retired {
		sha, why, _ := strings.Cut(r, " ")
		wantLines = append(wantLines, fmt.Sprintf("retired: fix-main-%s (%s)", sha[:7], why))
		wantEvents = append(wantEvents, fmt.Sprintf("fix-main fix-main-%s retired: %s", sha[:7], why))
	}
	if !slices.Equal(lines, wantLines) {
		p.t.Errorf("gave the lines %q; want %q", lines, wantLines)
	}
	if !slices.Equal(p.recorded, wantEvents) {
		p.t.Errorf("logged %q; want %q", p.recorded, wantEvents)
	}
}

// If an events.tsv that cannot be read gave no red and no error, merge would take a red base for a
// green one; and if one that is not there were an error, no merge on a new board would go on.
func TestRedsLogUnread(t *testing.T) {
	p := newRedsTestProject(t, redsTestClone{})
	if got, err := p.KeyReds(redsTestKey, true); len(got) > 0 || err != nil {
		t.Errorf("KeyReds with no events.tsv = %q, %v; want none and no error", got, err)
	}
	p.red(redsTestKey, p.a)
	p.breakLog()
	for _, live := range []bool{false, true} {
		if got, err := p.KeyReds(redsTestKey, live); len(got) > 0 || err == nil {
			t.Errorf("KeyReds (live %v) on an events.tsv that cannot be read = %q, %v; want an error", live, got, err)
		}
	}
	if got, err := p.RedMains(); len(got) > 0 || err == nil {
		t.Errorf("RedMains on an events.tsv that cannot be read = %q, %v; want an error", got, err)
	}
}

// If MainRed took an older red first, or one whose fix is escalated, building or off the board, next
// would name a fix nobody can start.
func TestRedsMainRed(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(p *redsTestProject)
		want func(p *redsTestProject) string
	}{
		{"the newest", func(*redsTestProject) {}, func(p *redsTestProject) string { return p.b }},
		{"the newest is escalated", func(p *redsTestProject) { p.story(p.b, "kind: lead\nstatus: ready") }, func(p *redsTestProject) string { return p.a }},
		{"the newest is building", func(p *redsTestProject) { p.started[Prefix+p.b[:7]] = true }, func(p *redsTestProject) string { return p.a }},
		{"the newest is off the board", func(p *redsTestProject) { _ = os.Remove(p.redsStory(p.b[:7])) }, func(p *redsTestProject) string { return p.a }},
		{"each is building", func(p *redsTestProject) {
			p.started[Prefix+p.a[:7]], p.started[Prefix+p.b[:7]] = true, true
		}, func(*redsTestProject) string { return "" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newRedsTestProject(t, redsTestClone{})
			p.red("o/r one", p.a)
			p.red("o/r two", p.b)
			c.set(p)
			want := c.want(p)
			if want == p.a {
				want += " o/r one test (failure)"
			} else if want != "" {
				want += " o/r two test (failure)"
			}
			if got, err := p.MainRed(); got != want || err != nil {
				t.Errorf("MainRed = %q, %v; want %q", got, err, want)
			}
		})
	}
}

// redsTestHolds are the states of one fix-main story: whether it is unstarted, and whether it may move.
var redsTestHolds = []struct {
	name               string
	set                func(p *redsTestProject)
	unstarted, movable bool
}{
	{"ready", func(*redsTestProject) {}, true, true},
	{"building", func(p *redsTestProject) { p.started[Prefix+p.a[:7]] = true }, false, false},
	{"the started check fails", func(p *redsTestProject) { p.startErr = errors.New("no worktree read") }, false, false},
	{"in review", func(p *redsTestProject) { p.story(p.a, "kind: code\nstatus: review") }, false, false},
	{"off the board", func(p *redsTestProject) { _ = os.Remove(p.redsStory(p.a[:7])) }, false, false},
	{"escalated", func(p *redsTestProject) { p.story(p.a, "kind: lead\nstatus: ready") }, true, false},
	{"held_for", func(p *redsTestProject) { p.story(p.a, redsTestReady+"\nheld_for: paused") }, true, false},
	{"under the lead's hold", func(p *redsTestProject) { p.log(redsTestRow("hold", Prefix+p.a[:7], "lead (reading its logs)")) }, true, false},
	{"the hold released", func(p *redsTestProject) {
		p.log(redsTestRow("hold", Prefix+p.a[:7], "lead (reading its logs)") + redsTestRow("hold", Prefix+p.a[:7], "released"))
	}, true, true},
	{"the hold read fails", (*redsTestProject).breakLog, true, false},
}

// If a state below stopped counting (a failed started check read as not started, a hold read that fails
// as no hold), a story somebody has would be retired or moved.
func TestRedsFixUnstartedAndMovable(t *testing.T) {
	for _, c := range redsTestHolds {
		t.Run(c.name, func(t *testing.T) {
			p := newRedsTestProject(t, redsTestClone{})
			p.red(redsTestKey, p.a)
			c.set(p)
			if got, err := p.FixUnstarted(p.a[:7]); got != c.unstarted || !errors.Is(err, p.startErr) {
				t.Errorf("FixUnstarted = %v, %v; want %v and the started check's error, %v", got, err, c.unstarted, p.startErr)
			}
			if got, err := p.FixMovable(p.a[:7]); got != c.movable {
				t.Errorf("FixMovable = %v, %v; want %v", got, err, c.movable)
			}
		})
	}
	p := newRedsTestProject(t, redsTestClone{})
	if got, _ := p.FixUnstarted(""); got {
		t.Error("FixUnstarted of no sha = true; want false")
	}
}

// If FixOpen gave another base's red, an older one, or one whose story is held, fix_main would move a
// story out from under its holder.
func TestRedsFixOpen(t *testing.T) {
	p := newRedsTestProject(t, redsTestClone{})
	p.red(redsTestKey, p.a, p.b)
	p.red("o/r main", p.x)
	open := func(key, want string) {
		t.Helper()
		if got, err := p.FixOpen(key); got != want || err != nil {
			t.Errorf("FixOpen %s = %q, %v; want %q", key, got, err, want)
		}
	}
	open(redsTestKey, p.b[:7])
	open("o/r main", p.x[:7])
	open("o/none main", "")
	p.story(p.b, redsTestReady+"\nheld_for: paused")
	open(redsTestKey, "")
	p.breakLog()
	if got, err := p.FixOpen(redsTestKey); got != "" || err == nil {
		t.Errorf("FixOpen on an events.tsv that cannot be read = %q, %v; want an error", got, err)
	}
}

// If a red's fix were judged by the order events.tsv logged the reds in, or by a red that is not live,
// off the board or not in the clone, a fix still needed would leave the board, or a covered one stay.
func TestRedsRetireByAncestry(t *testing.T) {
	clone := newRedsTestClone(t)
	covered := func(p *redsTestProject) string { return p.a + " superseded by fix-main-" + p.b[:7] }
	for _, c := range []struct {
		name    string
		set     func(p *redsTestProject)
		kept    func(p *redsTestProject) []string
		retired bool // a's fix, covered by b's
	}{
		{"the newer red logged first", func(p *redsTestProject) { p.red(redsTestKey, p.b, p.a) },
			func(p *redsTestProject) []string { return []string{p.b} }, true},
		{"the older red logged first", func(p *redsTestProject) { p.red(redsTestKey, p.a, p.b) },
			func(p *redsTestProject) []string { return []string{p.b} }, true},
		{"the newer fix is building", func(p *redsTestProject) { p.red(redsTestKey, p.b, p.a); p.started[Prefix+p.b[:7]] = true },
			func(p *redsTestProject) []string { return []string{p.b} }, true},
		{"the older fix is building", func(p *redsTestProject) { p.red(redsTestKey, p.a, p.b); p.started[Prefix+p.a[:7]] = true },
			func(p *redsTestProject) []string { return []string{p.a, p.b} }, false},
		{"neither red descends from the other", func(p *redsTestProject) { p.red(redsTestKey, p.x, p.y) },
			func(p *redsTestProject) []string { return []string{p.x, p.y} }, false},
		{"a red the clone lacks", func(p *redsTestProject) { p.red(redsTestKey, p.a, p.none) },
			func(p *redsTestProject) []string { return []string{p.a, p.none} }, false},
		{"a red the clone lacks beside two it has", func(p *redsTestProject) { p.red(redsTestKey, p.none, p.a, p.b) },
			func(p *redsTestProject) []string { return []string{p.b, p.none} }, true},
		{"the newer red is cleared", func(p *redsTestProject) {
			p.red(redsTestKey, p.b)
			p.log(redsTestRow("main-green", p.b, redsTestKey+" "+p.b))
			p.red(redsTestKey, p.a)
		}, func(p *redsTestProject) []string { return []string{p.a, p.b} }, false},
		{"the newer red's story left the board", func(p *redsTestProject) {
			p.red(redsTestKey, p.b, p.a)
			_, _ = p.Items.DeleteItem(p.redsStory(p.b[:7]), nil)
		}, func(p *redsTestProject) []string { return []string{p.a} }, false},
		{"the ancestry read is cut", func(p *redsTestProject) { p.red(redsTestKey, p.a, p.b); p.repo.slow = "--is-ancestor" },
			func(p *redsTestProject) []string { return []string{p.a, p.b} }, false},
		{"the newer red is another base's", func(p *redsTestProject) { p.red("me/proj next", p.b); p.red(redsTestKey, p.a) },
			func(p *redsTestProject) []string { return []string{p.a, p.b} }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newRedsTestProject(t, clone)
			c.set(p)
			lines, err := p.RetireFixes(redsTestKey, "")
			if err != nil {
				t.Fatal(err)
			}
			if c.retired {
				p.want(lines, c.kept(p), covered(p))
			} else {
				p.want(lines, c.kept(p))
			}
		})
	}
}

// If a green main left an unstarted fix, or took a started one or another base's, the board would hold
// a fix for a green base or lose one somebody builds.
func TestRedsRetireForAGreen(t *testing.T) {
	const key, why = "other/repo main", "CI on main is green"
	p := newRedsTestProject(t, redsTestClone{})
	p.red(key, p.x, p.y, p.none)
	p.red(redsTestKey, p.a)
	p.started[Prefix+p.y[:7]] = true
	lines, err := p.RetireFixes(key, why)
	if err != nil {
		t.Fatal(err)
	}
	gone := []string{p.x + " " + why, p.none + " " + why}
	slices.Sort(gone)
	p.want(lines, []string{p.a, p.y}, gone...)
}

// If a fix that did not leave the board were logged retired, red_mains would drop a red nobody fixes.
func TestRedsRetireDeleteFails(t *testing.T) {
	clone := newRedsTestClone(t)
	p := newRedsTestProject(t, clone)
	p.red(redsTestKey, p.a, p.b)
	p.Move = func(string) (string, error) { return "", errors.New("done/ is not writable") }
	lines, err := p.RetireFixes(redsTestKey, "")
	if err == nil {
		t.Error("RetireFixes with a delete that fails gave no error")
	}
	p.want(lines, []string{p.a, p.b})
}

// If FixAncestry took another repo's reds, they would be judged in a clone without them; and with no
// fetch for a missing red, that red would cover nothing.
func TestRedsFixAncestry(t *testing.T) {
	clone := newRedsTestClone(t)
	for _, c := range []struct {
		name    string
		key     string
		sha     func(p *redsTestProject) string
		set     func(p *redsTestProject)
		want    bool
		fetched []string
	}{
		{"the clone has each red", redsTestKey, func(p *redsTestProject) string { return p.b }, func(p *redsTestProject) { p.red(redsTestKey, p.a) }, true, nil},
		{"the clone lacks the red", redsTestKey, func(p *redsTestProject) string { return p.c }, func(*redsTestProject) {}, true, []string{"main"}},
		{"the clone lacks another red on the board", redsTestKey, func(p *redsTestProject) string { return p.b }, func(p *redsTestProject) { p.red(redsTestKey, p.c) }, true, []string{"main"}},
		{"the clone lacks a red whose story is gone", redsTestKey, func(p *redsTestProject) string { return p.b }, func(p *redsTestProject) {
			p.log(redsTestRow("main-red", p.c, redsTestKey+" test (failure)"))
		}, true, nil},
		{"a red in no clone", redsTestKey, func(p *redsTestProject) string { return p.none }, func(*redsTestProject) {}, true, []string{"main"}},
		{"another repo", "other/repo main", func(p *redsTestProject) string { return p.c }, func(*redsTestProject) {}, false, nil},
		{"gh does not say", redsTestKey, func(p *redsTestProject) string { return p.c }, func(p *redsTestProject) { p.host.name = "" }, false, nil},
		{"the clone has no origin", redsTestKey, func(p *redsTestProject) string { return p.c }, func(p *redsTestProject) {
			redsTestGit(p.t, p.Items.ProjectDir, "remote", "remove", "origin")
		}, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newRedsTestProject(t, clone)
			c.set(p)
			if got := p.FixAncestry(c.key, c.sha(p)); got != c.want {
				t.Errorf("FixAncestry = %v; want %v", got, c.want)
			}
			if !slices.Equal(p.fetched, c.fetched) {
				t.Errorf("fetched %q; want %q", p.fetched, c.fetched)
			}
		})
	}
	// The fetch brings c, so its red then covers b's.
	p := newRedsTestProject(t, clone)
	p.red(redsTestKey, p.b, p.c)
	p.FixAncestry(redsTestKey, p.c)
	lines, err := p.RetireFixes(redsTestKey, "")
	if err != nil {
		t.Fatal(err)
	}
	p.want(lines, []string{p.c}, p.b+" superseded by fix-main-"+p.c[:7])
}
