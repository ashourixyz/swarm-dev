package frontmatter

// This file runs bin/lib/board.sh's fm, get_fm, get_fm_or_gone and `get_fm - <key>` in one bash
// process over every file under the checkout's board/ and templates/ and the fixtures under testdata/,
// plain and then from a report's snapshot (board_snapshot), and compares each answer with the Go's.
// It reaches inside the bash, so docs/port/tests.tsv lists it, and bash-retired deletes it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// absentKey is the key no file has: every file is read for it too.
	absentKey = "no_such_key"
	// harnessTimeout bounds the one bash run when go test has no deadline (-timeout 0).
	harnessTimeout = 30 * time.Minute
	// deadlineMargin is the time left, at go test's deadline, to stop the harness, report what it did
	// and remove the temp dir, which holds every read's output: on macOS, 30 seconds ran out during
	// that removal, and go test's own timeout fired.
	deadlineMargin = 2 * time.Minute
	// harnessWaitDelay is how long the wait for the killed harness's output may take: a process that
	// left its group can hold the pipe open.
	harnessWaitDelay = 5 * time.Second
	// bashCompareBuildTimeout bounds the build of the binary the harness's binary_run starts.
	bashCompareBuildTimeout = 5 * time.Minute
	// maxMismatches is how many mismatches a pass names before it only counts the rest.
	maxMismatches = 20
	// overSlug is the fixture whose state file the harness rewrites after the snapshot pass.
	overSlug = "fx-over"
	// overRewritten is the line that state file then holds.
	overRewritten = "status: done"
	// dieExit is die's status (bin/swarm.sh's exit 1), the Go's for any error but ErrGone.
	dieExit = 1
	// The passes: plain reads, reads after board_snapshot, and reads after the state rewrite.
	plainPass    = "plain"
	snapshotPass = "snapshot"
	writtenPass  = "written"
)

// errHarnessTimeout is the harness's own timeout: TestBashCompare fails with it, not go test's panic.
var errHarnessTimeout = errors.New("ran past its timeout")

var (
	setFMKeysLine = regexp.MustCompile(`(?m)^SET_FM_KEYS="([^"]*)"$`)
	itemGoneLine  = regexp.MustCompile(`(?m)^ITEM_GONE=([0-9]+)$`)
	dieFunc       = regexp.MustCompile(`(?ms)^die\(\) \{$.*?^\}$`)
	boardRelFunc  = regexp.MustCompile(`(?m)^board_rel\(\) \{.*\}$`)
	keyLine       = regexp.MustCompile(`(?m)^([a-z_]+):`)
	absentLine    = regexp.MustCompile(`(?m)^` + absentKey + `:`)
)

// calls are the harness's four reads of a pair, by the names its files carry.
var calls = []string{"fm", "get_fm", "get_fm_or_gone", "stdin"}

// project is one temp project, and the Reader the Go reads it with.
type project struct {
	name string
	dir  string
	r    Reader
}

// pair is one (file, key) read: name is the file as the manifest lists it.
type pair struct {
	name string
	item string
	key  string
}

// answer is one read's stdout, stderr and exit status.
type answer struct {
	out    []byte
	stderr []byte
	rc     int
}

// pass is one run over pairs in one project: dir holds the harness's answers, and want the Go's.
type pass struct {
	name  string
	proj  *project
	dir   string
	pairs []pair
	want  [][]answer
}

// TestBashCompare: the Go's four reads print the bytes, exit status and stderr bash's do, for every
// (file, key) pair over the checkout's board/ and templates/ and the fixtures, read plain and from a
// report's snapshot: each key a file has a line for, absentKey and, in the fixtures, every SET_FM_KEYS
// key (corpusPairs). Where the item cannot be read, both only have to fail with something on stderr:
// sed's and awk's own words and codes differ between GNU and BSD. One bash bug is let pass, and must
// still be there (snapshotNewline): where bash's snapshot and plain reads differ, the Go follows the
// plain read.
func TestBashCompare(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("no bash on PATH: %v", err)
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	boardSh := filepath.Join(root, "bin", "lib", "board.sh")
	gone := checkBoardSh(t, boardSh)
	tmp := t.TempDir()
	prelude := writePrelude(t, root, tmp)
	bin := bashCompareBuild(t, root, tmp)

	var manifest []string
	boardCorpus := newProject(tmp, "board-corpus", "board")
	boardPairs := copyCorpus(t, filepath.Join(root, "board"), "board", filepath.Join(boardCorpus.dir, "board"), &manifest)
	tplCorpus := newProject(tmp, "templates-corpus", "docs")
	tplPairs := copyCorpus(t, filepath.Join(root, "templates"), "templates", tplCorpus.dir, &manifest)
	fixtures := newProject(tmp, "fixtures", "board")
	fxPairs, spacePairs, overPairs := makeFixtures(t, fixtures, &manifest)
	checkManifest(t, manifest)
	checkAbsent(t, boardPairs, tplPairs, fxPairs, spacePairs)

	var spec strings.Builder
	var passes []*pass
	add := func(p *project, name string, pairs []pair) *pass {
		ps := &pass{name: name, proj: p, dir: filepath.Join(tmp, "out", p.name+"-"+name), pairs: pairs}
		if err := os.MkdirAll(ps.dir, 0o755); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&spec, "pass\t%s\n", ps.dir)
		for i, pr := range pairs {
			fmt.Fprintf(&spec, "pair\t%d\t%s\t%s\n", i, pr.item, pr.key)
		}
		passes = append(passes, ps)
		return ps
	}
	for _, c := range []struct {
		p     *project
		pairs []pair
	}{{boardCorpus, boardPairs}, {tplCorpus, tplPairs}, {fixtures, fxPairs}} {
		fmt.Fprintf(&spec, "project\t%s\t%s\n", c.p.dir, c.p.r.Board)
		add(c.p, plainPass, c.pairs)
		fmt.Fprintf(&spec, "snapshot\t%s\n", filepath.Join(tmp, c.p.name+".mark"))
		if c.p == fixtures {
			add(c.p, snapshotPass, append(slices.Clone(c.pairs), spacePairs...))
		} else {
			add(c.p, snapshotPass, c.pairs)
		}
	}
	// The Go has no snapshot: both passes want what it reads from the files before the harness runs.
	start := time.Now()
	for _, ps := range passes {
		ps.want = goAnswers(ps.proj.r, ps.pairs, gone)
	}
	t.Logf("the Go read every pair in %s", time.Since(start).Round(time.Millisecond))
	state := filepath.Join(fixtures.dir, ".swarm", "board-state", "stories", overSlug)
	fmt.Fprintf(&spec, "state\t%s\t%s\nwritten\n", state, overRewritten)
	written := add(fixtures, writtenPass, overPairs)

	specFile := filepath.Join(tmp, "spec")
	if err := os.WriteFile(specFile, []byte(spec.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	runHarness(t, bash, root, bin, prelude, boardSh, specFile, tmp)
	written.want = goAnswers(fixtures.r, written.pairs, gone)

	slices.Sort(manifest)
	for _, m := range manifest {
		t.Logf("compared: %s", m)
	}
	allowed := 0
	for _, ps := range passes {
		t.Logf("pass %s/%s: %d (file, key) pairs", ps.proj.name, ps.name, len(ps.pairs))
		allowed += comparePass(t, ps)
	}
	if allowed == 0 {
		t.Errorf("no snapshot read of fm added a newline the plain read has not: if board_snap_read now keeps a missing last newline, delete snapshotNewline")
	}
}

// checkBoardSh fails unless the Go's SET_FM_KEYS is board.sh's, and returns its ITEM_GONE. It reads
// board.sh with os.ReadFile, so go test's cache keys on it.
func checkBoardSh(t *testing.T, path string) int {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := setFMKeysLine.FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s has no SET_FM_KEYS=\"...\" line", path)
	}
	if got := strings.Fields(string(m[1])); !slices.Equal(got, SetFMKeys()) {
		t.Fatalf("SET_FM_KEYS is %q in %s, %q in the Go", got, path, SetFMKeys())
	}
	g := itemGoneLine.FindSubmatch(src)
	if g == nil {
		t.Fatalf("%s has no ITEM_GONE=<n> line", path)
	}
	gone, err := strconv.Atoi(string(g[1]))
	if err != nil {
		t.Fatal(err)
	}
	return gone
}

// writePrelude writes die and board_rel, as bin/swarm.sh has them, with DIE_FILE and DIE_LEVEL as
// swarm.sh sets them outside a logged command, for the harness to source. bin/lib/binary.sh's
// binary_run needs board_rel, BOARD_IN_REPO (0, as swarm.sh sets it for a project that is no git
// checkout, as each temp project is) and CONFIG_KEYS (none: the readers it starts read no setting).
func writePrelude(t *testing.T, root, tmp string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root, "bin", "swarm.sh"))
	if err != nil {
		t.Fatal(err)
	}
	die := dieFunc.Find(src)
	if die == nil {
		t.Fatal("bin/swarm.sh has no die() { ... } at the start of a line")
	}
	boardRel := boardRelFunc.Find(src)
	if boardRel == nil {
		t.Fatal("bin/swarm.sh has no one-line board_rel() { ... } at the start of a line")
	}
	p := filepath.Join(tmp, "prelude.sh")
	text := string(die) + "\n" + string(boardRel) + "\nDIE_FILE=\"\"\nDIE_LEVEL=-1\nBOARD_IN_REPO=0\nCONFIG_KEYS=\"\"\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// bashCompareBuild builds ./cmd/swarm from the checkout at root into tmp and returns its path: the
// binary the harness's binary_run starts (SWARMDEV_BIN), as a real run does for board.sh's readers
// that the binary holds the rule of (fm_list_each, story_deps). go test's cache does not key on
// cmd/swarm's source, which only this build reads.
func bashCompareBuild(t *testing.T, root, tmp string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), bashCompareBuildTimeout)
	defer cancel()
	bin := filepath.Join(tmp, "swarm")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/swarm")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/swarm: %v\n%s", err, out)
	}
	return bin
}

// newProject is a temp project under tmp named name, with BOARD its board folder.
func newProject(tmp, name, board string) *project {
	dir := filepath.Join(tmp, name)
	return &project{name: name, dir: dir, r: Reader{Store: store.Files{}, Board: filepath.Join(dir, board), ProjectDir: dir}}
}

// copyCorpus copies every regular file under src, dotfiles included and with no name filter, to its
// relative path under dst, lists it in the manifest as label/<rel>, and returns its pairs (corpusPairs).
func copyCorpus(t *testing.T, src, label, dst string, manifest *[]string) []pair {
	t.Helper()
	var pairs []pair
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		writeFile(t, to, data)
		name := label + "/" + filepath.ToSlash(rel)
		*manifest = append(*manifest, name)
		pairs = append(pairs, corpusPairs(name, to, data)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) == 0 {
		t.Fatalf("no file under %s", src)
	}
	return pairs
}

// makeFixtures builds the fixtures project from testdata/board and testdata/state, then makes the
// fixtures a file cannot hold: an unreadable item and state file (left out as root, who reads them
// anyway), a dangling symlink, a gone item, and the snapshot pass's item whose name holds a space.
// It returns every pass's pairs, the snapshot pass's extra pairs and the pairs of the item whose state
// the harness rewrites.
func makeFixtures(t *testing.T, p *project, manifest *[]string) (all, space, over []pair) {
	t.Helper()
	board := p.r.Board
	stateDir := filepath.Join(p.dir, ".swarm", "board-state")
	copyTree(t, filepath.Join("testdata", "state"), stateDir)
	root := os.Geteuid() == 0
	unreadable := map[string]string{
		filepath.Join(board, "stories", "fx-noread.md"):       filepath.Join(board, "stories", "fx-noread.md"),
		filepath.Join(board, "stories", "fx-noread-state.md"): filepath.Join(stateDir, "stories", "fx-noread-state"),
	}
	src := filepath.Join("testdata", "board")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		to := filepath.Join(board, rel)
		writeFile(t, to, data)
		if _, ok := unreadable[to]; ok && root {
			t.Logf("left out as root, who reads a file with mode 000: %s", rel)
			return nil
		}
		name := "testdata/board/" + filepath.ToSlash(rel)
		*manifest = append(*manifest, name)
		pairs := pairsOf(name, to, data)
		all = append(all, pairs...)
		if strings.TrimSuffix(filepath.Base(rel), itemSuffix) == overSlug {
			over = pairs
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !root {
		for _, f := range unreadable {
			if err := os.Chmod(f, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	dangling := filepath.Join(board, "stories", "fx-dangling.md")
	if err := os.Symlink("fx-nowhere.md", dangling); err != nil {
		t.Fatal(err)
	}
	goneItem := filepath.Join(board, "stories", "fx-gone.md")
	for _, f := range []string{dangling, goneItem} {
		*manifest = append(*manifest, "(made) "+strings.TrimPrefix(f, p.dir+"/"))
		all = append(all, pairsOf(f, f, nil)...)
	}
	text, err := os.ReadFile(filepath.Join("testdata", "space-item.md"))
	if err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(board, "stories", "fx space.md")
	writeFile(t, spaced, text)
	*manifest = append(*manifest, "(made) "+strings.TrimPrefix(spaced, p.dir+"/"))
	space = pairsOf(spaced, spaced, text)
	if len(over) == 0 {
		t.Fatalf("no testdata/board/stories/%s%s", overSlug, itemSuffix)
	}
	return all, space, over
}

// copyTree copies every file and folder under src to the same path under dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeFile(t, filepath.Join(dst, rel), data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// writeFile writes data to path, making its folders.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// pairsOf is item's pairs: each key on a ^[a-z_]+: line anywhere in data, each SET_FM_KEYS key and
// absentKey, once each.
func pairsOf(name, item string, data []byte) []pair {
	var keys []string
	for _, m := range keyLine.FindAllSubmatch(data, -1) {
		keys = append(keys, string(m[1]))
	}
	keys = append(append(keys, SetFMKeys()...), absentKey)
	var pairs []pair
	seen := map[string]bool{}
	for _, k := range keys {
		if !seen[k] {
			seen[k] = true
			pairs = append(pairs, pair{name: name, item: item, key: k})
		}
	}
	return pairs
}

// corpusPairs is a corpus file's pairs: pairsOf's, less each SET_FM_KEYS key data has no line for.
// A corpus has no state folder, so each of those reads finds no state file and no line, which the
// fixtures' items with no state file check for every SET_FM_KEYS key. Left in, they made up half the
// board corpus's pairs, and so half the time of its two passes.
func corpusPairs(name, item string, data []byte) []pair {
	has := map[string]bool{}
	for _, m := range keyLine.FindAllSubmatch(data, -1) {
		has[string(m[1])] = true
	}
	return slices.DeleteFunc(pairsOf(name, item, data), func(p pair) bool {
		return !has[p.key] && slices.Contains(SetFMKeys(), p.key)
	})
}

// checkManifest fails unless the manifest holds a file not named *.md from each of board/ and
// templates/: a discovery narrowed to *.md would leave those out.
func checkManifest(t *testing.T, manifest []string) {
	t.Helper()
	for _, dir := range []string{"board/", "templates/"} {
		if !slices.ContainsFunc(manifest, func(m string) bool {
			return strings.HasPrefix(m, dir) && !strings.HasSuffix(m, itemSuffix)
		}) {
			t.Fatalf("the manifest has no file under %s that is not named *%s: %q", dir, itemSuffix, manifest)
		}
	}
}

// checkAbsent fails when a file has a line for absentKey, which then is not a key no file has.
func checkAbsent(t *testing.T, sets ...[]pair) {
	t.Helper()
	for _, set := range sets {
		for _, p := range set {
			if p.key != absentKey {
				continue
			}
			if data, err := os.ReadFile(p.item); err == nil && absentLine.Match(data) {
				t.Fatalf("%s has a %s: line; pick another absentKey", p.name, absentKey)
			}
		}
	}
}

// goAnswers is the Go's answer to each pair's four reads, in calls' order: GetFMText reads the
// item's bytes through the store, and fails as the redirect does when they cannot be read.
func goAnswers(r Reader, pairs []pair, gone int) [][]answer {
	out := make([][]answer, len(pairs))
	for i, p := range pairs {
		text := answer{rc: dieExit}
		if data, err := r.Store.ReadFile(p.item); err != nil {
			text.stderr = []byte(err.Error())
		} else {
			text = goAnswer(gone)(r.GetFMText(data, p.key))
		}
		out[i] = []answer{
			goAnswer(gone)(r.FM(p.item, p.key)),
			goAnswer(gone)(r.GetFM(p.item, p.key)),
			goAnswer(gone)(r.GetFMOrGone(p.item, p.key)),
			text,
		}
	}
	return out
}

// goAnswer turns a read's result into what bash would show: ErrGone as ITEM_GONE with nothing on
// stderr, any other error as die's line and status.
func goAnswer(gone int) func(out []byte, printed bool, err error) answer {
	return func(out []byte, _ bool, err error) answer {
		switch {
		case errors.Is(err, ErrGone):
			return answer{rc: gone}
		case err != nil:
			return answer{rc: dieExit, stderr: []byte("swarm: " + err.Error() + "\n")}
		}
		return answer{out: out}
	}
}

// runHarness runs the spec in one bash process (harnessRun), stopped at harnessBudget so go test's
// own deadline does not fire first, and logs how long each pass took. The harness sources root's
// bin/lib/binary.sh, whose binary_run starts bin (SWARMDEV_BIN), with SWARM_HOME root.
func runHarness(t *testing.T, bash, root, bin, prelude, boardSh, spec, tmp string) {
	t.Helper()
	// The test reads the harness and runs that copy, so go test's cache keys on it: bash's own reads
	// are not seen.
	text, err := os.ReadFile(filepath.Join("testdata", "harness.sh"))
	if err != nil {
		t.Fatal(err)
	}
	harness := filepath.Join(tmp, "harness.sh")
	writeFile(t, harness, text)
	progress := filepath.Join(tmp, "progress")
	d, ok := t.Deadline()
	binarySh := filepath.Join(root, "bin", "lib", "binary.sh")
	h := harnessRun{bash: bash, args: []string{harness, prelude, binarySh, boardSh, spec, progress}, tmp: tmp,
		env:     []string{"SWARM_HOME=" + root, "SWARMDEV_BIN=" + bin},
		timeout: harnessBudget(time.Until(d), ok), waitDelay: harnessWaitDelay}
	start := time.Now()
	out, err := h.run()
	logProgress(t, progress)
	if err != nil || len(out) > 0 {
		t.Fatalf("the harness: %v\n%s", err, out)
	}
	t.Logf("the harness ran in %s", time.Since(start).Round(time.Millisecond))
}

// harnessBudget is how long the harness may run: left, go test's time to its deadline, less
// deadlineMargin, or harnessTimeout when go test has no deadline (ok false).
func harnessBudget(left time.Duration, ok bool) time.Duration {
	if !ok {
		return harnessTimeout
	}
	return left - deadlineMargin
}

// logProgress logs, from the harness's progress file, how long each step took by bash's SECONDS
// (whole seconds), and the step a run that did not finish stopped in.
func logProgress(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Logf("no harness progress: %v", err)
		return
	}
	var steps [][]string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if f := strings.Fields(l); len(f) == 3 {
			steps = append(steps, f)
		}
	}
	for i, s := range steps {
		if s[0] == "end" {
			return
		}
		if i+1 == len(steps) {
			t.Logf("the harness stopped in %s %s, which started at %ss", s[0], filepath.Base(s[1]), s[2])
			return
		}
		from, _ := strconv.Atoi(s[2])
		to, _ := strconv.Atoi(steps[i+1][2])
		t.Logf("harness step %s %s: %ds", s[0], filepath.Base(s[1]), to-from)
	}
}

// harnessRun is one bash run of a harness: bash runs args, with an environment of PATH, HOME, TMPDIR
// (tmp) and env only, so no SWARM_ setting of the caller's reaches board.sh.
type harnessRun struct {
	bash      string
	args      []string
	tmp       string
	env       []string
	timeout   time.Duration
	waitDelay time.Duration
}

// run runs the harness in a process group of its own and returns its output. Past timeout it kills
// the whole group, the harness's background reads too, and fails with errHarnessTimeout. Once the
// group is killed, the wait gives up on the output pipe after waitDelay, which a process that left the
// group may still hold. It kills the group once the harness has ended too, so no read it left behind
// writes into the temp dir while the test removes it.
func (h harnessRun) run() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), h.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.bash, h.args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TMPDIR=" + h.tmp}, h.env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = h.waitDelay
	out, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%w (%s), its process group killed: %v", errHarnessTimeout, h.timeout.Round(time.Second), err)
	}
	return out, err
}

// readStatuses reads a pass's rc file: "<i> <call> <status>" per read.
func readStatuses(t *testing.T, dir string) map[string]int {
	t.Helper()
	data := readOut(t, dir, "rc")
	rcs := map[string]int{}
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		fields := strings.Fields(l)
		if len(fields) != 3 {
			t.Fatalf("%s/rc: bad line %q", dir, l)
		}
		rc, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatal(err)
		}
		rcs[fields[0]+"."+fields[1]] = rc
	}
	return rcs
}

// comparePass compares each of the pass's bash answers with the Go's: stdout, status and stderr byte
// for byte, but for an item that is there and cannot be read (and, for the stdin read, any item that
// cannot be read) only that both fail with something on stderr. It returns how many snapshot reads it
// let pass as the known bash bug (snapshotNewline).
func comparePass(t *testing.T, ps *pass) (allowed int) {
	t.Helper()
	rcs := readStatuses(t, ps.dir)
	bad := 0
	for i, p := range ps.pairs {
		_, readErr := os.ReadFile(p.item)
		_, lstatErr := os.Lstat(p.item)
		for c, call := range calls {
			id := strconv.Itoa(i) + "." + call
			rc, ok := rcs[id]
			if !ok {
				t.Fatalf("pass %s/%s: the harness has no status for %s %s %s", ps.proj.name, ps.name, call, p.name, p.key)
			}
			got := answer{rc: rc, out: readOut(t, ps.dir, id+".o"), stderr: readOut(t, ps.dir, id+".e")}
			want := ps.want[i][c]
			loose := readErr != nil && (lstatErr == nil || call == "stdin")
			if same(got, want, loose) {
				continue
			}
			if ps.name == snapshotPass && call == "fm" && snapshotNewline(got, want) {
				allowed++
				t.Logf("pass %s/%s, fm %s %s: allowed, a bash bug: the snapshot printed %q where the plain read prints %q",
					ps.proj.name, ps.name, p.name, p.key, got.out, want.out)
				continue
			}
			if bad++; bad <= maxMismatches {
				t.Errorf("pass %s/%s, %s %s %s: bash printed %q (exit %d, stderr %q), the Go %q (exit %d, stderr %q)",
					ps.proj.name, ps.name, call, p.name, p.key, got.out, got.rc, got.stderr, want.out, want.rc, want.stderr)
			}
		}
	}
	if bad > maxMismatches {
		t.Errorf("pass %s/%s: %d mismatches in all, %d of them named above", ps.proj.name, ps.name, bad, maxMismatches)
	}
	return allowed
}

// readOut is one of the harness's output files.
func readOut(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// snapshotNewline says got is the one known bash bug in a snapshot read of fm: the Go, which follows
// bash's plain read, printed a value with no newline (its line is the file's last and has none), and
// bash's snapshot printed the same value with a newline, as board_snap_read's printf '%s\n' always
// does. Callers read fm through $( ), which drops it.
func snapshotNewline(got, want answer) bool {
	return got.rc == 0 && want.rc == 0 && len(got.stderr) == 0 && len(want.stderr) == 0 &&
		len(want.out) > 0 && !bytes.HasSuffix(want.out, []byte("\n")) &&
		bytes.Equal(got.out, append(slices.Clone(want.out), '\n'))
}

// same says got and want agree: byte for byte, or, when loose, in both failing with something on
// stderr.
func same(got, want answer, loose bool) bool {
	if loose {
		return got.rc != 0 && want.rc != 0 && len(got.stderr) > 0 && len(want.stderr) > 0
	}
	return got.rc == want.rc && bytes.Equal(got.out, want.out) && bytes.Equal(got.stderr, want.stderr)
}

// TestHarnessTimeout: a harness that never ends fails with errHarnessTimeout soon after its timeout,
// as TestBashCompare's does well before go test's deadline, and leaves no process of its group
// behind. Each part of harnessRun.run has a case of its own. Without the group kill at the timeout,
// the wait for a child in the group lasts the whole waitDelay. Without WaitDelay, the wait for a
// child that left the group (set -m) and holds the output pipe lasts as long as that child. Without
// the kill after a clean exit, the read that harness left behind lives on.
func TestHarnessTimeout(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("no bash on PATH: %v", err)
	}
	const (
		timeout = 2 * time.Second
		// longDelay is a waitDelay the group kill must return well inside.
		longDelay  = 30 * time.Second
		shortDelay = 2 * time.Second
		// slack is the time past timeout (and shortDelay) a run may take to return on a loaded machine.
		slack = 5 * time.Second
		// outsideSleep is the outside child's sleep, in seconds: well past timeout, shortDelay and slack.
		outsideSleep = "40"
	)
	tmp := t.TempDir()
	for _, c := range []struct {
		name   string
		script string
		delay  time.Duration
		limit  time.Duration
	}{
		{"in the group", `sleep 600 & echo "$!" > "$1"; wait`, longDelay, timeout + slack},
		{"outside the group", "set -m\nsleep " + outsideSleep + ` & echo "$!" > "$1"; wait`, shortDelay, timeout + shortDelay + slack},
	} {
		pids := filepath.Join(tmp, "pids")
		h := neverRun(t, bash, tmp, c.script, pids)
		h.timeout, h.waitDelay = timeout, c.delay
		start := time.Now()
		_, err := h.run()
		took := time.Since(start)
		child := readPids(t, pids, 1)[0]
		t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
		if !errors.Is(err, errHarnessTimeout) {
			t.Errorf("%s: a harness that never ends failed with %v, not %q", c.name, err, errHarnessTimeout)
		}
		if took > c.limit {
			t.Errorf("%s: a harness that never ends took %s to stop, past %s", c.name, took.Round(time.Millisecond), c.limit)
		}
		if c.delay == longDelay && alive(child) {
			t.Errorf("%s: the harness's background child %d still runs after its timeout", c.name, child)
		}
	}

	pids := filepath.Join(tmp, "clean.pids")
	h := neverRun(t, bash, tmp, `sleep 600 > /dev/null 2>&1 & echo "$!" > "$1"`, pids)
	h.timeout, h.waitDelay = timeout, shortDelay
	if out, err := h.run(); err != nil || len(out) > 0 {
		t.Errorf("a harness that exits at once failed: %v\n%s", err, out)
	}
	if left := readPids(t, pids, 1)[0]; alive(left) {
		_ = syscall.Kill(left, syscall.SIGKILL)
		t.Errorf("the background child %d of a harness that exited still runs", left)
	}
}

// neverRun writes script, a stand-in harness that writes its child's process ID to pids, and
// returns a harnessRun of it.
func neverRun(t *testing.T, bash, tmp, script, pids string) harnessRun {
	t.Helper()
	path := filepath.Join(tmp, "stand-in.sh")
	writeFile(t, path, []byte(script+"\n"))
	return harnessRun{bash: bash, args: []string{path, pids}, tmp: tmp}
}

// readPids reads want process IDs, one to a line, from path.
func readPids(t *testing.T, path string, want int) []int {
	t.Helper()
	var ids []int
	for _, f := range strings.Fields(string(readOut(t, filepath.Dir(path), filepath.Base(path)))) {
		id, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if len(ids) != want {
		t.Fatalf("%s holds %d process IDs, not %d", path, len(ids), want)
	}
	return ids
}

// alive says process id still runs, giving a killed one up to aliveWait to be reaped by init.
func alive(id int) bool {
	const aliveWait = 5 * time.Second
	for end := time.Now().Add(aliveWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if syscall.Kill(id, 0) != nil {
			return false
		}
	}
	return true
}
