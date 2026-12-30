package brief

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// storyRulesFlat is text with each run of whitespace one space, as a sentence reads across its line breaks.
func storyRulesFlat(text string) string { return strings.Join(strings.Fields(text), " ") }

// storyRulesRead is the text of each file under the checkout's root that one of globs names, flattened.
func storyRulesRead(t *testing.T, globs ...string) string {
	t.Helper()
	var b strings.Builder
	for _, glob := range globs {
		files, err := filepath.Glob(filepath.Join("..", "..", glob))
		if err != nil || len(files) == 0 {
			t.Fatalf("no file is named %s: %v", glob, err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	return storyRulesFlat(b.String())
}

// The builder's brief holds each sentence StoryBrief writes itself, and each rule that has a function of
// its own, whose words TestRules and stacktext's tests hold. If StoryBrief drops a sentence, stops
// calling a rule or gives it another base, slug or worktree, a case goes red.
func TestStoryRulesInTheBrief(t *testing.T) {
	_, s, _ := storyFixture(t)
	brief, warn := s.StoryBrief("s1", s.Project, "dev")
	if warn != "" {
		t.Errorf("StoryBrief warned %q", warn)
	}
	brief = storyRulesFlat(brief)
	for name, want := range map[string]string{
		"re-read what names the change": "Before you push, for each function, command-line flag or error message the diff changes, re-read its header comment, error text and every README, doc, command or skill line that names it, and fix each one that no longer matches.",
		"a long test run":               "Run a long test run in the background (Bash run_in_background), so its end wakes you, and act on its result when it ends.",
		"push what is ready":            "After the PR opens, push what is ready and put further points in the PR body, rather than a push for each: every push restarts CI.",
		"a branch past its checkout":    "the PR's branch is past your checkout (a merge GitHub made, or a push that did not land): pull it (`git pull --ff-only origin story/s1`), merge origin/dev in if it asks, push, and wait again on the new HEAD.",
		"a conflict":                    "merge origin/dev into your branch, resolve it (keep both sides of any list), re-run the tests for the files you resolved and push",
		"the draft rule":                s.DraftRule("dev"),
		"the merge rule":                s.MergeRule(),
		"the stop-run rule":             s.StopRunRule(s.Project),
		"the base-merge rule":           BaseMergeRule("dev"),
		"the push rule":                 stacktext.BaseMergePush("dev"),
		"the parent rule":               stacktext.ParentRule(),
		"the mutation rule":             s.MutationRule(),
		"the load rule":                 LoadRule("s1"),
		"the pinned wait-pr":            "wait-pr --head " + storyHead + " <PR URL>` (in the background), never a loop of your own: on exit 1 fix the red check; on a conflict, do as above.",
		"wait-pr's end":                 "If it ends the same way twice, stop and say so in your reply.",
	} {
		if !strings.Contains(brief, storyRulesFlat(want)) {
			t.Errorf("%s: the brief lacks %q", name, want)
		}
	}
}

// storyRulesPhrases is a phrase of each rule in rules.md.
var storyRulesPhrases = []string{
	"shared upstream cause", "narrow sample is not a conclusion", "against a stand-in (a mock, a sibling API, a narrower sample)",
	"scoped to one file, when the defect class spans many", "new code path must enforce every rule the existing paths enforce",
	"zero or empty value shown to a person must say what it means", "repair path that changes something must say what it did",
	"allowlist of its fields", "never shares the fail-closed guard", "exact records", "test can fail", "by the contract it checks",
	"ongoing LLM cost", "Never generate load", "any session log",
}

// rules.md holds a rule line for each phrase, and a Why: line under every rule. If a rule goes, is swapped
// for filler or loses its Why:, this goes red.
func TestStoryRulesFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "rules.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data)+"\n", "\n")
	var rules []string
	for i, l := range lines {
		if !strings.HasPrefix(l, "- ") {
			continue
		}
		rules = append(rules, l)
		if !strings.HasPrefix(lines[i+1], "  Why: ") {
			t.Errorf("the rule %q has no Why: line under it", l)
		}
	}
	if len(rules) < len(storyRulesPhrases) {
		t.Errorf("rules.md has %d rules, want at least %d", len(rules), len(storyRulesPhrases))
	}
	for _, phrase := range storyRulesPhrases {
		n := 0
		for _, r := range rules {
			n += strings.Count(r, phrase)
		}
		if n != 1 {
			t.Errorf("rules.md's rules say %q %d times, want once", phrase, n)
		}
	}
}

// A builder's brief ends with the project's brief, then each tagged line of its AGENTS.md, CLAUDE.md and
// .claude/CLAUDE.md, and no line without a tag. If a file is left out, an untagged line gets in, a
// CLAUDE.md that links to AGENTS.md repeats its rules, or a brief with no final newline runs into the
// first of them, a case goes red.
func TestStoryRulesTagged(t *testing.T) {
	const agents = "Prove it. <!-- lesson: agents-kind -->"
	for _, c := range []struct {
		name  string
		files map[string]string
		link  bool // CLAUDE.md links to AGENTS.md
		want  string
	}{
		{"each file's tagged lines", map[string]string{
			".claude/swarm/brief.md": "A PROJECT RULE.\n",
			"AGENTS.md":              "Untagged guidance.\nTag rules with <!-- lesson: <kind> -->.\n" + agents + "\n",
			"CLAUDE.md":              "Untagged.\nKeep it. <!-- lesson: claude-kind -->\n",
			".claude/CLAUDE.md":      "Name it. <!-- lesson: dot-claude-kind -->\n",
		}, false, "A PROJECT RULE.\n\n" + agents + "\nKeep it. <!-- lesson: claude-kind -->\nName it. <!-- lesson: dot-claude-kind -->\n"},
		{"a CLAUDE.md that links to AGENTS.md", map[string]string{
			".claude/swarm/brief.md": "A PROJECT RULE.\n", "AGENTS.md": agents + "\n",
		}, true, "A PROJECT RULE.\n\n" + agents + "\n"},
		{"files with no final newline", map[string]string{
			".claude/swarm/brief.md": "A PROJECT RULE. <!-- lesson: brief-kind -->",
			"AGENTS.md":              agents,
			"CLAUDE.md":              "Keep it. <!-- lesson: claude-kind -->",
		}, false, "A PROJECT RULE. <!-- lesson: brief-kind -->\n" + agents + "\nKeep it. <!-- lesson: claude-kind -->\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, s, _ := storyFixture(t)
			storyWrite(t, s.Project, c.files)
			if c.link {
				if err := os.Symlink("AGENTS.md", filepath.Join(s.Project, "CLAUDE.md")); err != nil {
					t.Fatal(err)
				}
			}
			want := "\n# rules\n\n- a rule\n\n" + c.want
			if got := storyBrief(t, s); !strings.HasSuffix(got, want) {
				t.Errorf("the brief ends %q, want %q", got[max(0, len(got)-len(want)):], want)
			}
		})
	}
}

// The docs and the lead's command text state the rules the briefs give, in the same words. If a doc
// loses one, states it a different number of times or takes an old one back, its row goes red.
func TestStoryRulesInTheDocs(t *testing.T) {
	building, swarm := []string{"docs/method.md", "docs/reference*.md"}, []string{"commands/swarm.md"}
	for _, c := range []struct {
		name  string
		files []string
		text  string
		want  int
	}{
		{"the clash rule", building, "Two stories clash only when their `touches` name the same file in the same repo and the same part (`file:part`) or a part and a longer one that starts with its words, or when both name the bare file. A bare file does not clash with a part of it. A part's words are compared past a leading `§`, `#`, \"the\", \"a\" or \"an\", so `x.md:merge queue` and `x.md:merge base` do not clash. Otherwise both build at once", 2},
		{"the merge-base-in rule", building, "A builder whose PR conflicts with its base merges its base in, resolves it, reruns the tests and pushes; a conflict never sends a story back to `ready`", 2},
		{"the pass rule", building, "whose findings are all declined is a pass", 2},
		{"no round 4", building, "round 4", 0},
		{"how a declined finding is logged", building, "logged with `log-finding --declined <reason> --reviewer <who>`: `nit` for a nit, an edge case or a low-value point, `out-of-scope` or `wrong` where they apply", 1},
		{"the conflict nudge's push line", swarm, "Put in it the line `swarm.sh _stack-text push <base>` prints, which tells the builder to push a clean merge at once and leave its testing to CI.", 1},
		{"a could-not-reach refusal is final", swarm, "A `could not reach <name>:` refusal from `swarm.sh tell` is final: the agent has no pane, or its session has ended, and the refusal names who acts on it. List the story under no agent and never tell it again.", 1},
	} {
		if got := strings.Count(storyRulesRead(t, c.files...), c.text); got != c.want {
			t.Errorf("%s: %s hold it %d times, want %d: %q", c.name, strings.Join(c.files, " and "), got, c.want, c.text)
		}
	}
	// The Go siblings item is a paragraph of its own, naming the line form the brief prints.
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "reference-building.md"))
	if err != nil {
		t.Fatal(err)
	}
	item := regexp.MustCompile("^\\*\\*Go siblings\\.\\*\\* .*`sibling <slug> <package dir>`")
	if !slices.ContainsFunc(strings.Split(string(data), "\n"), item.MatchString) {
		t.Error("docs/reference-building.md has no Go siblings item naming the `sibling <slug> <package dir>` line")
	}
}
