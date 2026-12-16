package initproject

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// record.sh's cases, the rows it recorded from the bash, and the files it reads.
const (
	boardData      = "testdata/board"
	boardCasesFile = boardData + "/cases.txt"
	boardWantFile  = boardData + "/expected.tsv"
	boardPast      = boardData + "/past.base"
	boardTemplates = boardData + "/templates"
)

// boardTmp is how the rows name a case's root, and boardCanary what each settings file's env holds,
// which no output or file a case makes may hold.
const (
	boardTmp    = "<tmp>"
	boardCanary = "canary"
)

// boardUnreadable marks a case that needs a mode 000 file to be unreadable, which it is not to root.
const boardUnreadable = "chmod | 000 |"

// boardStore is the real store with WriteFilePerm, which iface.Store gains in init-store-methods,
// making a file as open(2) does. It records the perm of each file it writes, and fails each Rename
// while failRename is set.
type boardStore struct {
	store.Files
	perms      map[string]fs.FileMode
	failRename bool
}

func (s *boardStore) WriteFilePerm(path string, data []byte, perm fs.FileMode) error {
	s.perms[path] = perm
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (s *boardStore) Rename(oldpath, newpath string) error {
	if s.failRename {
		return errors.New("a rename the test fails")
	}
	return s.Files.Rename(oldpath, newpath)
}

// boardNoOrigin stands in for git in a project with no origin: git remote get-url origin exits 2.
type boardNoOrigin struct{}

const boardRanSigner = "a test double ran a signer program, read PATH or probed"

func (boardNoOrigin) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
}
func (boardNoOrigin) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(boardRanSigner) }
func (boardNoOrigin) LookPath(string) (string, error)                        { panic(boardRanSigner) }
func (boardNoOrigin) Probe(iface.Probe, time.Duration) (bool, error)         { panic(boardRanSigner) }

// boardCase is one case of cases.txt as record.sh ran it: its root holds p/ (the project), home/ (the
// plugin) and cc/ (the user's Claude Code config dir), and board is its board step's folder.
type boardCase struct {
	name  string
	root  string
	board string
	store *boardStore
	runs  int
	rows  [][]string
	// checked counts the writes whose perm was checked against their template's mode.
	checked int
}

// If someone changes a rule of init's board, config, .gitignore or Claude Code steps (which files are
// copied or left, Board.base's replace and its past sums, the symlink, fifo and unreadable checks, the
// compare line, the CR strip, a missing last newline, the board outside the repo, the auto mode
// reads), a case's rows stop being the ones bash's init_project and auto_mode_done gave, and this goes
// red naming the case. Each copy must be written with its template's mode, and no output or file may
// hold a byte of a settings file's env.
func TestBoardAsTheBashRecorded(t *testing.T) {
	want := boardWantRows(t)
	cases := boardReadCases(t)
	if len(cases) != len(want) {
		t.Fatalf("cases.txt has %d cases and expected.tsv rows for %d: run record.sh again", len(cases), len(want))
	}
	checked := 0
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if os.Geteuid() == 0 && strings.Contains(strings.Join(c.steps, "\n"), boardUnreadable) {
				t.Skip("root reads a mode 000 file")
			}
			bc := boardStart(t, c.name)
			for _, s := range c.steps {
				bc.step(t, s)
			}
			got := append(bc.rows, bc.snapshot(t)...)
			if !reflect.DeepEqual(got, want[c.name]) {
				t.Errorf("rows differ from the bash's:\n got %q\nwant %q", got, want[c.name])
			}
			bc.noCanary(t)
			checked += bc.checked
		})
	}
	if checked == 0 {
		t.Error("no copy's mode was checked")
	}
}

// boardWantRows is expected.tsv by case: each row's fields past the case's name, its texts unquoted.
func boardWantRows(t *testing.T) map[string][][]string {
	t.Helper()
	data, err := os.ReadFile(boardWantFile)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string][][]string{}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		f := strings.Split(line, "\t")
		texts := []int{4, 5} // stdout and die
		if f[1] == "file" {
			texts = []int{1, 3} // path and detail
		}
		for _, i := range texts {
			s, err := strconv.Unquote(`"` + f[1+i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv: %q: %v", line, err)
			}
			f[1+i] = s
		}
		rows[f[0]] = append(rows[f[0]], f[1:])
	}
	return rows
}

// boardCaseSteps is one case of cases.txt: its name and its steps.
type boardCaseSteps struct {
	name  string
	steps []string
}

// boardReadCases is cases.txt's cases, in order.
func boardReadCases(t *testing.T) []boardCaseSteps {
	t.Helper()
	f, err := os.Open(boardCasesFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var cases []boardCaseSteps
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := scan.Text()
		switch {
		case strings.HasPrefix(line, "== ") && strings.HasSuffix(line, " =="):
			cases = append(cases, boardCaseSteps{name: strings.TrimSuffix(strings.TrimPrefix(line, "== "), " ==")})
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			cases[len(cases)-1].steps = append(cases[len(cases)-1].steps, line)
		}
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	return cases
}

// boardStart makes a case's root as record.sh's start does: p/.claude/swarm/, cc/ and the templates
// copied to home/templates/docs with their modes.
func boardStart(t *testing.T, name string) *boardCase {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &boardCase{name: name, root: root, board: "board", store: &boardStore{perms: map[string]fs.FileMode{}}}
	for _, d := range []string{"p/.claude/swarm", "cc"} {
		boardNoErr(t, os.MkdirAll(c.path(d), 0o755))
	}
	err = filepath.WalkDir(boardTemplates, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := c.path("home/templates/docs" + strings.TrimPrefix(path, boardTemplates))
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, info.Mode().Perm())
	})
	boardNoErr(t, err)
	return c
}

func boardNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// path is rel under the case's root.
func (c *boardCase) path(rel string) string { return c.root + "/" + rel }

// step runs one of the case's steps, as record.sh's step does.
func (c *boardCase) step(t *testing.T, line string) {
	t.Helper()
	op, rest, _ := strings.Cut(line, " | ")
	a, b, _ := strings.Cut(rest, " | ")
	switch op {
	case "board":
		c.board = a
	case "write":
		boardNoErr(t, os.MkdirAll(filepath.Dir(c.path(a)), 0o755))
		text := strings.NewReplacer(`\n`, "\n", `\r`, "\r").Replace(b)
		boardNoErr(t, os.WriteFile(c.path(a), []byte(text), 0o644))
	case "copy":
		src := c.path(a)
		if a == "@past" {
			src = boardPast
		}
		data, err := os.ReadFile(src)
		boardNoErr(t, err)
		boardNoErr(t, os.MkdirAll(filepath.Dir(c.path(b)), 0o755))
		boardNoErr(t, os.WriteFile(c.path(b), data, 0o644))
	case "rm":
		boardNoErr(t, os.Remove(c.path(a)))
	case "mkdir":
		boardNoErr(t, os.MkdirAll(c.path(a), 0o755))
	case "fifo":
		boardNoErr(t, os.MkdirAll(filepath.Dir(c.path(a)), 0o755))
		boardNoErr(t, syscall.Mkfifo(c.path(a), 0o644))
	case "symlink":
		boardNoErr(t, os.MkdirAll(filepath.Dir(c.path(b)), 0o755))
		boardNoErr(t, os.Symlink(a, c.path(b)))
	case "chmod":
		mode, err := strconv.ParseUint(a, 8, 32)
		boardNoErr(t, err)
		boardNoErr(t, os.Chmod(c.path(b), fs.FileMode(mode)))
	case "run":
		c.run(t, a)
	default:
		t.Fatalf("unknown step: %s", line)
	}
}

// run runs init's steps or AutoModeDone and adds its row, as record.sh's run does: the lines it
// printed and, where it stopped, exit 1 and the error's text.
func (c *boardCase) run(t *testing.T, what string) {
	t.Helper()
	c.runs++
	var lines []string
	var err error
	if what == "done" {
		var line string
		line, err = AutoModeDone(c.store, c.path("p"))
		if line != "" {
			lines = []string{line}
		}
	} else {
		lines, err = c.boardInit(t)
	}
	rc, die := "0", ""
	if err != nil {
		rc, die = "1", err.Error()
	}
	c.rows = append(c.rows, []string{"run", strconv.Itoa(c.runs), what, rc, c.hide(strings.Join(lines, "\n")), c.hide(die)})
}

// boardInit runs the steps of init_project this package holds, in its order: the board made and
// resolved, as mkdir -p and pwd -P do, then Copy, Config, GitIgnore and ClaudeSteps. It checks that
// each file Copy wrote got its template's mode.
func (c *boardCase) boardInit(t *testing.T) ([]string, error) {
	t.Helper()
	project := c.path("p")
	dir := filepath.Join(project, c.board)
	boardNoErr(t, os.MkdirAll(dir, 0o755))
	dir, err := filepath.EvalSymlinks(dir)
	boardNoErr(t, err)
	b := Board{Store: c.store, Templates: c.path("home/templates/docs"), Project: project, Dir: dir, Quote: agentenv.Quote}
	defer c.checkModes(t, b)
	lines, err := b.Copy(Templates(c.store, b.Templates))
	if err != nil {
		return lines, err
	}
	line, err := b.Config()
	if line != "" {
		lines = append(lines, line)
	}
	if err != nil {
		return lines, err
	}
	more, err := b.GitIgnore()
	lines = append(lines, more...)
	if err != nil {
		return lines, err
	}
	r := allowrule.Reader{Store: c.store, Repo: boardNoOrigin{}, ConfigDir: c.path("cc"), Project: project}
	return append(lines, ClaudeSteps(r)...), nil
}

// checkModes checks each perm the store was handed since the last check against its template's mode:
// a file under the board is its template's copy, and one in a Board.base.* scratch folder Board.base's.
func (c *boardCase) checkModes(t *testing.T, b Board) {
	t.Helper()
	for path, perm := range c.store.perms {
		name := strings.TrimPrefix(path, b.Dir+"/")
		if strings.HasPrefix(name, boardBaseName+".") {
			name = boardBaseName
		}
		info, err := os.Stat(b.Templates + "/" + name)
		boardNoErr(t, err)
		if perm != info.Mode().Perm() {
			t.Errorf("%s was written with mode %o, not its template's %o", name, perm, info.Mode().Perm())
		}
		c.checked++
	}
	c.store.perms = map[string]fs.FileMode{}
}

// hide is s with the case's root as boardTmp.
func (c *boardCase) hide(s string) string { return strings.ReplaceAll(s, c.root, boardTmp) }

// snapshot is record.sh's rows for the paths under the case's root: every path but home/, cc/ and
// p/.swarm/ (auto-mode-done aside), sorted bytewise, each with its kind and detail.
func (c *boardCase) snapshot(t *testing.T) [][]string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == c.root {
			return err
		}
		rel := strings.TrimPrefix(path, c.root+"/")
		switch {
		case rel == "home" || rel == "cc":
			return filepath.SkipDir
		case rel == "p/.swarm" || strings.HasPrefix(rel, "p/.swarm/") && rel != "p/"+claudeDone:
			return nil
		}
		paths = append(paths, rel)
		return nil
	})
	boardNoErr(t, err)
	sort.Strings(paths)
	var rows [][]string
	for _, rel := range paths {
		kind, detail := c.boardKind(t, rel)
		rows = append(rows, []string{"file", rel, kind, detail})
	}
	return rows
}

// boardKind is rel's kind and detail, as record.sh's snapshot reads them.
func (c *boardCase) boardKind(t *testing.T, rel string) (string, string) {
	t.Helper()
	info, err := os.Lstat(c.path(rel))
	boardNoErr(t, err)
	switch mode := info.Mode(); {
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(c.path(rel))
		boardNoErr(t, err)
		return "l", target
	case mode.IsDir():
		return "d", "-"
	case mode&fs.ModeNamedPipe != 0:
		return "p", "-"
	case rel == "p/"+claudeDone:
		return "f", "-"
	}
	data, err := os.ReadFile(c.path(rel))
	if err != nil {
		return "f", "unreadable"
	}
	sum := sha256.Sum256(data)
	return "f", hex.EncodeToString(sum[:])
}

// noCanary checks that no row and no file under the case's root but cc/ holds boardCanary.
func (c *boardCase) noCanary(t *testing.T) {
	t.Helper()
	for _, row := range c.rows {
		if strings.Contains(strings.Join(row, "\t"), boardCanary) {
			t.Errorf("a run printed a byte of the settings' env: %q", row)
		}
	}
	err := filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == c.path("cc") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), boardCanary) {
				t.Errorf("%s holds a byte of the settings' env", path)
			}
		}
		return nil
	})
	boardNoErr(t, err)
}

// If a failed replace of an unedited older Board.base stops leaving the board as it was (the old file
// kept and no Board.base.* scratch folder left), or stops with other text than bash's die, this goes red.
func TestBoardReplaceFailing(t *testing.T) {
	c := boardStart(t, "replace-rename-fails")
	c.step(t, "copy | @past | p/board/Board.base")
	c.store.failRename = true
	c.step(t, "run | init")
	wantRun := []string{"run", "1", "init", "1", "copied board/.obsidian/app.json", "init: could not replace board/Board.base with the current template"}
	if !reflect.DeepEqual(c.rows[0], wantRun) {
		t.Errorf("run gave %q, want %q", c.rows[0], wantRun)
	}
	left, err := filepath.Glob(c.path("p/board/Board.base*"))
	boardNoErr(t, err)
	if !reflect.DeepEqual(left, []string{c.path("p/board/Board.base")}) {
		t.Errorf("the board holds %q, want its old Board.base alone", left)
	}
	past, err := os.ReadFile(boardPast)
	boardNoErr(t, err)
	want := sha256.Sum256(past)
	if kind, sum := c.boardKind(t, "p/board/Board.base"); kind != "f" || sum != hex.EncodeToString(want[:]) {
		t.Errorf("Board.base is %s %s, want the past template, %x", kind, sum, want)
	}
}

// boardBashLib holds bash's BOARD_BASE_PAST, one sha256 a line between its quotes.
const boardBashLib = "../../bin/lib/lifecycle.sh"

// If a sum in boardBasePast drops out or differs from bash's BOARD_BASE_PAST, which tests/init_test.sh
// holds to every past Board.base in git history, this goes red. init-switch deletes the bash list
// and moves that history check onto the Go list, and deletes this test with it.
func TestBoardBasePastIsBashs(t *testing.T) {
	data, err := os.ReadFile(boardBashLib)
	boardNoErr(t, err)
	_, rest, found := strings.Cut(string(data), "\nBOARD_BASE_PAST='")
	list, _, closed := strings.Cut(rest, "'")
	if !found || !closed {
		t.Fatalf("%s has no BOARD_BASE_PAST='...'", boardBashLib)
	}
	bash := strings.Split(list, "\n")
	if !reflect.DeepEqual(boardBasePast, bash) {
		t.Errorf("boardBasePast is %q, bash's BOARD_BASE_PAST %q", boardBasePast, bash)
	}
}
