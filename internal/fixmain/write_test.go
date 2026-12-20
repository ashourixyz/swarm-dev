package fixmain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// writeTestFile holds what bash's fix_main gave for each case below.
const writeTestFile = "testdata/write/recorded.json"

// writeTestFrom, when set, names the root of a tree whose bin/lib/merge.sh still has fix_main:
// TestWriteRecord then runs it over each case and writes writeTestFile. The recorded rows came from bash
// 3.2 on macOS, under LC_ALL=en_US.UTF-8.
var writeTestFrom = flag.String("fixmain-write-record", "", "record "+writeTestFile+" from this repo root's bin/lib/merge.sh")

const (
	writeTestRun  = "https://github.com/O/r/actions/runs/"
	writeTestRoot = "<root>" // stands for a case's own folder in what it gave

	writeTestUnread = "unread" // a run's log gh cannot read
	writeTestLate   = "late"   // a run not finished in time
)

var writeTestNew, writeTestOld = redsTestSHA("a"), redsTestSHA("b")

// writeTestCase is one red on a project. Its zero value is a clone of o/r with its board in it, where
// the reds cannot be judged by ancestry.
type writeTestCase struct {
	name string
	red  WriteRed
	// logs is each run's FAIL lines, by its id, or writeTestUnread or writeTestLate.
	logs map[string]string
	// files is what the project holds before, by path from the root; -> starts a symlink's target.
	files  map[string]string
	events string
	// meanwhile is the event rows another run logs while this one reads the logs.
	meanwhile string
	outside   bool   // the board is outside the project's repo
	noGit     bool   // the project is no clone
	origin    string // origin_repo's answer; "" when gh cannot say
	ancestry  bool
	covers    string // the short sha of the red whose fix supersedes this one's at once
	retireBad bool   // the retire fails
	started   bool   // the open story's build starts once it was read as open
	lost      bool   // no event reaches events.tsv
	deleteBad bool   // the moved story cannot be deleted
	held      bool   // another run holds the lock past the wait
}

func writeTestRed(change func(*WriteRed)) WriteRed {
	r := WriteRed{Repo: "O/r", SHA: writeTestNew, Base: "main", Target: "s", FixRepo: writeOwnRepo,
		Checks: "test (linux) (failure) " + writeTestRun + "99/job/5; lint (timed_out) " + writeTestRun + "98/job/1; ci (failure) " + writeTestRun + "99"}
	if change != nil {
		change(&r)
	}
	return r
}

// writeTestStory is an open fix-main story of writeTestOld, under title, with body.
func writeTestStory(title, body string) string {
	return "---\nkind: code\nstatus: ready\ntouches: [.]\n---\n\n" + title + "\n\n" + body + "\n**Done when:**\n- green.\n"
}

const (
	writeTestNewFile = "board/stories/fix-main-aaaaaaa.md"
	writeTestOldFile = "board/stories/fix-main-bbbbbbb.md"
	writeTestFails   = "FAIL: a\nFAIL: b"
)

var (
	writeTestLogs    = map[string]string{"98": "--- FAIL: TestLint", "99": writeTestFails}
	writeTestOldText = writeTestStory("# Fix main, red at bbbbbbb", "\nIts red.\n\n```text\n**Done when:**\nFAIL: old\n```\n\n## Also red at ccccccc\n\nAn older one.\n")
	writeTestOpenRow = redsTestRed("b", "o/r main")
	writeTestOpen    = map[string]string{writeTestOldFile: writeTestOldText}
)

func writeTestCases() []writeTestCase {
	noMerge := func(repo string) WriteRed {
		return writeTestRed(func(r *WriteRed) { r.Target, r.FixRepo = "", repo })
	}
	return []writeTestCase{
		{name: "a merge", red: writeTestRed(nil), logs: writeTestLogs},
		{name: "a run with no merge", red: noMerge("."), logs: writeTestLogs},
		{name: "a run with no merge, in another repo", red: noMerge("lib"), logs: writeTestLogs},
		{name: "the merged story names a repo", red: writeTestRed(nil), logs: writeTestLogs,
			files: map[string]string{"board/stories/s.md": "---\nstatus: review\nrepo: lib\n---\n"}},
		{name: "backticks in a log", red: writeTestRed(nil), logs: map[string]string{"98": "FAIL ```", "99": "FAIL ```` x"}},
		{name: "no Actions run", red: writeTestRed(func(r *WriteRed) { r.Checks = "ci/circle (error) https://ci.example/1; cov (failure) None" })},
		{name: "logs not read", red: writeTestRed(nil), logs: map[string]string{"98": writeTestLate, "99": writeTestUnread}},
		{name: "one log of two read", red: writeTestRed(nil), logs: map[string]string{"98": writeTestLate, "99": writeTestFails}},
		{name: "no FAIL line", red: writeTestRed(nil), logs: map[string]string{"98": "", "99": ""}},
		{name: "over 20 FAIL lines, one long and one coloured", red: writeTestRed(nil), logs: map[string]string{
			"98": "FAIL \x1b[31m" + strings.Repeat("x", 400) + "\n" + strings.TrimSpace(strings.Repeat("FAIL: n\n", 15)), "99": strings.TrimSpace(strings.Repeat("FAIL: m\n", 15))}},
		{name: "a note", red: writeTestRed(func(r *WriteRed) { r.Note = "Run 99's rerun\x07 failed too\ngh: ````" }), logs: writeTestLogs},
		{name: "long and odd check names", red: writeTestRed(func(r *WriteRed) {
			r.Checks = strings.Repeat("n", 400) + "\tx\x07 (failure) " + writeTestRun + "99/job/5"
		}), logs: writeTestLogs},
		{name: "the base's name holds a slash", red: writeTestRed(func(r *WriteRed) { r.Base = "release/v1 x" }), logs: writeTestLogs},
		{name: "a red logged while the logs were read", red: writeTestRed(nil), logs: writeTestLogs,
			meanwhile: redsTestRed("a", "o/r main")},
		{name: "a red logged while the logs were read, its story written", red: writeTestRed(nil), logs: writeTestLogs,
			files: map[string]string{writeTestNewFile: "the other run's\n"}, meanwhile: redsTestRed("a", "o/r main")},
		{name: "a red logged and cleared before", red: writeTestRed(nil), logs: writeTestLogs,
			events: redsTestRed("a", "o/r main") + redsTestGreen("o/r main", "a")},
		{name: "its story is there", red: writeTestRed(nil), logs: writeTestLogs, events: writeTestOpenRow,
			files: map[string]string{writeTestNewFile: "the lead's edit\n", writeTestOldFile: writeTestOldText}},
		{name: "a story it cannot write", red: writeTestRed(nil), logs: writeTestLogs, events: writeTestOpenRow,
			files: map[string]string{writeTestNewFile: "->" + "none/x", writeTestOldFile: writeTestOldText}},
		{name: "no folder for the lock", red: writeTestRed(nil), logs: writeTestLogs, files: map[string]string{"proj/.swarm": "a file"}},
		{name: "the lock held past the wait", red: writeTestRed(nil), logs: writeTestLogs, held: true},
		{name: "fix-main stories ignored already", red: writeTestRed(nil), logs: writeTestLogs,
			files: map[string]string{"proj/.git/info/exclude": "a\n/board/stories/fix-main-*.md\nb\n"}},
		{name: "fix-main stories that cannot be ignored", red: writeTestRed(nil), logs: writeTestLogs,
			files: map[string]string{"proj/.git/info": "a file"}},

		{name: "its own story retired at once", red: writeTestRed(nil), logs: writeTestLogs, ancestry: true, covers: "bbbbbbb",
			files: writeTestOpen, events: writeTestOpenRow},
		{name: "its own story retired at once, the other gone since", red: writeTestRed(nil), logs: writeTestLogs, ancestry: true, covers: "bbbbbbb"},
		{name: "nothing to retire", red: writeTestRed(nil), logs: writeTestLogs, ancestry: true, files: writeTestOpen, events: writeTestOpenRow},
		{name: "a retire that fails", red: writeTestRed(nil), logs: writeTestLogs, ancestry: true, retireBad: true},

		{name: "outside: the project is the red repo", red: writeTestRed(nil), logs: writeTestLogs, outside: true, origin: "o/r"},
		{name: "outside: the project is another repo", red: writeTestRed(nil), logs: writeTestLogs, outside: true, origin: "o/other"},
		{name: "outside: gh cannot name the origin", red: writeTestRed(nil), logs: writeTestLogs, outside: true},
		{name: "outside: the project is no clone", red: writeTestRed(nil), logs: writeTestLogs, outside: true, noGit: true},
		{name: "outside: the merged story names a repo", red: writeTestRed(nil), logs: writeTestLogs, outside: true, origin: "o/r",
			files: map[string]string{"board/stories/s.md": "---\nstatus: review\nrepo: lib\n---\n"}},
		{name: "outside: a run with no merge", red: noMerge("."), logs: writeTestLogs, outside: true, origin: "o/r"},

		{name: "a second red takes the open story in", red: writeTestRed(nil), logs: writeTestLogs, files: writeTestOpen, events: writeTestOpenRow},
		{name: "a second red of another base", red: writeTestRed(func(r *WriteRed) { r.Base = "next" }), logs: writeTestLogs,
			files: writeTestOpen, events: writeTestOpenRow},
		{name: "a second red whose main-red is lost", red: writeTestRed(nil), logs: writeTestLogs, files: writeTestOpen, events: writeTestOpenRow, lost: true},
		{name: "a second red, the open story started meanwhile", red: writeTestRed(nil), logs: writeTestLogs, files: writeTestOpen, events: writeTestOpenRow, started: true},
		{name: "a second red, the open story's delete fails", red: writeTestRed(nil), logs: writeTestLogs, files: writeTestOpen, events: writeTestOpenRow, deleteBad: true},
		{name: "a second red, the open story with no title", red: writeTestRed(nil), logs: writeTestLogs, events: writeTestOpenRow,
			files: map[string]string{writeTestOldFile: writeTestStory("# Another", "x\n")}},
		{name: "a second red, the open story with nothing under its title", red: writeTestRed(nil), logs: writeTestLogs, events: writeTestOpenRow,
			files: map[string]string{writeTestOldFile: writeTestStory("# Fix main, red at bbbbbbb", "")}},
	}
}

// writeTestRecorded is what one case gave: what it printed, how it ended, the lock it took, and the
// board's files, the clone's info/exclude and events.tsv after it.
type writeTestRecorded struct {
	Name   string            `json:"name"`
	Out    []string          `json:"out"`
	Err    string            `json:"err"`
	Failed bool              `json:"failed"`
	Lock   string            `json:"lock"`
	Files  map[string]string `json:"files"`
	Events []string          `json:"events"`
}

// writeTestProject makes c's project and gives its root. The board is proj/board, or board outside.
func writeTestProject(t *testing.T, c writeTestCase) (root string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(writeTestBoard(root, c)+"/stories", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root+"/proj", 0o755); err != nil {
		t.Fatal(err)
	}
	if !c.noGit {
		redsTestGit(t, root+"/proj", "init", "-q", "-b", "main", "--template=")
	}
	logsTestWrite(t, root+"/events.tsv", c.events, 0o644)
	for name, text := range c.files {
		file := root + "/" + name
		if rest, ok := strings.CutPrefix(name, "board/"); ok {
			file = writeTestBoard(root, c) + "/" + rest
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if to, ok := strings.CutPrefix(text, "->"); ok {
			if err := os.Symlink(to, file); err != nil {
				t.Fatal(err)
			}
			continue
		}
		logsTestWrite(t, file, text, 0o644)
	}
	return root
}

func writeTestBoard(root string, c writeTestCase) string {
	if c.outside {
		return root + "/board"
	}
	return root + "/proj/board"
}

// writeTestGave fills in what a case left under root, root itself taken out of each text.
func writeTestGave(t *testing.T, root string, c writeTestCase, out string, got *writeTestRecorded) {
	t.Helper()
	plain := func(s string) string { return strings.ReplaceAll(s, root, writeTestRoot) }
	got.Name, got.Files = c.name, map[string]string{}
	got.Out = strings.Split(strings.TrimSuffix(plain(out), "\n"), "\n")
	got.Err, got.Lock = plain(got.Err), plain(got.Lock)
	for _, e := range logsTestLines(root + "/events.tsv") {
		got.Events = append(got.Events, plain(e))
	}
	for _, dir := range []string{writeTestBoard(root, c), root + "/proj/.git/info"} {
		err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			text, rerr := os.ReadFile(path)
			if rerr != nil {
				text = []byte("cannot be read")
			}
			got.Files[plain(path)] = string(text)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A stray lock or temp file would be one no case names.
	entries, _ := os.ReadDir(root + "/proj/.swarm")
	for _, e := range entries {
		got.Files[writeTestRoot+"/proj/.swarm/"+e.Name()] = ""
	}
}

// writeTestDriver runs fix_main, cut from merge.sh with each function it has in write.go, logs.go and
// the log's readers in reds.go. What Write takes as a func is a stub here that answers as the case says.
const writeTestDriver = `set -euo pipefail
src="$1"; export FX="$2"; shift 2
eval "$(grep -E '^(FIX_MAIN_LINES|FIX_MAIN_LINE_CHARS|CI_CONCLUSIONS|FIX_MAIN_LOG_SECONDS)=|^(red_names_only|ci_data|main_key|fix_lock)\(\) ' "${src}/bin/lib/merge.sh")"
eval "$(grep -E '^(EVENT_SEP|EVENT_OUTCOME_AWK)=' "${src}/bin/lib/agents.sh")"
eval "$(grep -E '^board_rel\(\) ' "${src}/bin/swarm.sh")"
cut_fn() { sed -n '/^'"$2"'() {/,/^}/p' "${src}/bin/lib/$1.sh"; }
for f in fix_main ignore_fixes fix_carry fix_repo_name fix_open key_reds red_mains; do eval "$(cut_fn merge "${f}")"; done
eval "$(grep -E '^(STATE_LOCK_WAIT|BOARD_LOCK_HELD_EXIT)=' "${src}/bin/lib/board.sh")"
for f in state_lock state_unlock; do eval "$(cut_fn board "${f}")"; done
die() { echo "swarm: $*" >&2; exit 1; }
binary_run() { # _board-lock take <dir> ... or release <dir> <pid>
  if [[ "$2" == release ]]; then rmdir "$3"; return; fi
  echo "$3" > "${FX}/lock"; [[ -z "${HELD}" ]] || return 3
  mkdir "$3"
}
fm() { sed -n "s/^$2: *//p" "$1" | head -1; }
record_event() { [[ -n "${LOST}" ]] || printf 'T\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${EVENTS_LOG}"; }
run_fail_lines() {
  if [[ -f "${FX}/meanwhile" ]]; then cat "${FX}/meanwhile" >> "${EVENTS_LOG}"; rm "${FX}/meanwhile"; fi
  case "$(cat "${FX}/run.$2")" in ` + writeTestUnread + `) return 1 ;; ` + writeTestLate + `) return 2 ;; esac
  cat "${FX}/run.$2"
}
fix_ancestry() { echo "${ANCESTRY}"; }
origin_repo() { [[ -n "${ORIGIN}" ]] && echo "${ORIGIN}"; }
fix_movable() { # yes for a story on the board, until its build starts after the first look
  [[ -f "${BOARD}/stories/fix-main-$1.md" ]] || return 1
  [[ -z "${STARTED}" || ! -e "${FX}/looked" ]] || return 1
  : > "${FX}/looked"
}
delete_item() { [[ -z "${DELETE_BAD}" ]] || exit 1; rm "$1"; echo "deleted: $1"; }
retire_fixes() {
  [[ -z "${RETIRE_BAD}" ]] || exit 1
  [[ -n "${COVERS}" ]] || return 0
  rm "${BOARD}/stories/fix-main-aaaaaaa.md"; record_event fix-main fix-main-aaaaaaa "retired: superseded by fix-main-${COVERS}"
  echo "retired: fix-main-aaaaaaa (superseded by fix-main-${COVERS})"
}
rc=0; ( fix_main "$@" ) || rc=1
exit "${rc}"
`

func writeTestFlag(on bool) string {
	if on {
		return "1"
	}
	return ""
}

func writeTestBash(t *testing.T, src string, c writeTestCase) writeTestRecorded {
	t.Helper()
	root, fx := writeTestProject(t, c), t.TempDir()
	for id, text := range c.logs {
		if text != "" {
			text += "\n"
		}
		logsTestWrite(t, fx+"/run."+id, text, 0o644)
	}
	if c.meanwhile != "" {
		logsTestWrite(t, fx+"/meanwhile", c.meanwhile, 0o644)
	}
	number := func(on bool) string { return strconv.Itoa(len(writeTestFlag(on))) }
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", writeTestDriver, "bash", src, fx, c.red.Repo, c.red.SHA, c.red.Base, c.red.Checks, c.red.Note)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8", "PROJECT_DIR="+root+"/proj", "BOARD="+writeTestBoard(root, c),
		"EVENTS_LOG="+root+"/events.tsv", "MERGE_TARGET="+c.red.Target, "FIX_MAIN_REPO="+c.red.FixRepo,
		"PROJECT_IS_GIT="+number(!c.noGit), "BOARD_IN_REPO="+number(!c.outside && !c.noGit), "ANCESTRY="+number(c.ancestry),
		"ORIGIN="+c.origin, "COVERS="+c.covers, "HELD="+writeTestFlag(c.held), "LOST="+writeTestFlag(c.lost),
		"STARTED="+writeTestFlag(c.started), "DELETE_BAD="+writeTestFlag(c.deleteBad), "RETIRE_BAD="+writeTestFlag(c.retireBad))
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	got := writeTestRecorded{Failed: exit != nil}
	// bash's own words on a failed mkdir are no line of fix_main's.
	for _, line := range strings.Split(stderr.String(), "\n") {
		if said, ok := strings.CutPrefix(line, "swarm: "); ok {
			got.Err = said
		} else if line != "" && !strings.HasPrefix(line, "mkdir: ") {
			t.Fatalf("%s: bash wrote %q on stderr", c.name, line)
		}
	}
	got.Lock = strings.Join(logsTestLines(fx+"/lock"), "")
	writeTestGave(t, root, c, out.String(), &got)
	return got
}

func TestWriteRecord(t *testing.T) {
	if *writeTestFrom == "" {
		t.Skip("set -fixmain-write-record <repo root> to record " + writeTestFile)
	}
	var rec []writeTestRecorded
	for _, c := range writeTestCases() {
		rec = append(rec, writeTestBash(t, *writeTestFrom, c))
	}
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(writeTestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	logsTestWrite(t, writeTestFile, string(out)+"\n", 0o644)
}

// writeTestClock is a clock that only a sleep moves, from a moment past every file the test made.
type writeTestClock struct{ now time.Time }

func (k *writeTestClock) sleep(d time.Duration) { k.now = k.now.Add(d) }

// writeTestDeps is c's WriteDeps over root, what it printed in out and the lock it took in lock. The log
// and its readers are Reds' own.
func writeTestDeps(t *testing.T, root string, c writeTestCase, out *bytes.Buffer, lock *string) WriteDeps {
	t.Helper()
	board, events := writeTestBoard(root, c), root+"/events.tsv"
	add := func(rows string) {
		old, err := os.ReadFile(events)
		if err != nil {
			t.Fatal(err)
		}
		logsTestWrite(t, events, string(old)+rows, 0o644)
	}
	clock := &writeTestClock{now: time.Now()}
	start := clock.now
	items := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root + "/proj"}
	looks, meanwhile := 0, c.meanwhile
	r := Reds{Items: frontmatter.Writer{Reader: items}, Events: events,
		Buildable: func(string) (bool, error) { return true, nil },
		Started:   func(string) (bool, error) { looks++; return c.started && looks > 1, nil }}
	d := WriteDeps{Items: items, ProjectIsGit: !c.noGit, BoardInRepo: !c.outside && !c.noGit, Events: events,
		Repo: git.Repo{}, RefWait: redsTestWait, Now: func() time.Time { return clock.now }, LogWait: logsWait, LockWait: 10 * time.Second,
		Stdout: out, KeyReds: r.KeyReds, FixOpen: r.FixOpen, FixMovable: r.FixMovable}
	d.Lock = func(path string, wait time.Duration) (func() error, error) {
		*lock = path
		ld := boardlock.Deps{Store: store.Files{}, Now: d.Now, Sleep: clock.sleep, Pid: os.Getpid(), Self: os.Getpid(),
			Broke: func(string, int, string) { t.Error("the take broke a lock") }}
		if c.held {
			if err := boardlock.Take(ld, path, 0); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = boardlock.Release(store.Files{}, path, os.Getpid()) }()
		}
		if err := boardlock.Take(ld, path, wait); err != nil {
			return nil, fmt.Errorf("%w: %w", frontmatter.ErrLockHeld, err)
		}
		return func() error { return boardlock.Release(store.Files{}, path, os.Getpid()) }, nil
	}
	locked := func(what string) {
		if _, err := os.Stat(*lock + "/" + boardlock.HolderName); *lock == "" || err != nil {
			t.Errorf("%s ran outside the lock (%q): %v", what, *lock, err)
		}
	}
	d.Record = func(command, target, outcome string) {
		locked("record " + command)
		if !c.lost {
			add(redsTestRow(command, target, outcome))
		}
	}
	d.RunFailLines = func(repo, id string, end time.Time, attempt string) ([]string, error) {
		if repo != c.red.Repo || end != start.Add(logsWait) || attempt != "" {
			t.Errorf("read run %s of %s until %v, attempt %q; want %s's newest until %v", id, repo, end, attempt, c.red.Repo, start.Add(logsWait))
		}
		add(meanwhile)
		meanwhile = ""
		switch text := c.logs[id]; text {
		case "":
			return nil, nil
		case writeTestUnread:
			return nil, ErrLogUnread
		case writeTestLate:
			return nil, ErrLogDeadline
		default:
			return strings.Split(text, "\n"), nil
		}
	}
	d.FixAncestry = func(key, sha string) bool {
		if *lock != "" || key != MainKey(c.red.Repo, c.red.Base) || sha != c.red.SHA {
			t.Errorf("read the ancestry of %s at %s, the lock taken: %v; want it before the lock", key, sha, *lock != "")
		}
		return c.ancestry
	}
	d.Origin = func() (string, bool) { return c.origin, c.origin != "" }
	d.Delete = func(file string) error {
		locked("the delete")
		if c.deleteBad {
			return errors.New("done/ is not writable")
		}
		return os.Remove(file)
	}
	d.RetireFixes = func(_, why string) ([]string, error) {
		locked("the retire")
		if why != "" {
			t.Errorf("retired for %q; want no why", why)
		}
		if c.retireBad {
			return nil, ErrNotRetired
		}
		if c.covers == "" {
			return nil, errors.New("a story's state could not be read")
		}
		if err := os.Remove(board + "/stories/fix-main-aaaaaaa.md"); err != nil {
			t.Error(err)
		}
		d.Record("fix-main", "fix-main-aaaaaaa", "retired: superseded by fix-main-"+c.covers)
		return []string{"retired: fix-main-aaaaaaa (superseded by fix-main-" + c.covers + ")"}, nil
	}
	return d
}

// If a rule of fix_main moved (the story's bytes, what is quoted and under which fence, the repo it
// names, what is ignored, when a red is logged, which story moves, retires or stays, or a line it
// prints), its case would differ from the bash's. Each write runs with the lock's holder file there.
func TestWriteAsBash(t *testing.T) {
	data, err := os.ReadFile(writeTestFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec []writeTestRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	cases := writeTestCases()
	if len(rec) != len(cases) {
		t.Fatalf("%s holds %d cases; want %d: record it again", writeTestFile, len(rec), len(cases))
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := writeTestProject(t, c)
			var out bytes.Buffer
			var got writeTestRecorded
			err := Write(writeTestDeps(t, root, c, &out, &got.Lock), c.red)
			got.Failed = err != nil
			if err != nil && !errors.Is(err, ErrWriteSaid) && !errors.Is(err, ErrNotRetired) {
				got.Err = err.Error()
			}
			writeTestGave(t, root, c, out.String(), &got)
			writeTestSame(t, got, rec[i])
		})
	}
}

// writeTestSame fails for each field of got that is not want's.
func writeTestSame(t *testing.T, got, want writeTestRecorded) {
	t.Helper()
	if got.Name != want.Name {
		t.Fatalf("the case is recorded as %q: record it again", want.Name)
	}
	if !slices.Equal(got.Out, want.Out) {
		t.Errorf("printed\n%s\nwant bash's\n%s", strings.Join(got.Out, "\n"), strings.Join(want.Out, "\n"))
	}
	if got.Err != want.Err || got.Failed != want.Failed || got.Lock != want.Lock {
		t.Errorf("failed %v with %q on the lock %q; want bash's %v, %q and %q", got.Failed, got.Err, got.Lock, want.Failed, want.Err, want.Lock)
	}
	if !slices.Equal(got.Events, want.Events) {
		t.Errorf("events.tsv holds %q; want bash's %q", got.Events, want.Events)
	}
	if !reflect.DeepEqual(got.Files, want.Files) {
		t.Errorf("left the files %q; want bash's %q", got.Files, want.Files)
	}
}

// If Write read any error of RetireFixes as a failed retire, a read that failed would lose the
// fix-main: line; and if RetireFixes did not mark a failed delete, Write would name a story that stayed.
func TestWriteRetires(t *testing.T) {
	clone := newRedsTestClone(t)
	for _, c := range []struct {
		name  string
		set   func(p *redsTestProject)
		fails bool
		want  string
	}{
		{"its own story covered at once", func(*redsTestProject) {}, false,
			"story: BOARD/stories/fix-main-NEWER.md, whose red descends from OWN, so it covers this red too\n"},
		{"a started check that fails", func(p *redsTestProject) { p.startErr = errors.New("no worktree read") }, false,
			"story: BOARD/stories/fix-main-OWN.md\n"},
		{"a delete that fails", func(p *redsTestProject) {
			p.Move = func(string) (string, error) { return "", errors.New("done/ is not writable") }
		}, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newRedsTestProject(t, clone)
			p.red(redsTestKey, p.b)
			c.set(p)
			var out bytes.Buffer
			red := WriteRed{Repo: "Me/Proj", SHA: p.a, Base: "main", Checks: "cov (failure) None", Target: "s", FixRepo: writeOwnRepo}
			err := Write(WriteDeps{Items: p.Items.Reader, ProjectIsGit: true, BoardInRepo: true, Events: p.Events, Repo: p.repo, RefWait: redsTestWait,
				Now: time.Now, Stdout: &out, Record: p.Record, KeyReds: p.KeyReds, FixAncestry: p.FixAncestry, FixOpen: p.FixOpen,
				FixMovable: p.FixMovable, RetireFixes: p.RetireFixes,
				Lock: func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }}, red)
			if (err != nil) != c.fails || errors.Is(err, ErrNotRetired) != c.fails {
				t.Errorf("Write = %v; want ErrNotRetired: %v", err, c.fails)
			}
			want := strings.NewReplacer("BOARD", p.Items.Board, "NEWER", p.b[:7], "OWN", p.a[:7]).Replace(c.want)
			_, story, _ := strings.Cut(out.String(), "\nstory: ")
			if story != strings.TrimPrefix(want, "story: ") {
				t.Errorf("printed %q; want it to end in %q", out.String(), want)
			}
		})
	}
}

// If a lock that cannot be made were taken as held, or as taken, a run would blame another or write
// with no lock.
func TestWriteNoLock(t *testing.T) {
	c := writeTestCase{red: writeTestRed(nil)}
	root := writeTestProject(t, c)
	var out bytes.Buffer
	var lock string
	d := writeTestDeps(t, root, c, &out, &lock)
	d.Lock = func(string, time.Duration) (func() error, error) { return nil, errors.New("disk full") }
	err := Write(d, c.red)
	if want := "board state: cannot take " + root + "/proj/.swarm/fix-main.o-r-main.lock"; err == nil || err.Error() != want {
		t.Errorf("Write = %v; want %q", err, want)
	}
	if _, serr := os.Stat(writeTestBoard(root, c) + "/stories/fix-main-aaaaaaa.md"); serr == nil || out.Len() > 0 {
		t.Errorf("with no lock, the story is there: %v, and it printed %q; want neither", serr == nil, out.String())
	}
}

// If an open story whose file cannot be read were moved, its text would be lost with it.
func TestWriteCarryUnread(t *testing.T) {
	c := writeTestCase{red: writeTestRed(nil), files: map[string]string{writeTestOldFile + "/x": ""}}
	root := writeTestProject(t, c)
	var out bytes.Buffer
	var lock string
	d := writeTestDeps(t, root, c, &out, &lock)
	d.FixOpen = func(string) (string, error) { return "bbbbbbb", nil }
	d.Delete = func(file string) error { t.Errorf("deleted %s", file); return nil }
	if err := Write(d, c.red); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(writeTestBoard(root, c) + "/stories/fix-main-aaaaaaa.md"); err != nil || strings.Contains(string(text), "Also red") {
		t.Errorf("the new story is %q, %v; want one that carries no other", text, err)
	}
}
