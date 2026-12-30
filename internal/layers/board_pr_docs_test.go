package layers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// boardPRDocsCut is text's lines from the first that starts with from up to the next that starts with
// to (the next blank line for "", the end when there is none), on one line, each run of white space one
// space. It is "" when no line starts with from; with from "", it is all of text.
func boardPRDocsCut(text, from, to string) string {
	var got []string
	for line := range strings.SplitSeq(text, "\n") {
		if len(got) == 0 {
			if strings.HasPrefix(line, from) {
				got = append(got, line)
			}
			continue
		}
		if from != "" && (to == "" && line == "" || to != "" && strings.HasPrefix(line, to)) {
			break
		}
		got = append(got, line)
	}
	return strings.Join(strings.Fields(strings.Join(got, "\n")), " ")
}

// The lead and the planners follow these texts by hand: which board PR gets a codex-review pass, what to
// do with an agreement PR left open or closed, how a plan split too far is folded, and that a board edit
// goes through swarm.sh board-pr. If a command file or the method loses one, its row goes red.
func TestBoardPRDocsPhrases(t *testing.T) {
	root, _ := moduleRoot(t)
	const (
		hld, epic, planEpic, planHLD, swarm = "commands/hld.md", "commands/epic.md", "commands/plan-epic.md", "commands/plan-hld.md", "commands/swarm.md"

		agreePass = "run one `swarm.sh codex-review` pass in the worktree and fix what it finds, then run `swarm.sh board-pr open agree-<name> \"<title>\" <body-file>`, which commits a fix, pushes and opens the PR"
		cleared   = "Once that PR has merged or closed, `swarm.sh board-pr done agree-<name>` removes its worktree and branch"
		noPR      = "No PR on the branch means step 5's `board-pr open` failed after the draft moved: the draft is in the worktree `<repo>-wt/_board-agree-<name>`, so finish step 5 from there"
		listFails = "or `gh pr list` fails, stop and tell the user; do not resume co-writing."
		fetched   = "run `git fetch origin board/agree-<name>`, then `git diff --name-only origin/<base>...origin/board/agree-<name>`"

		decompose, verify, critic, size, report = "**2. Decompose**", "**3. Verify**", "- one `critic`", "**The size line", "**Then report**"
	)
	for _, tc := range []struct{ file, from, to, phrase string }{
		{hld, "5. ", "6. ", agreePass},
		{hld, "5. ", "6. ", cleared},
		{hld, "1. ", "2. ", "An open PR means the user agreed this HLD and it waits on that PR: tell them so with its URL, and stop."},
		{hld, "1. ", "2. ", "A closed one: write the HLD back from the branch first, as `status: draft`"},
		{hld, "1. ", "2. ", noPR},
		{hld, "1. ", "2. ", listFails},
		{hld, "1. ", "2. ", fetched},
		{epic, "5. ", "6. ", agreePass},
		{epic, "5. ", "6. ", cleared},
		// The agreement PR is named after the epic's file, which board-pr matches it against, and never the title.
		{epic, "1. ", "2. ", "by argument, by slug or by title, `<slug>` is its name without `.md`, whatever the title says now"},
		{epic, "1. ", "2. ", "`<name>` below is `<slug>` made clean the same way"},
		{epic, "1. ", "2. ", "An open PR means the user agreed this epic and it waits on that PR: tell them so with its URL, and stop."},
		{epic, "1. ", "2. ", "A closed one: write the epic back from the branch first, as `status: draft`"},
		{epic, "1. ", "2. ", noPR},
		{epic, "1. ", "2. ", listFails},
		{epic, "1. ", "2. ", fetched},
		{planEpic, "", "", "run one `swarm.sh codex-review` pass over them in that worktree"},
		{planEpic, "", "", "Then commit (in the worktree), run one `swarm.sh codex-review` pass"},
		{planEpic, "", "", "open the board PR `scope-$1` with one `swarm.sh codex-review` pass"},
		{planEpic, decompose, verify, "Fold these shapes, and name each fold under `contradictions`"},
		{planEpic, decompose, verify, "are one story that runs them in order and stops at the first failure, unless the items need separate merges or approvals"},
		{planEpic, decompose, verify, "One small change in many repos that one tool run makes is one `kind: lead` story whose run opens the PRs"},
		{planEpic, decompose, verify, "A step the survey found already done is no story"},
		{planEpic, decompose, verify, "An agent's story changes one repo"},
		{planEpic, critic, size, "and each story that is only a merge, as a finding of kind `over-split`, with the count of stories the fold would save"},
		{planEpic, size, report, "It gives the count of stories and the plan's summed `estimate_lines`"},
		{planHLD, "", "", "run one `swarm.sh codex-review` pass there, then `swarm.sh board-pr open plan-$1"},
		{swarm, "", "", "swarm.sh board-pr"},
		{"docs/method.md", "## Who does what", "## ", "swarm.sh board-pr"},
	} {
		if !strings.Contains(boardPRDocsCut(boardPRDocsRead(t, root, tc.file), tc.from, tc.to), tc.phrase) {
			t.Errorf("%s, from %q to %q, does not say %q", tc.file, tc.from, tc.to, tc.phrase)
		}
	}

	// In /swarm's board-edit paragraph these two sentences are all that name codex: one more could give an
	// edit, a hold or a finish a review it does not need.
	var said []string
	for s := range strings.SplitAfterSeq(boardPRDocsCut(boardPRDocsRead(t, root, swarm), "When the board is in the project's repo, make each board edit", ""), ". ") {
		if strings.Contains(s, "codex") {
			said = append(said, strings.TrimSpace(s))
		}
	}
	const want = "An edit, a hold (`hold-<slug>`) or a finish PR gets no `swarm.sh codex-review`: it lands on green CI alone.\n" +
		"Only a plan PR (`plan-<hld>`, `scope-<epic>`) or an agreement PR (`agree-<hld or epic>`) gets one codex-review pass before it merges; `board-pr open` names the PR's kind on stderr."
	if got := strings.Join(said, "\n"); got != want {
		t.Errorf("%s's board-edit paragraph says of codex:\n%s\nwant:\n%s", swarm, got, want)
	}
}

// boardPRDocsRead is the file's text, by its path from root.
func boardPRDocsRead(t *testing.T, root, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
