package reconcile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// goneTestData holds the cases of record.sh, the rows the bash gave for them and the fixture both sides run.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/reconcile/testdata/gone/record.sh
const goneTestData = "testdata/gone/"

// goneRig is one case's project, its GoneDeps and what they wrote.
type goneRig struct {
	t        *testing.T
	root     string
	d        GoneDeps
	out, err strings.Builder
}

// newGoneRig makes the project fixture.sh makes of place and steps, with record.sh's stubs.
func newGoneRig(t *testing.T, place, steps string) *goneRig {
	t.Helper()
	if strings.Contains(steps, "shut ") && os.Geteuid() == 0 {
		t.Skip("root reads a file of any mode")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &goneRig{t: t, root: t.TempDir()}
	cmd := exec.Command("bash", goneTestData+"fixture.sh", r.root, place, steps)
	cmd.Stderr = &r.err
	board, err := cmd.Output()
	if err != nil {
		t.Fatalf("fixture.sh: %v\n%s", err, r.err.String())
	}
	r.err.Reset()
	r.d = GoneDeps{
		FM:          frontmatter.Reader{Store: store.Files{}, Board: strings.TrimSpace(string(board)), ProjectDir: r.root + "/project"},
		BoardInRepo: place != "..",
		Repo:        git.Repo{},
		PRState:     goneTestPR,
		MergedBuild: func(slug string) (bool, error) {
			r.d.say("merged_build " + slug)
			if slug == "dies" {
				return false, errors.New("build died")
			}
			return slug == "kept", nil
		},
		Event: func(slug, outcome string) { r.d.say("event reconcile " + slug + " " + outcome) },
		Out:   &r.out, Err: &r.err,
	}
	return r
}

// goneTestPR is record.sh's pr_state.
func goneTestPR(url string) (string, error) {
	switch url[strings.LastIndexByte(url, '/')+1:] {
	case "7", "17":
		return "MERGED", nil
	case "8":
		return "OPEN", nil
	}
	return "", ErrReadsUnread
}

// run runs the rule over args and gives its exit, stdout, stderr and the paths left, as record.sh does.
func (r *goneRig) run(rule, args string) string {
	name, key, _ := strings.Cut(args, " ")
	item := r.d.FM.Board + "/" + name + ".md"
	var err error
	var text string
	switch rule {
	case "d":
		err = r.d.DropGone()
	case "m":
		var state GoneState
		state, err = r.d.GoneMerged(item)
		text = map[GoneState]string{GoneStateMerged: "merged", GoneStateUnread: "unread"}[state]
	case "f":
		text, err = r.d.FMGone(item, key)
	case "c":
		var data []byte
		data, err = r.d.GoneCopy(item)
		text = strings.TrimSuffix(string(data), "\n")
	}
	if text != "" {
		r.d.say(text)
	}
	code := "0"
	if err != nil {
		code = "1"
		r.d.warn("swarm: " + err.Error())
	}
	return strings.Join([]string{code, r.quote(r.out.String()), r.quote(r.err.String()), r.left()}, "\t")
}

// quote is text Go-quoted without its quotes, the case's root written ROOT.
func (r *goneRig) quote(text string) string {
	q := strconv.Quote(strings.ReplaceAll(text, r.root, "ROOT"))
	return q[1 : len(q)-1]
}

// left is the paths two or more levels under .swarm/, sorted.
func (r *goneRig) left() string {
	var paths []string
	swarm := r.d.FM.ProjectDir + "/.swarm"
	_ = filepath.WalkDir(swarm, func(p string, _ fs.DirEntry, err error) error {
		if rel := strings.TrimPrefix(p, swarm); err == nil && strings.Count(rel, "/") > 1 {
			paths = append(paths, "."+rel)
		}
		return nil
	})
	slices.Sort(paths)
	return strings.Join(paths, " ")
}

// TestGoneRecorded runs each rule over each case record.sh ran the bash over, on the same git repo, and
// wants the bash's exit, stdout, stderr and the files it left.
func TestGoneRecorded(t *testing.T) {
	cases, want := goneTestLines(t, "cases.tsv"), goneTestLines(t, "expected.tsv")
	if len(cases) < 2 || len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for i, line := range cases {
		f := strings.SplitN(line, "\t", 5)
		t.Run(f[0]+"-"+f[1], func(t *testing.T) {
			r := newGoneRig(t, f[2], f[4])
			if got := f[0] + "\t" + f[1] + "\t" + r.run(f[0], f[3]); got != want[i] {
				t.Errorf("got  %s\nbash %s", got, want[i])
			}
		})
	}
}

func goneTestLines(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(goneTestData + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// goneTestReview is a story off the board in review with one PR, its state and its escalated block.
const goneTestReview = `gone stories/g 'status: ready'; state stories/g 'status: review' "prs: $P/7"; block g`

// goneTestKept is what left gives while that story's state and block are kept.
const goneTestKept = "./board-state/stories ./board-state/stories/g ./escalated/g"

// TestGoneRateLimit holds a PR read GitHub's rate limit refused as DropGone's own error, not an unread PR
// or a board state that cannot be read, with nothing dropped.
func TestGoneRateLimit(t *testing.T) {
	r := newGoneRig(t, "board", goneTestReview)
	r.d.PRState = func(string) (string, error) { return "", fmt.Errorf("read: %w", &RateLimitError{Resets: "soon"}) }
	err := r.d.DropGone()
	var limit *RateLimitError
	if !errors.As(err, &limit) || strings.Contains(err.Error(), "board state") || r.err.Len() > 0 {
		t.Errorf("DropGone = %v, with stderr %q; want the rate-limit error alone", err, r.err.String())
	}
	if got := r.left(); got != goneTestKept {
		t.Errorf("left %q; want %q", got, goneTestKept)
	}
}

// goneTestRepo is git, with the run whose arguments start with fail ending as res and err say. It counts
// the runs and fails the test on one with no bound.
type goneTestRepo struct {
	iface.Repo
	t    *testing.T
	fail string
	res  iface.GitResult
	err  error
	runs int
}

func (g *goneTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	g.runs++
	if call.Bound != buildGitWait {
		g.t.Errorf("git %v ran with the bound %s; want %s", call.Args, call.Bound, buildGitWait)
	}
	if g.fail != "" && strings.HasPrefix(strings.Join(call.Args, " "), g.fail) {
		return g.res, g.err
	}
	return git.Repo{}.Run(call)
}

// TestGoneGitNoAnswer holds each git run that was cut or could not start as no answer: the story keeps its
// state and block, its build is not cleared, why is said, and the epic after it is still dropped.
func TestGoneGitNoAnswer(t *testing.T) {
	steps := goneTestReview + `; gone epics/e 'status: active'; state epics/e 'status: active'`
	cut := iface.GitResult{Code: -9, TimedOut: true, Stdout: "abc123\n"}
	for _, c := range []struct {
		name, fail string
		res        iface.GitResult
		err        error
	}{
		{"cat-file cut", "cat-file -e HEAD:board/stories/", cut, nil},
		{"log cut", "log -1 --format=%h HEAD -- board/stories/", cut, nil},
		{"show HEAD cut", "show HEAD:board/stories/", cut, nil},
		{"log for the copy cut", "log -1 --format=%H HEAD -- board/stories/", cut, nil},
		{"no start", "cat-file -e HEAD:board/stories/", iface.GitResult{}, errors.New("no git")},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newGoneRig(t, "board", steps)
			r.d.Repo = &goneTestRepo{t: t, fail: c.fail, res: c.res, err: c.err}
			if err := r.d.DropGone(); err != nil {
				t.Errorf("DropGone = %v; want nil", err)
			}
			if got, want := r.left(), "./board-state/epics "+goneTestKept; got != want {
				t.Errorf("left %q; want %q", got, want)
			}
			if r.out.Len() > 0 || !strings.HasPrefix(r.err.String(), "reconcile: g keeps its board state until the next reconcile: git ") {
				t.Errorf("stdout %q, stderr %q; want nothing, and why g keeps its state", r.out.String(), r.err.String())
			}
		})
	}
}

// TestGoneParentCut holds a cut read of the deleting commit's parent as no answer, never as no value.
func TestGoneParentCut(t *testing.T) {
	r := newGoneRig(t, "board", "gone stories/g 'repo: api'")
	sha, err := git.Repo{}.Run(iface.GitCall{Dir: r.d.FM.ProjectDir, Bound: buildGitWait, Args: []string{"rev-parse", "HEAD"}})
	if err != nil {
		t.Fatal(err)
	}
	r.d.Repo = &goneTestRepo{t: t, fail: "show " + strings.TrimSpace(sha.Stdout) + "^:", res: iface.GitResult{TimedOut: true}}
	if v, err := r.d.FMGone(r.d.FM.Board+"/stories/g.md", "repo"); v != "" || !errors.Is(err, ErrGoneGit) {
		t.Errorf("FMGone = %q, %v; want ErrGoneGit", v, err)
	}
}

// TestGoneLogStderr holds git log's stderr passed on, as the bash left it, and an item git never had kept.
func TestGoneLogStderr(t *testing.T) {
	r := newGoneRig(t, "board", "state stories/g 'status: ready'")
	r.d.Repo = &goneTestRepo{t: t, fail: "log", res: iface.GitResult{Code: 128, Stderr: "fatal: bad HEAD\n"}}
	if err := r.d.DropGone(); err != nil || r.err.String() != "fatal: bad HEAD\n" {
		t.Errorf("DropGone = %v, with stderr %q; want nil and git's line", err, r.err.String())
	}
	if got, want := r.left(), "./board-state/stories ./board-state/stories/g"; got != want {
		t.Errorf("left %q; want %q", got, want)
	}
}

// TestGoneOutsideNoGit holds that an item of a board outside the repo asks git nothing.
func TestGoneOutsideNoGit(t *testing.T) {
	r := newGoneRig(t, "..", "true")
	repo := &goneTestRepo{t: t}
	r.d.Repo = repo
	if v, err := r.d.FMGone(r.d.FM.Board+"/stories/g.md", "status"); v != "" || err != nil || repo.runs != 0 {
		t.Errorf("FMGone = %q, %v after %d git runs; want nothing, from none", v, err, repo.runs)
	}
}

// TestGoneDropFails holds a drop that fails as DropGone's error, under the name of bash's entry for it.
func TestGoneDropFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a folder of any mode")
	}
	r := newGoneRig(t, "board", "gone stories/g 'status: ready'; state stories/g 'status: ready'")
	dir := r.d.FM.ProjectDir + "/.swarm/board-state/stories"
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := r.d.DropGone(); !errors.Is(err, fs.ErrPermission) || !strings.HasPrefix(err.Error(), "_state-drop: ") {
		t.Errorf("DropGone = %v; want _state-drop's permission error", err)
	}
}
