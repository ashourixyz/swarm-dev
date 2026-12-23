# shellcheck shell=bash

# findings_goal <slug> <since> <goal-file> <from> — send the builder a fresh /goal mid-turn, once its findings
# are taken up, so the goal drives the fix (sent after the turn, the judge would find it met at once): the
# findings addressed, the reply its brief asks for in its mode, and the turn bound. Mid-turn it sets at
# once and costs one extra short turn, as a story's start does. send_goal's rules confirm it from entries newer
# than the tell, so the build-time goal never counts; a refusal or no entry fails naming the story.
# <from> is who sent the tell, review or conductor, as tell read it for the header: the goal names the
# review agent's findings, or the conductor's review findings, to match. The binary's _findings-goal
# entry (cmd/swarm/findings_goal.go, internal/goal's Findings and Send) writes the goal file and sends it;
# reply_sentence passes as its <reply>. bin/swarm.sh's dispatch runs this for `swarm.sh _findings-goal`.
findings_goal() { binary_run _findings-goal "$1" "$2" "$3" "$4" "$(reply_sentence)"; }

# guard_rule <waits> — the command forms hooks/merge-guard.sh passes, and a delete auto mode ran for a
# builder with no permission prompt, for the review and conductor briefs; the builder's brief has it
# through internal/brief's MergeRule. <waits> is the brief's own wait commands, with swarm.sh as the brief
# writes it (the review brief's names the project), so a conductor, which never waits on CI, is shown its
# own watch and no wait-pr. It shows no merge command: each brief gives its own, and the rule says only
# that it runs alone. The binary's `_rule guard-rule` (internal/brief's GuardRule) prints it.
# tests/guard_forms_test.sh feeds each Bash form to the guard.
guard_rule() { binary_run _rule guard-rule "$1"; }
# stop_rule <epic> — when a conductor stops: only once no agent work is left in its scope, and with
# merge = agent on a broken base too (internal/brief/conduct_stop.go's conductStopRule).
# shellcheck disable=SC2154 # assigned in another file
stop_rule() { binary_run _rule stop-rule "$1" "${CFG_merge}"; }
# fix_running — a fix-main story an epic conductor started counts as running until its PR merges
# (internal/brief/conduct_stop.go).
fix_running() { binary_run _rule fix-running; }
# base_stop — the broken base a conductor stops on under merge = agent (internal/brief/conduct_stop.go).
base_stop() { binary_run _rule base-stop; }
# review_rule — who reviews a story's PR: its own review agent, which the conductor starts and then
# leaves alone (internal/brief/conduct_stop.go's conductStopReview).
review_rule() { binary_run _rule review-rule; }

# finding_rule, dropped_lines_cmd <PR URL> <head> <base> and dropped_lines_rule <PR URL> <head> <base>
# <findings file> — the review brief's rules on logging findings and on the dropped-lines check, which
# ReviewBrief and review-agent --next print; their text is internal/brief/review_rules.go's.
finding_rule() { binary_run _rule finding-rule; }
dropped_lines_cmd() { binary_run _rule dropped-lines-cmd "$@"; }
dropped_lines_rule() { binary_run _rule dropped-lines-rule "$@"; }
# conduct_merge_rule <epic>|backlog — what a conductor does about its stories' merges, which their review
# agents make or hand to the user (review_rule): it merges no story PR, starts what each merge note in
# its inbox made startable, lists the PRs that wait on the user and, for an epic, puts the epic in review
# or finishes it; with backlog the backlog conductor's, whose stories have no epic to review or finish.
# The binary's `_rule conduct-merge` prints it (internal/brief/conduct_merge.go).
conduct_merge_rule() { binary_run _rule conduct-merge "$1"; }

# merge_note_rule <epic>|backlog — a merge note in the conductor's inbox (_story-note's) is its cue to start
# what the merge made ready, through the startable pass after each inbox pass. A note's finish: line
# (internal/conductornote's) is the stop rule's cue.
# The binary's `_rule merge-note` prints it (internal/brief/conduct_merge.go).
merge_note_rule() { binary_run _rule merge-note "$1"; }

# fix_main_rule — a review agent's merge that turns the base red (merge = agent, or under merge = human
# an HLD's merge grant) writes a fix-main story, which next names to the lead, whose note asks a running
# conductor to build it. It is outside
# every epic, and watch says no fix-main PR opened (internal/watch's opened rule), so the conductor starts its review agent
# from the builder's reply.
# The binary's `_rule fix-main` prints it (internal/brief/conduct_merge.go).
fix_main_rule() { binary_run _rule fix-main; }

# startable_rule <epic>|backlog — after a merge, and after each wait's inbox pass, start every ready story
# in scope with no build, not only the ones this unblock readied: a board PR can add one already ready.
# The binary's `_rule startable` prints it (internal/brief/conduct_merge.go).
startable_rule() { binary_run _rule startable "$1"; }

# costs_wait_rule — with merge = agent, a story --strict refusal that ends (costs money) (internal/touchesrows' OverlapCheck):
# only the user merges the named story, so the conductor reports instead of waiting. Nothing under
# costs_lifted, where no refusal ends so (money_walk).
# The binary's `_rule costs-wait` prints it (internal/brief/conduct_merge.go).
costs_wait_rule() { binary_run _rule costs-wait; }

# held_ready_rule — what to do when unblock readies a child review held, for both merge modes: its
# build is kept, so story would refuse it.
# The binary's `_rule held-ready` prints it (internal/brief/conduct_merge.go).
held_ready_rule() { binary_run _rule held-ready; }

# stacked_start_rule — what unblock's (stacked on <parents>) means, for both merge modes. With
# stack_on_clash = on, also that the one story such a line names may be one it only clashes with
# (internal/unblock's ClashParent), which then holds it back no more.
# The binary's `_rule stacked-start` prints it (internal/brief/conduct_merge.go).
stacked_start_rule() { binary_run _rule stacked-start; }

# reply_sentence — what a builder replies, and when: the brief's rule on finishing, and what its goal
# condition waits for. One sentence, so the two cannot drift: the binary's `_rule reply-sentence`
# (internal/brief's ReplySentence), which the builder's brief prints too.
reply_sentence() { binary_run _rule reply-sentence; }

# story_path <slug> <src> — the story file as its builder names it: relative to the worktree when the
# board is in the repo it builds and git tracks the story (the copy it reads, and its PR deletes),
# else the board's own: an untracked one (_fix-main-story's) is not in the worktree.
story_path() {
  if [[ ${BOARD_IN_REPO} == 1 && "$2" == "${PROJECT_DIR}" ]] \
    && git -C "${PROJECT_DIR}" ls-files --error-unmatch -- "${BOARD}/stories/$1.md" >/dev/null 2>&1; then
    echo "$(board_rel)stories/$1.md"
  else echo "${BOARD}/stories/$1.md"; fi
}

# goal_entry <name> <since-epoch> [<goal-file>] — the kind of the newest goal entry written at or
# after <since> in <name>'s session log (its agents.tsv session id, its log under CLAUDE_PROJECTS),
# or nothing. The binary's _goal-entry entry (cmd/swarm/goal_entry.go) reads it. Never the pane. The kinds, as the goal spike (Claude Code 2.1.299)
# found them: set (goal_status with sentinel:true), continuing (the judge's met:false), met (the
# judge's met:true, which is also how a turn bound and an IMPOSSIBLE escape are written), and
# `refused: <Claude Code's reason>` (a system/local_command whose stdout is a /goal refusal, as with
# hooks restricted or an untrusted folder; no goal_status follows). The spike saw no entry for a
# stalled, paused or errored goal, so none is read. With <goal-file>, a goal_status for another
# condition (whitespace aside) is skipped, and with no goal entry, `pasted` when a queued_command
# attachment's prompt, its <pasted_content> tags aside, starts with that /goal: Claude Code collapsed
# the paste and queued it as a prompt, as it did on 2026-10-16.
goal_entry() {
  binary_run _goal-entry "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" "$2" "${3:-}"
}

# send_goal <slug> <goal-file> <brief|findings> [<since-epoch>] — send <slug>'s builder `/goal <condition>` once (deliver_prompt's
# once mode, to TELL_PANE, else own_target's pane) and confirm it set from its session log (goal_entry, for this condition), polling up to
# PROMPT_TIMEOUT_MS. The condition goes on one line (internal/goal's Message): the spike only saw a one-line /goal set, and a
# multi-line paste could be split or become a "[Pasted text]" placeholder; goal_entry compares it
# whitespace aside. Any goal_status newer than <since> means it set: the judge may already have
# written its own after the sentinel. A refusal, or no entry, fails naming the story and why (a /goal
# Claude Code queued as pasted text, when goal_entry finds one), and leaves the builder open for the
# lead to read. <since> defaults to now. The /goal goes only into a
# turn that has started: herdr can say working while the session is still idle, and deliver_prompt
# takes blocked as taken up, so it waits up to PROMPT_TIMEOUT_MS for the session (session_state) to
# read busy, or, for the brief, idle with own work (session_mtime) at or after <since>: a short first
# turn that ended before this read took the brief. Findings get no such shortcut: their /goal must go
# mid-turn (findings_goal). It fails with nothing sent if it reads waiting (a dialog, where Enter could
# approve what auto mode flagged) or neither. Each failure says the brief or the findings were
# delivered, so they are not sent again. The binary's _send-goal entry (cmd/swarm/send_goal.go,
# internal/goal's Send) does it all; its failure exits as die did, its line on stderr and in the die file.
send_goal() {
  binary_run _send-goal "$1" "$2" "$3" "${4:-$(date +%s)}" "${TELL_PANE:-}" || exit 1
}

# sign_rule — with sign_commits = true, the rule every builder's and conductor's brief gives; nothing
# when it is off: the binary's `_rule sign-rule` (internal/brief's SignRule). swarm.sh's own commits and
# merges (board-pr, a stacked start) pass -S then too.
sign_rule() { binary_run _rule sign-rule; }

# story_brief <slug> <src> <base> — the brief every story builder gets: the story file is the task, the
# rest is the rules. The binary's _brief (internal/brief's StoryBrief) prints it.
story_brief() { binary_run _brief "$1" "$2" "$3"; }

# project_rules — swarm-dev's own rules (rules.md at the plugin root), the brief, then only the
# lesson-tagged lines of the project's AGENTS.md, CLAUDE.md and .claude/CLAUDE.md, each once: the
# binary's `_rule project-rules` (internal/brief's ProjectRules). A missing rules.md is said on stderr.
project_rules() { binary_run _rule project-rules "${PROJECT_BRIEF}"; }

# agent_kind — true for a kind a swarm agent may build (AGENT_KINDS); an empty kind means code.
# Anything else, lead or a typo, stays with the lead, so an unknown kind can never reach an agent.
# touches_rows.py --idle reads AGENT_KINDS as SWARM_AGENT_KINDS.
AGENT_KINDS="code docs chore"
agent_kind() {
  local k
  [[ -n "$1" ]] || return 0
  for k in ${AGENT_KINDS}; do [[ "$1" == "${k}" ]] && return 0; done
  return 1
}

# goal_preflight <slug> <src> — before a builder starts: with goal off, require_claude and an empty
# PREFLIGHT_GOAL; else PREFLIGHT_GOAL is the story's goal condition (internal/goal's Condition: its
# **Done when** and **From review** named by story_path, reply_sentence, an IMPOSSIBLE escape and the
# turn bound), refused when its /goal message is over internal/goal's SendMax or Claude Code is older
# than its MinClaude. The binary's _goal-preflight entry (cmd/swarm/goal_preflight.go) decides and prints
# the condition, or the refusal for die, so a die is its caller's own; CLAUDE_CHECKED goes in and is set
# once it passes.
# shellcheck disable=SC2154 # assigned in another file
goal_preflight() { PREFLIGHT_GOAL="$(binary_run _goal-preflight "${CLAUDE_CHECKED}" "$1" "$([[ "${CFG_goal}" == off ]] || story_path "$1" "$2")" "$(reply_sentence)")" || die "${PREFLIGHT_GOAL}"; CLAUDE_CHECKED=1; }

# load_hold <slug> — with max_load set, the binary's _load-hold (internal/loadhold) dies when the
# machine's 1-minute load per core is over it, counting each build of this project started in the last
# 60 seconds (events.tsv's story lines) as more load, as the average has not risen for those yet. Its
# line names the load and the recent starts, so the conductor holds the story and starts it once the
# load drops. With max_load off it runs no program. A load or core count it cannot read holds nothing,
# and says so on stderr.
load_hold() {
  # shellcheck disable=SC2154 # CFG_<key> is set from bin/settings/ by load_settings
  [[ "${CFG_max_load}" != off ]] || return 0
  binary_run _load-hold "$1" "${CFG_max_load}" || exit   # its die line is the outcome
}

# name_clash <command> <name> [pane-name] — fail, starting nothing, when another of this project's
# agents runs under <name>'s herdr agent name. herdr refuses a name over AGENT_NAME_MAX (32) characters,
# so agent_name cuts each name there, and two names that share their first 32 characters share one
# herdr name: every check on that name would then read the other agent's state as this one's.
# [pane-name] (default <name>) is the full name the start records for its pane (its tab record), which
# pane_name_of reads back for the holder (a conductor's from its tab's label). When neither name runs past the limit nothing was cut, so
# the start goes on as before, and free_agent_name decides. The binary's _name-clash entry
# (cmd/swarm/agentnames.go, internal/agentnames' NameClash) decides over herdr's list, which bash reads
# as agent_field does, and prints the die line.
name_clash() {
  local list
  list="$(herdr agent list 2>/dev/null)" || true
  binary_run _name-clash "${STATE_DIR}" "$@" <<< "${list}" || exit 1
}

# STARTS_PER_REVIEW: how many starts review-agent's start makes of review-<slug>, and the story command (internal/story's Build) of a
# builder, while each one runs nothing (start_retryable).
# shellcheck disable=SC2034 # read by binary_run (SWARMDEV_STARTS_PER_REVIEW), bin/swarm.sh and lifecycle.sh
STARTS_PER_REVIEW=3

# start_unclear <err> — true when <err>, start_agent's stderr, says the brief may have gone out:
# deliver_prompt's sent or unread tries, in sent_note's words. Something else that could not be read
# (its pane, origin's default branch) says nothing about the brief. The binary's _start-unclear entry
# (cmd/swarm/start_unclear.go, internal/startretry's Unclear) decides.
start_unclear() { binary_run _start-unclear "$1"; }

# start_retryable <err> [state] — print the class and succeed when a start that failed with <err>
# (start_agent's stderr) ran nothing and left no agent that can hold the brief, so another start loses
# nothing. Either herdr surely sent nothing and a line of <err> has one of herdr's texts (#688):
# pane_not_found or `pane <id> not found`, a pane's shell that did not take the agent's environment
# (clean_env), or agent_not_found; or the start was unclear (start_unclear) and <state>, internal/agentnames' ReadState's
# for its agent, is none, gone or herdr: (nothing runs to have the brief). With no <state>
# (the story command's), an unclear start never is. Line by line, so words from two lines (a warning, then
# another failure) never make one of herdr's texts. The binary's _start-retryable entry
# (cmd/swarm/start_retryable.go, internal/startretry's Retryable) decides.
start_retryable() { binary_run _start-retryable "$@"; }

# review_round <slug> — the review round a story's PR is on: one more than the findings rounds of its
# build since the story's last build start (its `story` event), counted as the ladder counts them: a
# findings tell that is ok or that herdr sent (internal/tellrounds' FindingsTold), and a findings step-up (escalate's
# `ok (findings-N: ...)`), whose brief carried the findings in place of a tell, and, which the ladder does
# not count, a wording recheck refused with a full round due (review_rounds). A step-up or a
# restarted builder (escalate, agent) keeps the same PR, so neither starts the count again, and nor
# does a build started after a kept close (review_rounds). The binary's _review-round entry
# (cmd/swarm/review_rounds.go, internal/review's Round) decides.
review_round() { binary_run _review-round "$1"; }

# review_rounds <slug> — "<round> <started>": review_round's round, and the round the newest review start
# since the story's last build start began (an ok review-agent or review-agent:next line, each on the round
# review_round gave then), or 0 with none. A review-agent:recheck refused with a full round due counts as
# the findings round its wording nudge was not, once per round started (none counted since that start), so
# the brief's --next after it runs. A story start that follows a kept close (close's kept line, then
# that close's own line), with no later ok close, reset or drop line of the slug and no reconcile that
# reopened it (its PR closed unmerged), keeps both: the kept PR is still the one under review, so the
# round cap still counts its rounds. With no readable events.tsv it is "1 0". The binary's _review-rounds
# entry (cmd/swarm/review_rounds.go, internal/review's Rounds) decides.
review_rounds() { binary_run _review-rounds "$1"; }

# decline_only_round <slug> <sha> — the round a decline-only reply ended, for review's decline-only line:
# review_rounds' <started>, printed when a review started (started > 0), a findings round came after it
# (round > started) and the head that round started on is still <sha>, so the builder pushed nothing in
# reply to the findings: .swarm/reviews/<slug>.head holds <sha>, and so does the head: line of
# <slug>.round.md, the round's findings to fix, when that file has one (a wording recheck that passed
# moved .head to the fixed head and left .round.md at the head the findings were on); else nothing.
# Fails, printing nothing, when the head file is there and cannot be read. The binary's _decline-only-round
# entry (cmd/swarm/review_rounds.go, internal/review's DeclineOnlyRound) decides.
decline_only_round() { binary_run _decline-only-round "$1" "$2"; }

# shellcheck disable=SC2034 # read in another file: binary_run hands it to the binary as SWARMDEV_CAP_ROUND
CAP_ROUND=2   # the review round from which the round cap holds findings back (the binary's round-line rule, _review-brief and conduct-brief)

# tab_pane <tab> <pane-name> — the last pane <tab>'s records (next_pane's, <tab> and <tab>-<n>) hold
# under <pane-name> that herdr still lists, or nothing: the binary's _tab-pane (cmd/swarm/tab_pane.go).
tab_pane() { ( binary_run _tab-pane "$@" ) 2>/dev/null || true; }

# review_pass <slug> <sha> [file] — true when <slug>'s findings file (or <file>, as review-agent --recheck's
# round file) is a pass on <sha>: its head: line is <sha>, and it has a ## Findings section and no head
# moved: line (review_rule's test). A head that merge made by merging the base into the PR (events.tsv's
# `base-merged <sha> from <head>`, base_merged_from), or that review --head took as adding only clean
# merges of the base to the head it named (`base-accepted <slug> <sha> from <head>`, base_accepted_from),
# passes when that head does, since its only new content is the base's, followed back ten heads at most.
# The binary's _review-pass (cmd/swarm/review_pass.go, internal/review's Pass).
review_pass() { binary_run _review-pass "$@"; }

# review_on_head <slug> <sha> — true while <sha> has a review agent's review, for watch and next
# (queued_line): its findings file for <sha> is a pass, <sha> is a head merge made from a head that
# passed (review_pass), or, with no file for <sha> yet, a review agent
# started on it (.swarm/reviews/<slug>.head) and review-<slug> is still open in a pane this project
# opened. One that crashed, was closed or tidied, or that herdr cannot list, is no review. The binary's
# _review-on-head (cmd/swarm/review_pass.go, internal/review's OnHead).
review_on_head() { binary_run _review-on-head "$1" "$2"; }

# SECURITY_CHECKLIST: the security pass in codex's story prompt (so the fallback reviewer's too), for
# a story security_story picks.
# shellcheck disable=SC2034 # read by codex_story_prompt, in bin/swarm.sh
SECURITY_CHECKLIST="This story is risk: high, or names credentials, tokens, secrets, auth, identity or permissions, so review it against this security checklist too. Start the title of each finding it raises with its kind and a colon, as in \`security-secrets: the token is logged\`.
- security-secrets: a secret that is printed, logged, written to a file, a commit or a PR, or passed on a command line, or one inspected with a denylist in place of an allowlist of its fields.
- security-auth: an auth or permission check that is missing, skipped on one path, or checks the wrong subject.
- security-injection: input from outside (a file, a flag, an API reply, a PR) that reaches a shell, a query, a path or a pattern unvalidated.
- security-privilege: a token, role, scope, permission or file mode wider than the change needs.
- security-fails-open: an error, a timeout, a missing value or an empty result that lets the action go ahead where it should stop."
# security_story <story file> — whether the story gets the security pass: it is risk: high, or its
# touches, its title or its scope (the text above its first bold line) name credentials, tokens,
# secrets, auth, identity or permissions (internal/brief's SecurityWordsRE, matched case-blind; auth
# not followed by o, so author and authored stay out). The binary's _security-story entry
# (cmd/swarm/story_readers.go, internal/brief's SecurityStory) answers. The skeptic of
# commands/plan-epic.md asks the same questions of a risk: high story's plan.
security_story() { binary_run _security-story "$1"; }

# review_checklist [story file] — the checks the lead learned by hand, one line each, for the fallback
# reviewer's brief alone (a review agent reads no diff, so ReviewBrief carries none); with a story file,
# also the check on the user's decisions and each decision its story and its epic mark. The binary's
# `_rule review-checklist` (internal/brief/scope.go's Checklist) prints them.
review_checklist() { binary_run _rule review-checklist "${1:-}"; }

# story_conductor <slug> — the conductor a review agent of <slug> tells when it stops: its epic's, or the
# backlog conductor's for a story with no epic, but for a fix-main story the conductor that started its
# build. The binary's _story-conductor (cmd/swarm/story_conductor.go, internal/review's Conductor) names it.
story_conductor() { binary_run _story-conductor "$1"; }

# conduct_brief <epic>|backlog — the brief a conductor gets: one epic, from a fresh session, so its
# context holds only that epic, or the backlog conductor's, for the ready stories with no epic. The
# binary's `_rule conduct-brief <epic|backlog> <inbox>` prints it (internal/brief/conduct.go), given the
# conductor's inbox.
conduct_brief() { binary_run _rule conduct-brief "$1" "$(conductor_inbox "$(conductor_name "$1")")"; }

# WORKSPACE_SEP: between the project's label and the rest of a workspace label (`app · <epic>`).
WORKSPACE_SEP=" · "
# LEAD_AGENTS_LABEL: the label after `<project> · ` of the workspace the lead's own agents open in (next_pane),
# a name conduct refuses for an epic; internal/nextpane's Label holds it for the binary.
LEAD_AGENTS_LABEL="lead-agents"

# WORKSPACE_WAIT: seconds each herdr call of herdr_workspaces, project_label and epic_workspace may take.
# A caller that bounds its herdr calls tighter sets it for its own (lead_rename).
WORKSPACE_WAIT=30

# herdr_workspaces — herdr's workspaces, one "<id>\t<label>\t<cwd>\t<others>" line each. A workspace has no cwd
# of its own in herdr, so it is the cwd of its first pane in herdr's pane list: the conductor's, a
# review agent's, a lead agent's or the pane at PROJECT_DIR next_pane keeps ahead of a lead agent's
# outside the project, or, while new, the placeholder's epic_workspace made it with. A pane in a story
# worktree of this project's repo (<project>-wt/<slug>) counts as the project's, so a workspace whose
# conductor pane has gone is still its own; one in any other story worktree (<repo>-wt/<slug>, whose
# project it does not say) is skipped. With no pane left, empty. <others> is 1 when any pane not
# skipped is in a dir other than the project's (another project's), else 0. Fails when herdr gives no
# workspace list, or no pane list while it has a workspace. The binary's _herdr-workspaces works it out
# (internal/workspaces), each herdr list cut at WORKSPACE_WAIT seconds.
herdr_workspaces() { binary_run _herdr-workspaces "${PROJECT_DIR}" "${WORKSPACE_WAIT}"; }

# project_label [<herdr_workspaces lines>] — this project's part of its workspace labels: its dir's
# name, with -<path_hash> after it only when herdr has a workspace labelled `<that name> · ...` whose
# cwd is another dir (/a/app's is app, then /b/app's is app-<hash>). The binary's _project-label works it
# out, from the lines given on its stdin, or else from herdr's. It returns 1, printing nothing, when
# herdr gives no list.
project_label() {
  if [[ $# -gt 0 ]]; then
    binary_run _project-label "${PROJECT_DIR}" "${WORKSPACE_SEP}" - <<< "$1"
  else
    binary_run _project-label "${PROJECT_DIR}" "${WORKSPACE_SEP}" "${WORKSPACE_WAIT}"
  fi
}

# epic_workspace <label> — "<id>\t<workspace label>\t<placeholder tab>": this project's herdr workspace
# for <label>, created as `<project_label> · <label>` if there is none. A conductor's <label> is its
# epic's parent: (so the child epics of a split one share a workspace), else the epic's own slug, or
# backlog. Found by label and cwd (herdr_workspaces), so never another project's: under either form of
# project_label, since /b/app's turns back to app once /a/app has no workspace, or under the bare
# <label> an older swarm.sh gave it, and then only with no other project's pane in it (an older
# swarm.sh put every project's backlog, and each project's same-named epic, in one). A new workspace's placeholder tab is closed once the caller has
# added its own; a found one has none. Refused, with the reason printed and 1 returned, when herdr
# gives no list or no new workspace. The binary's _epic-workspace works it out (internal/workspaces).
epic_workspace() { binary_run _epic-workspace "${PROJECT_DIR}" "${WORKSPACE_SEP}" "${WORKSPACE_WAIT}" "$1"; }

# path_hash — 6 hex characters of a checksum of the project's path, which tell two dirs of one name apart,
# and no newline. The binary's _path-hash works them out (internal/pathhash, POSIX cksum's CRC mod 2^24),
# as the binary's own backlog conductor name, its swarms entry and its _project-label do. A failed run prints nothing and
# returns its code.
path_hash() { binary_run _path-hash "${PROJECT_DIR}"; }

# conductor_name <epic>|backlog — a conductor's agent name. herdr's names span projects and every
# project has a backlog, so the backlog conductor's is conduct-backlog-<the dir's name, cut to 9>-<6 hex
# of the project's path>: 32 characters at most, distinct for two dirs of one name, and never ending
# like a retired agent's (-done). The binary's _conductor works it out (internal/conductor's Name).
conductor_name() { binary_run _conductor "$1"; }

# conductor_report <agent> — where a conductor writes its report as its last act.
conductor_report() { echo "${PROJECT_DIR}/.swarm/conduct-$(conduct_epic "$1").report.md"; }
# conductor_inbox <name> — the conductor's inbox, without its .md: notes are <it>.md, a read in progress <it>.reading.md.
conductor_inbox() { echo "${PROJECT_DIR}/.swarm/inbox/$1"; }

# conduct_epic <agent> — the epic a conductor's agent name is for. The name may be cut at 32
# characters, so it is matched against the conductors started here (their briefs), which outlive
# the epic's own file. Two long epics can share a cut name; the newest brief is the one running.
# With no brief, it is the one epic on the board whose conductor's name it is, so a cut name still
# finds its epic; else the name without conduct-. The binary's _conduct-epic works it out
# (internal/conductor's Epic).
conduct_epic() { binary_run _conduct-epic "$1"; }

# epic_env <epic> — the env: names of the stories in <epic> (empty: the stories with no epic) that a
# builder may still get: open (ready, blocked, or review, whose PR may close unmerged and send it back
# to ready) and of a kind an agent builds. A lead story's names stay with the lead, and a done one's
# never stop a conductor. Each is checked as story_env does; a refused one, or a story whose epic,
# status or kind cannot be read, prints the reason and returns 1. The binary's _epic-env entry
# (cmd/swarm/epic_env.go, internal/conduct's EpicEnv) decides.
epic_env() { binary_run _epic-env "$1"; }

# start_conductor <epic>|--backlog — a conductor for one epic, or with --backlog for the ready
# stories with no epic: conduct-backlog-<project dir> (conductor_name), in its project's backlog workspace
# (epic_workspace), needing no epic file.
# Under merge = agent with no allow rule for swarm.sh merge, it dies with merge_rule_stop's line first.
# It refuses, starting nothing, when another of this project's agents runs under its agent name (that of
# conduct-<epic>, or the backlog's) with another full name (free_agent_name's clash check): another epic's conductor, whose full name
# is read back from its tab's label.
start_conductor() {
  local epic="$1" epic_file="${BOARD}/epics/$1.md" label prompt ws wslabel placeholder out inbox err names tab name report why full
  if [[ "${epic}" == --backlog ]]; then
    epic=backlog; label=backlog; epic_file="${BOARD}/epics/backlog.md"
    # conduct-backlog would be both conductors' name, brief and report.
    [[ ! -e "${epic_file}" ]] || die "conduct --backlog: ${epic_file} is an epic named backlog; rename it first"
  else
    [[ "${epic}" =~ ^[a-z0-9-]+$ ]] || die "bad epic '${epic}'"
    # An epic whose conductor would take this project's backlog conductor's name.
    [[ "${epic}" != backlog && "$(conductor_name "${epic}")" != "$(conductor_name backlog)" ]] \
      || die "conduct: ${epic} would take the backlog conductor's name; run conduct --backlog, or rename ${epic_file}"
    [[ -f "${epic_file}" ]] || die "no epic ${epic_file}"
    label="$(fm_list "${epic_file}" parent)"; label="${label:-${epic}}"
    [[ "${label}" =~ ^[a-z0-9-]+$ ]] || die "${epic}: bad parent '${label}'"
    # Its workspace would be the lead's own agents' (internal/nextpane's, which next_pane opens a lead start in).
    [[ "${label}" != "${LEAD_AGENTS_LABEL}" ]] \
      || die "conduct: ${epic} would take the lead's agents' workspace, <project>${WORKSPACE_SEP}${LEAD_AGENTS_LABEL}; rename the epic, or its parent:"
  fi
  # Before the brief, the old report's removal and the workspace, so a refusal changes nothing.
  if why="$(merge_rule_stop)"; then die "${why}"; fi
  require_claude
  if [[ "$1" == --backlog ]]; then names="$(epic_env "")"; else names="$(epic_env "${epic}")"; fi || die "${names}"
  name="$(conductor_name "${epic}")"
  # The clash check runs on free_agent_name's own read of herdr, before it would retire another epic's
  # idle conductor whose name cuts to this one. The backlog's name is never cut, but at 32 characters a
  # longer name can cut to it.
  full="conduct-${epic}"; [[ "$1" != --backlog ]] || full="${name}"
  free_agent_name "${name}" conduct "${full}"   # a name held elsewhere leaves the report be
  prompt="${PROJECT_DIR}/.swarm/briefs/conduct-${epic}.md"; mkdir -p "$(dirname "${prompt}")"
  conduct_brief "${epic}" > "${prompt}"
  report="${PROJECT_DIR}/.swarm/conduct-${epic}.report.md"
  # A report left by an earlier run is not this one's. Its time, when that run ended, goes to
  # events.tsv first: outcomes' held_min ends the run there.
  [[ ! -f "${report}" ]] || record_event report "${epic}" "ok ($(date -u -r "${report}" +%Y-%m-%dT%H:%M:%SZ))"
  rm -f "${report}"
  out="$(epic_workspace "${label}")" || die "${out}"
  IFS=$'\t' read -r ws wslabel placeholder <<< "${out}"
  # On exit, not after start_agent: a conductor that fails to start dies, and left the tab empty.
  # shellcheck disable=SC2064 # expand now; the tab id is herdr's, [a-zA-Z0-9:]
  [[ -z "${placeholder}" ]] || trap "herdr tab close '${placeholder}' >/dev/null 2>&1 || true" EXIT
  # The backlog's tab takes the conductor's name too: an older swarm.sh put every project's backlog tab
  # in one workspace named backlog, which a project still reuses, and close shuts every tab with its label there.
  tab="${epic}"; [[ "${epic}" != backlog ]] || tab="${name}"
  # In that workspace, even when the tab's record still lists a live pane in another (a retired
  # conductor's, in a workspace an older swarm.sh shared): next_pane then opens <tab>-2.
  PANE_WORKSPACE="${ws}" start_agent "${tab}" "${name}" "${PROJECT_DIR}" conduct "${prompt}" conductor "${names}"
  # Notes left for an earlier run are not this one's. Only once it started: a refused second conduct
  # must leave a live conductor's notes; this one reads its inbox only after its first wait.
  inbox="$(conductor_inbox "${name}")"; rm -f "${inbox}.md" "${inbox}.reading.md" "${inbox}.woke" "${inbox}.later" "${inbox}.upgrade"   # a stale .lock the next take clears (internal/tells' Lock)
  echo "workspace ${wslabel} (${ws})"
  # An epic being built is active, or status and next list it as a later epic waiting on the user.
  # In BOARD_STATE_DIR, as unblock's is (set_fm), never the epic file; any other status is left as it is.
  # The conductor is already running, so a state file that cannot be written is reported, never
  # fatal: a failed conduct would invite a second conductor. set_fm dies, so it runs in a subshell.
  [[ -f "${epic_file}" && "$(get_fm "${epic_file}" status)" == later ]] || return 0
  if err="$(set_fm "${epic_file}" status active 2>&1)"; then
    echo "epic ${epic}: status later -> active (in .swarm/board-state)"
  else
    echo "epic ${epic}: could not write its state in ${BOARD_STATE_DIR}/epics, so it is still later; set status: active by hand, with agreed: <today> in the same edit (${err#swarm: })" >&2
  fi
}
