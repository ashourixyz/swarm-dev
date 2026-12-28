package frontmatter

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// goldenAnswers is what bash's four reads printed. Its header says how to read it.
	goldenAnswers = "testdata/golden/answers.tsv"
	goldenColumns = 8
	goldenDirMark = "@DIR@"
	// goldenFail is the status of a read bash failed in sed's or awk's own words and code.
	goldenFail = "fail"
	// goldenGoneExit is bash's status for ErrGone, and goldenDieExit its die's, for any other error.
	goldenGoneExit = "3"
	goldenDieExit  = "1"
	// goldenWritten is the pass read once goldenOver's state file holds goldenOverLine alone.
	goldenWritten  = "written"
	goldenOver     = ".swarm/board-state/stories/fx-over"
	goldenOverLine = "status: done\n"
)

// goldenPasses are the passes in the order they were recorded.
var goldenPasses = []string{"plain", "snapshot", goldenWritten}

// goldenUnreadable are the fixtures' items that cannot be read, or whose state file cannot, each with
// the file that is made mode 000. Root reads them anyway, so their rows are left out as root.
var goldenUnreadable = map[string]string{
	"board/stories/fx-noread.md":       "board/stories/fx-noread.md",
	"board/stories/fx-noread-state.md": ".swarm/board-state/stories/fx-noread-state",
}

// goldenAnswer is one read's exit status, stdout and stderr.
type goldenAnswer struct{ rc, out, stderr string }

// goldenRow is one line of goldenAnswers: want is the answer of each call in calls, in each pass.
type goldenRow struct {
	project, file, key string
	passes, calls      []string
	want               goldenAnswer
}

// TestGolden: the Go's four reads give the stdout, exit status and stderr bash's gave, for every
// recorded (file, key) pair of the fixtures (testdata/board and testdata/state, and the items
// goldenFixtures makes) and of a frozen copy of templates/. The reads keep a value's quotes and its
// whole list, as bash's did: a list's quotes go in PRWords, which prwords_test.go checks.
func TestGolden(t *testing.T) {
	rows := goldenRows(t)
	projects := map[string]fixture{"templates": goldenTemplates(t), "fixtures": goldenFixtures(t)}
	for _, pass := range goldenPasses {
		if pass == goldenWritten {
			projects["fixtures"].write(goldenOver, goldenOverLine)
		}
		cases := map[string]map[string]bool{"templates": {}, "fixtures": {}}
		for _, row := range rows {
			if !slices.Contains(row.passes, pass) {
				continue
			}
			cases[row.project][row.file+"\t"+row.key] = true
			goldenCheck(t, projects[row.project], pass, row)
		}
		if len(cases["fixtures"]) == 0 {
			t.Errorf("%s has no fixture row for the pass %s", goldenAnswers, pass)
		}
		t.Logf("pass %s: %d fixture and %d template (file, key) cases", pass, len(cases["fixtures"]), len(cases["templates"]))
	}
}

// goldenCheck fails for each of the row's calls whose answer in the project f is not the row's.
func goldenCheck(t *testing.T, f fixture, pass string, row goldenRow) {
	t.Helper()
	want := row.want
	want.stderr = strings.ReplaceAll(want.stderr, goldenDirMark, f.root)
	for _, call := range row.calls {
		got := goldenRead(t, f.r, call, filepath.Join(f.root, row.file), row.key)
		if want.rc == goldenFail && got.rc != "0" && got.stderr != "" {
			continue
		}
		if got != want {
			t.Errorf("%s/%s, %s %s %s: the Go printed %q (exit %s, stderr %q), bash %q (exit %s, stderr %q)",
				row.project, pass, call, row.file, row.key, got.out, got.rc, got.stderr, want.out, want.rc, want.stderr)
		}
	}
}

// goldenRead is the Go's answer to one of bash's four reads, as bash would show it. stdin is
// `get_fm - <key> < <item>`, which fails before the read when the item cannot be opened.
func goldenRead(t *testing.T, r Reader, call, item, key string) goldenAnswer {
	t.Helper()
	var out []byte
	var err error
	switch call {
	case "fm":
		out, _, err = r.FM(item, key)
	case "get_fm":
		out, _, err = r.GetFM(item, key)
	case "get_fm_or_gone":
		out, _, err = r.GetFMOrGone(item, key)
	case "stdin":
		var data []byte
		if data, err = r.Store.ReadFile(item); err == nil {
			out, _, err = r.GetFMText(data, key)
		}
	default:
		t.Fatalf("%s names an unknown call %q", goldenAnswers, call)
	}
	switch {
	case errors.Is(err, ErrGone):
		return goldenAnswer{rc: goldenGoneExit}
	case err != nil:
		return goldenAnswer{rc: goldenDieExit, stderr: "swarm: " + err.Error() + "\n"}
	}
	return goldenAnswer{rc: "0", out: string(out)}
}

// goldenRows reads goldenAnswers, less the rows root cannot be given (goldenUnreadable).
func goldenRows(t *testing.T) []goldenRow {
	t.Helper()
	data, err := os.ReadFile(goldenAnswers)
	if err != nil {
		t.Fatal(err)
	}
	var rows []goldenRow
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != goldenColumns {
			t.Fatalf("%s: %d columns, not %d: %q", goldenAnswers, len(f), goldenColumns, l)
		}
		if _, ok := goldenUnreadable[f[2]]; ok && os.Geteuid() == 0 {
			continue
		}
		out, outErr := strconv.Unquote(f[6])
		stderr, stderrErr := strconv.Unquote(f[7])
		if err := errors.Join(outErr, stderrErr); err != nil {
			t.Fatalf("%s: %v: %q", goldenAnswers, err, l)
		}
		rows = append(rows, goldenRow{project: f[0], passes: strings.Split(f[1], ","), file: f[2], key: f[3],
			calls: strings.Split(f[4], ","), want: goldenAnswer{rc: f[5], out: out, stderr: stderr}})
	}
	return rows
}

// goldenProject is a temp project with BOARD its folder named board.
func goldenProject(t *testing.T, board string) fixture {
	t.Helper()
	root := t.TempDir()
	return fixture{t: t, root: root, r: Reader{Store: store.Files{}, Board: root + "/" + board, ProjectDir: root}}
}

// goldenCopy copies the tree at src to rel under the project.
func goldenCopy(t *testing.T, f fixture, src, rel string) {
	t.Helper()
	if err := os.CopyFS(filepath.Join(f.root, rel), os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
}

// goldenTemplates is a project of the frozen templates/, its docs/ as BOARD.
func goldenTemplates(t *testing.T) fixture {
	t.Helper()
	f := goldenProject(t, "docs")
	goldenCopy(t, f, "testdata/golden/templates", ".")
	return f
}

// goldenFixtures is a project of testdata/board and testdata/state, and what those cannot hold: an
// unreadable item and state file, a dangling symlink and an item whose name holds a space. The rows'
// fx-gone.md is an item that is not there.
func goldenFixtures(t *testing.T) fixture {
	t.Helper()
	f := goldenProject(t, "board")
	goldenCopy(t, f, "testdata/board", "board")
	goldenCopy(t, f, "testdata/state", ".swarm/board-state")
	spaced, err := os.ReadFile("testdata/space-item.md")
	if err != nil {
		t.Fatal(err)
	}
	f.write("board/stories/fx space.md", string(spaced))
	if err := os.Symlink("fx-nowhere.md", filepath.Join(f.root, "board/stories/fx-dangling.md")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range goldenUnreadable {
		if err := os.Chmod(filepath.Join(f.root, rel), 0); err != nil {
			t.Fatal(err)
		}
	}
	return f
}
