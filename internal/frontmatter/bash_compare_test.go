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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// absentKey is the key no file has: every file is read for it too.
	absentKey = "no_such_key"
	// harnessTimeout bounds the one bash run when go test has no deadline (-timeout 0).
	harnessTimeout = 30 * time.Minute
	// deadlineMargin is the time left, at go test's deadline, to report what the harness did.
	deadlineMargin = 30 * time.Second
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

var (
	setFMKeysLine = regexp.MustCompile(`(?m)^SET_FM_KEYS="([^"]*)"$`)
	itemGoneLine  = regexp.MustCompile(`(?m)^ITEM_GONE=([0-9]+)$`)
	dieFunc       = regexp.MustCompile(`(?ms)^die\(\) \{$.*?^\}$`)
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
// report's snapshot. Where the item cannot be read, both only have to fail with something on stderr:
// sed's and awk's own words and codes differ between GNU and BSD. One bash bug is let pass, and must
// still be there (snapshotNewline): where bash's snapshot and plain reads differ, the Go follows the
// plain read.
func TestBashCompare(t *testing.T) {
	// Skipped on macOS until frontmatter-compare-hang lands: its bash harness hung past go test's
	// 10-minute limit on 4 macOS runs on 2026-12-07 and froze merges. Linux still runs it.
	if runtime.GOOS == "darwin" {
		t.Skip("skipped on macOS until frontmatter-compare-hang fixes the harness hang")
	}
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
	runHarness(t, bash, prelude, boardSh, specFile, tmp)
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

// writePrelude writes die, as bin/swarm.sh has it, with DIE_FILE and DIE_LEVEL as swarm.sh sets them
// outside a logged command, for the harness to source.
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
	p := filepath.Join(tmp, "prelude.sh")
	text := string(die) + "\nDIE_FILE=\"\"\nDIE_LEVEL=-1\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// newProject is a temp project under tmp named name, with BOARD its board folder.
func newProject(tmp, name, board string) *project {
	dir := filepath.Join(tmp, name)
	return &project{name: name, dir: dir, r: Reader{Store: store.Files{}, Board: filepath.Join(dir, board), ProjectDir: dir}}
}

// copyCorpus copies every regular file under src, dotfiles included and with no name filter, to its
// relative path under dst, lists it in the manifest as label/<rel>, and returns its pairs.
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
		pairs = append(pairs, pairsOf(name, to, data)...)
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

// runHarness runs the spec in one bash process, with an environment of PATH, HOME and TMPDIR only,
// so no SWARM_ setting of the caller's reaches board.sh.
func runHarness(t *testing.T, bash, prelude, boardSh, spec, tmp string) {
	t.Helper()
	timeout := harnessTimeout
	if d, ok := t.Deadline(); ok {
		timeout = time.Until(d) - deadlineMargin
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// The test reads the harness and runs that copy, so go test's cache keys on it: bash's own reads
	// are not seen.
	text, err := os.ReadFile(filepath.Join("testdata", "harness.sh"))
	if err != nil {
		t.Fatal(err)
	}
	harness := filepath.Join(tmp, "harness.sh")
	writeFile(t, harness, text)
	cmd := exec.CommandContext(ctx, bash, harness, prelude, boardSh, spec)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TMPDIR=" + tmp}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Fatalf("the harness: %v\n%s", err, out)
	}
	t.Logf("the harness ran in %s", time.Since(start).Round(time.Millisecond))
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
