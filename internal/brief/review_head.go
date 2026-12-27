package brief

import "strings"

// This file is the review brief's head: the bash brief's text (bin/lib/build.sh) from its first line
// (`Review <PR>, the PR of story ...`) to the end of the moved-head paragraph, with the ladder, stepped
// and stepnote fragments escalate_ladder adds and codex off's word for again, byte for byte.
// testdata/review_head/record.sh recorded the bash's slice that review_head_test.go compares it with.
// ReviewBrief (review.go) runs it.

// ReviewHeadInput is what the review brief's head reads, each as the bash brief held it. Findings is the
// review file ($4), and Round, Nudge and Stop the files beside it. Swarm is the swarm.sh prefix, its
// project and path quoted (`SWARM_PROJECT=%q %q`). Agent is the builder's herdr name and Conductor the
// conductor a stop is told to. Touches is the story's touches: as fm reads it, DoneWhen its Done when
// items as story_items prints them, Scope the scope text and StackNote StackNote's text, each as
// $( ) gives it, trailing newlines cut (StackNote empty for a story stacked on nothing). Ladder is
// escalate_ladder, and Codex and BuilderCodex the settings of those names.
type ReviewHeadInput struct {
	Slug, PR, Head               string
	Project, Board               string
	Findings, Round, Nudge, Stop string
	Swarm, Agent, Conductor      string
	Touches, DoneWhen            string
	Scope, StackNote             string
	Ladder                       string
	Codex, BuilderCodex          string
}

// ReviewHead is the review brief's head, ending with the moved-head paragraph's newline.
func ReviewHead(in ReviewHeadInput) string {
	return reviewHeadOpen(in) + "\n" + reviewHeadWait(in) + "\n\n" + reviewHeadTell(in) + "\n\n" + reviewHeadStop(in) + "\n"
}

// ReviewHeadLadder is the ladder fragment the green step's exit 1 line ends with: with escalate_ladder
// set, what the agent does when wait-pr prints a step-up; else nothing. It starts with a newline.
func ReviewHeadLadder(in ReviewHeadInput) string {
	if in.Ladder == "" {
		return ""
	}
	return "\n" + strings.Join([]string{
		"  When it also prints `stepped up: " + in.Slug + "`, the build's red heads handed it to the next model on the",
		"  escalation ladder, and the head it waited on is gone: send no nudge; write " + in.Findings + " with the Write tool",
		"  holding two lines, `head: <the head wait-pr waited on>` and `head moved: <that stepped up: line>`,",
		"  then stop. When it prints `step-up failed: " + in.Slug + "` instead, the builder was closed and no new one runs,",
		"  so no nudge can reach it: write " + in.Findings + " with the Write tool holding `head: <the head wait-pr waited",
		"  on>`, a `## Findings` heading with that `step-up failed:` line as its one item, and a",
		"  `## Handled by the review agent` heading with `none`, then stop.",
	}, "\n")
}

// reviewHeadStory is the story's file, as the bash brief's ${story}.
func (in ReviewHeadInput) reviewHeadStory() string { return in.Board + "/stories/" + in.Slug + ".md" }

// reviewHeadOpen is the brief's opening: the PR and head to review, never editing, the files it writes,
// the guard rule with the review agent's waits, the touches, Done when, scope, the input check and the
// stack note.
func reviewHeadOpen(in ReviewHeadInput) string {
	sw, story := in.Swarm, in.reviewHeadStory()
	return strings.Join([]string{
		"Review " + in.PR + ", the PR of story " + in.Slug + ", at its head " + in.Head + ", in this worktree. Never edit, commit or push here:",
		"the builder changes the code. Merge only as the pass step below says. The files you write are",
		in.Findings + ", " + in.Round + " and, to nudge the builder, " + in.Nudge + ".",
		"",
		GuardRule("`" + sw + " wait --stall <slug>`, for a fix `" + sw + " wait --stall --past <sha> <slug>`, `" + sw + " wait-pr <PR URL>` and, after the builder pushes, `" + sw + " wait-pr --head <sha> <PR URL>`"),
		"",
		"The story touches: " + in.Touches,
		"",
		"Its **Done when:**",
		in.DoneWhen,
		"",
		"Judge each finding against these touches and items. " + in.Scope,
		"",
		"Check the inputs the PR leaves open before any round passes. Read the PR body (`gh pr view " + in.PR,
		"--json body --jq .body`) and each file its description names. This check reads that text, never",
		"the diff. When it says a value or resource the change needs is undecided, left for the lead, or made",
		"by nothing yet, find the story under " + in.Board + "/stories/ that supplies it, and check that the `depends_on:` of " + story + " names that story. When no story supplies",
		"it, or " + in.Slug + " does not depend on the one that does, the PR does not pass, whatever else holds: stop with",
		"`stopped: <the input> is not supplied by any story " + in.Slug + " depends on`, as below.",
		in.StackNote,
	}, "\n")
}

// reviewHeadStepped is the stepped fragment: with escalate_ladder set, what the agent does when its wait
// on the builder prints a step-up; else nothing.
func reviewHeadStepped(in ReviewHeadInput) string {
	if in.Ladder == "" {
		return ""
	}
	return " When it prints `stepped up: " + in.Slug + "`, the stalled build went to\n" +
		"the next model on the escalation ladder, and when it prints `stepping up: " + in.Slug + "`, another step-up or a\n" +
		"restart of it is running: in both cases, wait on it the same way. A build stepped up after this\n" +
		"round's findings were told has none of them in its handover brief (that brief pastes " + in.Findings + ", which\n" +
		"holds no findings to fix): once the new builder is idle, send it " + in.Round + " as a nudge, which is no\n" +
		"round (write " + in.Nudge + " as below holding what " + in.Round + " holds, then `" + in.Swarm + " tell " + in.Slug + " nudge " + in.Nudge + "`),\n" +
		"and wait for its fix with `" + in.Swarm + " wait --stall --past <HEAD before the tell> " + in.Slug + "`, as below."
}

// reviewHeadWait is the wait on the builder, plain and for a fix.
func reviewHeadWait(in ReviewHeadInput) string {
	return strings.Join([]string{
		"To wait for the builder, run `" + in.Swarm + " wait --stall " + in.Slug + "` in the background and wait for it to exit,",
		"never a loop of your own. It prints `idle`, or `done` for a builder with no Claude session, once",
		"the builder's turn has ended." + reviewHeadStepped(in) + " When it ends any other way (`stalled:`, `stuck:`, a timeout",
		"or an error), stop with what it printed, as below: the builder is then the conductor's or the lead's",
		"to act on.",
		"",
		"A wait for a fix, at each place this brief names one, is that wait with `--past <head>` added,",
		"<head> the full sha the fix goes on top of. After a tell, <head> is what `git rev-parse HEAD` prints",
		"just before the tell goes, or, for a queued tell, just before you wait for its delivery, once the",
		"builder's turn has ended: a push the builder made before it had the tell is no fix of it, and would",
		"end the wait at once, while one it makes as the delivery lands must still end it. It ends every way the wait above does, and also exits 0",
		"with `pushed <sha>` as soon as this worktree is clean at a new commit <sha> that is the PR's head,",
		"while the builder's turn may still be running. On `pushed <sha>`, go on at once with <sha> as the",
		"head the builder pushed, as this brief says for a pushed head: its turn need not have ended, and",
		"read its pane (`herdr agent read " + in.Agent + " --source recent-unwrapped`) for any finding it declined.",
		"On `idle` or `done`, go on as after the wait above. Every other wait on the builder is the plain",
		"wait above. Before a tell it must be: a tell sent once the builder's turn has ended goes at once,",
		"not queued, and the wait before a queued tell's delivery check must not end on a push, or the queued",
		"tell would land on a head it was not about.",
	}, "\n")
}

// reviewHeadTell is a queued tell to a busy builder: the wait for its delivery and what that delivery did.
// The wait lists the folder and greps the names. With a glob, ls looks for each name after the shell has
// read it, so a mark renamed in between (.sending to .claimed) prints nothing and reads as delivered.
func reviewHeadTell(in ReviewHeadInput) string {
	tells := in.Project + "/.swarm/tells/"
	past := "`" + in.Swarm + " wait --stall --past <HEAD before the delivery> " + in.Slug + "`, as above."
	return strings.Join([]string{
		"A tell to a busy builder is queued, not refused: it prints `queued: " + in.Agent + " (busy); delivered when",
		"its turn ends, so do not tell it again` and exits 0, and its queue's check sends it once the",
		"builder's turn has ended (a findings tell counts its round then, not before). After a queued tell,",
		"wait for the builder as above, then for the delivery, with this one command in the background",
		"(Bash run_in_background), waiting for it to exit, never a loop of your own:",
		"`for i in $(seq 90); do ls " + tells + " 2>/dev/null | grep '^" + in.Agent + "\\.findings' | grep -qv -e '\\.sent$' -e undelivered || break; [ -e " + tells + in.Agent + ".findings.undelivered.md ] && break; sleep 10; done; ls " + tells + "`",
		"(for a queued nudge, `nudge` in place of `findings`, in both places). The tell is",
		tells + in.Agent + ".<kind> while queued, then a `.sending.<token>` and a",
		"`.claimed.<token>` mark of that name while on its way (the check looks once a minute). The",
		"command ends once only its `.sent` mark is left, which means the builder has it; when",
		"`" + in.Agent + ".<kind>.undelivered.md` appears, which means the check dropped the tell, which",
		"`wait --lead` tells the lead: stop with that, as below; or after 15 minutes with the marks still",
		"there: a check that has not looked for 10 minutes counts as stopped, and `wait --lead` then hands",
		"its tells to the lead: stop with `stopped: the queued <kind> tell was not delivered in 15 minutes`,",
		"as below. Once only `.sent` is left, see what the",
		"delivery did before you wait on the builder, since a delivery of findings that holds the story for",
		"the lead or steps the build up leaves `.sent` too: when " + in.reviewHeadStory() + " now has a `held_for:` line, stop",
		"with `held for the lead: <that line>`, as below; when " + in.Project + "/.swarm/events.tsv gained an",
		"`escalate` line for " + in.Slug + " since your tell whose outcome starts `ok (findings-`, the delivery stepped",
		"the build up with the findings in its handover brief: tell it nothing, and wait for the new builder's",
		"fix with " + past + " Otherwise the builder has the tell: wait for its fix with",
		past,
	}, "\n")
}

// reviewHeadAgain is codex off's word for again (the bash brief's again): the gates a followed head runs
// again, the review bot's with codex off for builders, else the PR body's codex check, then the threads.
func reviewHeadAgain(in ReviewHeadInput) string {
	if off, _ := (Rules{Codex: in.Codex, BuilderCodex: in.BuilderCodex}).rulesCodexOff(); off != "" {
		return "review bot step and the threads step"
	}
	return "PR body check and the threads step"
}

// reviewHeadStop is how the agent stops, runs a background command again once, never asks, and stops on
// or follows a moved head. With escalate_ladder set, a stepped up: stop sends no moved-head note.
func reviewHeadStop(in ReviewHeadInput) string {
	f := in.Findings
	stepnote := ""
	if in.Ladder != "" {
		stepnote = ", unless that line names a `stepped up:` build, whose head has not moved (the\nnew builder's push gets its review from watch)"
	}
	return strings.Join([]string{
		f + " is read as a finished review of the head on its `head:` line the moment it exists, so write it",
		"only when a round passes, or when you stop. To stop before a round passes, write " + f + " with the Write",
		"tool holding two lines, `head: <the PR's head as you last saw it>` and `stopped: <why: what tell or",
		"wait printed, or that no fix was pushed>`. Then tell the conductor, which reads no review file: after",
		"`rm -f " + in.Stop + "`, write " + in.Stop + " with the Write tool holding one line, `review-" + in.Slug + " stopped on <that",
		"head>: <the stopped: line's why>`, and run `" + in.Swarm + " tell " + in.Conductor + " note " + in.Stop + "`. Reply with the same,",
		"and stop: with no `## Findings` heading it is no pass, and the conductor takes the story from there.",
		"When that tell fails (no conductor runs for the story), your reply's first line says so: the lead",
		"takes it.",
		"When a wait or merge you run in the background is killed, or exits without any of the endings this",
		"brief names for it, run the same command again once. If that run ends the same way too, stop with",
		"`stopped: <the command> ended twice with no answer: <what it printed last>`, as above.",
		"After a pass, that stop leaves the pass file as it is and sends only the stop note, as this brief",
		"says for a merge that fails.",
		"Never end your turn on a question or a list of choices: no one reads your pane, so a question waits",
		"there for good. Where you would ask, decide by this brief, or stop as above.",
		"A stop on a moved head, wherever this brief has you write " + f + " with a",
		"`head moved:` line, sends the conductor the same stop note once " + f + " is written, its why that",
		"`head moved:` line" + stepnote + ": watch's `checks finished` line for the new head may have come while you were",
		"still in this session, when the conductor's start was refused, so the note is what starts its review.",
		"A head that moves under a round you are in is followed in this session instead, at each place this",
		"brief says to follow it. To follow a moved head, write no review file for the head you were on, run the",
		"green step below on the new head, then `review-agent --next`, which prints this round again on",
		"the new head (or the next round, when findings went out since), and do that round: its dropped-lines",
		"check and " + reviewHeadAgain(in) + " again, then triage. When --next refuses because the worktree is not at the PR's",
		"head or has uncommitted changes, the builder is still at work: wait for its fix with",
		"`" + in.Swarm + " wait --stall --past <the head the green step ran on> " + in.Slug + "`, as above, then follow again from",
		"the green step. A second such refusal on the same head ends the follow: write " + f + " with",
		"the Write tool holding two lines, `head: <the head you were on>` and `head moved: <that refusal",
		"line>`, then stop. When --next refuses any other way, stop with what it printed, as above.",
	}, "\n")
}
