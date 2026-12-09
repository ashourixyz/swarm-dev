package sections

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// retroRecurringNow is the clock's pin, 2026-11-25T12:00:00Z, so today is 2026-11-25 in every zone
// the rows' days need: none of them sits within a day of today.
const retroRecurringNow = "1795608000"

// retroRecurringDay is the window's day the cases run with.
const retroRecurringDay = "2026-11-19"

// retroRecurringFindings is a findings.tsv over the window: ci on 3 PRs (one as a URL); docs-stale and
// stale-docs folding into docs on 3; test-gap and missing-case on 3, whose group has a check story on
// the board; lint on 2 since the day and a third before it; flaky on 2 and a third after today.
var retroRecurringFindings = strings.Join([]string{
	"2026-11-20\tci\to/r#1\ta red check\tfixed\tcodex",
	"2026-11-21\tci\to/r#2\ta red check\tfixed\tcodex",
	"2026-11-22\tci\thttps://github.com/o/r/pull/3\ta red check\tfixed\tcodex",
	"2026-11-20\tdocs-stale\to/r#10\ta stale line\tfixed\tcodex",
	"2026-11-21\tstale-docs\to/r#11\ta stale line\tescaped\tescaped",
	"2026-11-22\tdocs-stale\to/r#12\ta stale line\tfixed\tcodex",
	"2026-11-20\ttest-gap\to/r#20\tno test\tfixed\tcodex",
	"2026-11-21\tmissing-case\to/r#21\tno test\tfixed\tcodex",
	"2026-11-22\ttest-gap\to/r#22\tno test\tfixed\tcodex",
	"2026-11-18\tlint\to/r#30\ta lint error\tfixed\tcodex",
	"2026-11-20\tlint\to/r#31\ta lint error\tfixed\tcodex",
	"2026-11-21\tlint\to/r#32\ta lint error\tfixed\tcodex",
	"2026-11-20\tflaky\to/r#40\ta flaky test\tfixed\tcodex",
	"2026-11-21\tflaky\to/r#41\ta flaky test\tfixed\tcodex",
	"2026-12-30\tflaky\to/r#42\ta flaky test\tfixed\tcodex",
}, "\n") + "\n"

// retroRecurringCheck is the one check story the board's log holds: missing-case's, a name folded
// into test-gap, deleted by a merge on its day.
var retroRecurringCheck = map[string]string{"missing-case": "\x012026-11-23\x00docs/stories/check-missing-case.md\x00"}

// retroRecurringRepo answers CheckStory's git calls for one board: no origin/HEAD, and a log that
// holds retroRecurringCheck's story for its kind alone. A call in any other folder fails, as git
// does outside a repo, so a section that looks on another folder finds no check. With fail set,
// every call fails to start.
type retroRecurringRepo struct {
	iface.Repo
	board string
	fail  error
}

func (r retroRecurringRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if r.fail != nil {
		return iface.GitResult{}, r.fail
	}
	if call.Dir != r.board {
		return iface.GitResult{Code: 128, Stderr: "fatal: not a git repository\n"}, nil
	}
	if call.Args[0] != "log" {
		return iface.GitResult{Code: 1}, nil
	}
	for i, a := range call.Args {
		if a == "-G" && i+1 < len(call.Args) {
			kind := strings.TrimSuffix(strings.TrimPrefix(call.Args[i+1], "^checks: *"), " *$")
			return iface.GitResult{Stdout: retroRecurringCheck[kind]}, nil
		}
	}
	return iface.GitResult{}, nil
}

// retroRecurringRun runs the registered section over args, with repo and the real store, and
// returns its code and streams.
func retroRecurringRun(t *testing.T, args []string, repo iface.Repo) (int, string, string) {
	t.Helper()
	s, ok := Lookup(RetroRunner, retroRecurringName)
	if !ok {
		t.Fatalf("the retro runner holds no section %q", retroRecurringName)
	}
	var out, errOut bytes.Buffer
	code := s.Run(Input{Args: args, Getenv: os.Getenv, Stdout: &out, Stderr: &errOut, Store: store.Files{}, Repo: repo})
	return code, out.String(), errOut.String()
}

// retroRecurringArgs is the eight context arguments for a project under root, with day as the
// window's day, and writes findings to its findings.tsv unless findings is "".
func retroRecurringArgs(t *testing.T, root, day, findings string) []string {
	t.Helper()
	path := filepath.Join(root, "findings.tsv")
	if findings != "" {
		if err := os.WriteFile(path, []byte(findings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"v0.1.0", day, root, filepath.Join(root, "docs"), filepath.Join(root, "events.tsv"), path,
		filepath.Join(root, "memory"), filepath.Join(root, "open")}
}

// If the section counts from another day than the window's (lint would show), keeps a row after
// today (flaky would show), looks for check stories anywhere but the board through in.Repo (test-gap
// would show), stops folding, or prints the empty line with another day, this goes red.
func TestRetroRecurringListsTheWindowsKinds(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", retroRecurringNow)
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex ci escaped")
	root := t.TempDir()
	repo := retroRecurringRepo{board: filepath.Join(root, "docs")}

	code, out, errOut := retroRecurringRun(t, retroRecurringArgs(t, root, retroRecurringDay, retroRecurringFindings), repo)
	if want := "ci: 3 PRs, as ci\ndocs: 3 PRs, as docs-stale, stale-docs\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("the scene: exit %d, stderr %q, stdout:\n%s\nwant exit 0, no stderr, stdout:\n%s", code, errOut, out, want)
	}

	empty := t.TempDir()
	code, out, errOut = retroRecurringRun(t, retroRecurringArgs(t, empty, retroRecurringDay, ""), retroRecurringRepo{board: filepath.Join(empty, "docs")})
	want := "no recurring kind without a check: none was fixed on 3 or more PRs since 2026-11-19 and lacks a merged checks: story\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("no findings.tsv: exit %d, stderr %q, stdout %q; want exit 0, no stderr, %q", code, errOut, out, want)
	}
}

// If a failure stops failing the section, prints a partial list, or loses its cause on stderr, this
// goes red: a day that is not YYYY-MM-DD, a git that cannot start for the check story, the reviewer
// list unset, and the wrong number of arguments.
func TestRetroRecurringFails(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", retroRecurringNow)
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex ci escaped")
	root := t.TempDir()
	args := retroRecurringArgs(t, root, retroRecurringDay, retroRecurringFindings)
	board := filepath.Join(root, "docs")
	noGit := errors.New("exec: \"git\": executable file not found in $PATH")
	badDay := slices.Clone(args)
	badDay[1] = "19 Nov"
	cases := []struct {
		name string
		args []string
		repo iface.Repo
		code int
		want string
	}{
		{"a bad day", badDay, retroRecurringRepo{board: board}, 1,
			"recurring: the window's day \"19 Nov\" is not YYYY-MM-DD\n"},
		{"no git", args, retroRecurringRepo{board: board, fail: noGit}, 1, "recurring: " + noGit.Error() + "\n"},
		{"seven arguments", args[1:], retroRecurringRepo{board: board}, 2,
			"recurring: a retro section takes the 8 context arguments tag day project board events findings memory findings_open, and was given 7\n"},
	}
	for _, c := range cases {
		code, out, errOut := retroRecurringRun(t, c.args, c.repo)
		if code != c.code || out != "" || errOut != c.want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, nothing, %q", c.name, code, out, errOut, c.code, c.want)
		}
	}

	if err := os.Unsetenv("SWARM_FINDING_REVIEWERS"); err != nil { // t.Setenv above restores it
		t.Fatal(err)
	}
	code, out, errOut := retroRecurringRun(t, args, retroRecurringRepo{board: board})
	if want := "recurring: " + report.ErrNoReviewers.Error() + "\n"; code != 1 || out != "" || errOut != want {
		t.Errorf("no reviewer list: exit %d, stdout %q, stderr %q; want exit 1, nothing, %q", code, out, errOut, want)
	}
}
