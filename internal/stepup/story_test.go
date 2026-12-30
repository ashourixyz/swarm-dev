package stepup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// storyTestData holds the cases of record.sh, the rows bash gave for them, and the AGENT_KINDS it
// ran with.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/stepup/testdata/story/record.sh
const storyTestData = "testdata/story/"

// storyTestOrigin is the origin URL the git stub gives.
const storyTestOrigin = "https://github.com/o/r"

// storyTestHoldExit is the exit record.sh's stub of the holds read gave for holds it cannot read: the binary's
// holdFailed, which the entry passes as HoldExit.
const storyTestHoldExit = 3

// storyTestCut is the case whose gh run TestStory cuts short in place of gh-fail's failing one: bash
// gave gh no bound, so a cut must read as that failure, with its line.
const storyTestCut = "gh-fail"

// storyCase is one cases.tsv row, as record.sh reads it.
type storyCase struct {
	name, slug, hold    string
	origin, wt, noStory bool
	ghExit              int
	ghOut, story        string
}

// storyRow is one expected.tsv row: what bash gave for a case.
type storyRow struct {
	status         int
	stdout, stderr string
}

// TestStory runs Story over each case record.sh ran the bash over, and wants bash's status, stdout and
// stderr: the refusal as die printed it, or STEP_SRC, STEP_PR and STEP_PRS a line each. cases.tsv's
// names say what each holds: auto-merge goes red if an auto-merging PR is let through, held-by if
// held_by: is ignored, lead-hold if the lead's hold is, and holds-unread if a log that cannot be read
// reads as no hold.
func TestStory(t *testing.T) {
	kinds := strings.TrimSpace(storyRead(t, "kinds"))
	want := storyRows(t)
	cases := storyCases(t)
	if len(want) != len(cases) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, ok := want[c.name]
			if !ok {
				t.Fatalf("expected.tsv has no row for %s", c.name)
			}
			storyWant(t, storyRun(t, c, kinds, false), w)
		})
	}
	// If Story reads a gh run cut at its bound as anything but gh failing, this goes red.
	t.Run("gh-cut-at-its-bound", func(t *testing.T) {
		i := slices.IndexFunc(cases, func(c storyCase) bool { return c.name == storyTestCut })
		if i < 0 {
			t.Fatalf("cases.tsv has no %s case", storyTestCut)
		}
		storyWant(t, storyRun(t, cases[i], kinds, true), want[storyTestCut])
	})
}

// storyRun lays case c out under a new root, runs Story, and gives what it gave as record.sh wrote it,
// the root written ROOT. cut makes gh's run cut short at its bound.
func storyRun(t *testing.T, c storyCase, kinds string, cut bool) storyRow {
	t.Helper()
	root := t.TempDir()
	project := root + "/project"
	board := project + "/board"
	for _, dir := range []string{board + "/stories", project + "/.git", project + "/.swarm", root + "/repos"} {
		storyNoErr(t, os.MkdirAll(dir, 0o755))
	}
	if c.wt {
		storyNoErr(t, os.MkdirAll(root+"/project-wt/"+c.slug, 0o755))
	}
	if !c.noStory {
		storyWrite(t, board+"/stories/"+c.slug+".md", c.story)
	}
	log := project + "/.swarm/events.tsv"
	switch {
	case c.hold == "fail":
		storyNoErr(t, os.Mkdir(log, 0o755)) // a log that cannot be read
	case strings.HasPrefix(c.hold, "lead:"):
		storyWrite(t, log, "2026-12-22T10:00:00Z\t"+hold.Command+"\t"+c.slug+"\tw:lead\t"+hold.LeadOutcome(strings.TrimPrefix(c.hold, "lead:"))+"\n")
	}
	host := &storyHost{c: c, cut: cut}
	var stderr bytes.Buffer
	d := StoryDeps{
		FM:       frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: project},
		ReposDir: root + "/repos", Kinds: kinds, EventsLog: log, HoldExit: storyTestHoldExit,
		Repo: storyRepo{dir: project, ok: c.origin}, Host: host, Stderr: &stderr,
	}
	b, err := Story(d, c.slug)
	got := storyRow{stdout: b.Src + "\n" + b.PR + "\n" + b.PRs + "\n"}
	if err != nil {
		got = storyRow{status: 1, stdout: err.Error() + "\n"}
	}
	if host.ran && (host.left <= 0 || host.left > StoryGhSeconds*time.Second) {
		t.Errorf("gh ran with %v left, want a bound of at most %d s", host.left, StoryGhSeconds)
	}
	got.stdout = strings.ReplaceAll(got.stdout, root, "ROOT")
	got.stderr = strings.ReplaceAll(stderr.String(), root, "ROOT")
	return got
}

// storyRepo is the git record.sh stubs: it answers `git -C <dir> remote get-url origin` alone.
type storyRepo struct {
	iface.Repo
	dir string
	ok  bool
}

func (r storyRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	if c.Dir != r.dir || !slices.Equal(c.Args, []string{"remote", "get-url", "origin"}) || c.Bound <= 0 {
		return iface.GitResult{Code: 99, Stderr: "unexpected git -C " + c.Dir + " " + strings.Join(c.Args, " ") + "\n"}, nil
	}
	if !r.ok {
		return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
	}
	return iface.GitResult{Stdout: storyTestOrigin + "\n"}, nil
}

// storyHost is the gh record.sh stubs: it answers step_up_story's one gh pr list alone, and keeps how
// long its context had left.
type storyHost struct {
	c    storyCase
	cut  bool
	ran  bool
	left time.Duration
}

func (h *storyHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.ran = true
	if dl, ok := ctx.Deadline(); ok {
		h.left = time.Until(dl)
	}
	want := []string{"pr", "list", "-R", storyTestOrigin, "--head", "story/" + h.c.slug, "--state", "all",
		"--json", "state,url,autoMergeRequest"}
	if !slices.Equal(args, want) {
		return iface.GhResult{Exit: 99, Stderr: []byte("unexpected gh " + strings.Join(args, " ") + "\n")}
	}
	if h.cut {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Exit: h.c.ghExit, Stdout: []byte(h.c.ghOut), Stderr: []byte("gh-said\n")}
}

// storyCases reads cases.tsv as record.sh does.
func storyCases(t *testing.T) []storyCase {
	t.Helper()
	var out []storyCase
	for _, line := range strings.Split(strings.TrimRight(storyRead(t, "cases.tsv"), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 8 {
			t.Fatalf("cases.tsv: %d fields in %q", len(f), line)
		}
		n, err := strconv.Atoi(f[5])
		if err != nil {
			t.Fatalf("cases.tsv: gh_exit %q: %v", f[5], err)
		}
		out = append(out, storyCase{name: f[0], slug: f[1], hold: f[2], origin: f[3] == "ok", wt: f[4] == "1", ghExit: n,
			ghOut: storyField(f[6]), story: storyField(f[7]), noStory: f[7] == "-"})
	}
	return out
}

// storyField is a cases.tsv field as it stands for: - is empty, and \n is a newline.
func storyField(v string) string {
	if v == "-" {
		return ""
	}
	return strings.ReplaceAll(v, `\n`, "\n")
}

// storyRows reads expected.tsv, keyed by case.
func storyRows(t *testing.T) map[string]storyRow {
	t.Helper()
	rows := map[string]storyRow{}
	for _, line := range strings.Split(strings.TrimRight(storyRead(t, "expected.tsv"), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv: %d fields in %q", len(f), line)
		}
		status, err := strconv.Atoi(f[1])
		if err != nil {
			t.Fatalf("expected.tsv: status %q: %v", f[1], err)
		}
		out, err1 := strconv.Unquote(`"` + f[2] + `"`)
		errText, err2 := strconv.Unquote(`"` + f[3] + `"`)
		if err1 != nil || err2 != nil {
			t.Fatalf("expected.tsv: a field of %q does not unquote", line)
		}
		rows[f[0]] = storyRow{status: status, stdout: out, stderr: errText}
	}
	return rows
}

// storyRead is a file of storyTestData.
func storyRead(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(storyTestData, name))
	storyNoErr(t, err)
	return string(b)
}

// storyWrite writes text to path.
func storyWrite(t *testing.T, path, text string) {
	t.Helper()
	storyNoErr(t, os.WriteFile(path, []byte(text), 0o644))
}

// storyWant fails t when got is not want.
func storyWant(t *testing.T, got, want storyRow) {
	t.Helper()
	if got != want {
		t.Errorf("got status %d, stdout %q, stderr %q\nwant status %d, stdout %q, stderr %q",
			got.status, got.stdout, got.stderr, want.status, want.stdout, want.stderr)
	}
}

// storyNoErr stops t on a setup step that failed.
func storyNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
