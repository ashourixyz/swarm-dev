package boardsnap

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The files and folders under testdata/. expected.tsv holds what bin/lib/board.sh printed in each
// phase (record.sh wrote it, and its header says how):
// <phase> TAB <function> TAB <item> TAB <key> TAB <exit status> TAB <output, Go-quoted>.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/boardsnap/testdata/record.sh
const (
	snapTestData    = "testdata"
	snapTestRows    = "expected.tsv"
	snapTestBoard   = "board"
	snapTestState   = "state"
	snapTestGone    = "gone.txt"
	snapTestFields  = 6
	snapTestFailed  = "1"
	snapTestSuccess = "0"
)

// The phases, in the order record.sh runs them, each a folder of testdata/ but own's state write.
const (
	snapPhaseStart   = "start"
	snapPhaseChanged = "changed"
	snapPhaseOwn     = "own"
)

var snapTestPhases = []string{snapPhaseStart, snapPhaseChanged, snapPhaseOwn}

// The functions a row names: board_snap_read F and G, fm, get_fm and board_snap_records.
const (
	snapFnReadF   = "snap_F"
	snapFnReadG   = "snap_G"
	snapFnFM      = "fm"
	snapFnGetFM   = "get_fm"
	snapFnRecords = "records"
)

var snapTestFns = []string{snapFnReadF, snapFnReadG, snapFnFM, snapFnGetFM}

// snapTestRow is one recorded answer.
type snapTestRow struct {
	phase, fn, item, key, rc, want string
}

func snapTestReadRows(t *testing.T) []snapTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(snapTestData, snapTestRows))
	if err != nil {
		t.Fatal(err)
	}
	var rows []snapTestRow
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		p := strings.Split(line, "\t")
		if len(p) != snapTestFields {
			t.Fatalf("%s: a row has %d fields, not %d: %q", snapTestRows, len(p), snapTestFields, line)
		}
		want, err := strconv.Unquote(`"` + p[5] + `"`)
		if err != nil {
			t.Fatalf("%s: output %q does not unquote: %v", snapTestRows, p[5], err)
		}
		rows = append(rows, snapTestRow{phase: p[0], fn: p[1], item: p[2], key: p[3], rc: p[4], want: want})
	}
	return rows
}

// snapTestCopy copies the tree at src over dst, making folders as it goes.
func snapTestCopy(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dst, rel)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// snapTestProject is a temp project: the start board and its state, and a snapshot taken of them.
type snapTestProject struct {
	root, board, state string
	snap               *Snapshot
}

func snapTestTake(t *testing.T) *snapTestProject {
	t.Helper()
	root := t.TempDir()
	p := &snapTestProject{root: root, board: filepath.Join(root, snapTestBoard), state: root + snapStateDir}
	snapTestCopy(t, filepath.Join(snapTestData, snapPhaseStart, snapTestBoard), p.board)
	snapTestCopy(t, filepath.Join(snapTestData, snapPhaseStart, snapTestState), p.state)
	snap, err := Take(frontmatter.Reader{Store: store.Files{}, Board: p.board, ProjectDir: root})
	if err != nil {
		t.Fatal(err)
	}
	p.snap = snap
	return p
}

// enter makes the changes record.sh makes before phase: another process's edits for changed, and
// this process's state write, with Written, for own.
func (p *snapTestProject) enter(t *testing.T, phase string) {
	t.Helper()
	dir := filepath.Join(snapTestData, phase)
	switch phase {
	case snapPhaseChanged:
		snapTestCopy(t, filepath.Join(dir, snapTestBoard), p.board)
		gone, err := os.ReadFile(filepath.Join(dir, snapTestGone))
		if err != nil {
			t.Fatal(err)
		}
		for _, rel := range strings.Fields(string(gone)) {
			if err := os.Remove(filepath.Join(p.board, rel)); err != nil {
				t.Fatal(err)
			}
		}
		snapTestCopy(t, filepath.Join(dir, snapTestState), p.state)
	case snapPhaseOwn:
		snapTestCopy(t, filepath.Join(dir, snapTestState), p.state)
		p.snap.Written()
	}
}

// answer is the Go's exit status and output for one row.
func (p *snapTestProject) answer(c snapTestRow) (rc, out string) {
	file := p.board + "/" + c.item
	var b []byte
	ok := true
	var err error
	switch c.fn {
	case snapFnReadF:
		b, ok = p.snap.Read(RuleFM, file, c.key)
	case snapFnReadG:
		b, ok = p.snap.Read(RuleGetFM, file, c.key)
	case snapFnFM:
		b, _, err = p.snap.FM(file, c.key)
	case snapFnGetFM:
		b, _, err = p.snap.GetFM(file, c.key)
	case snapFnRecords:
		b = []byte(p.snap.Records(strings.Fields(c.key)...))
	default:
		return "unknown function " + c.fn, ""
	}
	if !ok || err != nil {
		return snapTestFailed, string(b)
	}
	return snapTestSuccess, string(b)
}

// TestSnapshotAsBash replays record.sh's three phases over a copy of the fixtures, and checks every
// read against the bash's answer: a key read at the start; after another process edited a file,
// added one, removed one and wrote one's board state, which the snapshot does not see; and after
// this process's own board-state write, which every later read sees. If the snapshot read the files
// again after the start, or kept answering after Written, a row goes red.
func TestSnapshotAsBash(t *testing.T) {
	rows := snapTestReadRows(t)
	p := snapTestTake(t)
	for _, phase := range snapTestPhases {
		p.enter(t, phase)
		for _, c := range rows {
			if c.phase != phase {
				continue
			}
			rc, out := p.answer(c)
			if rc != c.rc || out != c.want {
				t.Errorf("%s %s %s %s: got status %s, output %q; bash gave %s, %q", c.phase, c.fn, c.item, c.key, rc, out, c.rc, c.want)
			}
		}
	}
}

// TestEveryCaseRecorded: expected.tsv has, in each phase, a row of each function for every item
// path under the start and changed boards and every key, and one records row. If a fixture is added
// without its rows, or the rows lose a phase, this goes red.
func TestEveryCaseRecorded(t *testing.T) {
	rows := snapTestReadRows(t)
	have := map[snapTestRow]bool{}
	keys := map[string]bool{}
	records := map[string]int{}
	for _, c := range rows {
		if c.fn == snapFnRecords {
			records[c.phase]++
			continue
		}
		keys[c.key] = true
		have[snapTestRow{phase: c.phase, fn: c.fn, item: c.item, key: c.key}] = true
	}
	var items []string
	for _, phase := range []string{snapPhaseStart, snapPhaseChanged} {
		root := filepath.Join(snapTestData, phase, snapTestBoard)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, p)
			items = append(items, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(items) == 0 || len(keys) == 0 {
		t.Fatalf("no fixture items (%d) or recorded keys (%d)", len(items), len(keys))
	}
	for _, phase := range snapTestPhases {
		if records[phase] != 1 {
			t.Errorf("phase %s has %d records rows, not 1", phase, records[phase])
		}
		for _, item := range items {
			for key := range keys {
				for _, fn := range snapTestFns {
					if !have[snapTestRow{phase: phase, fn: fn, item: item, key: key}] {
						t.Errorf("no %s row for %s %s %s", phase, fn, item, key)
					}
				}
			}
		}
	}
}

// TestTakeRelative: a board or project that is not an absolute path takes no snapshot and says so,
// as board_snapshot refuses one, so every read goes to the files. If Take snapshotted a relative
// board, this goes red.
func TestTakeRelative(t *testing.T) {
	p := snapTestTake(t)
	rel, err := filepath.Rel(p.root, p.board)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(p.root)
	snap, err := Take(frontmatter.Reader{Store: store.Files{}, Board: rel, ProjectDir: p.root})
	if err == nil || snap.Live() {
		t.Fatalf("Take of the relative board %q: error %v, live %v; want an error and no snapshot", rel, err, snap.Live())
	}
	if !p.snap.Live() {
		t.Fatal("Take of the absolute board took no snapshot")
	}
}
