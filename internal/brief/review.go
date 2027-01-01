package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// This file is the review agent's whole brief, once bash in bin/lib/build.sh: ReviewBrief puts
// ReviewHead, RedRunsEarly, ReviewGreen, ReviewTail and the project's rules together, with reviewRefusedMerge
// after the pass step. All but RedRunsEarly and reviewRefusedMerge are in the order the bash brief's heredoc had them. The binary's _review-brief entry (cmd/swarm/review_brief.go) runs it
// for review-agent's start. The round line is in _rule's table too, as round-line, for review-agent --next.

// reviewRoundLineName is RoundLine's name in _rule's table, which review-agent --next runs in process.
const reviewRoundLineName = "round-line"

// The settings the round line reads, by their config keys, and builder_codex's default.
const (
	reviewCodexKey        = "codex"
	reviewBuilderCodexKey = "builder_codex"
	reviewVerifyKey       = "review_verify"
	reviewDemoteKey       = "demote_kinds"
	reviewBuilderCodexOn  = "on"
	reviewVerifyCI        = "ci"
)

func init() {
	registryAdd(reviewRoundLineName, Rule{Args: "<round>", Arity: 1, Frame: true, Text: func(in Input, args []string) (string, string) {
		round, err := strconv.Atoi(args[0])
		if err != nil {
			return "", "swarm: " + reviewRoundLineName + ": the round is " + strconv.Quote(args[0]) + ", not a whole number\n"
		}
		return ReviewSettings(in).RoundLine(round), ""
	}})
}

// ReviewSettings is the round line's and the gates' settings as Input holds them, each read as bash's
// ${CFG_<key>:-<default>} did: builder_codex on and review_verify ci when unset. CodexMinutes is left at 0:
// a caller that prints the bot gate sets it.
func ReviewSettings(in Input) ReviewGates {
	return ReviewGates{
		Store: in.Store, Board: in.Board, Project: in.Project,
		Codex:        in.Setting(reviewCodexKey),
		BuilderCodex: reviewOr(in.Setting(reviewBuilderCodexKey), reviewBuilderCodexOn),
		ReviewVerify: reviewOr(in.Setting(reviewVerifyKey), reviewVerifyCI),
		DemoteKinds:  in.Setting(reviewDemoteKey),
		CapRound:     in.CapRound,
	}
}

// reviewOr is v, or def when v is empty.
func reviewOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// ReviewBriefIn is what the review brief reads besides the story's file. Frame is the store, the
// plugin's root, the project, the board, CapRound and FindingsLog; Gates the codex, round line and bot
// gate settings (ReviewSettings, with CodexMinutes). Findings is the review file, the agent's absolute
// path; its round, nudge and stop files sit beside it. Merge and Ladder are the merge and escalate_ladder
// settings, CIMinutes MERGE_CI_SECONDS in whole minutes and BaseRounds MERGE_BASE_ROUNDS. Parents is the
// story's stacked parents (internal/stacked's Parents, on), "" for none; Conductor the conductor a stop is
// told to; ProjectBrief the project brief's path.
type ReviewBriefIn struct {
	Frame                          Input
	Gates                          ReviewGates
	Slug, PR, Base, Findings, Head string
	Round                          int
	Merge, Ladder                  string
	CIMinutes, BaseRounds          int
	Parents, Conductor             string
	ProjectBrief                   string
}

// ReviewBrief is _review-brief <slug> <PR URL> <base> <findings file> <head> <round>: the review
// agent's brief, and on warn what its reads went on without (a story that cannot be read, a missing
// rules.md), each on a line of its own. It reads the story's touches:, repo: and **Done when** through
// the store.
func ReviewBrief(in ReviewBriefIn) (text, warn string) {
	var w strings.Builder
	sw := reviewRulesSwarm(in.Frame)
	follow := FollowMoved(in.Slug, in.PR, sw)
	files := strings.TrimSuffix(in.Findings, ".md")
	nudge := files + ".nudge.md"
	story := in.Frame.Board + "/stories/" + in.Slug + ".md"
	gate, err := in.Gates.Gate(in.Slug, in.PR, in.Head, nudge, sw)
	reviewWarn(&w, story+"'s risk:", err)
	gate += "\n" + strings.TrimRight(in.Gates.RoundLine(in.Round), "\n")
	touches, repo, done := reviewStory(in.Frame, story, &w)
	codex := Rules{Codex: in.Gates.Codex, BuilderCodex: in.Gates.BuilderCodex}
	agent := report.AgentName(in.Slug)
	head := ReviewHead(ReviewHeadInput{
		Slug: in.Slug, PR: in.PR, Head: in.Head, Project: in.Frame.Project, Board: in.Frame.Board,
		Findings: in.Findings, Round: files + ".round.md", Nudge: nudge, Stop: files + ".stop.md",
		Swarm: sw, Agent: agent, Conductor: in.Conductor, Touches: touches, DoneWhen: done,
		Scope: Scope(), StackNote: strings.TrimRight(StackNote(in.Parents, in.Base), "\n"),
		Ladder: in.Ladder, Codex: codex.Codex, BuilderCodex: codex.BuilderCodex,
	})
	green := ReviewGreen(ReviewGreenInput{
		Home: in.Frame.Home, Project: in.Frame.Project, Slug: in.Slug, PR: in.PR, Base: in.Base,
		Findings: in.Findings, Head: in.Head, Repo: repo, Codex: codex.Codex, BuilderCodex: codex.BuilderCodex,
		EscalateLadder: in.Ladder,
	}, follow, gate)
	handoff := Handoff(HandoffArgs{
		Slug: in.Slug, PR: in.PR, Findings: in.Findings, Head: in.Head, Swarm: sw, Conductor: in.Conductor,
		Follow: follow, Merge: in.Merge, CIMinutes: in.CIMinutes, BaseRounds: in.BaseRounds,
	}) + reviewRefusedMerge
	tail := ReviewTail(ReviewTailIn{
		Frame: in.Frame, Codex: codex, Slug: in.Slug, PR: in.PR, Findings: in.Findings, Head: in.Head,
		Round: in.Round, DemoteKinds: in.Gates.DemoteKinds, Agent: agent, Handoff: handoff,
	})
	text = head + "\n" + RedRunsEarly(in.Slug, in.PR, sw) + "\n" + green + "\n" + tail
	rules, rw := ProjectRules(in.Frame.Store, in.Frame.Home, in.Frame.Project, in.ProjectBrief)
	w.WriteString(rw)
	if rules = strings.TrimRight(rules, "\n"); rules != "" {
		text += "\n" + rules + "\n"
	}
	return text, w.String()
}

// reviewRefusedMerge follows the pass step: what the agent does when Claude Code denies its merge. Its
// needs-user: line is the one next.WaitItems reads, which puts the PR on the user's list.
const reviewRefusedMerge = "When Claude Code itself denies your merge, the command never ran, and whether the PR merges is the user's\n" +
	"to answer: run nothing in its place. Send the conductor the stop note as for any other refusal above,\n" +
	"quoting the denial, with one more line under the first, on a line of its own:\n" +
	"`" + next.WaitRefusedLine + " <the reason it gave>`\n" +
	"That line puts the PR on the user's list. A stop the swarm can act on never gets it: a refusal\n" +
	"`swarm.sh merge` printed, a red check, a conflict, a moved head, or any other stop this brief names.\n"

// reviewStory is story's touches: and repo: as fm reads them and its **Done when** items as
// story_items prints them, each as $( ) gave it, trailing newlines cut. A read that fails leaves its part
// empty and says so on w.
func reviewStory(in Input, story string, w *strings.Builder) (touches, repo, done string) {
	fm := frontmatter.Reader{Store: in.Store, Board: in.Board, ProjectDir: in.Project}
	t, _, err := fm.FM(story, "touches")
	reviewWarn(w, story+"'s touches:", err)
	r, _, err := fm.FM(story, "repo")
	reviewWarn(w, story+"'s repo:", err)
	data, err := in.Store.ReadFile(story)
	reviewWarn(w, story, err)
	return strings.TrimRight(string(t), "\n"), strings.TrimRight(string(r), "\n"),
		strings.TrimRight(string(Items(data, "Done when")), "\n")
}

// reviewWarn says on w that what could not be read, when err is set.
func reviewWarn(w *strings.Builder, what string, err error) {
	if err != nil {
		w.WriteString("swarm: cannot read " + what + ": " + err.Error() + "\n")
	}
}

// CodexOff is whether codex is off for builders (codex = off or builder_codex = off), when the bot
// gate takes the codex loop's place.
func (g ReviewGates) CodexOff() bool {
	off, _ := (Rules{Codex: g.Codex, BuilderCodex: g.BuilderCodex}).rulesCodexOff()
	return off != ""
}
