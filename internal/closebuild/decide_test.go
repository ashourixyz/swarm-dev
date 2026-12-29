package closebuild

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
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// decideTestData holds the cases of record.sh, the rows bash gave for them, and the AGENT_KINDS
// and AGENT_NAME_MAX it ran with.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/closebuild/testdata/decide/record.sh
const decideTestData = "testdata/decide/"

// decideTestOrigin is the origin URL the git stub gives.
const decideTestOrigin = "https://github.com/o/r"

// decideTestCut is the case whose gh run TestDecide cuts short in place of gh-fail-quiet's failing
// one: bash gave gh no bound, so a cut must read as that failure, with its line and status.
const decideTestCut = "gh-fail-quiet"

// decideCase is one cases.tsv row, as record.sh reads it.
type decideCase struct {
	rule, name, slug    string
	drop, pane, origin  bool
	ghExit              int
	ghOut, ghErr, story string
	noStory             bool
}

// decideRow is one expected.tsv row: what bash gave for a case.
type decideRow struct {
	status         int
	stdout, stderr string
}

// TestDecide runs FailedBuild and ImpossibleRefused over each case record.sh ran the bash over, and
// wants bash's status, stdout and stderr. Each case's comment in cases.tsv's name says what it holds;
// the auto-open case goes red if an open PR with auto-merge set reads as not merging, and the
// kind-empty cases go red if an empty kind reads as no agent's.
func TestDecide(t *testing.T) {
	kinds := strings.TrimSpace(decideRead(t, "kinds"))
	max, err := strconv.Atoi(strings.TrimSpace(decideRead(t, "namemax")))
	if err != nil {
		t.Fatalf("namemax: %v", err)
	}
	want := decideRows(t)
	cases := decideCases(t)
	if len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for _, c := range cases {
		t.Run(c.rule+"-"+c.name, func(t *testing.T) {
			w, ok := want[c.rule+"\t"+c.name]
			if !ok {
				t.Fatalf("expected.tsv has no row for %s %s", c.rule, c.name)
			}
			got := decideRun(t, c, kinds, max, false)
			if got != w {
				t.Errorf("got status %d, stdout %q, stderr %q\nwant status %d, stdout %q, stderr %q",
					got.status, got.stdout, got.stderr, w.status, w.stdout, w.stderr)
			}
		})
	}
	// If FailedBuild reads a gh run cut at its bound as anything but gh failing, this goes red.
	t.Run("f-gh-cut-at-its-bound", func(t *testing.T) {
		i := slices.IndexFunc(cases, func(c decideCase) bool { return c.rule == "f" && c.name == decideTestCut })
		if i < 0 {
			t.Fatalf("cases.tsv has no f %s case", decideTestCut)
		}
		if got, w := decideRun(t, cases[i], kinds, max, true), want["f\t"+decideTestCut]; got != w {
			t.Errorf("got %+v, want %+v", got, w)
		}
	})
}

// decideRun lays case c out under a new root, runs its rule, and gives what it gave with the root
// written ROOT, as record.sh wrote it. cut makes gh's run cut short at its bound.
func decideRun(t *testing.T, c decideCase, kinds string, max int, cut bool) decideRow {
	t.Helper()
	root := t.TempDir()
	project := root + "/project"
	board := project + "/board"
	state := project + "/.swarm/state"
	for _, dir := range []string{board + "/stories", project + "/.git", state, root + "/repos"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if !c.noStory {
		decideWrite(t, board+"/stories/"+c.slug+".md", c.story)
	}
	name := agentnames.Cut(c.slug, max)
	decideWrite(t, state+"/tabs", "w:p1 "+name+"\n")
	pane := "w:p9"
	if c.pane {
		pane = "w:p1"
	}
	list := `{"result":{"agents":[{"name":"` + name + `","pane_id":"` + pane + `"}]}}`
	host := &decideHost{c: c, cut: cut}
	var stderr bytes.Buffer
	d := Deps{
		FM:       frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: project},
		ReposDir: root + "/repos",
		State:    state,
		NameMax:  max,
		Kinds:    kinds,
		List:     func() []byte { return []byte(list) },
		Repo:     decideRepo{dir: project, ok: c.origin},
		Host:     host,
		Stderr:   &stderr,
	}
	var got decideRow
	if c.rule == "f" {
		prs, code := d.FailedBuild(c.slug, c.drop)
		got.status = code
		if code == Failed {
			got.stdout = prs + "\n"
		}
	} else {
		why, refused := d.ImpossibleRefused(c.slug)
		got.status = 1
		if refused {
			got.status, got.stdout = 0, why+"\n"
		}
	}
	if host.ran && (host.left <= 0 || host.left > FailedBuildGhSeconds*time.Second) {
		t.Errorf("gh ran with %v left, want a bound of at most %d s", host.left, FailedBuildGhSeconds)
	}
	got.stdout = strings.ReplaceAll(got.stdout, root, "ROOT")
	got.stderr = strings.ReplaceAll(stderr.String(), root, "ROOT")
	return got
}

// decideRepo is the git record.sh stubs: it answers `git -C <dir> remote get-url origin` alone.
type decideRepo struct {
	iface.Repo
	dir string
	ok  bool
}

func (r decideRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	if c.Dir != r.dir || !slices.Equal(c.Args, []string{"remote", "get-url", "origin"}) || c.Bound <= 0 {
		return iface.GitResult{Code: 99, Stderr: "unexpected git -C " + c.Dir + " " + strings.Join(c.Args, " ") + "\n"}, nil
	}
	if !r.ok {
		return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
	}
	return iface.GitResult{Stdout: decideTestOrigin + "\n"}, nil
}

// decideHost is the gh record.sh stubs: it answers failed_build's one gh pr list alone, and keeps how
// long its context had left.
type decideHost struct {
	c    decideCase
	cut  bool
	ran  bool
	left time.Duration
}

func (h *decideHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.ran = true
	if dl, ok := ctx.Deadline(); ok {
		h.left = time.Until(dl)
	}
	want := []string{"pr", "list", "-R", decideTestOrigin, "--head", "story/" + h.c.slug, "--state", "all",
		"--json", "number,state,url,autoMergeRequest,headRefOid"}
	if !slices.Equal(args, want) {
		return iface.GhResult{Exit: 99, Stderr: []byte("unexpected gh " + strings.Join(args, " ") + "\n")}
	}
	if h.cut {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Exit: h.c.ghExit, Stdout: []byte(h.c.ghOut), Stderr: []byte(h.c.ghErr)}
}

// decideCases reads cases.tsv as record.sh does.
func decideCases(t *testing.T) []decideCase {
	t.Helper()
	var out []decideCase
	for _, line := range strings.Split(strings.TrimRight(decideRead(t, "cases.tsv"), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 10 {
			t.Fatalf("cases.tsv: %d fields in %q", len(f), line)
		}
		c := decideCase{rule: f[0], name: f[1], slug: f[2], drop: f[3] == "1", pane: f[4] == "1", origin: f[5] == "ok",
			ghOut: decideField(f[7]), ghErr: decideField(f[8]), story: decideField(f[9]), noStory: f[9] == "-"}
		if f[6] != "-" {
			n, err := strconv.Atoi(f[6])
			if err != nil {
				t.Fatalf("cases.tsv: gh_exit %q: %v", f[6], err)
			}
			c.ghExit = n
		}
		out = append(out, c)
	}
	return out
}

// decideField is a cases.tsv field as it stands for: - is empty, and \n is a newline.
func decideField(v string) string {
	if v == "-" {
		return ""
	}
	return strings.ReplaceAll(v, `\n`, "\n")
}

// decideRows reads expected.tsv, keyed by rule and case.
func decideRows(t *testing.T) map[string]decideRow {
	t.Helper()
	rows := map[string]decideRow{}
	for _, line := range strings.Split(strings.TrimRight(decideRead(t, "expected.tsv"), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			t.Fatalf("expected.tsv: %d fields in %q", len(f), line)
		}
		status, err := strconv.Atoi(f[2])
		if err != nil {
			t.Fatalf("expected.tsv: status %q: %v", f[2], err)
		}
		out, err1 := strconv.Unquote(`"` + f[3] + `"`)
		errText, err2 := strconv.Unquote(`"` + f[4] + `"`)
		if err1 != nil || err2 != nil {
			t.Fatalf("expected.tsv: a field of %q does not unquote", line)
		}
		rows[f[0]+"\t"+f[1]] = decideRow{status: status, stdout: out, stderr: errText}
	}
	return rows
}

// decideRead is a file of decideTestData.
func decideRead(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(decideTestData, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// decideWrite writes text to path.
func decideWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
