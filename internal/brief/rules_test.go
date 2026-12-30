package brief

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// rulesFixture is the tree record.sh builds: a board with the stories secure (risk: high, so
// SecurityStory picks it) and plain, a worktree with scripts/select-tests.sh (runner) and one without
// (plain), one whose scripts/select-tests.sh is a folder (dir), and the settings record.sh exports,
// each minutes setting off its default, so a default written in place of the setting goes red. codex and
// builderCodex are set per case.
func rulesFixture(t *testing.T) (root string, r Rules) {
	t.Helper()
	root = t.TempDir()
	files := map[string]string{
		"board/stories/secure.md":           "---\nkind: code\nrisk: high\ntouches: [a.go]\n---\n\n# T\n\nNothing here.\n",
		"board/stories/plain.md":            "---\nkind: code\nrisk: low\ntouches: [a.go]\n---\n\n# T\n\nNothing here.\n",
		"runner/scripts/select-tests.sh":    "",
		"plain/scripts/not-select-tests.sh": "",
	}
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "dir", "scripts", "select-tests.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, Rules{
		Store: store.Files{}, Home: "/plugins/swarm-dev/0.48.2", Project: "/work/my project", Board: filepath.Join(root, "board"),
		CodexMinutes: "7", StallMinutes: "90",
	}
}

// rulesCodex is r with codex and builder_codex set, as record.sh's codex sets them.
func rulesCodex(r Rules, codex, builderCodex string) Rules {
	r.Codex, r.BuilderCodex = codex, builderCodex
	return r
}

// rulesCodexText is CodexRule's text, failing the test on its error.
func rulesCodexText(t *testing.T, r Rules, base, slug string) string {
	t.Helper()
	text, err := r.CodexRule(base, slug)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// TestRules compares each rule, under each setting it reads, with what bash printed for the same
// case, recorded by testdata/rules/record.sh as testdata/rules/<case>.out.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/rules/record.sh
func TestRules(t *testing.T) {
	root, r := rulesFixture(t)
	merge := func(m string) Rules { r := r; r.Merge = m; return r }
	sign := func(s string) Rules { r := r; r.SignCommits = s; return r }
	cases := map[string]func() string{
		"guard_rule":       func() string { return GuardRule("`swarm.sh watch --epic e1`") },
		"sign_rule_true":   func() string { return sign("true").SignRule() },
		"sign_rule_false":  func() string { return sign("false").SignRule() },
		"merge_rule_human": func() string { return merge("human").MergeRule() },
		"merge_rule_agent": func() string { return merge("agent").MergeRule() },
		"wait_pr_rule": func() string {
			return r.WaitPRRule("on exit 1 fix the red check.", "say so in your reply", `"$(git rev-parse HEAD)"`)
		},
		"base_merge_rule":        func() string { return BaseMergeRule("main") },
		"codex_review_cmd":       func() string { return r.CodexReviewCmd("main", "") },
		"codex_review_cmd_slug":  func() string { return r.CodexReviewCmd("main", "it's-a-slug") },
		"codex_rule_secure":      func() string { return rulesCodexText(t, rulesCodex(r, "on", "on"), "main", "secure") },
		"codex_rule_plain":       func() string { return rulesCodexText(t, rulesCodex(r, "on", ""), "main", "plain") },
		"codex_rule_missing":     func() string { return rulesCodexText(t, rulesCodex(r, "on", "on"), "main", "missing") },
		"codex_rule_codex_off":   func() string { return rulesCodexText(t, rulesCodex(r, "off", "on"), "main", "secure") },
		"codex_rule_builder_off": func() string { return rulesCodexText(t, rulesCodex(r, "on", "off"), "main", "secure") },
		"mutation_rule":          func() string { return r.MutationRule() },
		"load_rule":              func() string { return LoadRule("builder-rules-go") },
		"load_rule_empty":        func() string { return LoadRule("") },
		"reply_sentence":         ReplySentence,
	}
	for _, name := range []string{"runner", "plain", "dir"} {
		dir := filepath.Join(root, name)
		cases["review_tests_rule_"+name] = func() string { return rulesCodex(r, "on", "on").ReviewTestsRule(dir) }
		cases["review_tests_rule_"+name+"_codex_off"] = func() string { return rulesCodex(r, "off", "on").ReviewTestsRule(dir) }
		cases["review_tests_rule_"+name+"_builder_off"] = func() string { return rulesCodex(r, "on", "off").ReviewTestsRule(dir) }
		cases["stop_run_rule_"+name] = func() string { return r.StopRunRule(dir) }
	}
	recorded, err := filepath.Glob(filepath.Join("testdata", "rules", "*.out"))
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded) != len(cases) {
		t.Errorf("testdata/rules has %d recordings and the test %d cases: give each recording a case", len(recorded), len(cases))
	}
	for name, rule := range cases {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", "rules", name+".out"))
			if err != nil {
				t.Fatal(err)
			}
			if got := rule(); got != string(want) {
				t.Errorf("got %q\nbash printed %q", got, want)
			}
		})
	}
}

// rulesUnreadable is a store whose ReadFile fails, for CodexRule's unreadable story.
type rulesUnreadable struct{ iface.Store }

func (rulesUnreadable) ReadFile(string) ([]byte, error) { return nil, fs.ErrPermission }

// TestCodexRuleUnreadableStory checks that a story that is there but cannot be read gets the loop
// without the security sentence, and its error, as bash printed the rest after _security-story failed.
func TestCodexRuleUnreadableStory(t *testing.T) {
	_, r := rulesFixture(t)
	r = rulesCodex(r, "on", "on")
	want := rulesCodexText(t, r, "main", "plain")
	r.Store = rulesUnreadable{store.Files{}}
	got, err := r.CodexRule("main", "secure")
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("CodexRule on an unreadable story gave error %v, want %v", err, fs.ErrPermission)
	}
	if want = strings.Replace(want, "SWARM_STORY=plain", "SWARM_STORY=secure", 1); got != want {
		t.Errorf("CodexRule on an unreadable story = %q, want the loop with no security sentence %q", got, want)
	}
}

// TestMutationRulePastesFailLines is tests/fail_lines_test.sh's text check (docs/port/tests.tsv): the
// mutation rule tells builders to paste each test's FAIL line into the PR body, which fail-lines and
// the review agent read.
func TestMutationRulePastesFailLines(t *testing.T) {
	rule := Rules{Home: "/plugin"}.MutationRule()
	for _, want := range []string{"paste each test's FAIL line", "into the PR body", "/plugin/bin/swarm.sh fail-lines <body-file>"} {
		if !strings.Contains(rule, want) {
			t.Errorf("the mutation rule no longer says %q: %q", want, rule)
		}
	}
}

// TestReplySentence is tests/next_agents_test.sh's and next_test.sh's read of the reply sentence
// (docs/port/tests.tsv): the one sentence the brief's finishing rule and the goal condition share, as
// bash printed it, with no newline, which would split the goal it ends.
func TestReplySentence(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "rules", "reply_sentence.out"))
	if err != nil {
		t.Fatal(err)
	}
	got := ReplySentence()
	if got != string(want) {
		t.Errorf("ReplySentence() = %q, bash's reply_sentence printed %q", got, want)
	}
	if strings.Contains(got, "\n") || !strings.HasSuffix(got, ".") || strings.Count(got, ". ") != 0 {
		t.Errorf("ReplySentence() = %q, want one sentence on one line", got)
	}
}
