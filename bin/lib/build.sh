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

# max_load_rule — with max_load set, what a conductor does on story --strict's load refusal (load_hold).
max_load_rule() {
  # shellcheck disable=SC2154 # CFG_<key> is set from bin/settings/ by load_settings
  [[ "${CFG_max_load}" != off ]] || return 0
  printf '%s' " On one that names \`over max_load\`, run \`swarm.sh hold <slug> '<the load it names>'\` once, and start the story again in a later wave, once the load has dropped. Builds already running go on. When nothing of yours is running to end a wave, wait 5 minutes (\`sleep 300\`, in the background) and try again."
}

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
# (clean_env), or agent_not_found; or the start was unclear (start_unclear) and <state>, read_state's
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

CAP_ROUND=2   # the review round from which the round cap holds findings back (the binary's round-line rule and _review-brief)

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

# board_pr_merge_rule — who lands a conductor's board PR: the conductor with merge = agent, the user
# with merge = human. A story-scope edit, a hold or a finish PR gets no codex-review under either.
board_pr_merge_rule() {
  if [[ "${CFG_merge}" == human ]]; then
    echo "Run no \`swarm.sh codex-review\` on it. With merge = human you cannot land that PR: list it in your report for the user."
  else
    echo "Run no \`swarm.sh codex-review\` on it: land it with \`swarm.sh merge --board <url>\` once its checks are green."
  fi
}

# The brief a conductor gets: one epic, from a fresh session, so its context holds only that epic.
# It has the guard's forms (guard_rule), as every brief does.
# The epic backlog is the backlog conductor's: the ready stories with no epic.
conduct_brief() {
  local epic="$1" inbox scope="Stay inside this epic: start no story outside it, and leave the HLD and other epics alone."
  local watch="swarm.sh watch --epic ${epic}"   # its own watch, as its mode's rules run it
  [[ "${epic}" != backlog ]] || watch="swarm.sh watch --backlog"
  inbox="$(conductor_inbox "$(conductor_name "$1")")"
  if [[ "${epic}" == backlog ]]; then
    scope="Start only stories with no \`epic:\`, and leave every epic and its stories alone."
    cat <<EOF
You are the backlog conductor: you build the ready stories on the board with no \`epic:\`. Read
AGENTS.md (and STATUS.md if there is one), ${SWARM_HOME}/docs/method.md and ${SWARM_HOME}/docs/reference-building.md § Building first.

EOF
    conduct_backlog_mode
  else
    cat <<EOF
You are the conductor for the epic ${BOARD}/epics/${epic}.md. Read AGENTS.md (and STATUS.md if there
is one), ${SWARM_HOME}/docs/method.md, ${SWARM_HOME}/docs/reference-building.md § Building and the epic first.

EOF
    conduct_story_mode "${epic}"
  fi
  cat <<EOF

${scope} A
story whose \`kind\` is set and is not code, docs or chore (a \`lead\` story: real cloud, credentials, a human step) is not yours to run; list it
for the user, unless it has \`escalated_from:\`: that one is the lead's, as above. $(stop_rule "${epic}")

$(guard_rule "\`${watch}\` and \`swarm.sh wait <slug>\`")

When the board is in the project's repo, make a scope or body edit to a story in a board PR
(\`swarm.sh board-pr\`), as the lead does, never in the main checkout. $(board_pr_merge_rule) A builder
starts from origin's base, so it reads the old story text until that PR merges: do not start, or
start again, a story whose edit is still in a board PR.

Start every story, a retry too, with \`swarm.sh story --strict <slug>\`. It refuses when an open story
of another epic (in review, or with its builder open) touches the same part (or one that starts with it) of a
file, or both name the bare file. On a refusal
that says the named story \`is open\`, start yours in a later wave, after the named story merges.$(costs_wait_rule) On
one that says it \`cannot tell\` (herdr could not list its agents, or the board's touches could not
be read), nothing is known to be open: retry the story in a later wave.$(max_load_rule) Without --strict, story only
warns and starts it as the epic says.

A \`could not reach <name>:\` refusal from \`swarm.sh tell\` is final: the agent has no pane, or its
session has ended, and the refusal names who acts on it. List the story under no agent in your report
and never tell it again.

A finding a review agent declined as \`deferred\` (held back by the round cap, from review round
${CAP_ROUND}, or by demote_kinds before it) that a
later fix proves real is logged as escaped by the lead, against the PR it was deferred on, its text
copied exactly from the deferred row: name both in your report, and log nothing yourself.

The lead may leave you notes while you work, in ${inbox}.md. After each
\`swarm.sh wait\` or \`swarm.sh watch\` returns: if ${inbox}.reading.md is there (a read
cut off before its delete), read it, act on it and delete it first. Then, if the inbox exists, \`mv\`
it to ${inbox}.reading.md (atomic, so a note the lead adds meanwhile starts a new file),
read the moved copy, act on it, and delete it. Do this before that wait's \`swarm.sh unblock --startable\`
run (above), so one run starts what the notes made ready too. Do all this once more just before you
write your report, so a note left after your last wait is not lost. If that last pass read a note,
then $(startable_rule "${epic}") If that starts a builder, do not write the report: go back to waiting.

To reach the lead between reports, write ${PROJECT_DIR}/.swarm/inbox/to-lead-${epic}-<topic>.md with
what you need in its first line: the lead's \`swarm.sh wait --lead\` prints that line, and the lead
reads the file and deletes it.
EOF
  # shellcheck disable=SC2154 # assigned in another file
  [[ -z "${CFG_escalate_ladder:-}" ]] || cat <<EOF

swarm.sh steps a build up the escalation ladder (${CFG_escalate_ladder}) itself when its builder
stops with no PR (close), stalls (\`wait --stall\`), is sent findings round ${STEP_UP_FINDINGS} of its build
(tell), or its PR's checks go red on ${STEP_UP_RED_HEADS} heads of its build (\`watch --epic\` or
\`--backlog\`, or the review agent's \`wait-pr\` from its own pane). That command then prints
\`stepped up: <slug>\` (wait prints it in place of \`stalled:\`): the next model carries on in the
same worktree and branch. Do not close, retry or tell that story for it; wait on its builder again.
A review agent whose \`wait-pr\` steps the build up stops there; the head the new builder pushes
gets a new one on the \`checks finished\` line \`swarm.sh watch\` prints for it, as the review rule says. A
\`step-up failed: <slug>\` line means the step-up stopped after closing the builder. Leave that
story alone: \`wait --lead\` tells the lead, so it does not go in your report.
EOF
  local rules sign; sign="$(sign_rule)"
  [[ -z "${sign}" ]] || printf '\n%s\n' "${sign}"
  rules="$(project_rules)"
  [[ -z "${rules}" ]] || printf '\nswarm-dev'"'"'s rules and the project'"'"'s, which every builder also gets:\n\n%s\n' "${rules}"
  cat <<EOF

Your last act, after everything else, and only once no agent work is left (the stop rule above): write
your report (what merged, what is left, what waits on the user, each lead-blocked story among it) to
${PROJECT_DIR}/.swarm/conduct-${epic}.report.md, then reply with the same. The lead treats that file
as the only sign you have finished, and collects you on it: a report written while a review agent of
yours still owns a PR leaves that PR with nobody to act on its escalations. Being idle while you wait
on your own background work is no sign either.
EOF
}

# auth_rule — what a conductor does when `wait` on a builder prints auth, or a stuck: line.
auth_rule() {
  cat <<EOF
A builder whose \`swarm.sh wait\` prints \`auth\` stopped on an expired login, which only the user's
/login clears: send it no tell of any kind, and do not wait on it again. Note it, and once you are told your
login is renewed, tell each such builder to resume (\`swarm.sh tell <slug> resume <file>\`) and wait on it
again with \`swarm.sh wait <slug>\` in the background.

A \`wait\` that prints a line starting \`stuck:\` (exit 4) is not a stall: never close the builder as
stalled for it. \`stuck: api error\` is a turn that stopped on an API error after wait told it to carry
on three times: read the pane (\`herdr agent read <pane>\`), then tell it to resume once more and
wait on it again, or list it for the lead. \`stuck: model error (<line>)\` is a turn the provider
refused for its model (a 400 or 404 naming the model ID): a resume in the same session would send the
same model, so tell it nothing and list it for the lead, who restarts it in a fresh session. \`stuck: no output for <N>m (<pane>)\` is a busy session
whose pane has not changed that long with no background task running that it launched less than 3 times
stall_minutes ago (a background \`swarm.sh\` wait, watch, wait-pr or merge counts at any age); a \`tell\` to a busy session
is queued and delivered only when its turn ends, so do not tell it: read the pane and list it for the lead. With goal on, wait never tells a
builder to carry on: its \`stuck: api error\` or \`stuck: model error\` is the goal rule's to read, and the goal rule's close
for it stands.
EOF
}

# goal_rule — with goal on, how a conductor reads why a builder stopped short of its reply, and the
# close that cause takes. The causes are close's (internal/closeagent's Causes); reading them is the goal spike's.
goal_rule() {
  cat <<EOF
Each builder works to a goal (goal = ${CFG_goal}). When \`swarm.sh wait\` returns idle for a builder
short of its reply, read why it stopped from its reply and its transcript, never its pane. The
transcript is \`${CLAUDE_PROJECTS}/*/<session>.jsonl\`, where <session> is field 7 of the last line in
.swarm/agents.tsv whose name (field 3) is the builder's agent name: its slug lowercased, each
character outside a-z, 0-9, _ and - made -, an s in front unless it starts with a letter, then cut
to 32 characters. That line is the current build. Read the reply first: \`IMPOSSIBLE:\` or the story's reply. Then read
the \`reason\` of the last \`goal_status\` entry with \`met:true\`. Act on the cause:
- met: the story's reply is there. Its PR's review agent reviews it (below).
- impossible: the reply starts \`IMPOSSIBLE:\`.
  Run \`swarm.sh close <slug> impossible --drop\`, which makes the story \`kind: lead\`, and list it for the lead.
- stalled: \`wait --stall\` returned stalled.$([[ -z "${CFG_escalate_ladder:-}" ]] || echo " (With escalate_ladder set, a stall it steps up prints \`stepped up:\` instead: wait on the builder again, and close nothing.)")
  When its line names a hung command (\`longest-running: pid ...\`), stop it as the give-up rule
  below says and wait on the builder again. When nothing is named, or it stalls again after that,
  close it: Run \`swarm.sh close <slug> stalled --drop\` and start the story again in a later wave.
- bound: the reply is not there, and the met entry's reason says the stop-after clause applied.
  Run \`swarm.sh close <slug> bound --drop\` and start the story again in a later wave.
- paused: the goal is still set, with no met entry since, and the builder is idle.
  Send it one \`swarm.sh tell <slug> resume <file>\` and wait on it again.
  If it stops paused again, run \`swarm.sh close <slug> paused --drop\`. It counts nothing and holds the
  story for the lead (\`kind: lead\`, \`held_for: paused\`): list it for the lead, as for cleared-on-error.
- cleared-on-error: the transcript holds a \`/goal\` refusal (a \`system\` \`local_command\` entry whose
  stdout refuses \`/goal\`, with no \`goal_status\` after it), or the goal is gone and the transcript
  ends on an API error (wait prints \`stuck: api error\` or \`stuck: model error (<line>)\` for it); or \`swarm.sh story\` failed on a refused goal.
  Run \`swarm.sh close <slug> cleared-on-error --drop\`, start nothing more in this wave, and list it for
  the lead, who decides whether to build it again. The close holds the story for the lead
  (\`kind: lead\`, \`held_for: cleared-on-error\`), so no wave builds it until the lead lifts the hold.
  If either close prints no \`held:\` line (it prints \`not held:\` instead), the story stays \`ready\`
  with nothing on it to say so: do not start it again in a later wave. It waits for the lead.
- none of the above fits (no reply, no refusal, no stall, and no goal entry, or a met entry whose
  reason is not the stop-after clause): run \`swarm.sh close <slug> stalled --drop\`, which counts the
  attempt so escalate_after bounds the retries, and start the story again in a later wave.
EOF
}

# give_up_rule — when a conductor stops waiting on a builder and builds the story again, and how it
# answers Fable's usage-credits consent, which is not giving up. With goal on, an idle builder is the
# goal rule's, and the stall close names its cause.
give_up_rule() {
  local retry idle=", or when it is idle with no PR after wait's nudges" close="\`swarm.sh close <slug> --drop\`" one="That is the one close before a review passes." goal=""
  if [[ "${CFG_goal}" != off ]]; then
    idle=""
    close="\`swarm.sh close <slug> stalled --drop\`"
    one="Those and the goal rule's closes are the only ones before a review passes."
    goal="
A builder idle short of its reply is not one to give up on here: it is the goal rule's, which picks
its close and whether the story is started again."
  fi
  # shellcheck disable=SC2154 # assigned in another file
  if (( CFG_escalate_after > 0 )); then
    retry="swarm.sh picks Fable for build $((CFG_escalate_after + 1)) (escalate_after = ${CFG_escalate_after})."
  else
    retry="escalation is off (escalate_after = 0), so once a story has failed twice
(\`attempts: 2\`), do not start it again: report it to the lead."
  fi
  cat <<EOF
Give up on a builder when \`swarm.sh wait --stall <slug>\` returns stalled with no hung command to
stop (below), or stalls again after you stopped one${idle}. A PR's review rounds are its review agent's
and the ladder's to limit, never yours. Run ${close}: on a code, docs or chore story still \`ready\` it
counts the attempt and clears its worktree, branch and PR (a bare close keeps an open PR). ${one} Start the story again in a later
wave with \`swarm.sh story --strict <slug>\`, and never choose a model: ${retry}${goal}
A stalled line ends \`; longest-running: ...\`, and after \`stepped up:\` the same text is a line of
its own. \`pid <PID>, <N> min: <program> (under <parents>)\` names what the builder's foreground Bash
call runs, the leaf of its chain of parents, by program name only. It may still be wrong (a server
the builder started on purpose, or gone once a step-up closed the pane). Read the chain, and check
the PID with \`ps -o pid,ppid,etime,command -p <PID>\` before you stop anything. Stop only a hung
leaf, by its PID (\`kill <PID>\`, never pkill or killall), then tell the builder what you killed and
why with \`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>\` in the background. That wait is
your wait on it again, so start no other beside it, and do not close it.
\`none named (<why>)\` leaves nothing to stop. A stepped-up build's next rung works in the same
worktree, so a hung command there is still yours to stop.
A story that comes back \`kind: lead\` with \`escalated_from:\` is the lead's to decide: report it
to the lead, and do not count it as waiting on the user.

A builder whose wait prints \`waiting: dialog open\` may be on Fable's usage-credits consent. Answer it
only when it is an escalate build (\`swarm.sh _role <slug>\` prints \`escalate\`) and its pane
(\`swarm.sh _target <slug>\` prints it) shows that consent in \`herdr agent read <pane>\`. Then accept it
with \`herdr pane send-keys <pane> <key>...\`, run \`swarm.sh dialog <slug> accepted\` (or \`dismissed\`
if it would not accept, and tell the lead), and wait on it again. Never close or tell it over a
dialog: a dialog is not an attempt. Any other dialog, and every permission or tool prompt, is not
yours to answer: never send keys to it; leave it for the lead.
EOF
}

# goal_rule_if_on — goal_rule after a blank line, or nothing with goal off.
goal_rule_if_on() { [[ "${CFG_goal}" == off ]] || printf '\n\n%s' "$(goal_rule)"; }

# stacked_rule <epic>|backlog — how a conductor keeps its own stacked builds on their parents:
# unblock --startable after each wait, watch and new PR, then act on status's Stacked lines (internal/stacked),
# which cover the whole board, for its own stories only.
stacked_rule() {
  local mine="a story with \`epic: $1\`"
  [[ "$1" != backlog ]] || mine="a story with no \`epic:\`"
  cat <<EOF
After each \`swarm.sh wait\` or \`swarm.sh watch\` returns (after its inbox pass, below), and after a
builder opens a PR, $(startable_rule "$1") Yours is ${mine}; a ready story whose worktree exists has
started: never run \`swarm.sh story\` for it. Then run \`swarm.sh status\` and read its Stacked lines.
Unblock's \`ready:\` lines and the Stacked lines cover the whole board: act only on a line whose
<child> is yours, and leave the rest to their own conductor.
- \`<child>: merge <ref>\`: write a file saying to merge <ref> into its branch, re-run the tests and
  push, and send it with \`swarm.sh wait --stall --idle <child> && swarm.sh tell <child> nudge <file>\` in the
  background (not findings: those count review rounds). When <ref> is the base, the file carries this
  line as it stands in place of the re-run, the base named in place of <base>:
  $(binary_run _stack-text push '<base>')
  On a line that ends \`(no builder)\`,
  first start a builder in the child's worktree (\`<repo>-wt/<child>\` beside its repo) with
  \`swarm.sh agent <tab> <child> <worktree> <role> <brief>\`, where <tab> is the child's \`epic:\` (its
  slug when it has none), <role> is what \`swarm.sh _role <child>\` prints, and the brief says the
  same and to reply with the PR URL. Any review of the child from before that merge is stale: once
  its builder replies that it pushed, start the child's review agent on the new head, as the review
  rule below says. The line stays until the child pushes the merge, so send each merge once: until the
  child's builder replies to that tell (or brief), skip a line for the same child and ref, unless
  its wait ended without the tell (the clash rule above).
- \`<child>: lost story/<p>\`: on a ready child whose builder is open, run \`swarm.sh close <child>
  paused --drop\`, which holds it for the lead. If the line ends \`(no builder)\`, or close prints
  \`not held:\`, the child stays ready on a dead parent: do not start it, and list it in your report
  for the lead. A lost line on a held (blocked) child goes in your report too.
- \`<child>: could not check <what>\`: a gh or git call failed, so nothing is known: read status
  again after your next wait, and if the line stays, list it in your report.
EOF
}

# clash_rule — when two stories may build at once, what a conflict with the base costs (a nudge that
# carries the binary's push line: a clean merge goes up at once, untested locally), and how the
# conductor sends every nudge: wait --idle first, and tell only when that wait returns 0, which it does
# only on idle or done, so a builder still working, stalled, stepped up, stuck or on an expired login is
# never told (tests/nudge_idle_test.sh runs that form). Git merges
# edits to different parts of one file, so only the same part (or one that starts with it) or two bare files hold a
# story back; a bare file does not clash with a part of it, and a list file merge keeps both sides of
# (internal/listfile) holds none back.
clash_rule() {
  cat <<EOF
Two stories clash only when their \`touches\` name the same file in the same repo and the same part
(\`file:part\`) or a part and a longer one that starts with its words, or when both name the bare file (no \`:part\`). A bare file does not clash with a part of it.
A part's words are compared past a leading \`§\`, \`#\`, "the", "a" or "an", so \`x.md:merge queue\` and \`x.md:merge base\` do not clash.
Otherwise both build at once, even in the same file.
Two entries that both name a list file never clash, whatever their parts, since \`swarm.sh merge\` keeps both sides of a conflict in one: a \`.tsv\` file right under \`docs/port/\`, \`tests/nopy_list.txt\`, \`tests/speed_list.txt\` or \`scripts/test-map.tsv\`.
A builder whose PR conflicts with its base
merges the base in, resolves it, re-runs the tests and pushes. A conflict never sends a story back
to \`ready\`: never close a builder over one. When \`swarm.sh watch\` says a PR CONFLICTS, write a
file saying to merge origin/<base> into its branch, resolve it, re-run the tests for the files it resolved and push, and to
stop waiting on CI until then (a conflicting PR runs none), with this line in it as it stands, the base named in place of <base>:
$(binary_run _stack-text push '<base>') Send it with
\`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>\` in the background, never as
findings, which would count as a review round. Every nudge in this brief goes that way. With
\`--idle\` the wait exits 0 only when it prints \`idle\` or \`done\`, once the builder's turn is over,
so the tell never reaches a builder at work. A wait that times out, stalls, steps the build up or
prints \`stuck:\`, \`auth\`, \`waiting\` or \`gone\` sends nothing: act on what it printed, as the
give-up, goal and auth rules say. That wait is your wait on the builder: start no other beside it.
When a wait of yours on that builder is already running (a stacked child still building, say), do
not start the form beside it: once that wait returns \`idle\` or \`done\`, run the form, whose wait
then returns at once.
Watch reports each conflict once, so do not drop it: when its wait sent nothing, send it again the
same way once you have dealt with what the wait printed (after \`auth\`, once you have told the
builder to resume). If the story has no builder (closed after \`swarm.sh review\`), start one
in its worktree with \`swarm.sh agent <tab> <slug> <worktree> <role> <brief>\`, as the Stacked rule
below does for \`(no builder)\`, with a brief that says the same and to reply with the PR URL. If its
worktree is gone too, list the PR in your report for the lead.
EOF
}

# A PR per story.
conduct_story_mode() {
  local epic="$1"
  cat <<EOF
Drive the epic's stories (${BOARD}/stories/*.md with \`epic: ${epic}\`) to merge, as
reference-building.md § Building describes: pick waves of \`ready\` stories that do not clash,
start each with \`${SWARM_HOME}/bin/swarm.sh story --strict <slug>\`, wait with \`swarm.sh wait\` and
\`swarm.sh watch --epic ${epic}\` in the background, and start a review agent for each PR. Each story's base branch is in its brief,
.swarm/briefs/<slug>.md.

$(clash_rule)

$(stacked_rule "${epic}")

$(auth_rule)$(goal_rule_if_on)

$(give_up_rule)

$(review_rule)

$(conduct_merge_rule "${epic}")
EOF
}

# The backlog conductor: every ready story with no epic, a PR per story, reviewed as an epic's are.
# With merge = human its own one-off in review leaves review only once /swarm-dev:swarm reconciles, after this
# conductor reports, so a refusal naming one is reported, never waited on.
conduct_backlog_mode() {
  local own
  if [[ "${CFG_merge}" == human ]]; then own="

A \`swarm.sh story --strict\` refusal that names another story with no epic (\`(epic none) is open\`)
names one of yours in review, and it cannot merge while you run: do not wait for it. Report the
refused story as \`not started: <slug> (waits on <other>'s merge)\`."
  else own=""
  fi
  cat <<EOF
Drive every \`ready\` story with no \`epic:\` (${BOARD}/stories/*.md) to merge, as
reference-building.md § Building describes: pick waves of them that do not clash, start each with
\`${SWARM_HOME}/bin/swarm.sh story --strict <slug>\`, wait with \`swarm.sh wait\` and
\`swarm.sh watch --backlog\` in the background, and start a review agent for each PR. Each story's
base branch is in its brief, .swarm/briefs/<slug>.md.

A ready story whose worktree exists (\`<repo>-wt/<slug>\` beside its repo) has already started: never
run \`swarm.sh story\` for it again. Wait on its builder with \`swarm.sh wait <slug>\` in the
background; its PR gets its review agent as below. If it has no builder and no PR, the build died: do not
start it, and report it as not started, with the reason \`build died\`. A held child unblock readied
(\`(held: ...)\`, with \`held_by:\` in its front matter) is the exception: follow the rule for
\`(held: ...)\` below instead.

List each ready story with no \`epic:\` that you could not start in your report, one line each:
\`not started: <slug> (<the refusal's first line>)\`.${own}

$(clash_rule)

$(stacked_rule backlog)

$(auth_rule)$(goal_rule_if_on)

$(give_up_rule)

$(review_rule)

$(conduct_merge_rule backlog)
EOF
}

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
# like a retired agent's (-done). The backlog's returns 1, printing nothing, when its hash cannot be
# worked out, so binary_run's check of it, and a caller under set -e, stop on a name with no hash.
conductor_name() {
  local n h
  [[ "$1" == backlog ]] || { agent_name "conduct-$1"; return; }
  # Sanitized before the cut: a multibyte character can become several dashes.
  n="$(agent_name "conduct-backlog-$(basename "${PROJECT_DIR}")")"
  h="$(path_hash)" || return 1
  printf '%s-%s' "${n:0:25}" "${h}"
}

# conductor_report <agent> — where a conductor writes its report as its last act.
conductor_report() { echo "${PROJECT_DIR}/.swarm/conduct-$(conduct_epic "$1").report.md"; }
# conductor_inbox <name> — the conductor's inbox, without its .md: notes are <it>.md, a read in progress <it>.reading.md.
conductor_inbox() { echo "${PROJECT_DIR}/.swarm/inbox/$1"; }

# conduct_epic <agent> — the epic a conductor's agent name is for. The name may be cut at 32
# characters, so it is matched against the conductors started here (their briefs), which outlive
# the epic's own file. Two long epics can share a cut name; the newest brief is the one running.
# With no brief, it is the one epic on the board whose conductor's name it is (name_to_slug), so a
# cut name still finds its epic; else the name without conduct-.
conduct_epic() {
  local f e want
  want="$(agent_name "$1")"
  [[ "${want}" != "$(conductor_name backlog)" ]] || { echo backlog; return; }   # even with no brief
  # shellcheck disable=SC2012 # newest first; brief names are epic slugs, [a-z0-9-]
  while IFS= read -r f; do
    e="$(basename "${f}" .md)"; e="${e#conduct-}"
    [[ "$(conductor_name "${e}")" == "${want}" ]] && { echo "${e}"; return; }
  done < <(ls -t "${PROJECT_DIR}/.swarm/briefs"/conduct-*.md 2>/dev/null)
  board epics | name_to_slug "${want}" conduct- 2>/dev/null || echo "${want#conduct-}"
}

# epic_env <epic> — the env: names of the stories in <epic> (empty: the stories with no epic) that a
# builder may still get: open (ready, blocked, or review, whose PR may close unmerged and send it back
# to ready) and of a kind an agent builds. A lead story's names stay with the lead, and a done one's
# never stop a conductor. Each is checked as story_env does; a refused one prints the reason and
# returns 1.
epic_env() {
  local s n out=""
  while IFS= read -r s; do
    [[ "$(fm "${s}" epic)" == "$1" ]] || continue
    case "$(fm "${s}" status)" in ready|blocked|review) ;; *) continue ;; esac
    agent_kind "$(fm "${s}" kind)" || continue
    n="$(story_env "${s}")" || { echo "${n}"; return 1; }
    out+=" ${n}"
  done < <(board stories)
  printf '%s' "${out# }"
}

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
