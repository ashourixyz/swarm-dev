package noagent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// exitDir holds one folder per case, expected.tsv, asks and max, which record.sh wrote from the bash:
// one row a function run, <function> TAB <case> TAB <status> TAB <stdout>, the stdout Go-quoted
// without its quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/noagent/testdata/exit/record.sh
const exitDir = "testdata/exit"

// The functions a row names, each the bash function its Go replaces.
const (
	exitFnExit     = "no_agent_exit"
	exitFnTheirs   = "no_agent_theirs"
	exitFnHeld     = "pr_held"
	exitFnGranted  = "no_agent_granted"
	exitFnBrief    = "review_brief_url"
	exitFnReviewPR = "no_review_pr"
	exitFnBusy     = "no_agent_busy"
	exitFnResend   = "resend_busy"
	exitFnRunning  = "step_up_running"
	exitFnClosed   = "step_up_closed"
)

// exitCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var exitCases = []string{
	"exit-ready-restart", "exit-ready-held-by", "exit-ready-no-worktree", "exit-ready-no-builder",
	"exit-ready-no-repo", "exit-review-pass", "exit-review-two-prs", "exit-review-no-pr",
	"exit-review-no-origin", "exit-review-39hex", "exit-review-no-pass", "exit-review-no-findings",
	"theirs-costs-money", "theirs-pr-money", "theirs-pr-unreadable", "theirs-none", "theirs-ready",
	"theirs-no-prs", "theirs-no-prs-money",
	"granted-merge", "granted-none", "granted-empty", "granted-fail",
	"brief-url", "brief-none", "brief-second-line", "brief-no-newline",
	"noreviewpr-wrote", "noreviewpr-wrote-no-brief", "noreviewpr-not-wrote", "noreviewpr-two", "noreviewpr-none",
	"busy-tell", "busy-tell-name", "busy-wait-pr", "busy-merge", "busy-none",
	"resend-builder", "resend-review", "resend-conduct", "resend-backlog", "resend-backlog-unset",
	"resend-next", "resend-next-builder", "resend-long", "resend-none", "resend-wait", "resend-wait-flag",
	"resend-wait-digits", "resend-wait-unset", "resend-wait-tell",
	"stepup-live", "stepup-inner", "stepup-zeros", "stepup-other", "stepup-last-word", "stepup-dead",
	"stepup-alive-now", "stepup-none", "stepup-no-pid", "stepup-no-newline", "stepup-last-pid",
	"stepup-closed", "stepup-closed-not-whole", "stepup-closed-no-newline",
}

// exitRow is one recorded run: its function, case, exit status and stdout.
type exitRow struct {
	fn, name, stdout string
	status           int
}

func exitLoad(t *testing.T) []exitRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(exitDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []exitRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv row %q has %d fields, want 4", l, len(f))
		}
		status, err := strconv.Atoi(f[2])
		if err != nil {
			t.Fatalf("expected.tsv row %q: %v", l, err)
		}
		v, err := strconv.Unquote(`"` + f[3] + `"`)
		if err != nil {
			t.Fatalf("expected.tsv row %q: %v", l, err)
		}
		rows = append(rows, exitRow{fn: f[0], name: f[1], status: status, stdout: v})
	}
	return rows
}

// exitRows is the recorded rows for fn, each case's row checked to be there.
func exitRows(t *testing.T, fn, prefix string) []exitRow {
	t.Helper()
	var out []exitRow
	seen := map[string]bool{}
	for _, r := range exitLoad(t) {
		if r.fn == fn {
			out = append(out, r)
			seen[r.name] = true
		}
	}
	for _, c := range exitCases {
		if strings.HasPrefix(c, prefix) && !seen[c] {
			t.Errorf("expected.tsv has no %s row for %s", fn, c)
		}
	}
	return out
}

// exitWords is a recorded file of the testdata as words: asks, or a case's args.
func exitWords(t *testing.T, p string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// exitCase is one case copied to a temp dir, with its stub's lines.
type exitCase struct {
	root string
	args []string
	stub []string
}

func exitNewCase(t *testing.T, name string) exitCase {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(exitDir, name))); err != nil {
		t.Fatal(err)
	}
	// git ignores every .swarm folder, so a case keeps its own as swarm/, as record.sh reads it too.
	if err := os.Rename(filepath.Join(root, "swarm"), filepath.Join(root, ".swarm")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	c := exitCase{root: root, args: exitWords(t, filepath.Join(root, "args"))}
	if b, err := os.ReadFile(filepath.Join(root, "stub")); err == nil {
		c.stub = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	return c
}

// value is the rest of the stub's first `<key> <arg> ...` line, as record.sh's stub_value gives it.
func (c exitCase) value(key, arg string) string {
	for _, l := range c.stub {
		w := strings.SplitN(l, " ", 3)
		if len(w) >= 2 && w[0] == key && w[1] == arg {
			if len(w) == 3 {
				return w[2]
			}
			return ""
		}
	}
	return ""
}

// has reports whether the stub has a line for key.
func (c exitCase) has(key string) bool {
	return slices.ContainsFunc(c.stub, func(l string) bool { return strings.HasPrefix(l, key+" ") })
}

// deps is ExitDeps over the case, each func answering from its stub as record.sh's stubs do.
func (c exitCase) deps(held []string) ExitDeps {
	return ExitDeps{
		Reader:       frontmatter.Reader{Store: store.Files{}, Board: c.root + "/board", ProjectDir: c.root},
		BuilderModel: func(slug string) string { return c.value("model", slug) },
		Worktree: func(repo, slug string) bool {
			dir := c.value("repo", repo)
			if dir == "" {
				return false
			}
			dir = c.root + "/" + dir
			info, err := os.Stat(filepath.Dir(dir) + "/" + filepath.Base(dir) + "-wt/" + slug)
			return err == nil && info.IsDir()
		},
		ReviewPass: func(slug, head string) bool { return head != "" && c.value("pass", slug) == head },
		Origin: func(repo string) (string, error) {
			dir := c.value("repo", repo)
			if dir == "" {
				return "", errors.New("repo_dir failed")
			}
			if u := c.value("origin", dir); u != "" {
				return u + "\n", nil
			}
			return "", errors.New("git failed")
		},
		MoneyWalk: func(slug string) (string, error) { return c.value("walk", slug) + "\n", nil },
		PRHeld:    func([]string) ([]string, error) { return held, nil },
		ItemGrants: func(slug string) (string, error) {
			if c.has("grants-fail") {
				return "", errors.New("the binary failed")
			}
			return c.value("grants", slug) + "\n", nil
		},
	}
}

// exitLines is a recorded stdout as lines, none for "".
func exitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// exitOK is a recorded exit status as a bool: 0 is true.
func exitOK(status int) bool { return status == 0 }

// TestExit: no_agent_exit's line for each recorded case, as the bash printed it. It goes red when a
// ready story's restart check drops one of its three reads, when the merge --head exit takes a head
// that is not 40 hex or a story with two PRs, and when the gh pr list exit loses its origin fallback.
func TestExit(t *testing.T) {
	for _, r := range exitRows(t, exitFnExit, "exit-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, err := Exit(c.deps(nil), c.args[0])
			if err != nil {
				t.Fatal(err)
			}
			if got+"\n" != r.stdout {
				t.Errorf("Exit = %q, the bash printed %q", got+"\n", r.stdout)
			}
		})
	}
}

// TestTheirs: no_agent_theirs's answer for each recorded case, with pr_held's recorded lines as
// PRHeld's answer. It goes red when a pr_held reason, the fail-closed one for a story that cannot be
// read among them, is ignored, and when the story's own money_walk reason is.
func TestTheirs(t *testing.T) {
	held := map[string][]string{}
	for _, r := range exitRows(t, exitFnHeld, "theirs-") {
		held[r.name] = exitLines(r.stdout)
	}
	for _, r := range exitRows(t, exitFnTheirs, "theirs-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, err := Theirs(c.deps(held[r.name]), c.args[0], c.args[1], c.args[2:])
			if err != nil {
				t.Fatal(err)
			}
			if got != exitOK(r.status) {
				t.Errorf("Theirs = %v, the bash exited %d", got, r.status)
			}
		})
	}
}

// TestTheirsFailsClosed: a PRHeld that errs or gives a PR no line, and a money_walk that errs, hold the
// story for the user, as prs_held and graph_failed hold it. It goes red when any of those reads as free.
func TestTheirsFailsClosed(t *testing.T) {
	c := exitNewCase(t, "theirs-none")
	prs := []string{"https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"}
	cases := map[string]ExitDeps{}
	short := c.deps([]string{""})
	cases["a PR with no line"] = short
	errd := c.deps([]string{"", ""})
	errd.PRHeld = func([]string) ([]string, error) { return []string{"", ""}, errors.New("pr-held failed") }
	cases["an error from PRHeld"] = errd
	walk := c.deps([]string{"", ""})
	walk.MoneyWalk = func(string) (string, error) { return "", errors.New("money-walk failed") }
	cases["an error from money_walk"] = walk
	for name, d := range cases {
		if got, _ := Theirs(d, "s1", exitStatusReview, prs); !got {
			t.Errorf("%s: Theirs = false, want the story held for the user", name)
		}
	}
}

// TestGranted: no_agent_granted's answer for each recorded case, the binary's failure among them.
func TestGranted(t *testing.T) {
	for _, r := range exitRows(t, exitFnGranted, "granted-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, _ := Granted(c.deps(nil), c.args[0])
			if got != exitOK(r.status) {
				t.Errorf("Granted = %v, the bash exited %d", got, r.status)
			}
		})
	}
}

// TestReviewBriefURL: review_brief_url's URL for each recorded case, as $( ) reads it.
func TestReviewBriefURL(t *testing.T) {
	for _, r := range exitRows(t, exitFnBrief, "brief-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, err := ReviewBriefURL(c.deps(nil), c.args[0])
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.TrimRight(r.stdout, "\n"); got != want {
				t.Errorf("ReviewBriefURL = %q, the bash printed %q", got, want)
			}
		})
	}
}

// TestNoReviewPR: no_review_pr's URL for each recorded case: the brief's when the start wrote it, else
// the one PR.
func TestNoReviewPR(t *testing.T) {
	for _, r := range exitRows(t, exitFnReviewPR, "noreviewpr-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, err := NoReviewPR(c.deps(nil), c.args[0], c.args[1] == "1", c.args[2:])
			if err != nil {
				t.Fatal(err)
			}
			if got != r.stdout {
				t.Errorf("NoReviewPR = %q, the bash printed %q", got, r.stdout)
			}
		})
	}
}
