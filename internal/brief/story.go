package brief

import (
	"path"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// This file is the builder's brief, bash's story_brief (bin/lib/build.sh), with draft_rule, whose one
// caller it was, and story_path's test of whether git tracks the story.

// storyGitBound bounds story_path's git ls-files. Bash ran it with no bound; a run cut at it reads as
// a story git does not track.
const storyGitBound = 30 * time.Second

// The front-matter keys the brief reads: the story's epic and touches, and its epic's check.
const (
	storyEpicKey    = "epic"
	storyTouchesKey = "touches"
	storyCheckKey   = "check"
)

// storyGoFile is what a story's touches name when one is a .go file, as story_brief's *.go* matched.
const storyGoFile = ".go"

// storyHead is the wait-pr head the builder's brief names: its own HEAD, as its shell reads it.
const storyHead = `"$(git rev-parse HEAD)"`

// Story is what StoryBrief reads beside Rules: git for the story's path (Repo), the board as bash
// holds it (BoardRel, board_rel's output; BoardInRepo, BOARD_IN_REPO = 1), CFG_commit_trailers
// (Trailers), the project brief's path (ProjectBrief) and Siblings, the binary's _go-siblings for a
// story: what it printed, stdout and stderr together, and whether it exited 0.
type Story struct {
	Rules
	Repo         iface.Repo
	BoardRel     string
	BoardInRepo  bool
	Trailers     string
	ProjectBrief string
	Siblings     func(slug string) (out string, ok bool)
}

// StoryBrief is story_brief <slug> <src> <base>: the brief a story's builder gets, for its story in the
// repo at src, built on base. The story file is the task and the rest is the rules. warn is what bash
// said on stderr meanwhile: a read that failed (the brief goes on without what it would have read, as
// bash's did) and ProjectRules' warning.
func (s Story) StoryBrief(slug, src, base string) (text, warn string) {
	var w strings.Builder
	note := func(err error) {
		if err != nil {
			w.WriteString("swarm: " + err.Error() + "\n")
		}
	}
	story := s.Board + "/stories/" + slug + ".md"
	fm := frontmatter.Reader{Store: s.Store, Board: s.Board, ProjectDir: s.Project}
	epic := storyField(fm, story, storyEpicKey, note)
	epicFile := s.Board + "/epics/" + epic + ".md"
	inEpic := epic != "" && rulesIsFile(s.Store, epicFile)
	// The builder's worktree, cut from the base, which src's own checkout need not match; src before one exists.
	tree := boardstate.WorktreeFor(src, slug)
	if info, err := s.Store.Stat(tree); err != nil || !info.IsDir() {
		tree = src
	}
	ref, cleanup := s.storyCleanup(fm, slug, src, epic, inEpic, note)
	codex, err := s.CodexRule(base, slug)
	note(err)
	then := "on exit 1 fix the red check; on a conflict, do as above. When it exits 2 with `the PR's head is <X>, not <sha>`, the PR's branch is past your checkout (a merge GitHub made, or a push that did not land): pull it (`git pull --ff-only origin story/" + slug + "`), merge origin/" + base + " in if it asks, push, and wait again on the new HEAD."
	var b strings.Builder
	b.WriteString("Implement " + ref + ". Its **Done when** is the acceptance.\n\n" +
		"Title your commit and PR with a plain description of the change.\n\n" +
		"Rules: read AGENTS.md first. " + cleanup + " " + storyLine(s.MergeRule()) + " Never touch real cloud or\n" +
		"credentials. " + s.DraftRule(base) + " Before you push, for each function, command-line flag\n" +
		"or error message the diff changes, re-read its header comment, error text and every README, doc, command\n" +
		"or skill line that names it, and fix each one that no longer matches. " + codex + " " + s.ReviewTestsRule(tree) + " Run a long test run in the background\n" +
		"(Bash run_in_background), so its end wakes you, and act on its result when it ends. " + s.StopRunRule(tree) + " After the PR opens, push what is ready and put\n" +
		"further points in the PR body, rather than a push for each: every push restarts CI. If `gh pr view --json mergeable` says\n" +
		"CONFLICTING, merge origin/" + base + " into your branch, resolve it (keep both sides of any list), re-run\n" +
		"the tests for the files you resolved and push: a conflicted PR runs no checks and waits forever. " + BaseMergeRule(base) + " " + stacktext.BaseMergePush(base) + " " + stacktext.ParentRule() + " " + storyLine(s.WaitPRRule(then, "say so in your reply", storyHead)) + " " + s.MutationRule() + " Record it\n" +
		"in the PR body. " + LoadRule(slug) + " " + ReplySentence() + "\n")
	if strings.Contains(storyField(fm, story, storyTouchesKey, note), storyGoFile) {
		b.WriteString(s.storySiblings(slug))
	}
	if inEpic {
		if check := storyField(fm, epicFile, storyCheckKey, note); check != "" {
			b.WriteString("Before you open the PR, also run the epic's check from the worktree root, and make it pass: `" + check + "`\n")
		}
	}
	if trailers := storyLine(ConfigTrailers(s.Trailers)); trailers != "" {
		b.WriteString("End every commit message with these trailers, one per line:\n" + trailers + "\n")
	}
	b.WriteString(s.SignRule())
	rules, rulesWarn := ProjectRules(s.Store, s.Home, s.Project, s.ProjectBrief)
	w.WriteString(rulesWarn)
	if rules = storyLine(rules); rules != "" {
		b.WriteString("\n" + rules + "\n")
	}
	return b.String(), w.String()
}

// storyCleanup is the story as the brief names it and the brief's line on what its PR deletes. With the
// board in this repo and the story tracked (storyPath relative), the PR takes the story off it, and the
// epic with its last story. Else the board is elsewhere or git does not track the story: the builder
// reads it there and leaves it for the lead (reconcile deletes an untracked one once its PR merges).
func (s Story) storyCleanup(fm frontmatter.Reader, slug, src, epic string, inEpic bool, note func(error)) (ref, cleanup string) {
	ref = s.storyPath(slug, src)
	if strings.HasPrefix(ref, "/") {
		return ref + " (this worktree is " + path.Base(src) + ")", "Do not touch the story file; the lead takes it off the board after your PR merges."
	}
	rel := s.BoardRel
	if inEpic {
		board := boardstate.Board{Graph: graph.Graph{Reader: fm, Repo: s.Repo}}
		others, err := board.EpicHasStories(epic, slug)
		note(err)
		if !others {
			return ref, "Delete " + rel + "stories/" + slug + ".md and " + rel + "epics/" + epic + ".md (its epic's last story) in your PR, and nothing else under " + rel + "stories/ or " + rel + "epics/."
		}
	}
	return ref, "Delete " + rel + "stories/" + slug + ".md in your PR, and nothing else under " + rel + "stories/."
}

// storyPath is story_path <slug> <src>: the story file as its builder names it, relative to the
// worktree (BoardRel + stories/<slug>.md) when the board is in the repo it builds (src is the project)
// and git tracks the story, the copy it reads and its PR deletes; else the board's own, as an untracked
// story (fix_main's) is not in the worktree. A git that fails, cannot start or runs past storyGitBound
// reads as untracked.
func (s Story) storyPath(slug, src string) string {
	file := s.Board + "/stories/" + slug + ".md"
	if !s.BoardInRepo || src != s.Project {
		return file
	}
	got, err := s.Repo.Run(iface.GitCall{Dir: s.Project, Bound: storyGitBound, Args: []string{"ls-files", "--error-unmatch", "--", file}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return file
	}
	return s.BoardRel + "stories/" + slug + ".md"
}

// storySiblings is the brief's lines for a story whose touches name a .go file: the stories building
// beside it in the same Go package (Siblings), which no clash check holds back, and the rule every Go
// story gets, siblings or none, since one may start after this brief, or have merged to main. When
// Siblings fails, its first line, and the command to run before a push.
func (s Story) storySiblings(slug string) string {
	out, ok := s.Siblings(slug)
	sibs := storyLine(out)
	if !ok {
		first, _, _ := strings.Cut(sibs, "\n")
		return "swarm.sh could not list the stories building beside you in the same Go package (" + first + "): before you push, run `swarm.sh _go-siblings " + slug + " --refs` and build your branch merged with each ref it prints.\n"
	}
	var b strings.Builder
	if sibs != "" {
		b.WriteString("These stories build beside you and name a .go file in a Go package where your touches name one, so a name you both declare breaks only once both merge:\n" + sibs + "\n")
	}
	b.WriteString("Name every Go helper after its file, so a story building beside you in the same package never declares the same name. Before you push, build your branch merged with each ref `swarm.sh _go-siblings " + slug + " --refs` prints then (each sibling's branch on origin, then origin/main), and rename a name you both declare. Where `scripts/select-tests.sh --run` has the pre-push check (go-siblings-check), it runs that build for you.\n")
	return b.String()
}

// DraftRule is draft_rule <base>: how a builder opens its PR, as a draft, which GitHub will not merge,
// so nobody merges it before its review passes and the review agent's pass marks it ready. With codex
// off for builders the repo's review bot is the PR's only second look, and a bot may skip a draft, so
// that PR opens ready.
func (r Rules) DraftRule(base string) string {
	if off, _ := r.rulesCodexOff(); off != "" {
		return "Open the PR against `" + base + "`, not as a draft: with `" + off + "` the repo's review bot reviews it, and a bot may skip a draft."
	}
	return "Open the PR against `" + base + "` as a draft (`gh pr create --draft`): its review's pass marks it ready for review, so nobody merges it before the review ends. If gh says the repo does not support draft PRs, open it without `--draft`."
}

// storyField is `$(fm <item> <key>)`: the key's value with its trailing newlines cut; a read that
// fails gives nothing and goes to note.
func storyField(fm frontmatter.Reader, item, key string, note func(error)) string {
	out, _, err := fm.FM(item, key)
	note(err)
	return storyLine(string(out))
}

// storyLine is text as a bash $( ) gives it: its trailing newlines cut.
func storyLine(text string) string { return strings.TrimRight(text, "\n") }
