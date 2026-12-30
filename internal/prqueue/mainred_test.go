package prqueue

import (
	"encoding/json"
	"flag"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// mainredRecordFile holds what bash's main_red_lines gave for each case below, recorded with
// -prqueue-mainred-record.
const mainredRecordFile = "testdata/mainred/recorded.json"

// mainredRecordFrom, when set, names the repo root of a tree whose bin/lib/lifecycle.sh still has
// main_red_lines: TestMainRedRecord then runs it over each case's fixture and writes
// testdata/mainred/recorded.json. It is how that file was recorded while the bash was there, and how a
// tree that still has the bash, such as commit 9779b0e12's, records it again now the bash is gone.
var mainredRecordFrom = flag.String("prqueue-mainred-record", "", "record "+mainredRecordFile+" from this repo root's bin/lib")

// Whole shas for the fixtures, each with its own first seven characters.
const (
	mainredShaA = "aaaaaaa1111111111111111111111111111111aa"
	mainredShaB = "bbbbbbb2222222222222222222222222222222bb"
	mainredShaC = "ccccccc3333333333333333333333333333333cc"
)

// mainredKinds is bin/lib/build.sh's AGENT_KINDS, which the recording passes the binary as SWARMDEV_AGENT_KINDS.
const mainredKinds = "code docs chore"

// mainredLineChars is what ci_data cuts each line to.
const mainredLineChars = 300

// mainredCase is one poll: red_mains' rows, main_red's line, LEAD_BASES and LEAD_FIXES (each absent
// when its no flag is set), the board's stories by slug and the slugs whose one-off build has a
// worktree.
type mainredCase struct {
	name             string
	reds, pick       string
	bases, fixes     string
	noBases, noFixes bool
	stories          map[string]string
	started          []string
}

// mainredStory is a story file with the given front matter lines.
func mainredTestStory(fm ...string) string {
	return "---\n" + strings.Join(fm, "\n") + "\n---\n\n# fix\n"
}

// mainredTestReady is a fix-main story next builds.
var mainredTestReady = mainredTestStory("kind: code", "status: ready")

// mainredFix is fix-main-<short sha>'s slug.
func mainredTestFix(sha string) string { return "fix-main-" + sha[:7] }

// mainredRed is a red_mains row.
func mainredTestRed(sha, base, checks string) string { return sha + " o/r " + base + " " + checks }

// mainredFixRow is a LEAD_FIXES row with the given state.
func mainredTestFixRow(sha, state string) string {
	return "o/r main " + sha + " 1765500000 1 4242 1765500000 " + state + "\n"
}

var mainredCases = []mainredCase{
	{name: "no story, every run failed", reds: mainredTestRed(mainredShaA, "main", "test"),
		fixes: mainredTestFixRow(mainredShaA, "failed")},
	{name: "no story, a run going", reds: mainredTestRed(mainredShaA, "main", "test"),
		fixes: mainredTestFixRow(mainredShaA, "run")},
	{name: "no story, a run due", reds: mainredTestRed(mainredShaA, "main", "test"),
		fixes: mainredTestFixRow(mainredShaB, "failed") + mainredTestFixRow(mainredShaA, "wait")},
	{name: "no story, red only on unrequired checks", reds: mainredTestRed(mainredShaA, "main", "test"),
		fixes: mainredTestFixRow(mainredShaA, "skip")},
	{name: "no story, no LEAD_FIXES row", reds: mainredTestRed(mainredShaA, "main", "test"),
		fixes: mainredTestFixRow(mainredShaB, "failed")},
	{name: "no story, no LEAD_FIXES", reds: mainredTestRed(mainredShaA, "main", "test"), noFixes: true},
	{name: "held for the lead", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestStory("kind: code", "status: ready", "held_for: user")}},
	{name: "escalated", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestStory("kind: lead", "status: ready", "escalated_from: code")}},
	{name: "build begun", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady}, started: []string{mainredTestFix(mainredShaA)}},
	{name: "in review", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestStory("kind: code", "status: review")}},
	{name: "buildable, no pick", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady}},
	{name: "buildable, the pick", reds: mainredTestRed(mainredShaA, "main", "test"), pick: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady}},
	{name: "a pick on another base", pick: mainredTestRed(mainredShaB, "dev", "lint"),
		reds:    mainredTestRed(mainredShaA, "main", "test") + "\n" + mainredTestRed(mainredShaB, "dev", "lint"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady, mainredTestFix(mainredShaB): mainredTestReady}},
	{name: "not one next builds", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestStory("kind: lead", "status: ready")}},
	// The logged red's story is on the board: with none, its newer red head takes the line (TestMainRedLinesNewerHead).
	{name: "a logged red hides its LEAD_BASES row", reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady},
		bases: "o/r main " + mainredShaB + " red 1765500000 unit  lint\n" +
			"o/r dev " + mainredShaC + " red 1765500000 e2e\n" +
			"o/other main " + mainredShaB + " green 1765500000\n"},
	{name: "an empty LEAD_BASES", reds: mainredTestRed(mainredShaA, "main", "test")},
	{name: "no LEAD_BASES", reds: mainredTestRed(mainredShaA, "main", "test"), noBases: true},
	{name: "a red head only in LEAD_BASES", bases: "o/r main " + mainredShaC + " red 1765500000 unit (failure)   lint\n" +
		"o/r dev " + mainredShaB + " pending 1765500000\n" + "o/r rel " + mainredShaA + " red 1765500000\n"},
	{name: "nothing red", bases: "o/r main " + mainredShaC + " green 1765500000\n"},
	{name: "checks with a tab and runs of spaces", reds: mainredShaA + "  o/r\tmain  test (failure);\tlint  (failure)  "},
	{name: "a row with no base", reds: mainredShaA + " o/r\n" + mainredTestRed(mainredShaB, "main", "test")},
}

// mainredProject builds c's project under root: root/proj, a git checkout to repo_dir (it has a .git),
// with the board at proj/board, LEAD_BASES and LEAD_FIXES under .swarm/lead and a worktree beside it
// for each started slug. It gives the project and its board.
func mainredProject(t *testing.T, root string, c mainredCase) (proj, board string) {
	t.Helper()
	proj = filepath.Join(root, "proj")
	board = filepath.Join(proj, "board")
	for _, d := range []string{filepath.Join(proj, ".git"), filepath.Join(proj, ".swarm", "board-state"), filepath.Join(board, "stories")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if !c.noBases {
		prsWrite(t, filepath.Join(proj, ".swarm", "lead", "bases"), c.bases)
	}
	if !c.noFixes {
		prsWrite(t, filepath.Join(proj, ".swarm", "lead", "fixes"), c.fixes)
	}
	for slug, text := range c.stories {
		prsWrite(t, filepath.Join(board, "stories", slug+".md"), text)
	}
	for _, s := range c.started {
		if err := os.MkdirAll(filepath.Join(root, "proj-wt", s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return proj, board
}

// mainredDriver is the bash that records one case. It sources board.sh as bin/swarm.sh does, with a
// binary_run that runs a swarm built from the tree, takes ci_data and main_red_lines from merge.sh and
// lifecycle.sh, puts the fixture's rows in place of red_mains and main_red, and prints main_red_lines.
const mainredDriver = `fx="$1"; PROJECT_DIR="$2"; BOARD="$3"; root="$4"; bin="$5"
export LC_ALL=C
DIE_FILE=""; DIE_LEVEL=-1; BOARD_IN_REPO=0; BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${fx}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" SWARMDEV_AGENT_KINDS="${AGENT_KINDS}" "${bin}" "$@"
}
source "${root}/bin/lib/board.sh" || exit 7
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^FIX_MAIN_LINE_CHARS=|^ci_data\(\) ' "${root}/bin/lib/merge.sh")"
eval "$(sed -n '/^main_red_lines() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
declare -F main_red_lines ci_data > /dev/null && [[ -n "${AGENT_KINDS:-}" ]] || exit 8
red_mains() { cat "${fx}/reds"; }
main_red() { cat "${fx}/pick"; }
LEAD_BASES="${PROJECT_DIR}/.swarm/lead/bases"; LEAD_FIXES="${PROJECT_DIR}/.swarm/lead/fixes"
main_red_lines
`

// mainredRecorded is the recording: which bash made it, and each case's lines.
type mainredRecorded struct {
	Recorded string                `json:"recorded"`
	Cases    []mainredRecordedCase `json:"cases"`
}

type mainredRecordedCase struct {
	Name  string `json:"name"`
	Lines string `json:"lines"`
}

func TestMainRedRecord(t *testing.T) {
	if *mainredRecordFrom == "" {
		t.Skip("set -prqueue-mainred-record <repo root> to record " + mainredRecordFile)
	}
	root, err := filepath.Abs(*mainredRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "swarm")
	prsBash(t, `cd "$1" && go build -o "$2" ./cmd/swarm`, root, bin)
	var rec mainredRecorded
	for _, c := range mainredCases {
		dir := t.TempDir()
		proj, board := mainredProject(t, dir, c)
		fx := filepath.Join(dir, "fx")
		prsWrite(t, filepath.Join(fx, "reds"), c.reds+"\n")
		prsWrite(t, filepath.Join(fx, "pick"), c.pick+"\n")
		rec.Cases = append(rec.Cases, mainredRecordedCase{Name: c.name,
			Lines: prsBash(t, mainredDriver, fx, proj, board, root, bin)})
	}
	rec.Recorded = "bash " + strings.TrimSpace(prsBash(t, `echo "${BASH_VERSION}"`)) +
		"'s main_red_lines from bin/lib/lifecycle.sh, LC_ALL=C, over the fixtures TestMainRedRecord builds"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	prsWrite(t, mainredRecordFile, string(out)+"\n")
}

// mainredLoad reads the recording, failing when it lacks a case below or holds one they no longer have.
func mainredLoad(t *testing.T) mainredRecorded {
	t.Helper()
	data, err := os.ReadFile(mainredRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec mainredRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range mainredCases {
		want = append(want, c.name)
	}
	for _, c := range rec.Cases {
		got = append(got, c.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", mainredRecordFile, got, want)
	}
	return rec
}

// mainredCIData is ci_data as $( ) gives it for `ci_data <<< "<checks>"`: the control characters but
// the newline deleted, each line cut to mainredLineChars, the trailing newlines dropped.
func mainredCIData(checks string) string {
	kept := strings.Map(func(c rune) rune {
		if (c < ' ' && c != '\n') || c == 0x7f {
			return -1
		}
		return c
	}, checks+"\n")
	lines := strings.Split(kept, "\n")
	for i, l := range lines {
		lines[i] = l[:min(len(l), mainredLineChars)]
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// mainredReads is MainRedReads over the project under root, its funcs answering as bash's helpers do.
func mainredReads(proj, board string) MainRedReads {
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: proj}
	return MainRedReads{
		Ready: next.ReadyDeps{
			Graph:      graph.Graph{Reader: r},
			AgentKinds: mainredKinds,
			RepoDir:    func(name string) (string, error) { return base.RepoDir(r.Store, proj, proj+"/repos", name) },
			WorktreeFor: func(src, slug string) string {
				return path.Dir(src) + "/" + path.Base(src) + "-wt/" + slug
			},
		},
		BasesFile: filepath.Join(proj, ".swarm", "lead", "bases"),
		FixesFile: filepath.Join(proj, ".swarm", "lead", "fixes"),
		CIData:    mainredCIData,
		Now:       func() time.Time { return time.Unix(mainredTestAt, 0) },
		FixBound:  mainredTestBound,
	}
}

// mainredTestAt is the epoch mainredTestFixRow's rows name, the cases' now; mainredTestBound is
// leadstart.FixSeconds, which this package cannot import.
const (
	mainredTestAt    = 1765500000
	mainredTestBound = 600 * time.Second
)

// If a rule of main_red_lines moved (which rows it reads, a LEAD_BASES row a logged red hides, an exit's
// text or the order its tests run in, LEAD_FIXES' state, the pick, or a line's sha, repo, base or
// checks), the lines for its case would differ from the bash's.
func TestMainRedLinesAsBash(t *testing.T) {
	rec := mainredLoad(t)
	for i, c := range mainredCases {
		t.Run(c.name, func(t *testing.T) {
			proj, board := mainredProject(t, t.TempDir(), c)
			lines, err := mainredReads(proj, board).MainRedLines(c.reds, c.pick)
			if err != nil {
				t.Errorf("MainRedLines: %v", err)
			}
			if got, want := prsText(lines), rec.Cases[i].Lines; got != want {
				t.Errorf("MainRedLines() = %q; want bash's %q", got, want)
			}
		})
	}
}

// If the recording missed an exit (a case renamed or dropped, or the bash's text changed under it),
// this goes red: every exit main_red_lines has is in some recorded line.
func TestMainRedRecordingCoversEveryExit(t *testing.T) {
	var all strings.Builder
	for _, c := range mainredLoad(t).Cases {
		all.WriteString(c.Lines)
	}
	for _, exit := range []string{
		"exit: read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix main by hand\n",
		"exit: wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first\n",
		"exit: fix main by hand, as no fix-main story covers it yet\n",
		"exit: fix-main-aaaaaaa waits on the lead: handle its held: or escalated: line\n",
		"exit: wait for fix-main-aaaaaaa, whose build has started, to merge\n",
		"exit: build fix-main-aaaaaaa, which next names first\n",
		"exit: build fix-main-aaaaaaa, which next names after fix-main-bbbbbbb\n",
		"exit: fix-main-aaaaaaa is not one next builds: check its status and kind\n",
	} {
		if !strings.Contains(all.String(), exit) {
			t.Errorf("no recorded line ends %q", exit)
		}
	}
}

// If a front-matter read that fails were dropped, as bash's 2>/dev/null drops LEAD_BASES' read and
// not a story's, this goes red: the line still comes, read as no value, and the error comes beside it.
func TestMainRedLinesReadFailureComesBack(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads a file with no read permission")
	}
	c := mainredCase{reds: mainredTestRed(mainredShaA, "main", "test"),
		stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady}}
	proj, board := mainredProject(t, t.TempDir(), c)
	file := filepath.Join(board, "stories", mainredTestFix(mainredShaA)+".md")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	lines, err := mainredReads(proj, board).MainRedLines(c.reds, "")
	if err == nil {
		t.Error("MainRedLines over an unreadable story gave no error")
	}
	want := []string{"main-red: aaaaaaa o/r main (test), exit: fix-main-aaaaaaa is not one next builds: check its status and kind"}
	if !slices.Equal(lines, want) {
		t.Errorf("MainRedLines() = %q; want %q", lines, want)
	}
}

// If a LEAD_FIXES row whose run is not running were read as a run writing the story however old it
// is, as bash read it, a red head whose start a merge held back poll after poll would wait forever on
// a story no run writes: these go red. A row whose run is running, or that is younger than the bound
// since the head's first red read and its last start, keeps the wait.
func TestMainRedLinesStuckRunFails(t *testing.T) {
	const writing = "wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first"
	const failed = "read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix main by hand"
	bound := int64(mainredTestBound / time.Second)
	row := func(started int64, pid, state string) string {
		return "o/r main " + mainredShaA + " " + strconv.FormatInt(mainredTestAt, 10) + " 1 " + pid + " " +
			strconv.FormatInt(started, 10) + " " + state + "\n"
	}
	for _, c := range []struct {
		name, fixes string
		after       int64
		want        string
	}{
		{"never started, a bound old", row(0, "-", "wait"), bound, failed},
		{"never started, under a bound old", row(0, "-", "wait"), bound - 1, writing},
		{"a run that ended, a bound past its start", row(mainredTestAt+100, "4242", "wait"), bound + 100, failed},
		{"a run that ended, under a bound past its start", row(mainredTestAt+100, "4242", "wait"), bound + 99, writing},
		{"stale, a bound old", row(mainredTestAt, "4242", "stale"), bound, failed},
		{"absent, a bound old", row(mainredTestAt, "4242", "absent"), bound, failed},
		{"still running, long past a bound", row(mainredTestAt, "4242", "run"), 10 * bound, writing},
		{"a first read that is no epoch", "o/r main " + mainredShaA + " x 0 - 0 wait\n", 10 * bound, writing},
	} {
		t.Run(c.name, func(t *testing.T) {
			mc := mainredCase{reds: mainredTestRed(mainredShaA, "main", "test"), fixes: c.fixes}
			proj, board := mainredProject(t, t.TempDir(), mc)
			r := mainredReads(proj, board)
			r.Now = func() time.Time { return time.Unix(mainredTestAt+c.after, 0) }
			lines, err := r.MainRedLines(mc.reds, "")
			if err != nil {
				t.Fatalf("MainRedLines: %v", err)
			}
			if want := []string{"main-red: aaaaaaa o/r main (test), exit: " + c.want}; !slices.Equal(lines, want) {
				t.Errorf("MainRedLines() = %q; want %q", lines, want)
			}
		})
	}
}

// If a logged red whose story has left the board kept its by-hand line once a newer commit is the base's
// head, the lead would be sent to fix a base whose fix's checks still run, as on 2026-12-30: these go
// red. A pending head hides the red for mainredPendingMax alone, a red head takes the line, and a red
// that is still the head, or whose story is on the board, keeps its own.
func TestMainRedLinesNewerHead(t *testing.T) {
	const byHand = "fix main by hand, as no fix-main story covers it yet"
	line := func(sha, checks, exit string) []string {
		return []string{"main-red: " + sha[:7] + " o/r main (" + checks + "), exit: " + exit}
	}
	head := func(sha, rest string) string { return "o/r main " + sha + " " + rest + "\n" }
	at := strconv.FormatInt(mainredTestAt, 10)
	for _, c := range []struct {
		name, bases, fixes string
		after              time.Duration
		stories            map[string]string
		want               []string
	}{
		{name: "pending", bases: head(mainredShaB, "pending "+at)},
		{name: "pending, just under the most it may hide", bases: head(mainredShaB, "pending "+at), after: mainredPendingMax - time.Second},
		{name: "pending for the most it may hide", bases: head(mainredShaB, "pending "+at), after: mainredPendingMax,
			want: line(mainredShaA, "test", byHand)},
		{name: "pending since no epoch", bases: head(mainredShaB, "pending x"), want: line(mainredShaA, "test", byHand)},
		{name: "red, its story being written", bases: head(mainredShaB, "red "+at+" unit  lint"), fixes: mainredTestFixRow(mainredShaB, "run"),
			want: line(mainredShaB, "unit lint", "wait for fix-main-bbbbbbb, which a fix-main run is writing and next then names first")},
		{name: "red, its story written", bases: head(mainredShaB, "red "+at+" unit"),
			stories: map[string]string{mainredTestFix(mainredShaB): mainredTestReady},
			want:    line(mainredShaB, "unit", "build fix-main-bbbbbbb, which next names first")},
		{name: "green, not cleared yet", bases: head(mainredShaB, "green "+at), want: line(mainredShaA, "test", byHand)},
		{name: "no newer commit, red", bases: head(mainredShaA, "red "+at+" test"), want: line(mainredShaA, "test", byHand)},
		{name: "no newer commit, a rerun pending", bases: head(mainredShaA, "pending "+at), want: line(mainredShaA, "test", byHand)},
		{name: "another base's head pending", bases: "o/r dev " + mainredShaB + " pending " + at + "\n", want: line(mainredShaA, "test", byHand)},
		{name: "pending, the red's story on the board", bases: head(mainredShaB, "pending "+at),
			stories: map[string]string{mainredTestFix(mainredShaA): mainredTestReady},
			want:    line(mainredShaA, "test", "build fix-main-aaaaaaa, which next names first")},
	} {
		t.Run(c.name, func(t *testing.T) {
			mc := mainredCase{reds: mainredTestRed(mainredShaA, "main", "test"), bases: c.bases, fixes: c.fixes, stories: c.stories}
			proj, board := mainredProject(t, t.TempDir(), mc)
			r := mainredReads(proj, board)
			r.Now = func() time.Time { return time.Unix(mainredTestAt, 0).Add(c.after) }
			lines, err := r.MainRedLines(mc.reds, "")
			if err != nil {
				t.Fatalf("MainRedLines: %v", err)
			}
			if !slices.Equal(lines, c.want) {
				t.Errorf("MainRedLines() = %q; want %q", lines, c.want)
			}
		})
	}
}
