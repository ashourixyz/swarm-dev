package release

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fixesJSON holds release_fixes' cases, each recorded from bin/lib/board.sh's origin_nwo,
// release_memo, release_fixes and release_changes under bash 3.2 on the fixture fixesBuild makes: the
// files .swarm/ held before, what the gate and gh answer, and what the bash printed, called and left
// in .swarm/ after. commits holds the fixture's SHAs in the recording run, so a fixture that no
// longer builds the same commits fails before any case runs, as the memo's key holds them.
const fixesJSON = "testdata/fixes.json"

// fixesFixtureEnv, when set, names a folder TestFixesFixture builds the fixture in and keeps, with its
// SHAs in shas.tsv there, for the recording run. Unset, that test skips.
const fixesFixtureEnv = "FIXES_FIXTURE"

// fixesTestWait is the NonFixWait the deadline cases set, and the wait they expect.
const (
	fixesTestWait     = "7"
	fixesTestWaitWant = 7 * time.Second
)

// fixesGh is what the stand-in gh prints on stdout and exits with.
type fixesGh struct {
	Stdout string `json:"stdout"`
	Exit   int    `json:"exit"`
}

// fixesGateSpec is what the stand-in gate gives: its lines, and with Fails a failure whose why is Why.
type fixesGateSpec struct {
	Lines []string `json:"lines"`
	Why   string   `json:"why"`
	Fails bool     `json:"fails"`
}

// fixesWant is what the bash printed (lines, ok as its exit 0), the gate and gh calls it made, and
// the files .swarm/ held after; a nil file is one that is not there.
type fixesWant struct {
	Lines      []string   `json:"lines"`
	OK         bool       `json:"ok"`
	GateCalls  [][]string `json:"gate_calls"`
	GhCalls    [][]string `json:"gh_calls"`
	Memo       *string    `json:"memo"`
	OriginFile *string    `json:"origin_file"`
}

type fixesCase struct {
	Name         string        `json:"name"`
	InRepo       bool          `json:"in_repo"`
	SwarmDir     bool          `json:"swarm_dir"`
	Origin       string        `json:"origin"` // the origin remote's URL, "" for none
	Tag          string        `json:"tag"`
	Now          int64         `json:"now"`
	MemoBefore   *string       `json:"memo_before"`
	OriginBefore *string       `json:"origin_before"`
	Gate         fixesGateSpec `json:"gate"`
	Gh           fixesGh       `json:"gh"`
	Want         *fixesWant    `json:"want"`
}

type fixesData struct {
	Commits map[string]string `json:"commits"`
	Cases   []fixesCase       `json:"cases"`
}

// fixesRead reads fixesJSON, failing the test when it has no cases or a case has no recorded want.
func fixesRead(t *testing.T) fixesData {
	t.Helper()
	b, err := os.ReadFile(fixesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d fixesData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", fixesJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", fixesJSON, len(d.Cases), len(d.Commits))
	}
	for _, c := range d.Cases {
		if c.Want == nil {
			t.Fatalf("%s: case %q has no recorded want", fixesJSON, c.Name)
		}
	}
	return d
}

// fixesBuild makes the fixture under root: the repo at root/proj, its board in docs/, a tag v1.0.0
// on its first commit and main on its second. It has no origin remote: each case sets its own, with
// origin/main (fixesSetOrigin).
func fixesBuild(t *testing.T, root string) *nonfixRulesRepo {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: nonfixRulesEnv(cfg), shas: map[string]string{}}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	f.write("docs/stories/README.md", "# Stories\n")
	f.write("bin/a", "a\n")
	f.commit("one")
	f.git("tag", "v1.0.0")
	f.write("bin/a", "b\n")
	f.commit("two")
	return f
}

// TestFixesFixture builds the fixture for the recording run and writes its SHAs to shas.tsv.
func TestFixesFixture(t *testing.T) {
	root := os.Getenv(fixesFixtureEnv)
	if root == "" {
		t.Skip(fixesFixtureEnv + " is unset: no recording run")
	}
	f := fixesBuild(t, root)
	var b strings.Builder
	for _, n := range f.order {
		b.WriteString(n + "\t" + f.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixesIsolate points the git adapter's own calls at the fixture's config under root for the rest of
// t, as fixesBuild's calls are, so a user's url.<x>.insteadOf cannot rewrite the origin the cases read.
func fixesIsolate(t *testing.T, root string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// fixesSetOrigin makes the fixture's origin remote url, or removes it for "". A remove takes
// origin/main with it, so it is set again to main.
func fixesSetOrigin(f *nonfixRulesRepo, url string) {
	f.t.Helper()
	cmd := exec.Command("git", "-C", f.dir, "remote")
	cmd.Env = f.env
	out, err := cmd.Output()
	if err != nil {
		f.t.Fatal(err)
	}
	if slices.Contains(strings.Fields(string(out)), "origin") {
		f.git("remote", "remove", "origin")
	}
	if url != "" {
		f.git("remote", "add", "origin", url)
	}
	f.git("update-ref", "refs/remotes/origin/main", "refs/heads/main")
}

// fixesHost is a stand-in gh: it keeps each call's args and context, and answers with gh.
type fixesHost struct {
	gh    fixesGh
	calls *[][]string
	ctxs  *[]context.Context
}

func (h fixesHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, slices.Clone(args))
	*h.ctxs = append(*h.ctxs, ctx)
	if ctx.Err() != nil {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Stdout: []byte(h.gh.Stdout), Exit: h.gh.Exit}
}

// fixesGate is a stand-in gate answering spec, keeping each call's args.
func fixesGate(spec fixesGateSpec, calls *[][]string) FixesGate {
	return func(repo, from, ref string) ([]string, error) {
		*calls = append(*calls, []string{repo, from, ref})
		if spec.Fails {
			return slices.Clone(spec.Lines), errors.New(spec.Why)
		}
		return slices.Clone(spec.Lines), nil
	}
}

// fixesFile is path's bytes, or nil when it is not there.
func fixesFile(t *testing.T, path string) *string {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	return &s
}

// fixesSeed makes .swarm/ hold what c says it held before: the folder or not, and each file.
func fixesSeed(t *testing.T, dir string, c fixesCase) {
	t.Helper()
	swarm := filepath.Join(dir, fixesSwarmDir)
	if err := os.RemoveAll(swarm); err != nil {
		t.Fatal(err)
	}
	if !c.SwarmDir {
		return
	}
	if err := os.Mkdir(swarm, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]*string{fixesMemoName: c.MemoBefore, fixesOriginName: c.OriginBefore} {
		if text != nil {
			if err := os.WriteFile(filepath.Join(swarm, name), []byte(*text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// fixesDeps is the Deps a case runs under: the real git and store over the fixture, the stand-in gh,
// and the clock at now.
func fixesDeps(dir string, c fixesCase, host iface.CodeHost) Deps {
	now := time.Unix(c.Now, 0)
	return Deps{
		Repo:        git.Repo{},
		Host:        host,
		Store:       store.Files{},
		Clock:       func() time.Time { return now },
		ProjectDir:  dir,
		Board:       filepath.Join(dir, "docs"),
		BoardRel:    "docs/",
		BoardInRepo: c.InRepo,
	}
}

// TestReleaseFixes runs each recorded case through ReleaseFixes and checks the lines, the exit, the
// gate and gh calls and the bytes left in .swarm/ against the bash's. Each case's .swarm/ starts with
// the bytes the bash wrote in an earlier case, so the Go reads the bash's files, and each file the Go
// writes must equal the bash's byte for byte. It goes red when a memo is read at fixesRetry old or
// under another rule, when a failed answer is memoed, when the origin cache is read for another URL
// (or a line with no newline, or a name not lower-case), when a file's format moves, and when a board
// outside the repo reads its origin.
func TestReleaseFixes(t *testing.T) {
	nonfixRulesUnsetGit(t)
	data := fixesRead(t)
	root := t.TempDir()
	f := fixesBuild(t, root)
	fixesIsolate(t, root)
	for _, n := range f.order {
		if data.Commits[n] != f.shas[n] {
			t.Fatalf("fixture commit %s is %s, recorded as %s: the fixture no longer builds the recorded commits", n, f.shas[n], data.Commits[n])
		}
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			fixesSetOrigin(f, c.Origin)
			fixesSeed(t, f.dir, c)
			var gateCalls, ghCalls [][]string
			var ctxs []context.Context
			d := fixesDeps(f.dir, c, fixesHost{gh: c.Gh, calls: &ghCalls, ctxs: &ctxs})
			// The walk starts at the tag's commit, which the recorded calls name by its local ref.
			tag := OriginTag{Name: c.Tag, Commit: "refs/tags/" + c.Tag}
			lines, ok := d.ReleaseFixes(fixesGate(c.Gate, &gateCalls), tag, "main")
			w := c.Want
			if !slices.Equal(lines, w.Lines) || ok != w.OK {
				t.Errorf("got %q ok %v, want %q ok %v", lines, ok, w.Lines, w.OK)
			}
			if !slices.EqualFunc(gateCalls, w.GateCalls, slices.Equal) {
				t.Errorf("gate calls %q, want %q", gateCalls, w.GateCalls)
			}
			if !slices.EqualFunc(ghCalls, w.GhCalls, slices.Equal) {
				t.Errorf("gh calls %q, want %q", ghCalls, w.GhCalls)
			}
			for _, ctx := range ctxs {
				if dl, has := ctx.Deadline(); !has || time.Until(dl) > nonfixWaitDefault*time.Second {
					t.Errorf("gh ran with deadline %v (set %v), want one at most %ds ahead", dl, has, nonfixWaitDefault)
				}
			}
			for name, want := range map[string]*string{fixesMemoName: w.Memo, fixesOriginName: w.OriginFile} {
				got := fixesFile(t, filepath.Join(f.dir, fixesSwarmDir, name))
				if (got == nil) != (want == nil) || (got != nil && *got != *want) {
					t.Errorf(".swarm/%s holds %s, want %s", name, fixesShow(got), fixesShow(want))
				}
			}
		})
	}
}

// fixesShow is a file's bytes quoted, or "no file".
func fixesShow(s *string) string {
	if s == nil {
		return "no file"
	}
	b, _ := json.Marshal(*s)
	return string(b)
}

// TestFixesDeadline checks origin_nwo's gh bound, which the recorded cases cannot: under a report gh
// runs with the report's deadline, a deadline less than fixesMinLeft ahead starts no gh, and with no
// report gh gets SWARM_NON_FIX_WAIT seconds, 30 for a value that is not a whole number above 0. A cut
// fails with the line gh failing gives, and writes no cache. It goes red when gh runs unbounded or
// past the report, when a past deadline still starts gh, or when the wait is read wrongly.
func TestFixesDeadline(t *testing.T) {
	nonfixRulesUnsetGit(t)
	root := t.TempDir()
	f := fixesBuild(t, root)
	fixesIsolate(t, root)
	const origin = "https://github.com/Owner/Repo.git"
	fixesSetOrigin(f, origin)
	answer := fixesGh{Stdout: `{"nameWithOwner": "Owner/Repo"}`}
	run := func(t *testing.T, end time.Time, wait string) (string, []context.Context, error) {
		t.Helper()
		fixesSeed(t, f.dir, fixesCase{SwarmDir: true})
		var calls [][]string
		var ctxs []context.Context
		d := fixesDeps(f.dir, fixesCase{InRepo: true}, fixesHost{gh: answer, calls: &calls, ctxs: &ctxs})
		d.Clock = time.Now
		d.ReportEnd, d.NonFixWait = end, wait
		own, err := d.OriginNWO()
		return own, ctxs, err
	}
	t.Run("report deadline", func(t *testing.T) {
		end := time.Now().Add(time.Hour)
		own, ctxs, err := run(t, end, fixesTestWait)
		if err != nil || own != "owner/repo" || len(ctxs) != 1 {
			t.Fatalf("got %q, %v and %d gh calls; want owner/repo, no error and 1", own, err, len(ctxs))
		}
		if dl, has := ctxs[0].Deadline(); !has || !dl.Equal(end) {
			t.Errorf("gh deadline %v (set %v), want the report's %v", dl, has, end)
		}
	})
	for _, tc := range []struct {
		name string
		left time.Duration
	}{{"report deadline past", -time.Second}, {"report deadline under a millisecond", fixesMinLeft / 2}} {
		t.Run(tc.name, func(t *testing.T) {
			own, ctxs, err := run(t, time.Now().Add(tc.left), "")
			want := "gh repo view named no GitHub repo for " + origin + " (or gave no answer in time)"
			if err == nil || err.Error() != want || own != "" || len(ctxs) != 0 {
				t.Fatalf("got %q, %v and %d gh calls; want the failure %q and none", own, err, len(ctxs), want)
			}
			if got := fixesFile(t, filepath.Join(f.dir, fixesSwarmDir, fixesOriginName)); got != nil {
				t.Errorf("a cut read cached %s", fixesShow(got))
			}
		})
	}
	for _, tc := range []struct {
		wait string
		want time.Duration
	}{{fixesTestWait, fixesTestWaitWant}, {"", nonfixWaitDefault * time.Second}, {"0", nonfixWaitDefault * time.Second}, {"07", nonfixWaitDefault * time.Second}, {"1.5", nonfixWaitDefault * time.Second}} {
		t.Run("wait "+tc.wait, func(t *testing.T) {
			before := time.Now()
			_, ctxs, err := run(t, time.Time{}, tc.wait)
			if err != nil || len(ctxs) != 1 {
				t.Fatalf("got %v and %d gh calls; want no error and 1", err, len(ctxs))
			}
			dl, has := ctxs[0].Deadline()
			if !has || dl.Before(before.Add(tc.want)) || dl.After(time.Now().Add(tc.want)) {
				t.Errorf("gh deadline %v (set %v), want %v after the call", dl, has, tc.want)
			}
		})
	}
}
