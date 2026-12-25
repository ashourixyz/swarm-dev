package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/guard"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// guardTime is the shape of the line's first field, record's time.strftime("%Y-%m-%dT%H:%M:%SZ").
var guardTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// guardBase is a physical temp folder that git searches no higher than, with the session's guard
// variables cleared: no agent, no board, no pane and no forbidden project.
func guardBase(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", base)
	for _, name := range []string{"SWARM_AGENT", "SWARM_PROJECT", "HERDR_PANE_ID", "SWARM_FORBID_PROJECT"} {
		t.Setenv(name, "")
	}
	return base
}

// guardWrite writes text to path under a new folder.
func guardWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// guardCheckouts makes under base a project's main checkout with a commit, and a worktree of it on
// story/x, each with a .claude/swarm/, as swarm-dev's tracked one gives a worktree, so the project a
// call from the worktree is read in is the worktree. It returns both.
func guardCheckouts(t *testing.T, base string) (main, wt string) {
	t.Helper()
	main, wt = filepath.Join(base, "main"), filepath.Join(base, "main-wt")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "init"},
		{"worktree", "add", "-q", wt, "-b", "story/x"}} {
		res, err := git.Repo{}.Run(iface.GitCall{Dir: main, Bound: 30 * time.Second,
			Env: []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
			Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
				"-c", "init.defaultBranch=main"}, args...)})
		if err != nil || res.Code != 0 || res.TimedOut {
			t.Fatalf("git %q: %v %+v", args, err, res)
		}
	}
	for _, d := range []string{main, wt} {
		if err := os.MkdirAll(filepath.Join(d, ".claude", "swarm"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return main, wt
}

// guardRoot is a plugin root under base whose plugin.json holds manifest.
func guardRoot(t *testing.T, base, manifest string) string {
	t.Helper()
	root, err := os.MkdirTemp(base, "plugin")
	if err != nil {
		t.Fatal(err)
	}
	guardWrite(t, filepath.Join(root, guardVersionManifest), manifest)
	return root
}

// guardStdin is a Bash call of command from cwd, as Claude Code sends it.
func guardStdin(t *testing.T, cwd, command string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}, "cwd": cwd})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// guardRules is the merge rule, which passes every call, and a lose-work rule that checks.
func guardRules(check func(guard.Call) error) []guard.Rule {
	return []guard.Rule{
		{Name: guard.RulesMerge, FailClosed: true, Check: func(guard.Call) error { return nil }},
		{Name: guard.RulesLoseWork, Check: check},
	}
}

// guardRun runs the entry over rules, with the real store, as the hook runs it with no frame: its exit
// and what it wrote on stderr. Each case writes its says word out, merge or other, as the hook's
// wrapper is to pass it, so a change to the words the entry takes goes red.
func guardRun(t *testing.T, rules []guard.Rule, stdin string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(stdin), stdout: &stdout, stderr: &stderr, store: store.Files{}}
	code := guardEntry(c, rules)
	if stdout.Len() != 0 {
		t.Errorf("_guard %q printed %q on stdout, want nothing", args, stdout.String())
	}
	return code, stderr.String()
}

// guardLines is the lines of dir's events.tsv, none when it is missing.
func guardLines(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".swarm", "events.tsv"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// guardRefuse is the refusal of a gh pr checks loop.
func guardRefuse(guard.Call) error { return guard.NewUnsafe("gh pr checks loop", "") }

// A refusal from a worktree logs record's five fields to the main checkout, the tail slug= and role=
// from its agents.tsv and the version. If the line went to the worktree, lost a field, took a field
// from the wrong place, or the message or exit changed, this goes red.
func TestGuardLogsTheIncident(t *testing.T) {
	base := guardBase(t)
	main, wt := guardCheckouts(t, base)
	guardWrite(t, filepath.Join(main, ".swarm", "agents.tsv"), "2026-12-25T00:00:00Z\tcode\tpg-x\n")
	t.Setenv("SWARM_AGENT", "pg-x")
	t.Setenv("HERDR_PANE_ID", "p-1")
	root := guardRoot(t, base, `{"version": "0.48.10"}`)
	code, stderr := guardRun(t, guardRules(guardRefuse), guardStdin(t, wt, "gh pr checks 1 --watch"), "other", root)
	if want := guardRefuse(guard.Call{}).Error() + "\n"; code != guard.RunRefused || stderr != want {
		t.Errorf("_guard other: code %d, stderr %q; want %d, %q", code, stderr, guard.RunRefused, want)
	}
	lines := guardLines(t, main)
	if len(lines) != 1 {
		t.Fatalf("%s/.swarm/events.tsv holds %q, want one line", main, lines)
	}
	f := strings.Split(lines[0], "\t")
	want := []string{"incident", "-", "p-1", "guard-blocked: gh pr checks loop ~~ slug=pg-x role=code version=0.48.10"}
	if len(f) != 5 || !guardTime.MatchString(f[0]) || !slices.Equal(f[1:], want) {
		t.Errorf("the line is %q, want the time, then %q", f, want)
	}
	if got := guardLines(t, wt); got != nil {
		t.Errorf("the worktree's events.tsv holds %q, want none", got)
	}
}

// version= is the plugin.json's version, kept only as FIELD keeps it. If a manifest that is not JSON,
// one with no version or one whose version ends in a LF gave version=, or a lead's call gave slug= or
// role=, a case goes red.
func TestGuardVersionField(t *testing.T) {
	base := guardBase(t)
	main, _ := guardCheckouts(t, base)
	for _, c := range []struct{ name, manifest, outcome string }{
		{"a version", `{"version": "0.48.10"}`, "guard-blocked: gh pr checks loop ~~ version=0.48.10"},
		{"not JSON", `{"version": `, "guard-blocked: gh pr checks loop"},
		{"no version", `{"name": "swarm-dev"}`, "guard-blocked: gh pr checks loop"},
		{"a version that ends in a LF", `{"version": "0.48.10\n"}`, "guard-blocked: gh pr checks loop"},
	} {
		root := guardRoot(t, base, c.manifest)
		if code, _ := guardRun(t, guardRules(guardRefuse), guardStdin(t, main, "gh pr checks 1 --watch"), "other", root); code != guard.RunRefused {
			t.Errorf("%s: code %d, want %d", c.name, code, guard.RunRefused)
		}
		lines := guardLines(t, main)
		if len(lines) == 0 {
			t.Errorf("%s: the refusal wrote no line", c.name)
			continue
		}
		if f := strings.Split(lines[len(lines)-1], "\t"); len(f) != 5 || f[4] != c.outcome {
			t.Errorf("%s: the line is %q, want its outcome %q", c.name, f, c.outcome)
		}
	}
}

// The epic's Done when 5: from a worktree of the project the tests run from, a refusal still refuses
// and writes no line. If the line were written to the worktree or the main checkout, this goes red.
func TestGuardWritesNothingForTheForbiddenProject(t *testing.T) {
	base := guardBase(t)
	main, wt := guardCheckouts(t, base)
	t.Setenv("SWARM_FORBID_PROJECT", main)
	root := guardRoot(t, base, `{"version": "0.48.10"}`)
	if code, _ := guardRun(t, guardRules(guardRefuse), guardStdin(t, wt, "gh pr checks 1 --watch"), "merge", root); code != guard.RunRefused {
		t.Errorf("code %d, want %d", code, guard.RunRefused)
	}
	for _, d := range []string{main, wt} {
		if _, err := os.Stat(filepath.Join(d, ".swarm")); !os.IsNotExist(err) {
			t.Errorf("%s/.swarm is there (%v): the refusal wrote to the forbidden project", d, err)
		}
	}
}

// An agent's call outside every swarm project is read through its board, and its refusal logs to the
// board. If the merge rule ran there, StoriesOnly were unset, or the line went to the call's folder,
// this goes red.
func TestGuardStoriesOnly(t *testing.T) {
	base := guardBase(t)
	out, board := filepath.Join(base, "out"), filepath.Join(base, "board")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	guardWrite(t, filepath.Join(board, ".claude", "swarm", "config"), "")
	t.Setenv("SWARM_AGENT", "pg-x")
	t.Setenv("SWARM_PROJECT", board)
	rules := []guard.Rule{
		{Name: guard.RulesMerge, FailClosed: true, Check: func(guard.Call) error { return guard.NewBlocked("gh pr merge") }},
		{Name: guard.RulesLoseWork, Check: func(c guard.Call) error {
			if !c.StoriesOnly || c.Project != board {
				return nil
			}
			return guard.NewUnsafe("merge of another story's branch", "story/p is not this story's to merge")
		}},
	}
	code, stderr := guardRun(t, rules, guardStdin(t, out, "git merge story/p"), "merge", guardRoot(t, base, `{"version": "0.48.10"}`))
	if code != guard.RunRefused || !strings.Contains(stderr, "story/p is not this story's to merge") {
		t.Errorf("code %d, stderr %q; want %d and the story-branch refusal", code, stderr, guard.RunRefused)
	}
	lines := guardLines(t, board)
	if f := strings.Split(strings.Join(lines, "\n"), "\t"); len(lines) != 1 || len(f) != 5 ||
		f[4] != "guard-blocked: merge of another story's branch ~~ slug=pg-x version=0.48.10" {
		t.Errorf("the board's events.tsv holds %q, want one stories-only line", lines)
	}
	if _, err := os.Stat(filepath.Join(out, ".swarm")); !os.IsNotExist(err) {
		t.Errorf("%s/.swarm is there (%v): the line went to the call's folder", out, err)
	}
}

// The deps each rule reads: if the stop numbers were not signals.go's, the current user had no home,
// an unknown user had one, or the agent's name or board were dropped, this goes red.
func TestGuardFillsTheDeps(t *testing.T) {
	base := guardBase(t)
	main, _ := guardCheckouts(t, base)
	t.Setenv("SWARM_AGENT", "pg-x")
	t.Setenv("SWARM_PROJECT", "/no/such/board")
	var saw guard.Call
	rules := guardRules(func(c guard.Call) error { saw = c; return nil })
	if code, stderr := guardRun(t, rules, guardStdin(t, main, "kill -STOP 1"), "other", base); code != guard.RunPass || stderr != "" || saw.UserHome == nil {
		t.Fatalf("code %d, stderr %q, the rule ran %t; want a pass, nothing, and the rule run", code, stderr, saw.UserHome != nil)
	}
	if !slices.Equal(saw.StopNumbers, signalsStopNumbers) {
		t.Errorf("StopNumbers %v, want signals.go's %v", saw.StopNumbers, signalsStopNumbers)
	}
	if home, ok := saw.UserHome(""); !ok || home == "" {
		t.Errorf("UserHome(\"\") = %q, %t; want the current user's home", home, ok)
	}
	if home, ok := saw.UserHome("pg-run-go-no-such-user"); ok {
		t.Errorf("UserHome of an unknown user = %q, true; want false", home)
	}
	if agent, _ := saw.Env("SWARM_AGENT"); !saw.Agent || saw.Board != "/no/such/board" || agent != "pg-x" ||
		saw.Project != main || saw.Cwd != main || saw.StackRefusal == nil {
		t.Errorf("the rule saw agent %t (%q), board %q, project %q, cwd %q; want pg-x's, /no/such/board, %s, %s and a record check",
			saw.Agent, agent, saw.Board, saw.Project, saw.Cwd, main, main)
	}
}

// _stack-allow check and the guard's StackRefusal are one rule over one reader of the record. If they
// answered apart for an empty record, a missing one or one that names the branch, a case goes red.
func TestGuardStackRefusalIsCheck(t *testing.T) {
	base := guardBase(t)
	words := []string{"merge", "origin/story/p"}
	for _, c := range []struct {
		name, record  string
		none, refused bool // none: no record at all
	}{
		{"an empty record", "", false, true},
		{"no record", "", true, false},
		{"a record that names the branch", "story/p\n", false, false},
	} {
		project, err := os.MkdirTemp(base, "project")
		if err != nil {
			t.Fatal(err)
		}
		guardWrite(t, filepath.Join(project, ".claude", "swarm", "config"), "")
		if !c.none {
			guardWrite(t, filepath.Join(project, ".swarm", "stack", "x"), c.record)
		}
		check := runFixture(t, nil, "", append([]string{"_stack-allow", "check", project, "story/x"}, words...)...)
		rules := guardRules(func(call guard.Call) error {
			refusal, err := call.StackRefusal(call.Project, "story/x", words)
			if err != nil || refusal == "" {
				return err
			}
			return guard.NewUnsafe("merge of another story's branch", refusal)
		})
		code, stderr := guardRun(t, rules, guardStdin(t, project, "git merge origin/story/p"), "other", base)
		if (check.code == stackAllowRefused) != c.refused || (code == guard.RunRefused) != c.refused ||
			(c.refused && !strings.Contains(stderr, strings.TrimSuffix(check.stdout, "\n"))) {
			t.Errorf("%s: check gave %d, %q and _guard %d, %q; want both refused %t, with one refusal",
				c.name, check.code, check.stdout, code, stderr, c.refused)
		}
	}
}

// The hook's call is read whole: if a 3 MB call were cut, the rule would see less than its command.
func TestGuardReadsABigCall(t *testing.T) {
	base := guardBase(t)
	main, _ := guardCheckouts(t, base)
	command := strings.Repeat("x", 3<<20)
	rules := []guard.Rule{
		{Name: guard.RulesMerge, FailClosed: true, Check: func(c guard.Call) error {
			if c.Code != command {
				return nil
			}
			return guard.NewBlocked("the whole call")
		}},
		{Name: guard.RulesLoseWork, Check: func(guard.Call) error { return nil }},
	}
	if code, stderr := guardRun(t, rules, guardStdin(t, main, command), "merge", base); code != guard.RunRefused || !strings.Contains(stderr, "(the whole call)") {
		t.Errorf("a 3 MB call: code %d, stderr %q; want %d, the rule having seen the whole command", code, stderr[:min(len(stderr), 200)], guard.RunRefused)
	}
}

// The wrong arguments exit 1 with one line, never 2, which the hook's wrapper would read as a
// refusal, nor 0, a pass: each case goes red otherwise. The 1 is written out, so a change to the
// entry's own goes red too.
func TestGuardArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"merge"}, {"merge", "/root", "x"}, {"MERGE", "/root"}} {
		got := runFixture(t, nil, "", append([]string{"_guard"}, args...)...)
		if got.code != 1 || !strings.HasPrefix(got.stderr, "swarm: "+guardUsage) || strings.Count(got.stderr, "\n") != 1 || got.stdout != "" {
			t.Errorf("_guard %q: code %d, stdout %q, stderr %q; want 1 and one usage line", args, got.code, got.stdout, got.stderr)
		}
	}
}

// A panic in a rule cannot judge, with one line: if Go's own exit 2 for a panic were left, the wrapper
// would read it as the guard's refusal, and this goes red.
func TestGuardRecoversAPanic(t *testing.T) {
	base := guardBase(t)
	main, _ := guardCheckouts(t, base)
	rules := guardRules(func(guard.Call) error { panic("boom\nmore") })
	code, stderr := guardRun(t, rules, guardStdin(t, main, "git status"), "merge", base)
	if want := "merge-guard: cannot judge: the guard panicked: boom more\n"; code != guard.RunCannotJudge || stderr != want {
		t.Errorf("a panicking rule: code %d, stderr %q; want %d, %q", code, stderr, guard.RunCannotJudge, want)
	}
}

// A call with no cwd is in the folder the binary runs in, and a relative cwd is under that folder, as
// os.path.realpath reads it. If either were read from the root, the project lookup would start in the
// wrong place, and a case goes red.
func TestGuardCwdOfTheBinary(t *testing.T) {
	base := guardBase(t)
	_, wt := guardCheckouts(t, base)
	t.Chdir(base)
	guardWrite(t, filepath.Join(base, ".claude", "swarm", "config"), "") // so a call from base is judged too
	for _, c := range []struct{ name, stdin, cwd string }{
		{"a relative cwd", `{"tool_input": {"command": "git status"}, "cwd": "main-wt/../main-wt"}`, wt},
		{"no cwd", `{"tool_input": {"command": "git status"}}`, base},
	} {
		saw := guard.Call{}
		rules := guardRules(func(c guard.Call) error { saw = c; return nil })
		if code, stderr := guardRun(t, rules, c.stdin, "other", base); code != guard.RunPass || stderr != "" || saw.Cwd != c.cwd {
			t.Errorf("%s: code %d, stderr %q, the rule saw the cwd %q; want a pass and %s", c.name, code, stderr, saw.Cwd, c.cwd)
		}
	}
}
