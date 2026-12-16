# shellcheck shell=bash

# findings_goal <slug> <since> <goal-file> <from> — send the builder a fresh /goal mid-turn, once its findings
# are taken up, so the goal drives the fix (sent after the turn, the judge would find it met at once): the
# findings addressed, the reply its brief asks for in its mode, and the turn bound. Mid-turn it sets at
# once and costs one extra short turn, as build_story's does. send_goal confirms it from entries newer
# than the tell, so the build-time goal never counts; a refusal or no entry fails naming the story.
# <from> is who sent the tell, review or conductor, as tell_agent read it (tell_from) for the header:
# the goal names the review agent's findings, or the conductor's review findings, to match.
findings_goal() {
  local what="the conductor's review findings"
  [[ "$4" != review ]] || what="the review agent's findings"
  # shellcheck disable=SC2154 # assigned in another file
  printf '%s %s %s\n' "The goal: ${what}, sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied." \
    "$(reply_sentence)" "It is met once both hold, or stop after ${CFG_goal} more turns." > "$3"
  send_goal "$1" "$3" findings "$2"
}

# The merge and review rules, shared by the briefs. merge_rule ends with guard_rule, so a builder's
# brief has the guard's forms, with the wait-pr form its other rules use.
merge_rule() {
  local sw="${SWARM_HOME}/bin/swarm.sh" guard
  guard="$(guard_rule "\`${sw} wait-pr --head <sha> <PR URL>\`")"
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${CFG_merge}" == human ]]; then echo "Never merge, by any route (a human merges). ${guard}"
  else echo "Never merge, by any route (the story's review agent or the lead merges, with swarm.sh merge). ${guard}"; fi
}
# guard_rule <waits> — the command forms hooks/merge-guard.sh passes, and a delete auto mode ran for a
# builder with no permission prompt, for the builder (through merge_rule), review and conductor briefs.
# <waits> is the brief's own wait commands, with swarm.sh as the brief writes it (the review brief's
# names the project), so a conductor, which never waits on CI, is shown its own watch and no wait-pr.
# It shows no merge command: each brief gives its own (merge --head on the reviewed head, merge --board,
# or none under merge = human), and the rule says only that it runs alone. Bash that writes merge text
# to a file, or a gh api call that carries it, is a raw merge to the guard, so that text goes through
# the Write tool or a quoted heredoc in a gh pr command. A kill goes by PID, since the guard refuses an
# agent's pkill and killall. tests/guard_forms_test.sh feeds each Bash form to the guard.
guard_rule() {
  # shellcheck disable=SC2016 # the forms are shown, not run
  printf '%s ' "The plugin's guard hook checks each Bash call, and these forms pass it." \
    'Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`.' \
    'Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body "$(cat <<'"'EOF'"' ... EOF)"`.' \
    'A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run.' \
    'The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it.' \
    "Wait with $1, in the background, never a loop of your own." \
    'Never run pkill or killall, which can hit another session'"'"'s process; kill by PID, the one you started ($!).'
  # shellcheck disable=SC2016 # the forms are shown, not run
  printf '%s' 'Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf "$SP/$m"`, a path built from variables, stopped one on a prompt.'
}
# wait_pr_rule <then> <report> <head> — how every agent waits on a PR's CI: on <head> (wait-pr's --head:
# right after a push GitHub can still report the old head), <then>, what it does on red, a conflict or a head the PR never got,
# and what it does on wait-pr's other exit 2s, the last of which is <report>. wait-pr exits on red, on
# a conflict and on a deadline, where a loop of its own can sit for hours.
wait_pr_rule() {
  echo "Wait on a PR's CI only with \`${SWARM_HOME}/bin/swarm.sh wait-pr --head $3 <PR URL>\` (in the background), never a loop of your own: $1" \
    "Its other exit 2s print why: on a timeout or no check runs, read the checks once (\`gh pr checks <PR URL>\`), fix a workflow that never started, else run wait-pr again; on a gh error, run it again." \
    "If it ends the same way twice, stop and $2."
}
# stop_rule <epic> — when a conductor stops: only once no agent work is left in its scope (what
# agent_work_left counts), which the finish: line on a merge or handover note says (conductor_note). It
# then closes the review agents it left and writes its report. A story blocked only on the lead's work
# (held for the lead) holds nothing: it is listed for the user. With merge = agent a broken base stops it too.
stop_rule() {
  local scope="of this epic" fin="epic $1"
  [[ "$1" != backlog ]] || { scope="with no \`epic:\`"; fin="the backlog"; }
  printf '%s' "Never write your report while agent work is left: a story ${scope} of a kind an agent builds that is ready (to start, building, or with its PR open and not yet in review), blocked on work an agent builds (not blocked by hand, and not blocked only on a story reconcile reopened), or in review with its review agent still to merge it (not one \`swarm.sh merge\` has held for the user or the lead since), or kept by a close with one PR and still to be reviewed $(fix_running)." \
    " A merge or handover note that ends \`finish: ${fin} has no agent work left\` says none is: on it, close each \`review-<slug>\` of yours that \`herdr agent list\` still lists as idle, with \`swarm.sh close review-<slug>\` (leave a working one: it is still handing its PR on, and reconcile or tidy closes it), then write your report." \
    " With no such note, write it only once you find none left by the same rule." \
    " A story another rule here has you list in your report for the lead (a build that died, a \`not held:\` line, a PR closed unmerged, a story in review with several PRs, kept or not) is not agent work either." \
    " A story blocked only on a \`kind: lead\` story, a hand step, a story reconcile reopened after its PR closed unmerged, or stories that themselves wait on the lead that way (or in a depends_on cycle) waits on the user, not on you: list it in your report under Waits on the user; it holds nothing up."
  if [[ "${CFG_merge}" == agent ]]; then echo " The one exception: stop and report at once when $(base_stop)."; else echo; fi
}
# fix_running — a fix-main story an epic conductor started has no epic, yet the conductor built it:
# until its PR merges, the epic's stop and report rules count it as running.
fix_running() { printf '%s' "(a fix-main story you started counts as running until its PR merges)"; }
# base_stop — the broken base a conductor stops on under merge = agent: a red one has a fix-main story
# to build.
base_stop() { printf '%s' "CI on the base timed out, or is red with no \`fix-main:\` line"; }
# review_rule — who reviews a story's PR: its own review agent (review_agent, review_brief), which waits
# for green, triages, reviews each head, tells the builder its findings, logs them, and merges the PR or
# hands it to the user. The conductor starts it on watch's opened line (or a queued: line, or for a kept:
# story with one PR; a story in review with several PRs, kept or not, is the lead's, as next's review-agent rule (internal/next's ReviewAgentOwns)
# counts it), and again on each new head's checks-finished line, which review-agent refuses while the last one
# still reviews or once the head has passed; it is never in the loop otherwise: two in it would send
# findings and count rounds twice. A review agent's stop note hands the story back: on head moved: it
# starts a new one, on review's held: it waits for the parent's merge, and on the rest it acts as on its
# own wait on the builder. Its passed on note, a pass swarm.sh merge held for the user, is acted on as a
# stop note's held: line is. A second worktree refusal on one head with no base-merged line has the
# builder pull the PR's head (a worktree at another commit) or commit, push or set aside its changes.
# A PR review-agent refuses as in another repo than the worktree (review_at_head) goes in the report
# as not reviewed.
review_rule() {
  local sw="${SWARM_HOME}/bin/swarm.sh"
  cat <<EOF
A story is reviewed only by its review agent, review-<slug>, which you start and then leave alone.
When \`swarm.sh watch\` prints \`<repo> #<n> story/<slug> opened\`, a PR of yours has opened: start
its review agent once, at once, with \`${sw} review-agent <slug> <PR URL>\`. It returns at once.
Start one for every PR that opens, with no cap, and never hold one back for other PRs or reviews.
When \`swarm.sh watch\` prints, or the lead sends you, \`queued: <repo> #<n> <branch> green <m>m
with no review on <sha>\`, that head has had no review: start its review agent then, the same way.
When \`swarm.sh watch\` prints \`<repo> #<n> story/<slug> checks finished on <sha>\` for a PR of
yours, start its review agent again the same way: the one before may have stopped on an older head
(a push it did not review, a base merged in, a nudge to the builder after a failed merge). While it
still reviews, review-agent refuses and nothing starts; the stop note below starts it once that one
stops. When review-agent refuses because its findings file is a pass of that head and the story is no
longer ready, the review passed and its hand-off has the PR: start nothing for that head.
A story \`swarm.sh status\` lists as \`kept:\` (a close kept its PR unreviewed) gets one the same
way: first make sure its builder is open, since the review agent sends it the findings (with none,
start one in its worktree as the Stacked rule says for \`(no builder)\`, with a brief that names the
story and its PR), then start the review agent on the line's PR. A story in review with more than
one PR is the lead's, kept or not: list it in your report.
When review-agent refuses a PR because it is in another repo than the story's worktree, no review
agent can review it: start nothing for it, and name it in your report as not reviewed. swarm.sh has
recorded it, and the copy of your report the lead's drive keeps names it too.
When review-agent refuses because review-<slug> is
still reviewing, that agent has the PR: start nothing. When it refuses because the story's worktree
is not at the PR's head or has uncommitted changes, the builder is still at work: whatever the
refusal says to do next, start it again once \`swarm.sh wait <slug>\` on that builder returns, or
on \`swarm.sh watch\`'s next line for that PR, whichever comes first. When the refusal says the PR's
head is GitHub's merge of the base (events.tsv's \`base-merged <sha>\`), start nothing for that head:
the review agent merging the PR waits on it itself. If it refuses so again on the same head with the
builder idle and no such line, nudge the builder once, with a file telling it, when the refusal says
its worktree is at another commit (behind the PR), to pull the PR's head
(\`git pull --ff-only origin story/<slug>\`), or, when it says the worktree has uncommitted changes, to
commit and push them, or discard each by copying its file aside, as
\`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>\` in the background, and start
the review agent again once the next \`swarm.sh wait <slug>\` on it returns.
The review agent waits for the PR's checks, triages them, reviews each head, sends its findings to
the builder, logs them, and merges the PR or hands it to the user. Never wait on a PR or a review
agent (but the one wait the stop note below names), read a review file, triage, tell a builder findings, log a finding, close a review agent or
merge a story's PR: each is the review agent's, and doing it as well would send findings twice and
count a round twice. The one close that is yours is the stop rule's, of an idle review agent on a
\`finish:\` line.
A note that says \`review-<slug> passed on <sha>: held: ...\` is a pass \`swarm.sh merge\` held
for the user: act on that \`held:\` line as on a stop note's (below).
A note in your inbox that says \`review-<slug> stopped on <sha>: <why>\` is a review agent that
stopped before a pass, and the story is yours again. A why that starts \`head moved:\` names a head
that review agent never reviewed: start the review agent again on the PR at once, as above (on
review-agent's refusals, do as above; one that says review-<slug> is still working is that agent
ending the turn that sent the note: start it again once \`swarm.sh wait review-<slug>\` returns,
in the background, the one wait on a review agent you run). A why that holds \`held: <slug> waits
for <p> to merge\` (swarm.sh review's refusal, which it prints after \`swarm: \`) is a stacked story
\`swarm.sh review\` held until its parents merge: nudge no
builder and start no review agent; once <p> merges, the Stacked rule above has its builder merge it
in, and that new head gets its review agent then. Otherwise act on <why> as on your own wait on that builder:
a stalled or stuck builder by the give-up and stuck rules above. When the builder is idle and pushed
nothing (\`no fix pushed\`, or a red head left as it was), nudge it once, with a file naming the stop
line, as \`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>\` in the background
(the clash rule above says how that form sends). Once that tell has gone, start the review agent
again when the next \`swarm.sh wait <slug>\` on the builder returns. A note whose why is the merge's
comes after the review passed: for a \`dequeued\` merge, nudge the builder with a file naming the
failing checks, telling it to merge origin/<base> in, fix them and push, since the queue ran them on the
PR with the base merged in and the PR's own CI did not, in the same form,
\`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>\` in the background, and its
new head gets a new review agent as above; for \`base merged, red:\`, \`base merged, conflict:\` or a
moved base that ends \`merge origin/<base> in, push, and merge the new head\`, the review agent has
nudged the builder already, so wait on it and start the review agent again on the head it pushes; one
that ends \`run merge --head <sha> <PR URL> again\` the review agent has run twice, so it goes in your
report for the lead; for a \`held:\` line of \`swarm.sh merge\` (\`costs money\`, or one that
ends \`the user merges it\`), the user merges the PR, maybe days later, so close its builder with a
bare \`swarm.sh close <slug>\`, which counts nothing for a story in review, and list the PR under
Waits on the user; an \`unconfirmed\` merge or a base red or timed out after it goes in your report
for the lead. A second stop of the story for the same reason, a story held for the lead, a refused
tell or a failed step-up goes in your report for the lead.
EOF
}

# base_merge_rule <base> — when a builder merges the base in: only on a conflict or a swarm.sh line,
# since swarm.sh merge brings the base in itself (base_rounds) and every merge-in reruns CI.
base_merge_rule() {
  printf '%s' "Merge origin/$1 into your branch only when the PR is CONFLICTING or a swarm.sh line tells you to (a Stacked line, a merge refusal, a nudge); never because the base moved: \`swarm.sh merge\` brings the base in at merge time, and each merge-in reruns CI."
}

# codex_review_cmd <base> [slug] — how a brief runs codex: through codex-review, which stops it after
# codex_minutes. SWARM_PROJECT, as in finding_rule, so a sibling repo's worktree reads this config;
# SWARM_STORY, given a slug, so codex reviews against that story. A builder's brief runs it, once per
# story, unless codex = off or builder_codex = off (codex_rule); a review agent's brief runs no codex (review_brief).
codex_review_cmd() {
  [[ -z "${2:-}" ]] || printf 'SWARM_STORY=%q ' "$2"
  printf 'SWARM_PROJECT=%q %q codex-review %s' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh" "$1"
}
# builder_codex_off — sets CODEX_OFF to the setting that keeps builders from running codex, as the briefs
# name it, and CODEX_OFF_FOR to whom it keeps codex from: `codex = off` (this project: no caller of
# codex-review runs codex), or `builder_codex = off` (this project's builders, while the planning
# passes' codex-review still runs codex). Both are empty when builders run codex. It sets variables in
# place of printing, so a brief starts no subshell for it.
# The port-story epic ports codex_rule, and port-review-agent the review brief; each picks this up.
builder_codex_off() {
  CODEX_OFF=""; CODEX_OFF_FOR=""
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${CFG_codex}" == off ]]; then
    CODEX_OFF="codex = off"; CODEX_OFF_FOR="this project"
  elif [[ "${CFG_builder_codex:-on}" == off ]]; then
    CODEX_OFF="builder_codex = off"; CODEX_OFF_FOR="this project's builders"
  fi
}
# CLEAN_ROUND: when a codex round counts as clean, in the builder's codex loop (codex_rule) and the review
# agent's PR body check (codex_loop_gate), the same words in each. Without it a loop can run on and on: a
# PR's codex repeated findings already declined, then raised P3 edge cases, and never came back empty.
# The Go port takes these words with codex_rule (builder-rules-go) and codex_loop_gate (review-gates-go).
CLEAN_ROUND="A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on this story with the reason the PR body names, or low value (a P3, or a case the builder shows cannot happen). A new P1 or P2 finding is never cleared this way, even when the body declines it."
# codex_rule <base> <slug> — the builder's codex loop (story_brief): run codex-review on its story before it
# commits, converge on one clean pass (CLEAN_ROUND) and record the loop in the PR body. Then how to run codex-review, and what a
# usage or rate limit, an unreachable codex, a timeout or "codex did not review" means: a skip goes in the PR body,
# which its review agent passes on to whoever merges. Each skip's line stands in for the clean round, and a
# fallback's clean round counts as codex's, so the builder then commits and pushes (review_tests_rule's order).
# In the background, because a foreground Bash call ends sooner (Claude Code stops one at 2 minutes by default,
# 10 at most) and the tool's kill would preempt the timeout.
# For a story security_story picks, codex's prompt carries SECURITY_CHECKLIST, and its findings are logged
# under the kinds their titles start with (SECURITY_KINDS).
# With codex = off or builder_codex = off (builder_codex_off), none of that: the builder runs no codex, and its PR
# body says `codex: off (review bot)` where the loop's record would go, since its review agent triages the repo's
# review bot in codex's place (review_brief).
codex_rule() {
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    printf '%s' "codex is off for ${CODEX_OFF_FOR} (\`${CODEX_OFF}\`): run no codex review of your own. The repo's review bot reviews the PR, and its review agent triages what the bot says. Write \`codex: off (review bot)\` in the PR body, where the record of a codex loop would go."
    return 0
  fi
  printf '%s\n%s\n%s ' "Run \`$(codex_review_cmd "$1" "$2")\` before" "committing; fix real findings, decline nits with a reason, converge on one clean pass, and record the" "loop in the PR body."
  printf '%s ' "${CLEAN_ROUND} Stop the loop at a clean round, and name each finding it cleared and why in the PR body's codex section. Fix a new P1 or P2, or decline it with a reason, and run codex-review again."
  # shellcheck disable=SC2154 # assigned in another file
  printf '%s ' "Run codex-review in the background (Bash run_in_background) and wait for it to finish: it can run for ${CFG_codex_minutes} minutes (twice that when codex times out and a fallback reviews in its place), longer than a foreground Bash call may last."
  printf '%s' 'Wait for codex-review to exit, and act on what it prints last: a usage or rate limit it prints early may be followed by a fallback'"'"'s review. If it ends on codex'"'"'s usage or rate limit or on "codex skipped: ...", do not run it again: a builder carries on without it, and the PR (or a reply, where there is none) says "codex skipped: usage limit", "codex skipped: rate limit" or "codex skipped: timed out", or "codex skipped: unreachable" when codex could not reach its provider. That skip line stands in for the clean round: commit, then push and open the PR.'
  printf ' %s' 'When it ends on "codex did not review: <why>" (codex asked for approval or input, or failed), codex reviewed nothing: do not run it again, and the PR says "codex skipped: <why>". That line stands in for the clean round too: commit, then push and open the PR.'
  printf ' %s' 'When codex-review prints "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", "codex unreachable" or "codex timeout"), a fallback agent reviewed in codex'"'"'s place: its findings are codex'"'"'s to act on, logged with --reviewer fallback, and the PR says "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", as printed) in place of codex skipped. A fallback'"'"'s review is codex'"'"'s: once one of its rounds is clean, commit, then push and open the PR.'
  [[ ! -f "${BOARD}/stories/$2.md" ]] || ! security_story "${BOARD}/stories/$2.md" \
    || printf ' %s' "This story gets the security pass: codex's review brief carries a security checklist, and each finding it raises starts its title with its kind. Log that finding under that kind (${SECURITY_KINDS})."
}
# finding_rule — every fixed finding feeds the outer loop (outcomes' recurring block); declined ones
# are logged too, with their reason, and never count toward it. A deferred one (held back by the round
# cap or demote_kinds) that proves real is logged escaped, its text copied from the deferred row, so the two rows match.
finding_rule() {
  local proj sw
  proj="$(printf '%q' "${PROJECT_DIR}")"; sw="$(printf '%q' "${SWARM_HOME}/bin/swarm.sh")"
  cat <<EOF
Log each finding that was fixed, and each one declined (rebutted with a reason), from any directory, with:

    SWARM_PROJECT=${proj} ${sw} log-finding --reviewer <who> --round <n> <kind> <PR URL> "<one line>"
    SWARM_PROJECT=${proj} ${sw} log-finding --declined <reason> --reviewer <who> --round <n> <kind> <PR URL> "<the finding, and why it was declined>"

<n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
the one that passes included, so a nit the passing review raised and you declined is logged under its
own round. A review started again (head moved, no \`## Findings\` section, timed out or crashed) is
no new round. <n> is 0 for a finding on a plan or a board PR.

<reason> is out-of-scope when the finding is outside the story's touches and **Done when**, nit when
it is real but not worth the change, wrong when it is mistaken, and deferred when the round cap held
it back (from review round ${CAP_ROUND}) or demote_kinds did (a kind it lists, before that round).
<who> is the reviewer that first raised it, whoever passed it on: codex for a finding from
\`swarm.sh codex-review\` (fallback when it printed "reviewed by fallback"), ci for the PR review bot's or a
\`swarm.sh findings\` note's, conductor for a line the dropped-lines check printed (the review
agent's check keeps the conductor's old value), and lead only for one from the lead's own reading.
When a fix finds a defect in work that already merged, log it as \`--reviewer escaped\` against the
PR that merged it, not the PR that fixes it.
A finding declined as deferred that a later round or a fix finds real, and fixes, is logged as
escaped too, against the PR it was deferred on, never as declined (an escaped row is always fixed),
and its one line copied exactly from the deferred row's text, so the two rows match:
\`awk -F'\\t' '\$3 == "<PR URL>" && \$7 == "deferred" { print \$4 }' ${proj}/.swarm/${FINDINGS_LOG_NAME}\`
prints that text.
The kind is a short kebab-case name for the class of mistake, not this instance (vacuous-test,
denylist, docs-misstate-code, fails-open); reuse one that
\`awk -F'\\t' 'NF < 5 || \$5 == "fixed" || \$5 == "escaped" { print \$2 }' ${proj}/.swarm/${FINDINGS_LOG_NAME} 2>/dev/null | sort -u\`
already lists when it fits.
EOF
}
# dropped_lines_cmd <PR URL> <head> <base> — the dropped-lines check of <PR URL> at <head> against
# <base>, with the PR's owner/repo and number taken from its URL, as review_brief and review_next write it.
dropped_lines_cmd() {
  local path="${1#https://}"
  path="${path#*/}"
  printf 'SWARM_PROJECT=%q %q dropped-lines %s %s %s %s' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh" "${path%/pull/*}" "${1##*/}" "$2" "$3"
}
# dropped_lines_rule <PR URL> <head> <base> <findings file> — the review agent's check, after the green
# step, that the PR's own merges dropped no base line, each round on that round's head (round 1's is
# <head>; review_next prints the command on its own), run in the background: its gh read, fetch and git
# calls can outlast a foreground Bash call. The _dropped-lines check counts the head's copies of each line a merge
# dropped, so a line a later commit put back no longer prints. Each line of an exit 1 is a finding to fix
# that round, restored by the builder in a commit of its own, and logged as finding_rule says with the kind
# dropped-lines once a later round no longer prints it. A run killed or ending other
# than 0 or 1 is an exit 2 (cannot check), run once more; a second goes to the builder as a nudge and
# stops the round with no pass, the line under <findings file>'s head: line.
dropped_lines_rule() {
  local sw
  sw="$(printf 'SWARM_PROJECT=%q %q' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh")"
  cat <<EOF
Once the head is green, check that the PR's own merges dropped no line of the base: run
\`$(dropped_lines_cmd "$1" "$2" "$3")\` on this first round, and after each
\`review-agent --next\` the command it prints, on the head it names. Run it in the background (Bash
run_in_background) and wait for it to exit: its reads of GitHub and git can outlast a foreground Bash
call. A run that is killed, or that exits with anything but 0 or 1, counts as exit 2.
Exit 0: no base line is missing at that head: nothing was dropped, or each dropped line is back.
Exit 1: each line it printed (\`<sha7> <file>: <text>\`) is a base line one of the PR's own merge
commits dropped and the head it ran on has not put back: the check counts that head's copies of
the line, so a line the builder restored no longer prints. Each line it printed is a regression this
PR brings in, and a finding to fix this round, whatever else the round finds and whatever its round:
list it under \`## Findings\`, from conductor, and send it to the builder with the round's findings,
telling it to restore the line in a commit of its own (never by rewriting the merge). Once a later
round's run no longer prints it, log it as below:
\`${sw} log-finding --reviewer conductor --round <n> dropped-lines $1 "<the first line it printed>"\`.
When the builder declines it, saying in the PR that the drop is meant, and you accept that, log it
declined as below, and name the drop and the builder's answer in your reply on the pass, so whoever
merges sees it first.
Exit 2: it could not check. Run it once more first: a GitHub or fetch error, or a PR head GitHub has
not updated yet, can clear on a second run. A second exit 2 means the round cannot pass. Nudge the
builder with its last line as the green step says, without waiting on the builder, then stop as above:
${4} holds \`head: <the round's head>\`, then \`dropped-lines unchecked: <its last line>\`, then
\`stopped: dropped-lines could not check <the round's head>\`.
EOF
}
# conduct_merge_rule <epic>|backlog — what a conductor does about its stories' merges, which their review
# agents make or hand to the user (review_rule): it merges no story PR, starts what each merge note in
# its inbox made startable, lists the PRs that wait on the user and, for an epic, puts the epic in review
# or finishes it; with backlog the backlog conductor's, whose stories have no epic to review or finish.
conduct_merge_rule() {
  local epic_end="" backlog="" kept waits=" (a \`costs: money\` one waits for the user's merge)" money
  [[ "$1" != backlog ]] || backlog=1
  kept="A story \`swarm.sh status\` lists as \`kept:\` is not in review for this: a close kept its PR
unreviewed, so it waits for the review agent you start for it (above)."
  if [[ "${CFG_merge}" == human ]]; then
    [[ -n "${backlog}" ]] || epic_end=" When every story left
in the epic is in review and the epic's **Done when** will hold once they merge, run
\`swarm.sh review <epic> <every PR URL still waiting>\`: the epic leaves the board once they all merge.
${kept}"
    cat <<EOF
Never merge a PR, by any route: not \`gh pr merge\`, not \`gh api\`, not the web page. A human merges.
A story's review agent hands its PR to the user itself, with \`swarm.sh review\`, unless an HLD
grants merge, when it merges the PR itself. A note that says \`Story <slug> is in review: ...\` is
that handover: unless \`swarm.sh grants <PR URL>\` lists \`merge\` (the review agent then merges
it, and the merge closes the builder), close the story's builder with a bare \`swarm.sh close
<slug>\`, which counts nothing for a story in review, since the user may take days.

$(fix_main_rule)

$(merge_note_rule "$1")
$(stacked_start_rule)
$(held_ready_rule)${epic_end}
EOF
  else
    # merge_costs = on: swarm.sh merge merges a costs: money story's PR too (costs_lifted).
    money="A story whose front matter says \`costs: money\` (merging it can spend money) is the user's
to merge, as with merge = human: \`swarm.sh merge\` holds it for the user (\`held: <slug> costs
money\`), and its review agent leaves the PR there, as it does every PR merge holds. List each such
PR (\`swarm.sh status\` shows it as \`awaiting your merge (costs money)\`, \`(protected path)\` or
\`(dropped base lines)\`) in your report under Waits on the user."
    if costs_lifted; then
      waits=""
      money="A story whose front matter says \`costs: money\` (merging it can spend money) merges like any
other: with merge_costs = on, \`swarm.sh merge\` merges it and says so. When \`swarm.sh merge\` holds a
PR for the user, its review agent leaves the PR there: list each such PR (\`swarm.sh status\` shows it
as \`awaiting your merge (protected path)\` or \`(dropped base lines)\`) in your report under Waits on
the user."
    fi
    [[ -n "${backlog}" ]] || epic_end=" On a board in the project's repo,
the epic leaves the board with its last story's PR, whose brief deletes the epic file. Run
\`swarm.sh finish <epic>\` only on a board outside the repo, or when the epic file is still there after
the last story merged and the epic's **Done when** holds; on a board in the repo it opens a board PR,
which you land with the \`swarm.sh merge --board\` line it prints. Never finish the epic while a story
of it is still in review${waits}: once the Done when will
hold when they merge, run \`swarm.sh review <epic> <every PR URL still waiting>\` instead, and the
epic leaves the board once they all merge. ${kept}"
    cat <<EOF
A story's review agent merges its PR itself, with \`swarm.sh merge\`: never merge a story's PR
yourself. ${money}

$(fix_main_rule)

$(merge_note_rule "$1")
$(stacked_start_rule)
$(held_ready_rule) After a
cleared-on-error close or a give-up, start nothing more in this wave. Write your report only as the
stop rule below says: never while agent work is left, unless $(base_stop).${epic_end}
EOF
  fi
}

# merge_note_rule <epic>|backlog — a merge note in the conductor's inbox (story_note) is its cue to start
# what the merge made ready, through the startable pass after each inbox pass. A note's finish: line
# (conductor_note) is the stop rule's cue.
merge_note_rule() {
  printf '%s' "A note in your inbox that a story's PR just merged is the cue to start what that merge made ready. After each inbox pass, $(startable_rule "$1") A merge or handover note that ends with a \`finish:\` line is the stop rule's cue (below): act on the rest of the note first."
}

# fix_main_rule — a review agent's merge that turns the base red (merge = agent, or under merge = human
# an HLD's merge grant) writes a fix-main story, which next names to the lead, whose note asks a running
# conductor to build it. It is outside
# every epic, and watch says no fix-main PR opened (opened_due), so the conductor starts its review agent
# from the builder's reply.
fix_main_rule() {
  printf '%s' "When a note names a \`fix-main-<short sha>\` story (CI on the base went red after a merge, and \`swarm.sh merge\` wrote that story), start its builder at once with \`swarm.sh story --strict fix-main-<short sha>\`, ahead of every other story and whatever your scope: its PR is the one merge allowed while the base is red. \`swarm.sh watch\` prints no \`opened\` line for a fix-main PR, so start its review agent, as the review rule says, once its builder replies with the PR URL."
}

# startable_rule <epic>|backlog — after a merge, and after each wait's inbox pass, start every ready story
# in scope with no build, not only the ones this unblock readied: a board PR can add one already ready.
startable_rule() {
  local arg="$1" which="story of this epic"
  [[ "$1" != backlog ]] || { arg=--backlog; which="backlog story"; }
  printf '%s' "run \`swarm.sh unblock --startable ${arg}\`, and start each story it prints as \`startable:\` (every ready ${which} whose build has not started, whether or not this unblock readied it) that clashes with no running one, with \`swarm.sh story --strict <slug>\`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a \`not held:\` line left \`ready\` for the lead. Never start a line that ends \`(its PR <url> was closed unmerged)\`: list it in your report for the lead. For each \`startable:\` story you do not start, other than a closed-unmerged one, run \`swarm.sh hold <slug> '<why>'\`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, \`not held:\`). Run it at most once per wave for a story, and in a later wave only when the reason changed."
}

# costs_wait_rule — with merge = agent, a story --strict refusal that ends (costs money) (touches_overlap):
# only the user merges the named story, so the conductor reports instead of waiting. Nothing under
# costs_lifted, where no refusal ends so (money_walk).
costs_wait_rule() {
  [[ "${CFG_merge}" == agent ]] || return 0
  ! costs_lifted || return 0
  printf '%s' " If the refusal ends \`(costs money)\`, only the user merges the named story, maybe days later: do not wait for it, and report yours as \`not started: <slug> (waits on <other>'s merge)\`."
}

# max_load_rule — with max_load set, what a conductor does on story --strict's load refusal (load_hold).
max_load_rule() {
  # shellcheck disable=SC2154 # CFG_<key> is set from bin/settings/ by load_settings
  [[ "${CFG_max_load}" != off ]] || return 0
  printf '%s' " On one that names \`over max_load\`, run \`swarm.sh hold <slug> '<the load it names>'\` once, and start the story again in a later wave, once the load has dropped. Builds already running go on. When nothing of yours is running to end a wave, wait 5 minutes (\`sleep 300\`, in the background) and try again."
}

# held_ready_rule — what to do when unblock readies a child review held, for both merge modes: its
# build is kept, so story would refuse it.
held_ready_rule() {
  cat <<EOF
When \`swarm.sh unblock\` prints \`ready: <slug> (held: merge origin/<base>, review again)\`, the
story's parents have merged and its build is kept: never run \`swarm.sh story\` for it. Its merge
of the base is the Stacked line \`<slug>: merge origin/<base> (<parents> merged)\` that
\`swarm.sh status\` prints for it: the same instruction, so act on that line alone, as the Stacked
rule above says, and start at most one builder for it. A \`<slug>: could not check ...\` line in its
place means nothing is known: read status again after your next wait. Only with no Stacked line for
it at all does its branch have the base already. Then start its review agent, as the review rule
above says for an opened PR.
EOF
}

# stacked_start_rule — what unblock's (stacked on <parents>) means, for both merge modes. With
# stack_on_clash = on, also that the one story such a line names may be one it only clashes with
# (clash_parent), which then holds it back no more.
stacked_start_rule() {
  printf '%s' "A story printed \`(stacked on <parents>)\` starts on its parents' branches while their PRs are still open, and its PR says \`Merge after\` theirs. A parent whose branch conflicts with one merged in is left out: its code reaches the story through the base once its PR merges, when the story's Stacked line says to merge the base in. A \`not stacked: <slug>\` line names a story whose old build is in the way: list it in your report for the lead. A \`started elsewhere: origin/story/<slug> has no worktree here\` line names a story another machine built: never start it, and list it in your report for the lead."
  # shellcheck disable=SC2154 # CFG_stack_on_clash is set from bin/settings/ by load_settings
  [[ "${CFG_stack_on_clash}" != on ]] \
    || printf '%s' " With stack_on_clash on, the one story such a line names may be one it does not depend on and only clashes with: start it all the same, as that clash does not hold it back."
}

# A test that passes with its fix removed proves nothing; a builder shows each one can fail, and
# findings names each new test whose FAIL line the PR body lacks. Once the PR is open, a proof in
# place leaves the worktree dirty and review-agent refuses it (#695), so it runs on a copy. fail-lines
# runs findings' FAIL-line check on the worktree and a body file, so the builder fixes a missing line
# before the PR opens, not in a review round.
mutation_rule() {
  printf '%s' "For a code change, prove each new or changed test can fail. Before the PR opens, do it in place: back up the file you fixed with cp, break the fix, see the test fail, then restore it with cp (never git checkout, which drops uncommitted work). After the PR opens, prove it on a copy of the worktree without .git, never in place. Make the copy in a new directory outside the worktree (\`rsync -a --exclude .git <worktree>/ <copy>/\`), as a copy inside it leaves the worktree dirty too; break the fix in the copy, run the test there and delete the copy, so the worktree stays clean for its review. Either way, paste each test's FAIL line (the line the run printed, with FAIL and the test's name) into the PR body. Before \`gh pr create\`, and before each push that adds a test, write the PR body to a file, run \`${SWARM_HOME}/bin/swarm.sh fail-lines <body-file>\` in the worktree and fix every line it prints: each names a new test whose FAIL line the body lacks. Push what is ready, and put further points in the PR body rather than in more pushes."
}

# draft_rule <base> — how a builder opens its PR: as a draft, which GitHub will not merge, so nobody
# merges it before its review passes and the review agent's pass marks it ready (the binary's
# _pr-ready). With codex off for builders (builder_codex_off), the repo's review bot is the PR's only
# second look, and a bot may skip a draft, so that PR opens ready, as before.
draft_rule() {
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    printf '%s' "Open the PR against \`$1\`, not as a draft: with \`${CODEX_OFF}\` the repo's review bot reviews it, and a bot may skip a draft."
    return 0
  fi
  printf '%s' "Open the PR against \`$1\` as a draft (\`gh pr create --draft\`): its review's pass marks it ready for review, so nobody merges it before the review ends. If gh says the repo does not support draft PRs, open it without \`--draft\`."
}

# load_rule <slug> — a builder's cap on load it starts on purpose: 4 CPUs, gone when the check ends.
load_rule() {
  local slug="$1"
  printf '%s' "If you load the machine on purpose (stress loops, parallel test repeats, containers), use at most 4 CPUs in all, across everything you run at once (\`docker run --cpus 4\`, or that many loops). Cap your test runner's parallelism at 4 (its jobs or workers setting) too; it counts toward the same 4. Start each load process itself, with no wrapper that forks, record each \`\$!\`, and give it a marker in its command line (an argument \`${slug}-load\`), or wrap each in \`timeout <seconds>\`. Never start load with run_in_background, which outlives the step so its trap never fires, unless it is wrapped in \`timeout <seconds>\` no longer than the check and you kill it when the check ends. Remove leftovers from an earlier step first (\`docker rm -f \$(docker ps -aq --filter label=swarm=${slug})\`). Name and label every container (\`--name ${slug}-load-<n> --label swarm=${slug}\`), and remove them by that label in the trap, or use \`--rm\` and still remove them by name: killing the \`docker run\` client leaves the container running. Stop and remove what you started as soon as the check ends, with a trap that kills each recorded PID on EXIT, INT and TERM, and never leave it running between steps. Before you end any turn, check that none of it is still running, orphaned children too, which a load script that forks and exits leaves behind (\`ps -p <pids>\`, \`pgrep -f '[${slug:0:1}]${slug:1}-load'\`, killing what it finds by PID, \`docker ps --filter label=swarm=${slug}\`). Say in the PR how you loaded the machine. Never poll with a \`pgrep -f\` pattern that matches the poll's own command line or another poll's: such a loop finds itself or its twin and never ends. Poll the PIDs you recorded with \`ps -p <pids>\` (a later step's shell cannot \`wait\` on them), and find load by its \`${slug}-load\` marker with the bracketed pattern above, keeping the bare marker out of the poll's own command."
}

# review_tests_rule <dir> — when a builder tests, commits and pushes, in one order: start the change's
# tests in the background (scripts/select-tests.sh only when <dir>, the tree the builder works in, has
# it), reach a clean codex round, commit, then push and open the PR, leaving that run going. With codex
# off for builders (builder_codex_off) no round comes, so the change's own test files passing, or the run
# reaching stall_minutes, stands in for it. A mapped run on a slow machine can take hours, and CI's
# sharded run is the gate, so no first push waits for the whole run. After review fixes the builder
# pushes once the change's test files pass, or at stall_minutes, as no codex round follows a fix.
review_tests_rule() {
  local tests="the project's own tests for the change" files
  [[ ! -f "$1/scripts/select-tests.sh" ]] || tests="the tests mapped to the change (\`scripts/select-tests.sh --run\`)"
  # shellcheck disable=SC2154 # assigned in another file
  files="the test files for what you changed (those you edited, and those that test the code you changed) have passed, or the run has gone on for \`stall_minutes\` (${CFG_stall_minutes} minutes)"
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    printf '%s' "Start ${tests} in the background, and let CI run the full suite. With \`${CODEX_OFF}\` no codex round comes, so the change's own tests stand in for it. Go in this order: wait until ${files}, commit, then push and open the PR without waiting for the rest of the run."
  else
    printf '%s' "Start ${tests} in the background before you run codex-review, and let CI run the full suite. Then go in this order: run the codex loop above on the uncommitted change until a round is clean (or a skip line stands in for it, as above), commit, then push and open the PR without waiting for that test run to end."
  fi
  printf ' %s' "Leave that run going: it is the one run the stop before a push below does not cover. Say in the PR body which files had passed and that the run was still going. If a file fails later, fix it, commit and push. After review fixes, start ${tests} again in the background, and commit and push once ${files}, leaving the rest of the run going."
}

# stop_run_rule <worktree> — the brief's sentence on stopping the builder's other test runs before a
# push: every one but the run review_tests_rule leaves going. With scripts/select-tests.sh (swarm-dev's own
# runner: it execs make test, whose scripts/test.sh stops every job and test of the run on a TERM,
# tests/test_runner_test.sh) it names that kill;
# elsewhere the project's runner is unknown, so it names only the PID and the background task.
stop_run_rule() {
  if [[ -f "$1/scripts/select-tests.sh" ]]; then
    printf '%s' "Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: stop its background task, or kill the select-tests.sh or make you started by its PID (\`kill <pid>\`, never \`-9\`): make passes the TERM to scripts/test.sh, which then stops every job and test of the run (the guard refuses pkill and killall)."
  else
    printf '%s' "Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: kill it by the PID you started (\`kill <pid>\`), or stop its background task (the guard refuses pkill and killall)."
  fi
}

# reply_sentence — what a builder replies, and when: the brief's rule on finishing, and what its goal
# condition waits for. One sentence, so the two cannot drift.
reply_sentence() {
  printf '%s' "When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."
}

# story_path <slug> <src> — the story file as its builder names it: relative to the worktree when the
# board is in the repo it builds and git tracks the story (the copy it reads, and its PR deletes),
# else the board's own: an untracked one (fix_main's) is not in the worktree.
story_path() {
  if [[ ${BOARD_IN_REPO} == 1 && "$2" == "${PROJECT_DIR}" ]] \
    && git -C "${PROJECT_DIR}" ls-files --error-unmatch -- "${BOARD}/stories/$1.md" >/dev/null 2>&1; then
    echo "$(board_rel)stories/$1.md"
  else echo "${BOARD}/stories/$1.md"; fi
}

# board_text — stdin without the SET_FM_KEYS lines of its front matter: an older swarm.sh wrote its own
# keys there, and a builder reads none of them (keys_only compares files the same way).
board_text() {
  # shellcheck disable=SC2016 # $0 is awk's
  awk -v keys=" ${SET_FM_KEYS} " '/^---$/ { n++ } n == 1 && match($0, /^[a-z_]+:/) && index(keys, " " substr($0, 1, RLENGTH - 1) " ") { next } { print }'
}

# story_unpushed <slug> <src> <base> — refuse a story whose file in the main checkout has an edit
# origin/<base> lacks, uncommitted (staged or not) or in a local commit. Its builder reads the
# worktree's copy, made from origin/<base>, so it would miss the edit. The check is a three-way merge
# of the main checkout's copy into origin's, from their merge base, each read through board_text: it
# refuses on a conflict or when the merge changes origin's copy. So a main checkout only behind origin
# passes, and so does an edit origin already has (a squash-merged board PR, even with later origin
# changes to the file), or one to swarm.sh's own keys alone. A file missing from a side reads as empty,
# so a story committed only here is refused. Only a story story_path names relative to the worktree is
# checked: a sibling repo's story and an untracked one (fix_main's) are read from the board itself.
story_unpushed() {
  local rel mb tmp rc=0
  rel="$(story_path "$1" "$2")"
  [[ "${rel}" != /* ]] || return 0
  mb="$(git -C "${PROJECT_DIR}" merge-base HEAD "origin/$3")" || mb="origin/$3"   # no shared history: any edit counts
  tmp="$(mktemp -d)" || die "$1: mktemp failed; nothing was started"
  board_text < "${PROJECT_DIR}/${rel}" > "${tmp}/here"
  { git -C "${PROJECT_DIR}" show "${mb}:${rel}" 2>/dev/null || true; } | board_text > "${tmp}/base"
  { git -C "${PROJECT_DIR}" show "origin/$3:${rel}" 2>/dev/null || true; } | board_text > "${tmp}/origin"
  git merge-file -p "${tmp}/here" "${tmp}/base" "${tmp}/origin" > "${tmp}/merged" 2>/dev/null || rc=$?
  cmp -s "${tmp}/merged" "${tmp}/origin" || rc=1
  rm -rf "${tmp}"
  [[ ${rc} -ne 0 ]] || return 0
  die "$1: ${BOARD}/stories/$1.md in the main checkout has an edit origin/$3 lacks (uncommitted or in a local commit), and its builder reads the copy on origin/$3, so it would miss it; nothing was started: land the edit with swarm.sh board-pr (or push it), then start $1 again"
}

# goal_condition <slug> <src> — the builder's /goal, on one line: the story's **Done when**
# and **From review** items named by the path its brief gives (story_path; inlined, a long Done when
# made the /goal arrive as pasted text), the reply its brief asks for, an escape for a
# story that cannot be done, and the goal's turn bound. Fails, printing why, with no Done when or no
# item under it: a blank line under the heading is skipped, and a bold line before any item ends it.
goal_condition() {
  local f="${BOARD}/stories/$1.md"
  awk '/^\*\*Done when/ { on = 1; rest = $0; sub(/^\*\*[^*]*\*\*[[:space:]]*/, "", rest); if (rest != "") { found = 1; exit }; next }
    on && /^\*\*/ { on = 0; next }
    on && /[^[:space:]]/ { found = 1; exit }
    END { exit !found }' "${f}" \
    || { echo "$1 has no **Done when** with an item under it, so its goal would have nothing to meet"; return 1; }
  printf '%s %s %s\n' "Every item under **Done when:** and **From review**, if any, in $(story_path "$1" "$2") (your brief's story, already in this session) holds and is shown in this session." \
    "$(reply_sentence)" \
    "If the story cannot be done, reply \`IMPOSSIBLE: <why>\` and stop; that reply meets this goal. The goal is met once all of the above holds and you have replied, or stop after ${CFG_goal} more turns."
}
# goal_message <condition> — the line send_goal types: /goal and the condition, whitespace squeezed.
goal_message() { local c; c="$(tr -s '[:space:]' ' ' <<< "$1")"; c="${c# }"; printf '/goal %s' "${c% }"; }
# GOAL_SEND_MAX: the longest /goal message story sends. Claude Code collapses a longer paste into a
# "[Pasted text]" block and queues it as a prompt, so the /goal never runs.
GOAL_SEND_MAX=700   # Claude Code 2.1.301, measured in a herdr pane: 800 ran, 801 pasted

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
# once mode) and confirm it set from its session log (goal_entry, for this condition), polling up to
# PROMPT_TIMEOUT_MS. The condition goes on one line: the spike only saw a one-line /goal set, and a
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
# delivered, so they are not sent again.
send_goal() {
  local slug="$1" goal="$2" name since="${4:-$(date +%s)}" entry deadline state pre post t want="read busy, or idle with work since the brief,"
  name="$(agent_name "${slug}")"
  pre="${slug}: the brief was delivered, but"; post="; do not send it again"
  [[ "$3" != findings ]] || { pre="${slug}: the findings were delivered, but"; post="; do not send them again"; want="read busy"; }
  deadline=$((SECONDS + PROMPT_TIMEOUT_MS / 1000))
  while state="$(session_state "${name}")"
    if [[ "${state}" == idle && "$3" == brief ]]; then t="$(session_mtime "${name}")"; [[ -n "${t}" && "${t}" -ge "${since}" ]] && state=ran; fi
    [[ "${state}" != busy && "${state}" != ran && "${state}" != waiting* && ${SECONDS} -lt ${deadline} ]]; do nap 1; done
  case "${state}" in
    busy|ran) ;;
    waiting*) die "${pre} its builder is waiting on $(waiting_for "${state}"), so no /goal was sent; answer it (herdr agent read ${name})${post}" ;;
    *) die "${pre} its session did not ${want} within $((PROMPT_TIMEOUT_MS / 1000))s (${state}), so no /goal was sent${post}" ;;
  esac
  deliver_prompt "${name}" <(goal_message "$(cat "${goal}")") "" once   # read once, so a pipe will do
  deadline=$((SECONDS + PROMPT_TIMEOUT_MS / 1000))
  # A queued paste waits out the deadline: a goal_status may still follow it.
  while entry="$(goal_entry "${name}" "${since}" "${goal}")"; [[ ( -z "${entry}" || "${entry}" == pasted ) && ${SECONDS} -lt ${deadline} ]]; do nap 1; done
  case "${entry}" in
    pasted) die "${pre} its /goal was pasted as text, not run: its session log shows it queued as a prompt and no goal set; its builder is still open${post}" ;;
    refused:*) die "${pre} Claude Code refused its /goal (${entry#refused: }); its builder is still open${post}" ;;
    "") die "${pre} its session log shows no goal set for its condition $((PROMPT_TIMEOUT_MS / 1000))s after the /goal; its builder is still open${post}" ;;
  esac
}

# sign_rule — with sign_commits = true, the rule every builder's and conductor's brief gives; nothing
# when it is off. swarm.sh's own commits and merges (board-pr, a stacked start) pass -S then too.
sign_rule() {
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_sign_commits}" != true ]] || echo "Sign every commit and merge with -S. If signing fails, stop and report that you are blocked; never commit unsigned."
}

# The brief every story builder gets. The story file is the task; these are the rules.
story_brief() {
  local slug="$1" src="$2" base="$3" story_ref cleanup rel epic check rules trailers tree sibs
  story_ref="$(story_path "${slug}" "${src}")"
  # The builder's worktree, cut from the base, which src's own checkout need not match; src before one exists.
  tree="$(worktree_for "${src}" "${slug}")"; [[ -d "${tree}" ]] || tree="${src}"
  epic="$(fm "${BOARD}/stories/${slug}.md" epic)"
  if [[ "${story_ref}" != /* ]]; then
    # The board is in this repo: the PR takes the story off it, and the epic with its last story.
    rel="$(board_rel)"
    if [[ -n "${epic}" && -f "${BOARD}/epics/${epic}.md" ]] && ! epic_has_stories "${epic}" "${slug}"; then
      cleanup="Delete ${rel}stories/${slug}.md and ${rel}epics/${epic}.md (its epic's last story) in your PR, and nothing else under ${rel}stories/ or ${rel}epics/."
    else
      cleanup="Delete ${rel}stories/${slug}.md in your PR, and nothing else under ${rel}stories/."
    fi
  else
    # The board is elsewhere, or git does not track the story: read it there, and leave it for the
    # lead (reconcile deletes an untracked one once its PR merges).
    story_ref="${story_ref} (this worktree is $(basename "${src}"))"
    cleanup="Do not touch the story file; the lead takes it off the board after your PR merges."
  fi
  cat <<EOF
Implement ${story_ref}. Its **Done when** is the acceptance.

Title your commit and PR with a plain description of the change.

Rules: read AGENTS.md first. ${cleanup} $(merge_rule) Never touch real cloud or
credentials. $(draft_rule "${base}") Before you push, for each function, command-line flag
or error message the diff changes, re-read its header comment, error text and every README, doc, command
or skill line that names it, and fix each one that no longer matches. $(codex_rule "${base}" "${slug}") $(review_tests_rule "${tree}") Run a long test run in the background
(Bash run_in_background), so its end wakes you, and act on its result when it ends. $(stop_run_rule "${tree}") After the PR opens, push what is ready and put
further points in the PR body, rather than a push for each: every push restarts CI. If \`gh pr view --json mergeable\` says
CONFLICTING, merge origin/${base} into your branch, resolve it (keep both sides of any list), re-run
the tests for the files you resolved and push: a conflicted PR runs no checks and waits forever. $(base_merge_rule "${base}") $(binary_run _stack-text push "${base}") $(binary_run _stack-text rule) $(wait_pr_rule "on exit 1 fix the red check; on a conflict, do as above. When it exits 2 with \`the PR's head is <X>, not <sha>\`, the PR's branch is past your checkout (a merge GitHub made, or a push that did not land): pull it (\`git pull --ff-only origin story/${slug}\`), merge origin/${base} in if it asks, push, and wait again on the new HEAD." "say so in your reply" "\"\$(git rev-parse HEAD)\"") $(mutation_rule) Record it
in the PR body. $(load_rule "${slug}") $(reply_sentence)
EOF
  # A story whose touches name a .go file: the stories building beside it in the same Go package (the
  # binary's _go-siblings), which no clash check holds back. Only then, so other briefs start no binary.
  if [[ "$(fm "${BOARD}/stories/${slug}.md" touches)" == *.go* ]]; then
    if sibs="$(binary_run _go-siblings "${slug}" 2>&1)"; then
      [[ -z "${sibs}" ]] || printf '%s\n%s\n' \
        "These stories build beside you and name a .go file in a Go package where your touches name one, so a name you both declare breaks only once both merge:" "${sibs}"
      # Every Go story, siblings or none: one may start after this brief, or have merged to main.
      printf '%s\n' "Name every Go helper after its file, so a story building beside you in the same package never declares the same name. Before you push, build your branch merged with each ref \`swarm.sh _go-siblings ${slug} --refs\` prints then (each sibling's branch on origin, then origin/main), and rename a name you both declare. Where \`scripts/select-tests.sh --run\` has the pre-push check (go-siblings-check), it runs that build for you."
    else
      printf '%s\n' "swarm.sh could not list the stories building beside you in the same Go package (${sibs%%$'\n'*}): before you push, run \`swarm.sh _go-siblings ${slug} --refs\` and build your branch merged with each ref it prints."
    fi
  fi
  check=""; [[ -n "${epic}" && -f "${BOARD}/epics/${epic}.md" ]] && check="$(fm "${BOARD}/epics/${epic}.md" check)"
  [[ -z "${check}" ]] || printf '%s\n' "Before you open the PR, also run the epic's check from the worktree root, and make it pass: \`${check}\`"
  trailers="$(config_trailers)"
  [[ -z "${trailers}" ]] || printf '%s\n%s\n' "End every commit message with these trailers, one per line:" "${trailers}"
  sign_rule
  rules="$(project_rules)"
  [[ -z "${rules}" ]] || printf '\n%s\n' "${rules}"
}

# project_rules — swarm-dev's own rules (rules.md at the plugin root), the brief, then only the
# tagged rule lines (the grep below) of the project's AGENTS.md, CLAUDE.md and .claude/CLAUDE.md,
# those it has: a builder in another repo's worktree never reads them. These are the files the
# removed lessons_file could name, so its rules still land. A missing rules.md is said on stderr.
project_rules() {
  local f
  if [[ -f "${SWARM_HOME}/rules.md" ]]; then cat "${SWARM_HOME}/rules.md"; echo
  else echo "swarm: ${SWARM_HOME}/rules.md is missing, so this brief carries none of swarm-dev's rules" >&2; fi
  [[ ! -f "${PROJECT_BRIEF}" ]] || { cat "${PROJECT_BRIEF}"; echo; }   # a brief may lack its final newline
  for f in AGENTS.md CLAUDE.md .claude/CLAUDE.md; do
    grep -hE -- '<!--[[:space:]]*lesson:[[:space:]]*[a-z0-9-]+[[:space:]]*-->' "${PROJECT_DIR}/${f}" 2>/dev/null || true
  done | awk '!seen[$0]++'   # once each, as when CLAUDE.md links to AGENTS.md
}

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

# story_role <slug> — the role a story is built as: escalate for a kind an agent builds once its
# attempts: reaches escalate_after (> 0), else its kind, code-risky for code with risk: high, and with
# sonnet_share = N, code-sonnet for the other code stories marked easy: true whose slug's cksum mod N
# is 0, so a slug always lands in the same arm. Only a first attempt is sampled: a slug with an
# agents.tsv line already goes back to code. A missing story or a bad attempts: prints the reason and returns 1.
story_role() {
  local slug="$1" story="${BOARD}/stories/$1.md" kind risk attempts easy sum
  [[ -f "${story}" ]] || { echo "no story ${story}"; return 1; }
  kind="$(fm "${story}" kind)"; kind="${kind:-code}"; risk="$(fm "${story}" risk)"
  attempts="$(get_fm "${story}" attempts)"; attempts="${attempts:-0}"
  # Checked before any arithmetic, which would evaluate it.
  [[ "${attempts}" =~ ^(0|[1-9][0-9]*)$ ]] \
    || { echo "${story}: attempts must be a non-negative whole number, not '${attempts}'"; return 1; }
  # shellcheck disable=SC2154 # assigned in another file
  if agent_kind "${kind}" && (( CFG_escalate_after > 0 && attempts >= CFG_escalate_after )); then echo escalate; return; fi
  if [[ "${kind}" != code ]]; then echo "${kind}"; return; fi
  if [[ "${risk}" == high ]]; then echo code-risky; return; fi
  # Trailing spaces and a CRLF line's \r are trimmed; any value but true stays on code.
  easy="$(get_fm "${story}" easy)"; easy="${easy%"${easy##*[![:space:]]}"}"
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${easy}" != true || ${CFG_sonnet_share} -eq 0 ]]; then echo code; return; fi
  sum="$(printf '%s' "${slug}" | cksum)"; sum="${sum%% *}"
  if (( sum % CFG_sonnet_share == 0 )) \
     && ! awk -F'\t' -v n="$(agent_name "${slug}")" '$3 == n { f = 1 } END { exit !f }' "${AGENTS_LOG}" 2>/dev/null; then
    echo code-sonnet
  else
    echo code
  fi
}

# goal_preflight <slug> <src> — before a builder starts: with goal off, require_claude and an empty
# PREFLIGHT_GOAL; else PREFLIGHT_GOAL is the story's goal condition, refused when its /goal message is
# over GOAL_SEND_MAX or Claude Code is older than GOAL_MIN_CLAUDE. Run in the caller's shell, so a die
# is the command's own.
goal_preflight() {
  local msg
  PREFLIGHT_GOAL=""
  if [[ "${CFG_goal}" == off ]]; then require_claude; return; fi
  PREFLIGHT_GOAL="$(goal_condition "$1" "$2")" || die "${PREFLIGHT_GOAL}"
  msg="$(goal_message "${PREFLIGHT_GOAL}")"
  (( ${#msg} <= GOAL_SEND_MAX )) \
    || die "$1: its /goal message is ${#msg} characters, over GOAL_SEND_MAX (${GOAL_SEND_MAX}), past which Claude Code pastes it as text and never runs it; shorten its board path or slug"
  require_claude "${GOAL_MIN_CLAUDE}"
}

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

# old_build_hold <slug> <src> <base> — what keeps <slug>'s old build (its worktree, its story/<slug>
# branch, or both) from being cleared for a new start, as one phrase; nothing when nothing does. Held
# when, checked in this order: herdr cannot list its agents, or lists <slug>'s builder or review agent;
# herdr cannot list its panes, or one is open in the worktree or a folder under it (by the path as
# named or resolved); the folder is no worktree git knows, or git has locked it; `git status
# --porcelain` in it prints anything; its HEAD, or the branch's tip, is on neither origin/story/<slug>
# as this clone last saw it (a push sets that ref, and a branch GitHub deleted once its PR merged
# leaves it behind) nor origin/<base>, which base_for has fetched; the branch has an open PR, or gh
# cannot tell. These are tidy_worktrees' checks, all but the folder name, as the story is on the board
# here. The port-story epic's build-exists-go story moves this to Go with build_exists.
old_build_hold() {
  local slug="$1" src="$2" base="$3" wt real branch="story/$1" agents panes n locked st tip url pr
  wt="$(worktree_for "${src}" "${slug}")"
  agents="$(herdr agent list 2>/dev/null </dev/null)" || { echo "herdr gave no agent list, so whether its builder still runs is unknown"; return 0; }
  for n in "${slug}" "review-${slug}"; do
    n="$(agent_name "${n}")"
    [[ -z "$(list_field "${n}" pane_id any <<< "${agents}")" ]] || { echo "agent ${n} is still in herdr (swarm.sh close ${n} once it is done)"; return 0; }
  done
  if [[ -e "${wt}" ]]; then
    real="$(cd "${wt}" && pwd -P)" || real="${wt}"
    panes="$(herdr pane list 2>/dev/null </dev/null | json "'\n'.join('%s\t%s' % (p.get('pane_id') or '-', (p.get('cwd') or '').rstrip('/')) for p in d['result']['panes'])" 2>/dev/null)" \
      || { echo "herdr gave no pane list, so whether a pane is open in ${wt} is unknown"; return 0; }
    # As the path is named here or through any symlink in the way, as herdr may give either.
    st="$(A="${wt}" B="${real}" awk -F'\t' '$2 != "" && ($2 == ENVIRON["A"] || index($2, ENVIRON["A"] "/") == 1 || $2 == ENVIRON["B"] || index($2, ENVIRON["B"] "/") == 1) { print "pane " $1 " is open in " ENVIRON["A"]; exit }' <<< "${panes}")"
    [[ -z "${st}" ]] || { echo "${st}"; return 0; }
    # 1 when git lists the folder as a locked worktree, 0 unlocked, nothing when git does not list it,
    # matched as git names it or through any symlink in the way.
    # shellcheck disable=SC2016 # $0 is awk's
    locked="$(git -C "${src}" worktree list --porcelain 2>/dev/null </dev/null | awk -v a="${wt}" -v b="${real}" '
      /^worktree / { p = substr($0, 10); on = (p == a || p == b); if (on) f = 1 }
      on && /^locked/ { l = 1 }
      END { if (f) print l + 0 }')" || locked=""
    [[ -n "${locked}" ]] || { echo "${wt} is no worktree git knows (remove it by hand)"; return 0; }
    [[ "${locked}" == 0 ]] || { echo "${wt} is locked (git worktree unlock it first)"; return 0; }
    st="$(git -C "${wt}" status --porcelain 2>/dev/null)" || { echo "git status fails in ${wt}"; return 0; }
    [[ -z "${st}" ]] || { echo "${wt} has uncommitted work"; return 0; }
  fi
  for n in worktree branch; do
    if [[ "${n}" == worktree ]]; then [[ -e "${wt}" ]] || continue; tip="$(git -C "${wt}" rev-parse -q --verify HEAD 2>/dev/null)" || tip=""
    else tip="$(git -C "${src}" rev-parse -q --verify "refs/heads/${branch}" 2>/dev/null)" || continue; fi
    { [[ -n "${tip}" ]] && { git -C "${src}" merge-base --is-ancestor "${tip}" "refs/remotes/origin/${branch}" 2>/dev/null \
        || git -C "${src}" merge-base --is-ancestor "${tip}" "refs/remotes/origin/${base}" 2>/dev/null; }; } \
      || { echo "its ${n} has commits not on origin (${tip:0:7} is on neither origin/${branch} nor origin/${base})"; return 0; }
  done
  url="$(git -C "${src}" remote get-url origin 2>/dev/null)" || { echo "${src} has no origin"; return 0; }
  pr="$(gh pr list -R "${url}" --head "${branch}" --state open --json url --jq '.[0].url // empty' </dev/null 2>/dev/null)" \
    || { echo "gh could not list the open PRs, so whether ${branch} has one is unknown"; return 0; }
  [[ -z "${pr}" ]] || echo "${branch} has an open PR, ${pr}"
}

# clear_old_build <slug> <src> — remove <slug>'s old build once old_build_hold finds nothing holding it:
# `git worktree remove` (never --force, so git refuses a worktree that gained changes since), a
# `git worktree prune`, and the local story/<slug>. Says what it removed; dies with nothing started when git refuses. origin's
# story/<slug>, if GitHub kept it, stays: build_story's brief tells the new build its first push
# replaces it.
clear_old_build() {
  local wt branch="story/$1" err gone=""
  wt="$(worktree_for "$2" "$1")"
  if [[ -e "${wt}" ]]; then
    err="$(git -C "$2" worktree remove "${wt}" 2>&1 </dev/null)" || die "$1: could not remove its old worktree ${wt}: ${err%%$'\n'*}; nothing was started"
    gone="its worktree ${wt}"
  fi
  # A worktree folder removed by hand leaves git's record of it, which keeps the branch from deletion.
  git -C "$2" worktree prune </dev/null 2>/dev/null || true
  if git -C "$2" show-ref -q --verify "refs/heads/${branch}"; then
    err="$(git -C "$2" branch -q -D "${branch}" 2>&1 </dev/null)" || die "$1: could not delete its old branch ${branch}: ${err%%$'\n'*}; nothing was started"
    gone="${gone:+${gone} and }its branch ${branch}"
  fi
  echo "${1}: cleared its old build (${gone:-none here, only origin/${branch}}): nothing uncommitted, every commit on origin, no open PR; starting it afresh"
}

build_story() {
  local slug="$1" strict="${2:-}" story="${BOARD}/stories/$1.md" kind repo src role wt branch prompt base epic goal="" parents names since
  local try rc err why class pane clash="" reused=""
  [[ -f "${story}" ]] || die "no story ${story}"
  # A fix-main- slug fix_main did not write is a planner's, and git skips its file (fix_main_slug_why).
  if [[ -n "${strict}" ]] && ! fix_main_wrote "${slug}"; then
    why="$(fix_main_slug_why "${slug}")"; [[ -z "${why}" ]] || die "${why}"
  fi
  [[ "$(fm "${story}" status)" == ready ]] || die "${slug} is not status: ready"
  ! under_lead_hold "${slug}" story || die "${slug} is held by the lead (${LEAD_HOLD_WHY}): start it only after swarm.sh hold --release ${slug}; nothing was started"
  kind="$(fm "${story}" kind)"; kind="${kind:-code}"
  case "${kind}" in
    code|docs|chore) ;;
    lead) die "${slug} is kind: lead — real cloud, credentials or a human step; the lead runs it, not a swarm agent" ;;
    operator) die "${slug} is kind: operator, which is now kind: lead: change it, and mark the user's step **You:**" ;;
    *) die "${slug} has kind: ${kind}; an agent builds only code, docs or chore" ;;
  esac
  [[ -z "${strict}" ]] || load_hold "${slug}"   # before anything is made, as the clash check below
  # With stack_on_clash = on, the one open PR it clashes with, which it stacks on in place of waiting.
  clash="$(clash_parent "${story}")" || clash=""
  touches_overlap "${slug}" "${strict}" "${clash}"   # before anything is made, so --strict leaves nothing behind
  repo=$(sed -n 's/^repo: *//p' "${story}" | head -1)   # a repo in repos_dir; empty is the project's own
  role="$(story_role "${slug}")" || die "${role}"
  names="$(story_env "${story}")" || die "${names}"
  binary_run policy "${role}" >/dev/null || exit   # its die line is the outcome
  src="$(repo_dir "${repo}")" || die "${slug}: ${src}"
  # Before the worktree exists, so a refusal leaves nothing to clean up.
  require_trusted "${src}"
  goal_preflight "${slug}" "${src}"; goal="${PREFLIGHT_GOAL}"
  base="$(base_for "${src}")"
  story_unpushed "${slug}" "${src}" "${base}"   # needs base_for's fetch; still before the worktree
  branch="story/${slug}"; wt="$(worktree_for "${src}" "${slug}")"
  if build_exists "${src}" "${slug}"; then
    # Only origin's branch: another machine's build, which a conductor's fresh start would replace.
    # A small fix in place of build_exists' port (the port-story epic's build-exists-go story).
    [[ -z "${strict}" || -e "${wt}" ]] || git -C "${src}" show-ref -q --verify "refs/heads/${branch}" \
      || die "${slug}: started elsewhere: origin/${branch} has no worktree here, so nothing was started: the lead re-adopts that build, or, once no open PR is on ${branch}, runs swarm.sh story ${slug} to build it afresh"
    [[ -z "$(get_fm "${story}" held_by)" ]] \
      || die "${slug} was held until its parents merged, and its build is kept in ${wt}: never start it again. Act on the Stacked line swarm.sh status prints for ${slug}, then review it again and run swarm.sh review ${slug} <PR URL>"
    why="$(old_build_hold "${slug}" "${src}" "${base}")"
    [[ -z "${why}" ]] \
      || die "${slug} has a build already (${branch} or ${wt} exists in ${src}), and ${why}: it has started, so wait on its builder, and to build it again from scratch remove that worktree and branch first"
    clear_old_build "${slug}" "${src}"; reused=1
  fi
  # Recorded as the story's stacked_on:, which story_deps reads, so review holds it, unblock readies it
  # and reconcile restacks it as a depends_on child.
  [[ -z "${clash}" ]] || state_set "${story}" stacked_on "${clash}"
  parents="$(open_parents "${story}")" \
    || die "${slug}: its depends_on could not be read, so whether it starts on a parent's branch is not known; nothing was started"
  if [[ -n "${parents}" ]]; then stack_start "${story}" "${src}" "${wt}" "${parents}"
  else
    git -C "${src}" worktree add -q -b "${branch}" "${wt}" "origin/${base}"
    # A build on the base has no Stacked line: its record (stack_start's, which the guard reads) holds no
    # branch, so no parent an earlier build's named stays allowed. A missing record would allow every merge,
    # as for a build from before the guard.
    why="$( (binary_run _stack-allow set "${slug}") 2>&1)" \
      || echo "${slug}: could not empty .swarm/stack/${slug} (${why##*$'\n'}), so the guard lets its builder merge another story's branch" >&2
  fi
  prompt="${PROJECT_DIR}/.swarm/briefs/${slug}.md"; mkdir -p "$(dirname "${prompt}")"
  rm -f "${prompt%.md}.goal.md"   # an earlier build's, which a goal-off retry must not keep
  story_brief "${slug}" "${src}" "${base}" > "${prompt}"
  [[ -z "${parents}" ]] || stack_brief "${base}" >> "${prompt}"
  # A cleared old build may leave origin's story/<slug>, which a plain push of the new branch cannot move.
  [[ -z "${reused}" ]] \
    || printf '%s\n' "This slug was built before, and origin may still have that build's ${branch}, with no open PR: if a plain push of your branch is refused as not a fast-forward, push with \`git push --force-with-lease origin ${branch}\`, which replaces it." >> "${prompt}"
  [[ -z "${clash}" ]] || printf '%s\n' "${clash} is no depends_on of this story: its touches clash with yours, and stack_on_clash = on started you on its branch in place of waiting for its merge." >> "${prompt}"
  [[ -z "${goal}" ]] || printf '%s\n' "${goal}" > "${prompt%.md}.goal.md"
  # An epic's story gets a pane in the epic's tab; a one-off gets a tab of its own.
  epic="$(fm "${story}" epic)"
  # A start that ran nothing (start_retryable; an unclear one, whose brief may have gone, never is) is
  # tried again in this process, with the same worktree and brief, after a 3-second nap and once the
  # failed try's pane is closed, up to STARTS_PER_REVIEW starts in all. Each retried failure is a story
  # event ending (try N of STARTS_PER_REVIEW); the last try's is the command's own, from the die here.
  # OUTER_START_RETRY keeps start_agent's own fresh-pane retry off, so the two never nest.
  # Not `if start_agent`: there set -e is ignored inside start_agent too (tell_deliver). Its die is the
  # subshell's, so it writes no outcome, and the die below gives the command its line.
  for (( try = 1; ; try++ )); do
    since="$(date +%s)"   # before the brief: send_goal counts a turn that ran since as having taken it
    set +e; { err="$( set -e; OUTER_START_RETRY=1 start_agent "${epic:-${slug}}" "${slug}" "${wt}" "${role}" "${prompt}" "${slug}" "${names}" 2>&1 1>&3 )"; } 3>&1; rc=$?; set -e
    if [[ ${rc} -eq 0 ]]; then [[ -z "${err}" ]] || printf '%s\n' "${err}" >&2; break; fi
    if [[ "${err}" != *"swarm: "* ]]; then [[ -z "${err}" ]] || printf '%s\n' "${err}" >&2; exit "${rc}"; fi
    why="${err##*swarm: }"; [[ -z "${err%swarm: *}" ]] || printf '%s' "${err%swarm: *}" >&2
    # Nor is one whose pane may be left open: start_agent could not close it, or herdr cannot list its
    # agents or panes, so the lookup below would read an open pane as none.
    class="$(start_retryable "${err}")" && [[ "${err}" != *"could not be closed"* ]] || die "${why}"
    { herdr agent list && herdr pane list; } >/dev/null 2>&1 \
      || die "${why} (herdr could not list its agents or panes, so its pane may be left open: it is not started again)"
    pane="$(agent_field "$(agent_name "${slug}")" pane_id)"; [[ -n "${pane}" ]] || pane="$(tab_pane "${epic:-${slug}}" "${slug}")"
    if [[ -n "${pane}" ]] && ! herdr pane close "${pane}" >/dev/null 2>&1; then
      die "${why} (its pane ${pane} could not be closed, so it is not started again: close it by hand)"
    fi
    why="${why//$'\n'/ }; it ran nothing: ${class} (try ${try} of ${STARTS_PER_REVIEW})"
    [[ ${try} -lt ${STARTS_PER_REVIEW} ]] || die "${why}"
    echo "swarm: ${why}" >&2; record_event story "${slug}" "${why}"
    # That failed story line ends stack_start's stacked event for stacked_parents, so the next try's
    # build needs its own, as the same worktree still sits on its parents.
    [[ -z "${parents}" ]] || record_event stacked "${slug}" "${STACK_ON}"
    nap 3
  done
  # story_role has checked attempts: is a whole number. The build is attempt attempts + 1.
  [[ "${role}" != escalate ]] || record_event escalate "${slug}" "ok (attempt $(( $(get_fm "${story}" attempts) + 1 )))"
  # Once the brief is taken up: mid-turn the goal sets at once and costs one extra short turn; after a
  # short first turn that already ended, it starts a turn of its own.
  [[ -z "${goal}" ]] || send_goal "${slug}" "${prompt%.md}.goal.md" brief "${since}"
}

# review_agent <slug> <PR URL> — start review-<slug> on a story's PR in the story's worktree and tab,
# with role review and review_brief, and return at once: the conductor that starts it never waits on it;
# the lead may, with `swarm.sh wait review-<slug>`, which returns once the agent has written its
# findings file. It reviews the
# PR's head, and only when the worktree is at it with nothing uncommitted; the file's head: line
# names that commit. Refused, starting nothing and touching no file, when
# the board has a story named review-<slug> (its builder would hold the same agent name), when another
# agent of this project runs under review-<slug>'s agent name, cut to 32 characters (name_clash), when its
# findings file is a pass of the PR's head (review_pass) and the story has left ready (the pass's
# hand-off ran), or when
# review-<slug> cannot start (still working). Its earlier findings file goes once the agent has
# started (kept aside until then, and left aside when the start is unclear: review_start_failed), so
# a reader of it sees only this head's. A start that ran nothing (start_retryable) is tried again, after
# a 3-second nap, up to STARTS_PER_REVIEW starts in all (with start_agent's own fresh-pane retry off:
# OUTER_START_RETRY); each retried failure is a review-agent event
# ending (try N of STARTS_PER_REVIEW), and so is the last try's die. Each try is logged as it begins,
# before its files go aside and start_agent sends the brief, as `review-agent:try <slug> (try N of STARTS_PER_REVIEW) started`,
# so a try cut off with no outcome reads as one that may have sent it (review_restart_try). The first
# try is SWARM_START_TRY when set (wait --lead's restart of a start cut short, review_restart), else 1.
# Once started, the head goes in .swarm/reviews/<slug>.head, which review_on_head reads. Its later
# rounds run in the same session, through review_next.
review_agent() {
  local slug="$1" pr="$2" story="${BOARD}/stories/$1.md" src wt base prompt out epic head moved errf err round
  local stop try msg rc line tries first="${SWARM_START_TRY:-1}"
  # Unset once read, so the agent it starts never inherits it (internal/agentenv/lists.txt's AGENT_PREFIXES passes SWARM_* on).
  unset SWARM_START_TRY
  [[ "${first}" =~ ^[1-9][0-9]*$ && ${first} -le ${STARTS_PER_REVIEW} ]] \
    || die "review-agent: SWARM_START_TRY is '${first}', not a try from 1 to ${STARTS_PER_REVIEW}; nothing was started"
  [[ "${slug}" =~ ^[a-z0-9-]+$ ]] || die "review-agent: bad slug '${slug}' (swarm.sh review-agent <slug> <PR URL>)"
  [[ "${pr}" =~ ^https://[^[:space:]]+/pull/[0-9]+$ ]] || die "review-agent: '${pr}' is not a PR URL (swarm.sh review-agent <slug> <PR URL>)"
  [[ -f "${story}" ]] || die "no story ${story}"
  [[ ! -f "${BOARD}/stories/review-${slug}.md" ]] \
    || die "review-agent: the board has a story named review-${slug}, whose builder's agent name would be the same; nothing was started"
  [[ -n "$(story_items "${story}" 'Done when')" ]] || die "${slug}: ${story} has no **Done when** with an item under it"
  review_at_head "${slug}" "${pr}"; src="${REVIEW_SRC}"; wt="${REVIEW_WT}"; head="${REVIEW_HEAD}"
  out="${PROJECT_DIR}/.swarm/reviews/${slug}.md"
  # A second review of a passed head could send findings to a PR its hand-off is already merging. A
  # story still ready never got that hand-off (review --head failed), so a new review is its way on.
  [[ "$(fm "${story}" status)" == ready ]] || ! review_pass "${slug}" "${head}" \
    || die "review-agent: ${out} is a pass of ${head}, the PR's head, and ${slug} is no longer ready, so its hand-off (review, then merge or the user's merge) has the PR; nothing was started: a conductor starts nothing for this head, and the lead moves ${out} aside first to review it again"
  # Before the state checks below, which would read another story's review agent as this one.
  name_clash review-agent "review-${slug}"
  # An open review-<slug> with no findings file is still reviewing (idle while a background wait runs), and
  # free_agent_name would retire it as finished.
  [[ -f "${out}" || -z "$(agent_field "$(agent_name "review-${slug}")" pane_id)" ]] \
    || die "review-agent: review-${slug} is still reviewing (no ${out} yet); nothing was started: it still has the PR, so a conductor starts nothing; the lead may wait for it with swarm.sh wait review-${slug}, close it, then start the review again"
  # What start_agent would refuse on, before any file is touched.
  require_trusted "${wt}"; require_claude; free_agent_name "$(agent_name "review-${slug}")"
  base="$(base_for "${src}")"
  mkdir -p "${out%/*}"
  prompt="${PROJECT_DIR}/.swarm/briefs/review-${slug}.md"; mkdir -p "${prompt%/*}"
  round="$(review_round "${slug}")"
  review_brief "${slug}" "${pr}" "${base}" "${out}" "${head}" "${round}" > "${prompt}"
  # The story's tab: its epic's, or a one-off's own.
  epic="$(fm "${story}" epic)"
  # The last review's file is moved aside before the brief goes (a quick agent's new file must not be
  # the one removed), and dropped once the agent has started. A .prev an earlier unclear start left,
  # with no findings file since, stays: it is the last real review. The head on record is written
  # again only for an agent this start leaves running. start_agent's stderr goes out as it comes; a
  # copy tells an unclear start from a no-send. A failing tee drains the rest, so the start's own
  # status decides.
  errf="$(mktemp)" || die "review-agent: mktemp failed; nothing was started"
  # An earlier agent's stop note goes aside the same way, so a stop file left is the newest agent's
  # (the lead queue's stopped: lines). It comes back when review_start_failed dies (no agent runs) and the new agent wrote
  # none, and goes for good once an agent runs: a started one, or an unclear start whose agent runs.
  # review_start_failed dies, so each try runs it in a subshell: its stdout goes out as it comes, and
  # its die line, which ends (try N of STARTS_PER_REVIEW) only for a start that ran nothing, is kept.
  # Each further try puts the files aside again, as the first did. The last try dies here, so its
  # line is the command's own event.
  rm -f "${out%.md}.head"; stop="${out%.md}.stop.md"
  for (( try = first; ; try++ )); do
    # Before anything goes aside: a command cut off before this line has moved nothing, and one cut off
    # after it is an unclear try that wait --lead never starts again (review_restart_try).
    record_event review-agent:try "${slug}" "(try ${try} of ${STARTS_PER_REVIEW}) started"
    moved=""
    if [[ -f "${out}" ]]; then mv "${out}" "${out}.prev"; moved=yes; fi
    if [[ -f "${stop}" ]]; then mv "${stop}" "${stop}.prev"; fi
    if { OUTER_START_RETRY=1 start_agent "${epic:-${slug}}" "review-${slug}" "${wt}" review "${prompt}" 2>&1 1>&3 \
        | { tee "${errf}" >&2 || cat >/dev/null; }; } 3>&1; then
      rm -f "${out}.prev" "${stop}.prev"; break
    fi
    err="$(cat "${errf}")"; tries="${try} of ${STARTS_PER_REVIEW}"; rc=0
    { msg="$(set -e; review_start_failed "${slug}" "${moved}" "${err}" "${stop}" "${tries}" 2>&1 1>&3)" || rc=$?; } 3>&1
    if [[ ${rc} -eq 0 ]]; then
      [[ -z "${msg}" ]] || printf '%s\n' "${msg}" >&2
      rm -f "${stop}.prev"; break
    fi
    line="${msg##*$'\n'}"; line="${line#swarm: }"
    [[ "${msg}" != *$'\n'* ]] || printf '%s\n' "${msg%$'\n'*}" >&2
    if [[ ${try} -lt ${STARTS_PER_REVIEW} && "${line% (try "${tries}")}" != "${line}" ]]; then
      echo "swarm: ${line}" >&2; record_event review-agent "${slug}" "${line}"; nap 3; continue
    fi
    rm -f "${errf}"; die "${line}"
  done
  rm -f "${errf}"
  echo "${head}" > "${out%.md}.head"
}

# name_clash <command> <name> [pane-name] — fail, starting nothing, when another of this project's
# agents runs under <name>'s herdr agent name. herdr refuses a name over AGENT_NAME_MAX (32) characters,
# so agent_name cuts each name there, and two names that share their first 32 characters share one
# herdr name: every check on that name would then read the other agent's state as this one's.
# [pane-name] (default <name>) is the full name the start records for its pane (its tab record), which
# pane_name_of reads back for the holder. When neither name runs past the limit nothing was cut, so
# the start goes on as before, and free_agent_name decides.
name_clash() {
  local name holder full="${3:-$2}"
  name="$(agent_name "$2")"; holder="$(pane_name_of "${name}")"
  [[ -z "${holder}" || "${holder}" == "${full}" ]] && return 0
  (( ${#2} > AGENT_NAME_MAX || ${#holder} > AGENT_NAME_MAX )) || return 0
  die "$1: ${full} would run as ${name}, its first ${AGENT_NAME_MAX} characters (herdr's limit on an agent name), and ${holder} already runs under that name; nothing was started: herdr cannot tell the two apart, so ${full} cannot start while ${holder} runs. Close ${holder} once it is done, or give one of them a name that differs within its first ${AGENT_NAME_MAX} characters"
}

# STARTS_PER_REVIEW: how many starts review_agent makes of review-<slug>, and build_story of a
# builder, while each one runs nothing (start_retryable).
STARTS_PER_REVIEW=3

# start_unclear <err> — true when <err>, start_agent's stderr, says the brief may have gone out:
# deliver_prompt's sent or unread tries, in sent_note's words. Something else that could not be read
# (its pane, origin's default branch) says nothing about the brief.
start_unclear() {
  case "$1" in
    *"may or may not have the brief"*|*"herdr sent it the brief"*|*"reply to the brief could not be read"*) return 0 ;;
  esac
  return 1
}

# start_retryable <err> [state] — print the class and succeed when a start that failed with <err>
# (start_agent's stderr) ran nothing and left no agent that can hold the brief, so another start loses
# nothing. Either herdr surely sent nothing and a line of <err> has one of herdr's texts (#688):
# pane_not_found or `pane <id> not found`, a pane's shell that did not take the agent's environment
# (clean_env), or agent_not_found; or the start was unclear (start_unclear) and <state>, read_state's
# for its agent, is none, gone or herdr: (nothing runs to have the brief). With no <state>
# (build_story's), an unclear start never is. Line by line, so words from two lines (a warning, then
# another failure) never make one of herdr's texts.
start_retryable() {
  local line pane_re='(^|[^[:alnum:]_])pane [^[:space:]]+ not found'
  if start_unclear "$1"; then
    case "${2:-}" in none|gone|herdr:) echo "an unclear start with no agent running (${2})"; return 0 ;; esac
    return 1
  fi
  while IFS= read -r line; do
    if [[ "${line}" == *pane_not_found* || "${line}" =~ ${pane_re} ]]; then   # loose-match: ok a constant regex, herdr's pane <id> not found
      echo "pane not found"; return 0
    fi
    case "${line}" in
      *"the pane's shell did not take the agent's environment"*) echo "the pane's shell did not take the agent's environment"; return 0 ;;
      *agent_not_found*) echo "agent_not_found with nothing sent"; return 0 ;;
    esac
  done <<< "$1"
  return 1
}

# review_round <slug> — the review round a story's PR is on: one more than the findings rounds of its
# build since the story's last build start (its `story` event), counted as the ladder counts them: a
# findings tell that is ok or that herdr sent (findings_told), and a findings step-up (escalate's
# `ok (findings-N: ...)`), whose brief carried the findings in place of a tell, and, which the ladder does
# not count, a wording recheck refused with a full round due (review_rounds). A step-up or a
# restarted builder (escalate, agent) keeps the same PR, so neither starts the count again, and nor
# does a build started after a kept close (review_rounds).
review_round() {
  review_rounds "$1" | cut -d' ' -f1
}

# review_rounds <slug> — "<round> <started>": review_round's round, and the round the newest review start
# since the story's last build start began (an ok review-agent or review-agent:next line, each on the round
# review_round gave then), or 0 with none. A review-agent:recheck refused with a full round due counts as
# the findings round its wording nudge was not, once per round started (none counted since that start), so
# the brief's --next after it runs. A story start that follows a kept close (keep_build's kept line, then
# that close's own line), with no later ok close, reset or drop line of the slug and no reconcile that
# reopened it (its PR closed unmerged), keeps both: the kept PR is still the one under review, so the
# round cap still counts its rounds.
review_rounds() {
  awk -F'\t' -v s="$1" "${EVENT_OUTCOME_AWK}"'
    $3 != s { next } { o = outcome($5) }
    $2 == "kept" && o ~ /^ok/ { kept = 2; next }   # 2: its own close line is still to come
    ($2 == "close" || $2 ~ /^close:/) && kept == 2 { kept = 1; next }
    ($2 == "close" || $2 ~ /^close:/ || $2 == "reset" || $2 == "drop") && o ~ /^ok/ { kept = 0 }
    $2 == "reconcile" && o == "ok (reopened)" { kept = 0 }   # the kept PR closed unmerged
    $2 == "story" && o ~ /^ok/ && !kept { n = 0; at = 0 }
    ($2 == "tell" || $2 == "tell:findings") && (o == "ok" || o ~ /herdr sent it the brief/) { n++ }
    $2 == "escalate" && o ~ /^ok \(findings-[0-9]+:/ { n++ }
    $2 == "review-agent:recheck" && o ~ /a full round is due/ && at == n + 1 { n++ }
    ($2 == "review-agent" || $2 == "review-agent:next") && o ~ /^ok/ { at = n + 1 }
    END { print n + 1, at + 0 }' "${EVENTS_LOG}" 2>/dev/null || echo "1 0"
}

# decline_only_round <slug> <sha> — the round a decline-only reply ended, for mark_review's decline-only line:
# review_rounds' <started>, printed when a review started (started > 0), a findings round came after it
# (round > started) and the head that round started on is still <sha>, so the builder pushed nothing in
# reply to the findings: .swarm/reviews/<slug>.head holds <sha>, and so does the head: line of
# <slug>.round.md, the round's findings to fix, when that file has one (a wording recheck that passed
# moved .head to the fixed head and left .round.md at the head the findings were on); else nothing.
# Fails, printing nothing, when the head file is there and cannot be read.
decline_only_round() {
  local round started head f="${PROJECT_DIR}/.swarm/reviews/$1.head" r="${PROJECT_DIR}/.swarm/reviews/$1.round.md"
  read -r round started <<< "$(review_rounds "$1")"
  [[ "${started}" -gt 0 && "${round}" -gt "${started}" && -e "${f}" ]] || return 0
  head="$(cat "${f}" 2>/dev/null)" || return 1
  [[ "${head}" == "$2" ]] || return 0
  if grep -q '^head: ' "${r}" 2>/dev/null && ! grep -qx "head: $2" "${r}"; then return 0; fi
  echo "${started}"
}

# review_words <slug> [next|recheck] — for review-agent's refusals (its start, --next's or --recheck's):
# the command, what the refusal left undone and how to try again, in REVIEW_CMD, REVIEW_UNDONE and REVIEW_AGAIN.
review_words() {
  case "${2:-}" in
    next) REVIEW_CMD="review-agent --next"; REVIEW_UNDONE="no round was started"; REVIEW_AGAIN="run swarm.sh review-agent --next $1 <PR URL> again" ;;
    recheck) REVIEW_CMD="review-agent --recheck"; REVIEW_UNDONE="nothing was written"
             REVIEW_AGAIN="run swarm.sh review-agent --recheck $1 <PR URL> <old head> <file:line>... again" ;;
    *) REVIEW_CMD=review-agent; REVIEW_UNDONE="nothing was started"; REVIEW_AGAIN="start the review again" ;;
  esac
}

REVIEW_FETCH_SECONDS=60   # how long review_fast_forward's fetch of the PR's head may take

# review_fast_forward <worktree HEAD> — true once REVIEW_WT, clean and behind REVIEW_HEAD by merges
# alone (GitHub's merge of the base into the PR, which the builder never pulled), is fast-forwarded to
# it, saying so on stderr. The head is fetched from origin first when the worktree lacks it. False,
# changing nothing, for a worktree with uncommitted changes, one not an ancestor of the head, a head
# whose first-parent line back to it holds a commit that is no merge (a push the builder has not
# pulled is its own to pull), or a fetch or fast-forward that fails.
review_fast_forward() {
  [[ -z "$(git -C "${REVIEW_WT}" status --porcelain)" ]] || return 1
  git -C "${REVIEW_WT}" cat-file -e "${REVIEW_HEAD}^{commit}" 2>/dev/null \
    || within "${REVIEW_FETCH_SECONDS}" git -C "${REVIEW_WT}" fetch -q origin "${REVIEW_HEAD}" </dev/null >/dev/null 2>&1 \
    || return 1
  git -C "${REVIEW_WT}" merge-base --is-ancestor "$1" "${REVIEW_HEAD}" 2>/dev/null || return 1
  [[ -z "$(git -C "${REVIEW_WT}" rev-list --first-parent --no-merges "$1..${REVIEW_HEAD}" 2>/dev/null)" ]] || return 1
  git -C "${REVIEW_WT}" merge -q --ff-only "${REVIEW_HEAD}" </dev/null >/dev/null 2>&1 || return 1
  echo "${REVIEW_CMD}: fast-forwarded ${REVIEW_WT} from ${1} to the PR's head ${REVIEW_HEAD}, which adds only merges to it" >&2
}

# review_at_head <slug> <PR URL> [next|recheck] — the story's repo, worktree and PR head, in REVIEW_SRC,
# REVIEW_WT and REVIEW_HEAD, once the worktree is at the PR's head with nothing uncommitted; dies
# otherwise, as review-agent, or as review-agent --next or --recheck (review_words). A clean worktree
# behind a head that adds only merges to it is fast-forwarded to it first (review_fast_forward); a dirty
# one behind the head is refused, naming its uncommitted changes. review-agent's
# refusal of a worktree behind a head GitHub made by merging the base in (base_merged) says so, and
# that no review starts for it. A PR in another repo than the worktree's origin is refused as one no
# review agent can review, and the binary's _unreviewed records it in .swarm/unreviewed/<slug> for
# the conductor's report (cmd/swarm/unreviewed.go). Not for $(...): main
# logs its die's message, which internal/noagent's ReviewEvents reads.
review_at_head() {
  local at line rc
  review_words "$1" "${3:-}"
  REVIEW_SRC="$(repo_dir "$(fm "${BOARD}/stories/$1.md" repo)")" || die "$1: ${REVIEW_SRC}"
  REVIEW_WT="$(worktree_for "${REVIEW_SRC}" "$1")"
  [[ -d "${REVIEW_WT}" ]] || die "$1: no worktree at ${REVIEW_WT}: review-agent reviews a story built here"
  REVIEW_HEAD="$(gh pr view "$2" --json headRefOid --jq .headRefOid 2>/dev/null)" || REVIEW_HEAD=""
  [[ "${REVIEW_HEAD}" =~ ^[0-9a-f]{40}$ ]] || die "${REVIEW_CMD}: could not read $2's head (gh pr view --json headRefOid)"
  # A PR in another repo is no review agent's here, even at the same commit (a fork or a mirror).
  rc=0; line="$(binary_run _unreviewed record "$1" "$(git -C "${REVIEW_WT}" remote get-url origin 2>/dev/null || true)" "$2" "${REVIEW_UNDONE}")" || rc=$?
  [[ ${rc} -ne 1 ]] || die "${REVIEW_CMD}: ${line}"
  # Any other failure leaves the repo unchecked, so nothing starts on it.
  [[ ${rc} -eq 0 ]] || die "${REVIEW_CMD}: the binary's _unreviewed record failed (exit ${rc}), so whether $2 is in $1's worktree's repo is unknown; ${REVIEW_UNDONE}: ${REVIEW_AGAIN}"
  at="$(git -C "${REVIEW_WT}" rev-parse HEAD)"
  if [[ "${at}" != "${REVIEW_HEAD}" ]]; then
    # A head GitHub made by merging the base in is the merge's to wait on, never the builder's to push.
    [[ -n "${3:-}" ]] || ! base_merged "$1" "${REVIEW_HEAD}" \
      || die "${REVIEW_CMD}: $1's worktree is at ${at}, not the PR's head ${REVIEW_HEAD}, which is GitHub's merge of the base into the PR (events.tsv's base-merged ${REVIEW_HEAD}); ${REVIEW_UNDONE}: the swarm.sh merge that made it waits on it and merges it, so start no review for it"
    if ! review_fast_forward "${at}"; then
      # A fast-forward over uncommitted work would lose it, so the refusal names that work.
      [[ -z "$(git -C "${REVIEW_WT}" status --porcelain)" ]] \
        || die "${REVIEW_CMD}: $1's worktree is at ${at}, not the PR's head ${REVIEW_HEAD}, and has uncommitted changes, so it was not fast-forwarded; ${REVIEW_UNDONE}: wait for its builder to commit and push, then ${REVIEW_AGAIN}"
      die "${REVIEW_CMD}: $1's worktree is at ${at}, not the PR's head ${REVIEW_HEAD}; ${REVIEW_UNDONE}: wait for its builder, then ${REVIEW_AGAIN}"
    fi
  fi
  # Uncommitted work means the builder is still at it: the head it will push is not this one.
  [[ -z "$(git -C "${REVIEW_WT}" status --porcelain)" ]] \
    || die "${REVIEW_CMD}: $1's worktree has uncommitted changes, so it is not the PR's head ${REVIEW_HEAD}; ${REVIEW_UNDONE}: wait for its builder to commit and push, then ${REVIEW_AGAIN}"
}

# review_own_pane <slug> — dies, as review-agent --recheck, unless this pane is review-<slug>'s, checked as
# review_next checks it for --next: no story named review-<slug> on the board, herdr answers and lists a
# review-<slug> this project started, and HERDR_PANE_ID is its pane.
review_own_pane() {
  local pane
  review_words "$1" recheck
  [[ ! -f "${BOARD}/stories/review-$1.md" ]] \
    || die "${REVIEW_CMD}: the board has a story named review-$1, whose builder's agent name would be the same; ${REVIEW_UNDONE}"
  pane="$(agent_field "$(agent_name "review-$1")" pane_id)"
  if [[ -z "${pane}" ]]; then
    # agent_field is empty too when herdr's list fails: that is no answer, not no review agent.
    herdr agent list >/dev/null 2>&1 \
      || die "${REVIEW_CMD}: herdr could not list its agents, so whether review-$1 runs is unknown; ${REVIEW_UNDONE}: ${REVIEW_AGAIN} once herdr answers"
    die "${REVIEW_CMD}: herdr lists no review-$1 this project started, so ${REVIEW_UNDONE}: start one with swarm.sh review-agent $1 <PR URL>"
  fi
  [[ "${HERDR_PANE_ID:-}" == "${pane}" ]] \
    || die "${REVIEW_CMD}: only review-$1, in its pane ${pane}, runs its wording recheck, not pane ${HERDR_PANE_ID:-(none: HERDR_PANE_ID is not set)}; ${REVIEW_UNDONE}"
}

# review_moved <slug> <PR URL> — for review_next: REVIEW_FROM is the head .swarm/reviews/<slug>.head
# records when gh reads the PR's head as another one, else empty (the same head, or no head on record).
# Dies, as review-agent --next, when gh cannot read the PR's head. Not for $(...): main logs its die's message.
review_moved() {
  local f="${PROJECT_DIR}/.swarm/reviews/$1.head" was head
  REVIEW_FROM=""
  { IFS= read -r was < "${f}"; } 2>/dev/null && [[ -n "${was}" ]] || return 0
  head="$(gh pr view "$2" --json headRefOid --jq .headRefOid 2>/dev/null)" || head=""
  [[ "${head}" =~ ^[0-9a-f]{40}$ ]] \
    || die "review-agent --next: could not read $2's head (gh pr view --json headRefOid), so whether it moved since this round started is unknown; no round was started: run swarm.sh review-agent --next $1 <PR URL> again"
  [[ "${head}" == "${was}" ]] || REVIEW_FROM="${was}"
}

# review_next <slug> <PR URL> — review-agent --next: the next review round of review-<slug>, run from its
# own pane, in the same session; it starts no agent. Once the worktree is at the PR's head with nothing
# uncommitted (review_at_head), the last findings file goes aside to <slug>.md.prev (so the conductor's
# wait ends only on this round's), the head goes in .swarm/reviews/<slug>.head, and it prints the round
# (review_round), that round's instruction (review_round_line) and its dropped-lines check on the new head
# against the story's base (dropped_lines_cmd, base_for). Refused, touching no file under
# .swarm/reviews, when that base cannot be told, from any other pane, when the board has a story named review-<slug>, when herdr lists no
# review-<slug> this project started (or cannot list its agents), when the round would be 1 (no findings
# round since the build started: a findings tell or step-up, or a --recheck refused with a full round due),
# when this build has no ok review-agent start (review-<slug> is an earlier build's), or while that round
# has started already (review_rounds): no findings round since, so its review would be lost. Two of those
# refusals, the round-1 one and the started-already one, give way in one case: once this build has an ok
# start and no findings round came since it (round == started), a PR head that moved from the one in <slug>.head (review_moved) is followed. The same round
# is printed again, naming both heads, with the same checks, files and lines as a next round, so the
# round count stays: main's review-agent:next line logs the same round, which review_rounds reads as
# the round already started. A follow whose head is back at the recorded one by review_at_head's read is
# refused, touching nothing. review_agent's refusal while review-<slug> is live stays for every other caller.
review_next() {
  local slug="$1" pr="$2" out pane round rounds started base lead
  [[ "${slug}" =~ ^[a-z0-9-]+$ ]] || die "review-agent --next: bad slug '${slug}' (swarm.sh review-agent --next <slug> <PR URL>)"
  [[ "${pr}" =~ ^https://[^[:space:]]+/pull/[0-9]+$ ]] || die "review-agent --next: '${pr}' is not a PR URL (swarm.sh review-agent --next <slug> <PR URL>)"
  [[ -f "${BOARD}/stories/${slug}.md" ]] || die "no story ${BOARD}/stories/${slug}.md"
  [[ ! -f "${BOARD}/stories/review-${slug}.md" ]] \
    || die "review-agent --next: the board has a story named review-${slug}, whose builder's agent name would be the same; no round was started"
  pane="$(agent_field "$(agent_name "review-${slug}")" pane_id)"
  if [[ -z "${pane}" ]]; then
    # agent_field is empty too when herdr's list fails: that is no answer, not no review agent.
    herdr agent list >/dev/null 2>&1 \
      || die "review-agent --next: herdr could not list its agents, so whether review-${slug} runs is unknown; no round was started: run swarm.sh review-agent --next ${slug} <PR URL> again once herdr answers, and start no new review agent"
    die "review-agent --next: herdr lists no review-${slug} this project started, so no round was started: start one with swarm.sh review-agent ${slug} <PR URL>"
  fi
  [[ "${HERDR_PANE_ID:-}" == "${pane}" ]] \
    || die "review-agent --next: only review-${slug}, in its pane ${pane}, runs its next round, not pane ${HERDR_PANE_ID:-(none: HERDR_PANE_ID is not set)}; no round was started"
  rounds="$(review_rounds "${slug}")"; round="${rounds% *}"; started="${rounds#* }"
  # A head pushed since this build's round started, with no findings sent since, is that round's to follow.
  REVIEW_FROM=""
  if [[ "${started}" -gt 0 && "${round}" -eq "${started}" ]]; then review_moved "${slug}" "${pr}"; fi
  if [[ -z "${REVIEW_FROM}" ]]; then
    # Round 1 is always a plain review-agent start: with no findings sent since the build started (a new
    # build's story event resets the count), there is no next round.
    [[ "${round}" -gt 1 ]] \
      || die "review-agent --next: no findings went to ${slug}'s builder since its build started, so there is no next round (round 1 is a plain review-agent start); no round was started"
    # A review-<slug> left from an earlier build has no start in this one: its next round is not this build's.
    [[ "${started}" -gt 0 ]] \
      || die "review-agent --next: no review-agent start of ${slug} is on record since its build started, so review-${slug} is from an earlier build; no round was started: close it, then start one with swarm.sh review-agent ${slug} <PR URL>"
    [[ "${started}" -lt "${round}" ]] \
      || die "review-agent --next: round ${round} of ${slug} has started already, and no findings went to its builder since; no round was started: send this round's findings with swarm.sh tell ${slug} findings <file> first, then run it again"
  fi
  review_at_head "${slug}" "${pr}" next
  # review_moved read the head once; a push back to the recorded head since leaves nothing to follow.
  [[ -z "${REVIEW_FROM}" || "${REVIEW_HEAD}" != "${REVIEW_FROM}" ]] \
    || die "review-agent --next: ${pr}'s head is back at ${REVIEW_FROM}, the head round ${round} of ${slug} started on, since --next first read it; no round was started: run swarm.sh review-agent --next ${slug} <PR URL> again"
  base="$(base_for "${REVIEW_SRC}")" \
    || die "review-agent --next: could not tell ${slug}'s base branch, which its dropped-lines check needs; no round was started: run swarm.sh review-agent --next ${slug} <PR URL> again"
  out="${PROJECT_DIR}/.swarm/reviews/${slug}.md"
  if [[ -f "${out}" ]]; then mv "${out}" "${out}.prev"; fi
  echo "${REVIEW_HEAD}" > "${out%.md}.head"
  # The brief pins the head of the round it started: this round's head replaces it there.
  lead="Review round ${round} of story ${slug}:"
  [[ -z "${REVIEW_FROM}" ]] \
    || lead="Review round ${round} of story ${slug} again: ${pr}'s head moved from ${REVIEW_FROM} to ${REVIEW_HEAD} with no findings sent since this round started, so the round stays ${round};"
  echo "${lead} review ${pr} at its new head ${REVIEW_HEAD}, as your brief says, but with ${REVIEW_HEAD} in place of every head the brief names: when the review is done, check that \`git rev-parse HEAD\` still prints ${REVIEW_HEAD}; write this round's findings to fix to ${out%.md}.round.md, and ${out} only on a pass or a stop, each afresh with \`head: ${REVIEW_HEAD}\` as its first line. If the worktree moved, write neither: follow the new head as your brief says, with the green step on it, then review-agent --next again."
  review_round_line "${round}"
  echo "This round's dropped-lines check: run \`$(dropped_lines_cmd "${pr}" "${REVIEW_HEAD}" "${base}")\` in the background and act on its exit as your brief's dropped-lines check says."
}

RECHECK_CI_SECONDS=60   # how long --recheck's read of the new head's CI may take (SWARM_RECHECK_CI_SECONDS)

# review_recheck <slug> <PR URL> <old head> <file:line>... — review-agent --recheck: the wording recheck,
# run by review-<slug> from its own pane (review_own_pane) once its builder has pushed a wording fix. <old head>
# is the head review-<slug> last reviewed, as .swarm/reviews/<slug>.head records it, with that round's
# findings to fix written to <slug>.round.md (review_pass on it), and each file:line a point its ## Findings
# name, every finding there naming one (recheck_named), its line as at <old head>. With the worktree at the PR's new head
# (review_at_head), it passes when `git diff <old head>..<new head>` rewrites each named line and nothing
# else (recheck_hunks) and the new head is green (ci_gate head with the PR's base, number and changed file
# count, as wait-pr reads it, so a workflow its pull_request runs with no run on the head is not finished;
# the count's read and ci_gate's each within RECHECK_CI_SECONDS). A pass writes
# the new head's findings file, a pass whose ## Handled by the review agent carries the round file's, any
# file there before kept as <slug>.md.prev, and .head; main logs
# it as review-agent:recheck <slug> ok, which counts no round (review_rounds). A refusal writes nothing
# under .swarm/reviews. One on the old head, its findings, the diff or a red head names --next, a full
# round, and counts as that round (review_rounds); one on CI still running or unread says to run --recheck
# again, and the rest say what to fix first.
review_recheck() {
  local slug="$1" pr="$2" old="$3" usage="swarm.sh review-agent --recheck <slug> <PR URL> <old head> <file:line>..."
  local out round handled repo why rc point base changed secs="${SWARM_RECHECK_CI_SECONDS:-${RECHECK_CI_SECONDS}}" full="a full round is due: swarm.sh review-agent --next $1 $2"
  [[ "${slug}" =~ ^[a-z0-9-]+$ ]] || die "review-agent --recheck: bad slug '${slug}' (${usage})"
  [[ "${pr}" =~ ^https://[^/[:space:]]+/([^/[:space:]]+/[^/[:space:]]+)/pull/[0-9]+$ ]] \
    || die "review-agent --recheck: '${pr}' is not a PR URL (${usage})"
  repo="${BASH_REMATCH[1]}"
  [[ "${old}" =~ ^[0-9a-f]{40}$ ]] || die "review-agent --recheck: '${old}' is not a full commit SHA (${usage})"
  shift 3
  [[ $# -gt 0 ]] || die "review-agent --recheck: no file:line point named (${usage})"
  for point in "$@"; do
    [[ "${point}" =~ ^[^[:space:]]+:[0-9]+$ ]] || die "review-agent --recheck: '${point}' is not a file:line point (${usage})"
  done
  [[ -f "${BOARD}/stories/${slug}.md" ]] || die "no story ${BOARD}/stories/${slug}.md"
  review_own_pane "${slug}"
  review_at_head "${slug}" "${pr}" recheck
  out="${PROJECT_DIR}/.swarm/reviews/${slug}.md"; round="${out%.md}.round.md"
  [[ "$(cat "${out%.md}.head" 2>/dev/null)" == "${old}" ]] \
    || die "review-agent --recheck: ${old} is not the head review-${slug} last reviewed (${out%.md}.head); nothing was written: ${full}"
  # .head is written as a round starts: the round on the old head must have written its findings to fix, or
  # there is no review to recheck.
  review_pass "${slug}" "${old}" "${round}" \
    || die "review-agent --recheck: ${round} holds no finished review of ${old} (its head: line and a ## Findings section); nothing was written: ${full}"
  why="$(recheck_named "${round}" "${REVIEW_WT}" "$@")" || die "review-agent --recheck: ${why}; nothing was written: ${full}"
  why="$(recheck_hunks "${REVIEW_WT}" "${old}" "${REVIEW_HEAD}" "$@")" \
    || die "review-agent --recheck: ${old:0:7}..${REVIEW_HEAD:0:7} ${why}; nothing was written: ${full}"
  # The base and file count, as wait-pr passes them: a workflow the PR's pull_request should start, with no
  # run on the head yet, is not finished, so one green check alone does not pass the head.
  why="$(within "${secs}" gh pr view "${pr}" --json baseRefName,changedFiles --jq '.baseRefName + " " + (.changedFiles | tostring)' </dev/null 2>/dev/null)" || why=""
  read -r base changed <<< "${why}"
  [[ "${base}" =~ ^[A-Za-z0-9._/-]+$ && "${changed}" =~ ^[0-9]+$ ]] \
    || die "review-agent --recheck: could not read ${pr}'s base branch and changed file count (gh pr view --json baseRefName,changedFiles) within ${secs}s, so the workflows its pull_request runs are unknown; nothing was written: ${REVIEW_AGAIN}"
  rc=0; why="$(within "${secs}" "$(gate_bin)" _ci-gate head "${repo}" "${REVIEW_HEAD}" "${base}" "${pr##*/}" "${changed}" </dev/null 2>&1)" || rc=$?
  why="${why//$'\n'/; }"   # ci_gate's "not waited on:" line joins the first
  case "${rc}" in
    0) ;;
    1) die "review-agent --recheck: the head ${REVIEW_HEAD:0:7} is not green: ${why}; nothing was written: ${full}" ;;
    2) die "review-agent --recheck: CI on ${REVIEW_HEAD:0:7} has not finished: ${why}; nothing was written: wait for it (swarm.sh wait-pr ${pr}), then ${REVIEW_AGAIN}" ;;
    *) die "review-agent --recheck: could not read CI on ${REVIEW_HEAD:0:7}: ${why:-no answer within ${secs}s}; nothing was written: ${REVIEW_AGAIN}" ;;
  esac
  # The round's declined and out-of-scope points, which the agent logged and rebutted before its nudge.
  handled="$(awk '/^## / { in_h = ($0 ~ /^## Handled by the review agent/); next }
    in_h && /[^[:space:]]/ && tolower($0) !~ /^[-* ]*none\.?$/' "${round}")"
  if [[ -n "${handled}" ]]; then handled="Carried from the round on ${old:0:7}, each logged and rebutted then:"$'\n'"${handled}"
  else handled="None."; fi
  if [[ -f "${out}" ]]; then mv "${out}" "${out}.prev"; fi
  printf '%s\n' "head: ${REVIEW_HEAD}" "" "## Findings" "" \
    "None: the wording recheck passed. ${old:0:7}..${REVIEW_HEAD:0:7} changes only the lines the last findings named, and the head is green." \
    "" "## Handled by the review agent" "" "${handled}" > "${out}"
  echo "${REVIEW_HEAD}" > "${out%.md}.head"
  echo "wording recheck passed: ${out} holds the findings for ${REVIEW_HEAD}"
}

# recheck_named <findings file> <worktree> <file:line>... — nothing when the file's ## Findings section names
# each point, every finding there (each non-blank line) cites one, and every file:line a finding cites is
# a given point; else why not, failing. A citation is a whole path (<worktree>/ dropped from it) and a
# line, with any lines listed or ranged after it (3-8, 3,8, 3/8, 3–8) or a bare :<line> later in the
# finding, which no single point matches; anything that reads as one (a time, say) refuses too, which only
# costs a full round. A pass's own findings cite no point, so no recheck follows one.
recheck_named() {
  awk -v pts="${*:3}" -v wt="$2/" -v f="$1" '
    BEGIN { n = split(pts, w, " "); for (i = 1; i <= n; i++) given[w[i]] = i }
    /^## / { in_f = ($0 ~ /^## Findings/); next }
    !in_f || $0 !~ /[^[:space:]]/ { next }
    {
      s = $0; while ((k = index(s, wt))) s = substr(s, 1, k - 1) substr(s, k + length(wt))
      hit = 0; rest = ""
      while (match(s, /[A-Za-z0-9_.\/-]+:[0-9]+(-[0-9]+)?/)) {
        c = substr(s, RSTART, RLENGTH); rest = rest substr(s, 1, RSTART - 1) " "; s = substr(s, RSTART + RLENGTH)
        # Lines listed or ranged right after it (3,8  3/8  3–8) are cited too, and no single point names them.
        t = s; more = ""
        if (match(t, /^[,\/][0-9]+/)) more = substr(t, 1, RLENGTH)
        else if (sub(/^(–|—)/, "", t) && match(t, /^[0-9]+/)) more = substr(s, 1, length(s) - length(t) + RLENGTH)
        s = substr(s, length(more) + 1)
        if (c in given) seen[given[c]] = hit = 1
        if ((!(c in given) || more != "") && miss == "") { miss = c more; missed = $0 }
      }
      # A bare :<line> left over (doc.md:3 (and :8)) cites a line of some file no point names.
      if (match(rest s, /:[0-9]+/) && miss == "") { miss = substr(rest s, RSTART, RLENGTH); missed = $0 }
      if (!hit && left == "") left = $0
    }
    END {
      for (i = 1; i <= n; i++) if (!seen[i]) { print w[i] " is no point the ## Findings of " f " name"; exit 1 }
      if (miss != "") { print "the ## Findings of " f " cite " miss ", which is no point given, so a pass would drop it: " missed; exit 1 }
      if (left != "") { print "the ## Findings of " f " hold a finding that names no point given, which a pass would drop: " left; exit 1 }
    }' "$1"
}

# recheck_hunks <worktree> <old> <new> <file:line>... — nothing when the diff from <old> to <new> rewrites
# each named line, as at <old>, and nothing else: every line a hunk removes or rewrites is named, and no hunk
# adds more lines than it removes; else why not, failing. A file it adds, deletes, renames, changes the
# mode of or that is binary has no named line, and an empty diff fails too.
recheck_hunks() {
  local wt="$1" old="$2" new="$3"; shift 3
  git -C "${wt}" -c core.quotePath=false diff -U0 --no-color --no-ext-diff --no-textconv --no-renames \
      --src-prefix=a/ --dst-prefix=b/ "${old}" "${new}" 2>/dev/null \
    | awk -v pts="$*" '
      function bad(m) { print m; failed = 1; exit 1 }
      # A file header past: the file must be named, with only line changes (---/+++, then hunks).
      function header_done() { if (st == "head" && !(file in want)) bad("changes " (file == "" ? name : file) ", which no file:line point names") }
      BEGIN {
        n = split(pts, w, " ")
        for (i = 1; i <= n; i++) { f = w[i]; sub(/:[0-9]+$/, "", f); l[i] = f ":" (substr(w[i], length(f) + 2) + 0); want[f] = want[f] " " (substr(w[i], length(f) + 2) + 0) " " }
      }
      st == "body" && /^[-+]/ { if (--rem == 0) st = "hunks"; next }
      /^\\/ && st != "head" { next }   # \ No newline at end of file, after the line it marks
      /^diff --git / { header_done(); st = "head"; file = ""; name = substr($0, 12); files++; next }
      st == "head" && /^--- / { if ($0 != "--- /dev/null") file = substr($0, 7); next }
      st == "head" && /^\+\+\+ / { if ($0 != "+++ /dev/null" && file != substr($0, 7)) file = ""; next }
      st == "head" && /^index / { next }
      /^@@ / {
        header_done(); st = "hunks"
        o = $2; sub(/^-/, "", o); c = split(o, a, ","); lo = a[1] + 0; cnt = (c > 1 ? a[2] + 0 : 1)
        nw = $3; sub(/^\+/, "", nw); c = split(nw, a, ","); nc = (c > 1 ? a[2] + 0 : 1); rem = cnt + nc
        # A wording fix rewrites lines; more lines than it removes is new text no one reviewed.
        if (nc > cnt) bad("adds " (nc - cnt) " line(s) to " file " at line " lo ", more than it removes")
        # Every old line the hunk changes must be named; git joins adjacent edits into one hunk.
        for (k = lo; k < lo + cnt; k++) { if (!index(want[file], " " k " ")) bad("changes " file " at line " k ", which no file:line point names"); changed[file ":" k] = 1 }
        if (rem > 0) st = "body"
        next
      }
      st == "head" { bad("changes more than lines of " name " (" $0 ")") }
      { bad("has a line recheck cannot read: " $0) }
      END {
        if (failed) exit 1
        header_done(); if (!files) { print "changes nothing"; exit 1 }
        for (i = 1; i <= n; i++) if (!(l[i] in changed)) { print "does not change " w[i] ", a named point"; exit 1 }
      }'
}

CAP_ROUND=2   # the review round from which the round cap holds findings back (review_round_line)

# review_round_line <round> — what review round <round> runs, for review_brief and review_next:
# its gates (the green step, the dropped-lines check and the PR body's codex loop, or with codex = off or
# builder_codex = off the review bot's comments), and no codex of the review agent's own on any round, since
# the builder ran it or codex is off for builders (review_brief). Then whether the
# round may run tests (review_verify): with full, round 1 may run the project's tests for the changed files
# and check the builder's mutation proofs, leaving the worktree clean; any other round, and every round
# with ci, trusts CI, its line naming which of the two it is. From round CAP_ROUND on,
# the round cap: only a regression the PR introduces or a line now false about the code goes to the
# builder, and the rest is declined as deferred, with no --because (the call is the review agent's).
# Before CAP_ROUND, demote_kinds (when set) does the same for the kinds it lists; from CAP_ROUND on the
# cap line covers them, so it prints no line of its own there.
review_round_line() {
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    local why="codex is off"
    [[ "${CODEX_OFF}" == "codex = off" ]] || why+=" for builders"
    echo "This is review round $1 of the story: its gates are the green step, the dropped-lines check and the review bot's comments, and you run no codex: ${why}."
  else
    echo "This is review round $1 of the story: its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it."
  fi
  local trust="trust CI for the tests; run no local test suite and no mutation run."
  if [[ "${CFG_review_verify:-ci}" != full ]]; then
    echo "Tests (review_verify = ci): ${trust}"
  elif [[ "$1" == 1 ]]; then
    echo "Tests (review_verify = full): on this round, round 1, you may run the project's tests for the
files the PR changes, as its AGENTS.md or Makefile selects them, never its whole suite, and check the
builder's mutation proofs: each FAIL line its PR body pastes names a test the diff adds or changes, and
any proof you run again breaks the fix in a copy of this worktree, never here. Leave this worktree as
you found it: delete any file the tests wrote, so \`git status --porcelain\` prints nothing at the
end-of-review check. Rounds 2 and later run no tests of their own."
  else
    echo "Tests (review_verify = full, round $1): from round 2 on, ${trust}"
  fi
  [[ "$1" -lt "${CAP_ROUND}" ]] || echo "Round cap (from round ${CAP_ROUND}): of the findings that are real and inside the story,
send the builder only a regression this PR introduces or a line now false about the code; this
replaces the rule that each of them is to fix. Decline the rest as deferred: rebut them in the PR with
the other declined ones, and log each with \`--declined deferred\` and no \`--because\`, since holding
it back is your call, not the builder's."
  [[ -z "${CFG_demote_kinds:-}" || "$1" -ge "${CAP_ROUND}" ]] || echo "Demoted kinds (demote_kinds = ${CFG_demote_kinds}):
of the findings that are real and inside the story, send the builder one of kinds ${CFG_demote_kinds//,/, }
only when it is a regression this PR introduces or a line now false about the code; this replaces the
rule that each of them is to fix. Decline the rest of those kinds as deferred: rebut them in the PR
with the other declined ones, and log each with \`--declined deferred\` and no \`--because\`, since
holding it back is your call, not the builder's."
}

# tab_pane <tab> <pane-name> — the last pane <tab>'s records (next_pane's, <tab> and <tab>-<n>) hold
# under <pane-name> that herdr still lists, or nothing.
tab_pane() {
  local live
  live=$(herdr pane list 2>/dev/null | json "' '.join(p['pane_id'] for p in d['result']['panes'])" 2>/dev/null) || return 0
  # A tab with no <tab>-<n> record is the usual case: cat's failure on the unmatched glob is no error.
  { cat "${STATE_DIR}/$1" "${STATE_DIR}/$1"-[0-9]* 2>/dev/null || true; } \
    | awk -v n="$2" -v live=" ${live} " 'NF == 2 && $2 == n && index(live, " " $1 " ") { p = $1 } END { if (p != "") print p }'
}

# stop_back [stop] — put back the stop note review_agent moved aside to <stop>.prev, unless <stop> is
# empty or a stop note is there again (the new agent's).
stop_back() { [[ -z "${1:-}" || -e "$1" || ! -f "$1.prev" ]] || mv "$1.prev" "$1"; }

# review_start_failed <slug> <moved> <err> [stop] [try] — after review_agent's start of review-<slug> failed with
# <err> (its stderr), the last findings file moved aside to <slug>.md.prev when <moved> is non-empty.
# Each time it dies, it first puts back the stop note review_agent moved aside to <stop>.prev, unless a
# stop note is at <stop> again (stop_back): no agent runs, so the last one's stop still stands.
# Returns, so review_agent records the head, only when the start was unclear and the agent runs: <err>
# says the brief may have gone out (deliver_prompt's sent or unread tries) and read_state calls it busy
# or waiting (herdr's working or blocked for codex), or idle with its session log showing the brief
# (a review agent sits idle while a background wait runs) and no expired login after it. The file stays
# aside. Dies otherwise. When the
# brief may have reached an agent that is not running, or herdr cannot list its agents, the file stays
# aside and the message says what to do. In any other case (herdr surely sent nothing, no pane, a
# session that is gone or that herdr has no status for), it closes the pane and logs its pane-closed
# line (close_pane; with no agent listed, the one its tab records for review-<slug>: tab_pane) and puts
# back the file this start moved, unless a findings file is there again (a quick agent's, which stays). That last
# die names the class and ends ` (try <try>)` when the start ran nothing (start_retryable), its pane
# is closed and no quick agent's file is there, which review_agent reads as a start to try again.
review_start_failed() {
  local name f="${PROJECT_DIR}/.swarm/reviews/$1.md" state=none pane unclear="" kept="" note="" back="" class retry="" left="" tab
  name="$(agent_name "review-$1")"; pane="$(agent_field "${name}" pane_id)"
  # agent_field is empty too when herdr's list fails: that is no answer, not no pane.
  if [[ -n "${pane}" ]]; then state="$(read_state "${name}")"
  elif ! herdr agent list >/dev/null 2>&1; then state=unlisted
  else
    # No agent in it (agent_not_found) is no pane: the one the start opened is in its tab's record.
    tab="$(fm "${BOARD}/stories/$1.md" epic)"; pane="$(tab_pane "${tab:-$1}" "review-$1")"
  fi
  [[ ! -f "${f}.prev" ]] || kept="; the last review is kept aside in ${f}.prev"
  ! start_unclear "$3" || unclear=yes
  # Idle is no sign of a brief that was not taken: its session log has the brief when it was. An
  # agent that took it and then stopped on an expired login is idle too, and runs nothing.
  if [[ "${unclear}:${state}" == yes:idle ]] \
    && session_took "${name}" 0 "$(awk 'NF { print; exit }' "${PROJECT_DIR}/.swarm/briefs/review-$1.md" 2>/dev/null)" logonly; then
    if login_expired "${name}"; then state=auth; else state=running; fi
  fi
  case "${unclear}:${state}" in
    yes:unlisted)
      stop_back "${4:-}"
      die "review-agent: review-$1's start was unclear and herdr could not list its agents, so its state is unknown${kept}; no head is on record. A conductor starts nothing; once herdr answers, the lead looks at it (herdr agent read ${name}) and, to review again, closes it and runs swarm.sh review-agent $1 <PR URL>" ;;
    yes:none|yes:gone|yes:herdr:) ;;   # nothing runs to have the brief
    yes:busy|yes:running|yes:waiting*|yes:herdr:working|yes:herdr:blocked)
      echo "review-agent: review-$1's start was unclear, but the agent is running${kept}: it has the PR, so a conductor starts nothing; the lead may wait for it with swarm.sh wait review-$1"
      return 0 ;;
    yes:auth)
      stop_back "${4:-}"
      die "review-agent: review-$1 took its brief and stopped on an expired login${kept}; no head is on record. A conductor starts nothing: only the user's /login clears it, and then the lead closes it (herdr pane close ${pane}) and runs swarm.sh review-agent $1 <PR URL>" ;;
    yes:*)
      stop_back "${4:-}"
      die "review-agent: review-$1's start was unclear: it reads ${state} and may have its brief${kept}; no head is on record. A conductor starts nothing; the lead looks at it (herdr agent read ${name}) and, to review again, closes it (herdr pane close ${pane}) and runs swarm.sh review-agent $1 <PR URL>" ;;
  esac
  if [[ -n "${pane}" ]]; then
    note=" (its pane ${pane} is closed)"; CLOSE_PANE_KEPT=""
    # Through close_pane, alone (its tab may hold the builder), so events.tsv has the pane's
    # pane-closed line; a pane no tab record has closes here, logged the same way.
    if ! close_pane "${pane}" "${name}" "" alone >/dev/null 2>&1; then
      if herdr pane close "${pane}" >/dev/null 2>&1; then pane_closed "${pane}" "${name}" "" "$1"; else CLOSE_PANE_KEPT=1; fi
    fi
    [[ -z "${CLOSE_PANE_KEPT}" ]] || { note=" (its pane ${pane} could not be closed: close it by hand)"; left=yes; }
  fi
  # A findings file there now is a quick agent's: it ran, so this start is not tried again. Nor is one
  # whose pane is left open, which may still hold the agent's name.
  if [[ -n "${5:-}" && -z "${left}" && ! -f "${f}" ]] && class="$(start_retryable "$3" "${state}")"; then retry="; it ran nothing: ${class} (try $5)"; fi
  if [[ -n "$2" && ! -f "${f}" ]]; then mv "${f}.prev" "${f}"; back="; ${f} is put back"; fi
  [[ ! -f "${f}.prev" ]] || back+="; the last review is kept aside in ${f}.prev"
  stop_back "${4:-}"
  die "review-agent: review-$1 did not start${note}${back}${retry}"
}

# BASE_MERGED_LINKS: how many base-merged or base-accepted heads review_pass follows back from a head to a reviewed one.
BASE_MERGED_LINKS=10

# review_pass <slug> <sha> [file] [links] — true when <slug>'s findings file (or <file>, as review_recheck's
# round file) is a pass on <sha>: its head: line is <sha>, and it has a ## Findings section and no head
# moved: line (review_rule's test). A head that merge made by merging the base into the PR (events.tsv's
# `base-merged <sha> from <head>`, base_merged_from), or that review --head took as adding only clean
# merges of the base to the head it named (`base-accepted <slug> <sha> from <head>`, base_accepted_from),
# passes when that head does, since its only new content is the base's; <links> counts the heads
# followed so far, BASE_MERGED_LINKS at most.
review_pass() {
  local f="${3:-${PROJECT_DIR}/.swarm/reviews/$1.md}" from
  if grep -qx "head: $2" "${f}" 2>/dev/null && grep -q '^## Findings' "${f}" && ! grep -q '^head moved:' "${f}"; then return 0; fi
  (( ${4:-0} < BASE_MERGED_LINKS )) || return 1
  from="$(base_merged_from "$1" "$2")"
  [[ -n "${from}" ]] || from="$(base_accepted_from "$1" "$2")"
  [[ -n "${from}" && "${from}" != "$2" ]] && review_pass "$1" "${from}" "${3:-}" $(( ${4:-0} + 1 ))
}

# review_on_head <slug> <sha> — true while <sha> has a review agent's review, for watch and next
# (queued_line): its findings file for <sha> is a pass, <sha> is a head merge made from a head that
# passed (review_pass), or, with no file for <sha> yet, a review agent
# started on it (.swarm/reviews/<slug>.head) and review-<slug> is still open in a pane this project
# opened. One that crashed, was closed or tidied, or that herdr cannot list, is no review.
review_on_head() {
  local f="${PROJECT_DIR}/.swarm/reviews/$1.md"
  if grep -qx "head: $2" "${f}" 2>/dev/null; then review_pass "$1" "$2"; return; fi
  # A head merge made from a reviewed head by merging the base in (review_pass) is reviewed too.
  if review_pass "$1" "$2"; then return 0; fi
  [[ "$(cat "${f%.md}.head" 2>/dev/null)" == "$2" && -n "$(agent_field "$(agent_name "review-$1")" pane_id)" ]]
}

# review_stack_note <slug> <base> — for a story stacked on parents (stacked_parents on: those merged
# in, not one stack_start left out), that their commits are in its diff against <base> but are not its
# own; nothing for any other story.
review_stack_note() {
  local parents b="" p
  parents="$(stacked_parents "$1" on)"; [[ -n "${parents}" ]] || return 0
  for p in ${parents//,/ }; do b+="${b:+, }origin/story/${p}"; done
  printf '\n%s\n' "This story is stacked on ${parents}: their branches (${b}) are in its diff against origin/$2, but their code is not this story's. Leave it out of everything you write: it is neither a finding nor out of scope."
}

# SCOPE_RULE: what a reviewer holds out of scope, in the review agent's brief and codex's story prompt
# (so the fallback reviewer's too), the same words in each.
SCOPE_RULE="A point that only a change to a file outside the touches can fix is out of scope, not a finding. A gap in the PR's own code is a finding, even where the touches and Done when do not name it."

# SECURITY_KINDS: the security pass's finding kinds, one per item of SECURITY_CHECKLIST, so that
# flow reviewers counts each apart. SECURITY_WORDS_RE: the words that put a story in the pass
# (security_story), matched case-blind; auth not followed by o, so author and authored stay out.
SECURITY_KINDS="security-secrets, security-auth, security-injection, security-privilege and security-fails-open"
SECURITY_WORDS_RE='credential|secret|token|identit|permission|auth($|[^o])|authori[sz]'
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
# secrets, auth, identity or permissions (SECURITY_WORDS_RE). The skeptic of commands/plan-epic.md asks
# the same questions of a risk: high story's plan.
security_story() {
  local scope
  [[ "$(fm "$1" risk)" == high ]] && return 0
  scope="$(fm "$1" touches; awk 'NR == 1 && $0 == "---" { f = 1; next } f { if ($0 == "---") f = 0; next } /^\*\*/ { exit } { print }' "$1")"
  grep -Eiq -- "${SECURITY_WORDS_RE}" <<< "${scope}"   # loose-match: ok SECURITY_WORDS_RE is a fixed regex
}

# DECISION_MAX_BYTES: the most of one marked line a review brief carries; a longer one is cut on a
# character boundary, with "…". DECISIONS_MAX_BYTES: the most all of them take together; a line past
# it is left out, and the brief says how many were and in which files they are.
DECISION_MAX_BYTES=1500
DECISIONS_MAX_BYTES=2000

# user_decisions <file>... — each line of the files that holds a `(user, <date>` mark, verbatim, as
# `- <path>:<line>: <text>` (the path relative to the project), while they fit in DECISIONS_MAX_BYTES. A mark inside a fenced block (a
# ``` line toggles it), an inline code span or the first file's (the story's) **Done when** section,
# which the brief already quotes, is not a decision; an epic's decisions sit in its Done when.
user_decisions() {
  LC_ALL=C awk -v max="${DECISION_MAX_BYTES}" -v all="${DECISIONS_MAX_BYTES}" -v story="$1" -v root="${PROJECT_DIR}/" '
    function rel(f) { return index(f, root) == 1 ? substr(f, length(root) + 1) : f }
    function marked(s) { gsub(/`[^`]*`/, "", s); return s ~ /\(user, [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]/ }
    FNR == 1 { fence = 0; dw = 0 }
    /^ *```/ { fence = !fence; next }
    fence { next }
    /^\*\*|^#/ { dw = FILENAME == story && index($0, "**Done when") == 1 }
    dw || !marked($0) { next }
    {
      d = $0
      if (length(d) > max) {
        # Back off while the byte after the cut is a UTF-8 continuation byte (10xxxxxx).
        for (n = max; n > 0 && substr(d, n + 1, 1) >= "\200" && substr(d, n + 1, 1) < "\300"; n--) ;
        d = substr(d, 1, n) "…"
      }
      d = (out == "" ? "" : "\n") "- " rel(FILENAME) ":" FNR ": " d
      if (length(out) + length(d) <= all) out = out d
      else { left++; if (!(FILENAME in named)) { named[FILENAME]; where = where (where == "" ? "" : ", ") rel(FILENAME) } }
    }
    END {
      if (out != "") print out
      if (left) printf "\n%d more decision%s left out of this brief (past %d bytes): read %s.\n", left, (left > 1 ? "s are" : " is"), all, where
    }' "$@"
}

# review_checklist [story file] — the checks the lead learned by hand, one line each, for the fallback
# reviewer's brief alone (a review agent reads no diff, so review_brief carries none); the generic ones
# live in rules.md (project_rules). With
# a story file, also the check on the user's decisions and each decision its story and its epic mark
# (user_decisions).
review_checklist() {
  local epic decisions files
  cat <<'EOF'
Hold the PR to these as well:
- An exception to the scope rule above: a comment, doc or error-text line the changed code no longer matches is a finding at its file:line, even when that file is outside the touches.
- Another exception to the scope rule: a PR that changes what a user runs, sees or must do and does not update README.md, AGENTS.md, docs/ or command text to match is a finding.
- Report it at the stale doc's file:line, or at the change when no doc covers it. Example: swarm-dev's env: line, which kept the old env allowlist in AGENTS.md and README.md after the code changed.
- For each wait, external call (gh, herdr, curl) and status the diff adds, name its timeout, its failure, what clears it and what a second concurrent run does; a missing answer is a finding.
EOF
  [[ -f "${1:-}" ]] || return 0
  # shellcheck disable=SC2016 # the backticks are for the reader
  echo '- A change that contradicts a decision marked `(user, <date>)` in the epic or story is a finding, even when it is stricter.'
  files=("$1"); epic="$(fm "$1" epic)"
  [[ -z "${epic}" || ! -f "${BOARD}/epics/${epic}.md" ]] || files+=("${BOARD}/epics/${epic}.md")
  decisions="$(user_decisions "${files[@]}")"
  [[ -z "${decisions}" ]] || printf '\n%s\n%s\n%s\n' "The user's decisions, from the story and its epic:" "${decisions}" \
    "Read each decision in full at that line (it may continue on the following lines or list items) before you judge the PR against it."
}

# story_conductor <slug> — the conductor a review agent of <slug> tells when it stops: its epic's, or the
# backlog conductor's for a story with no epic, but for a fix-main story the conductor that started its
# build (note_group: an epic's conductor builds one).
story_conductor() {
  local e; e="$(fm "${BOARD}/stories/$1.md" epic 2>/dev/null || true)"
  group_conductor "$(note_group "$1" "${e:--}")"
}

# follow_moved <slug> <PR URL> <swarm.sh> — how the review brief follows a PR head that moved under the
# round it is in (review_brief's three moved-head sites): the green step on the new head, then
# review-agent --next (review_next), which runs the same round on it, in the same session.
follow_moved() {
  printf '%s' "run the green step above on the new head, waiting with \`$3 wait-pr --head <that head, from git rev-parse HEAD> $2\`, then run \`$3 review-agent --next $1 $2\` and do the round it prints in this session, as following a moved head says above"
}

# review_handoff <slug> <PR URL> <findings file> <head> <swarm.sh> — the review brief's pass step. A round
# with nothing to fix writes its review file first: a wait on the agent ends on it, and once the PR
# merges, the merge's reconcile, run from this pane, retires the agent and removes its worktree, so a
# file written after would never come. It then closes the story's red runs (the binary's _red-runs,
# cmd/swarm/red_runs.go) before review can tell the conductor the story is done, so a red run left open
# is recorded before the conductor's report. The builder opened the PR as a draft, so the binary's
# _pr-ready (cmd/swarm/pr_ready.go) marks it ready for review next, when the review file passes the PR's
# head; a merge refused as not green just after, as a workflow that runs on ready_for_review started
# again on that head, waits on wait-pr and runs once more. Then it puts the story in review pinned to <head>, the head it
# reviewed (swarm.sh review --head, which refuses a moved head), and, under merge = agent or when
# swarm.sh grants names merge for the PR, merges that head, pinned with swarm.sh merge --head, which
# checks the PR is still at it; otherwise the review is the handoff to the user. A head review refuses
# as moved is followed in the same session (follow_moved), the pass moved aside to .prev first, so no
# review file stands while the agent follows (a wait on it, or review-agent's start, would read one as
# finished). A head merge
# refuses as moved (the story already in review) turns the file into a head moved: one and sends the
# conductor (story_conductor) a stop note naming it, on which it starts a new agent on the new head.
# A base merge merge cannot check (base merge unchecked:) has the agent move the pass aside and run
# review-agent --next at once, which fast-forwards a clean worktree (review_fast_forward), then the
# green step and the round. Only when --next refuses (uncommitted changes, or a worktree off the PR's
# line) does it nudge the builder to pull and follow the new head (follow_moved); a tell that cannot
# reach a builder goes in the conductor's stop note.
# A base merged in whose CI goes red or conflicts (base merged,
# red: or conflict:), or a moved base merge refuses on, has the agent nudge the builder (pull the branch
# first; a base to merge in comes with the binary's push line) and stop; its push is a new head, which the conductor gives a new agent the same way. Any other
# refusal or failure (a dequeue, an unconfirmed merge, a red or timed-out base after it) sends the
# conductor the same stop note a stop before a pass sends, so the PR keeps an owner. A held: refusal of
# merge's (the user merges the PR) writes no stop note, as the round passed: the agent tells the
# conductor review-<slug> passed on <head>: <that line>, from <findings file> with .held.md for .md, so
# it closes the builder, and wait --lead prints no stopped: line for it.
# <swarm.sh> is the brief's swarm.sh with SWARM_PROJECT, as every call in it.
review_handoff() {
  local merge next nudge="${3%.md}.nudge.md" stop="${3%.md}.stop.md" held="${3%.md}.held.md" cond aside
  cond="$(story_conductor "$1")"
  # The move of a refused pass, each path quoted for the shell as the brief's swarm.sh is: bare, a
  # project path with a space would split it, and the pass would stay to be read as a finished review.
  aside="$(printf 'mv %q %q' "$3" "$3.prev")"
  merge="when \`_pr-ready\` printed \`marked ready for review: $2 at <head>\` above, first run \`$5 wait-pr --head <that head> $2\` in the background and wait for it to exit: a workflow that runs when a PR is marked ready may have started again on it, and only exit 0 goes on to the merge, any other exit being one of the other refusals below. Then run \`$5 merge --head $4 $2\` in the background (Bash run_in_background) and wait for it to exit. When the base gained code since $4's CI ran, it first has GitHub merge the base into the PR's branch and waits up to $((MERGE_CI_SECONDS / 60)) minutes for that new head's CI, ${MERGE_BASE_ROUNDS} rounds at most; after the merge it waits up to $((MERGE_CI_SECONDS / 60)) minutes for CI on the base, then reconciles. It merges only that head, or the head it made by merging the base in, by the literal PR number with \`--match-head-commit\`, once every check on it has passed."
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${CFG_merge}" == agent ]]; then
    next="Then merge the PR: ${merge}"
  else
    next="Then run \`$5 grants $2\`. When a line it prints is \`merge\`, the agreed HLD over the PR grants merge: ${merge} When it exits 0 with no \`merge\` line, the review is the handoff: the PR waits on the user's merge, so merge nothing. When it prints a \`held:\` line, put that line in your reply: it is the reason the PR waits on the user's merge. When it fails, run it once more; a second failure hands the PR to the user too, and your reply says grants failed."
  fi
  cat <<EOF
A round with nothing to fix is a pass, of $4, the head on ${3}'s \`head:\` line. Write the review to
${3} first: a wait on you ends on it, and once the PR merges, the merge's reconcile retires you
and removes this worktree, so a file written after would never come. Next, before you hand the PR
on, run \`$5 _red-runs $1 $2\`. It closes each open red run of the story (a PR from a
\`story/$1-red\` branch, or one $2's body links on a line that says red run), with a comment naming
$2. A red run it cannot close, it records for the conductor's report and prints as \`not closed:\`:
put that line in your reply, and go on whatever it exits. It runs before review, since review can
tell the conductor its last story is done, and a record made after the conductor's report misses it.
Then hand the PR on. The builder opened it as a draft, which nobody can merge, so first run
\`$5 _pr-ready $1 $2\`. It marks the PR ready for review when ${3} is a pass of the PR's head and the PR
is a draft, and leaves a PR that is not a draft as it is. When it exits 5 (\`not marked ready:\`, as
the PR's head is not $4), go on: review below refuses that head as moved, or takes it as adding only
merges of the base to $4. When review takes it, run \`$5 _pr-ready $1 $2\` once more at once, as
review has recorded that head, and act on it as here. When it exits 1 (\`not
marked ready:\`, as ${3} is missing or no pass, the PR is not open, or a review bot's thread on it
is unresolved or its threads cannot be read), hand nothing on: send the
conductor the stop note, as for any other refusal below, naming that line, and stop. When it fails
(exit 3), run it once more; a second failure goes on too, and your reply says the PR is still a
draft. Then run \`$5 review $1 --head $4 $2\`,
which puts the story in review. ${next}
When review refuses because the PR's head is no longer $4 (a push since your review), that head has
had no review, and the story is not in review. First move your pass of $4 aside, with
\`${aside}\`, so no review file is there while you follow: a wait on you, or a review agent's
start, would read it as a finished review. Then write no review file for the new head yet, and
$(follow_moved "$1" "$2" "$5").
When merge refuses because the PR's head is no longer $4, review had already put the story in
review, and you do not review that head in this session. Write ${3} again with the Write tool,
holding two lines, \`head: $4\` and
\`head moved: <the head merge named>\`, then send the conductor the stop note, as below,
naming that \`head moved:\` line, and stop: the conductor starts a new review agent on the new head on
that note (the lead does when no conductor runs). Your reply's first line says \`$1 is in review on
<the new head>, which nobody reviewed\`.
When merge refuses with \`base merge unchecked:\`, GitHub merged the base into the PR's branch, but
merge could not check that new head, so it merged nothing. Move your pass of $4 aside with
\`${aside}\`, then run \`$5 review-agent --next $1 $2\` at once, with no nudge first: it
fast-forwards a clean worktree that is behind a head adding only merges, so it needs no builder open.
When it prints a round, run the green step above on the new head, waiting with \`$5 wait-pr --head
<that head, from git rev-parse HEAD> $2\`, and do that round in this session, as following a moved
head says above. Nudge the builder only when it refuses because the worktree has uncommitted changes
or is not at the PR's head: nudge it (${nudge}, then \`$5 tell $1 nudge ${nudge}\`) to pull its branch
(\`git pull --ff-only origin story/$1\`) and change nothing else, then review the new head in this
session: $(follow_moved "$1" "$2" "$5"). When that tell refuses with \`could not reach\`, no builder
is open to pull: send the conductor the stop note, as for any other refusal below, naming both
refusals, and stop. When --next refuses any other way, stop with what it printed, as above.
When merge prints \`base merged: <PR URL> is now ...\`, GitHub merged the base into the PR's branch:
that head needs no new review, and merge goes on to wait for its CI and merge it, so leave it running
until it exits. When it prints \`already merged:\`, the PR merged elsewhere while it waited,
and merge reconciled the board. When it refuses with \`base merged, red:\` or \`base merged, conflict:\`,
or with a line that ends \`merge origin/<base> in, push, and merge the new head\`, it merged nothing:
nudge the builder as the green step says (${nudge}, then \`$5 tell $1 nudge ${nudge}\`), naming the red
check or the base to merge in, re-run the tests and push, and telling it to pull its branch first
(\`git pull --ff-only origin story/$1\`): the PR's head may be GitHub's merge commit, which its
worktree does not have. Then send the conductor the stop note, as for any other refusal below,
naming that line, and stop: the head the builder pushes gets a new review agent from the conductor
once watch reports its checks finished. A nudge to merge the base in carries this line as it stands,
the base named in place of <base>: $(binary_run _stack-text push '<base>') When it refuses with a line that ends \`merge brings <base>
in itself, with no merge-in from the builder: run merge --head <sha> <PR URL> again\`, GitHub did not
merge the base in and nothing is known to conflict: nudge nobody, and run \`$5 merge --head <sha> $2\`,
with the <sha> it names, once more, in the background as before. A second such refusal is one of the
other refusals below. A \`base merged, head moved:\` refusal is a moved
head, as for merge's above. Any other \`base merged, <cause>:\` refusal is one of the other refusals below.
When merge refuses with \`the head <sha> is not green\` after \`_pr-ready\` marked the PR ready, a
workflow that runs when a PR is marked ready may have started again on the head \`_pr-ready\` named:
run \`$5 wait-pr --head <that head> $2\` in the background, and when it exits 0, run the merge once more. When it
refuses with \`marked ready for review:\` (the PR was still a draft, and merge marked it), run the
wait-pr command that line names, on the head it names (a head merge took as adding only merges of
the base), the same way, then the merge once more. Any other exit, or a second such refusal, is one
of the other refusals below.
When merge refuses with \`held:\`, the user merges the PR: the review is the handoff, and your round
ends as passed, so write no stop note (one reads as a review that stopped before a pass). Tell the
conductor, so it closes the builder: write ${held} with the Write tool holding one line,
\`review-$1 passed on $4: <that held: line>\`, and run \`$5 tell ${cond} note ${held}\`.
Once the last of these commands has exited, run nothing more in this worktree (a merge removes it):
reply with ${3}, what the last command printed, and the PR body's \`codex skipped: <why>\` line when
it has one, then stop. On any other refusal or failure (a merge \`dequeued\` or \`unconfirmed\`, CI on the base red
or timed out after the merge, a story held until its parents merge, a story with a PR you did not
review), first send the conductor the stop note, leaving ${3} as it is: after \`rm -f ${stop}\`, write
${stop} with the Write tool holding one line, \`review-$1 stopped on <the PR's head>: <the line that
command printed>\`, and run \`$5 tell ${cond} note ${stop}\`. Then reply the same way. When that tell
fails (no conductor runs for the story), your reply's first line says so: the lead takes it.
EOF
}

# codex_loop_gate <slug> <PR URL> <nudge file> — review_brief's last gate with codex on: the PR body
# records the builder's codex loop (a clean pass, `codex skipped:` or `reviewed by fallback`), or a nudge,
# no round, asks the builder to add it, and the agent stops when it is still missing. A last round whose
# findings are all ones CLEAN_ROUND clears is a clean pass; one that raised a new P1 or P2 is not, and its
# nudge asks the builder to fix or decline that finding and run codex again. It runs no codex
# and reads no diff, not even for a body that says `codex skipped:`, which it passes on to whoever merges.
codex_loop_gate() {
  local nudge="$3" sw
  sw="$(printf 'SWARM_PROJECT=%q %q' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh")"
  cat <<EOF
Then check the PR body, the round's last gate. The builder ran codex on the diff before it committed,
fixed or declined its findings until a run came back clean, and recorded that loop in the PR body, so
you run no codex of your own and never read the diff. Read the body with
\`gh pr view $2 --json body --jq .body\`. When that read fails, run it once more: a second failure
is no missing loop, so stop with \`stopped: could not read the PR body: <gh's last line>\`, as above.
It records the loop when it names a codex run that came back clean, a \`codex skipped: <why>\` line or
a \`reviewed by fallback <model>: <why>\` line.
${CLEAN_ROUND} So a body whose last round raised only findings it clears that way, each named with
why, records a clean run. One whose last round raised a new P1 or P2 records none.
When it has none of them, nudge the builder, which is no round: write ${nudge} as the green step says,
asking it to add its codex loop to the PR body with \`gh pr edit $2 --body-file <file>\` and to
change no code, run \`${sw} tell $1 nudge ${nudge}\`, and wait for it with
\`${sw} wait --stall --past <HEAD before the tell> $1\`, as above.
When the last round raised a new P1 or P2, the nudge asks instead that the builder fix it or decline
it with a reason, run codex again, and record the round that comes back clean. On \`pushed <sha>\`, the head
moved: $(follow_moved "$1" "$2" "${sw}"). Otherwise read the body again: with the loop there now, go
on. Send this nudge once in this session: when the body still records no loop after it, on that head
or one pushed since, stop with \`stopped: the PR body records no codex loop\`, as above.
A \`codex skipped: <why>\` line passes this gate too, though no codex reviewed the diff: you still do
not read it, and pass the line on instead, as your review's second line and in your reply, so whoever
merges sees it.
EOF
}

# review_brief <slug> <PR URL> <base> <findings file> <head> <round> — a review agent's brief: it never
# edits the code, the story's touches and Done when, the undecided-input stop (an input the PR body or a file
# it names leaves undecided, with no story it depends on to supply it, is no pass), the green step first (wait-pr, then triage of the PR's check-run notes
# and code-scanning alerts, each real one, red check or conflict sent to the builder as a
# nudge, GitHub's runner-migration notice none of them, and wait-pr again on the head it pushes; bounded at two nudges and two red heads, past which,
# or when the builder stops pushing, it writes a findings file with the red check as its one finding,
# sent to the builder as any finding), the dropped-lines check on the round's head (dropped_lines_rule), and
# the PR body check (codex_loop_gate): the body records the builder's codex loop (a clean pass, as CLEAN_ROUND counts one, `codex skipped:` or `reviewed
# by fallback`), or a nudge, no round, asks the builder to add it, and the agent stops when it is still missing.
# It runs no codex and reads no diff, not even for a body that says `codex skipped:`: the builder ran codex
# before it committed (story_brief), and a skip is passed on, in the review file and the reply, to whoever
# merges. With codex = off or builder_codex = off, the review bot's triage (the binary's _review-gate bot,
# internal/review's BotGate) takes that check's place: the bot's
# findings are fixed or declined as any finding, and no bot review of the head in codex_minutes is passed on
# as `no review bot review on <head>`, as a skip is. Whatever the codex setting, the gate ends with the PR's
# open review-bot threads (_review-gate threads, internal/review's ThreadsGate): each is a finding, the
# round passes only once none is open, and the agent resolves each it logs. The lead's checklist (review_checklist) is the fallback reviewer's alone. Then whether round 1 may run tests (review_verify, review_round_line), the guard's forms (guard_rule), and swarm-dev's rules (rules.md) then the project's. After each review it fixes or declines each finding
# (from round CAP_ROUND, the round cap, and before it for demote_kinds' kinds: only a regression or a line
# now false is to fix, the rest deferred), logs each
# with log-finding --round (finding_rule), and writes the absolute <findings file> (the agent's cwd is
# the worktree) under its head: line, with the declined and out-of-scope points apart: on a pass, just
# before review_handoff hands the PR on (review --head, then merge --head where it may) and ends it,
# since that file is read as a finished review of its head the moment it exists (review_pass,
# wait review-<slug>); with findings to fix, to the .round.md beside it, which it tells the builder (tell
# counts the round, and may step the build up or hold it) after waiting for it, then waits for its push,
# with wait --stall --past on the head the fix goes on, after a tell the worktree's HEAD just before it
# goes (or before a queued one's delivery check), so an earlier push is no fix. Every wait for a fix is
# one: after findings, a wording or green-step nudge, a queued tell's delivery (a delivery that stepped
# the build up too), the round file nudged to a stepped-up build, and --next's worktree refusal. It
# ends at once on `pushed <sha>` while the builder's turn may still run. The waits before a tell and
# before a queued tell's delivery check, and every wait on the builder that is not for a fix, stay
# plain turn waits, so a tell goes at once and lands on the head it is about. Then it runs the green step on the new head, then review-agent --next (review_next) and the round that prints,
# in the same session. Findings that are all wording go as a nudge instead, no round, and the head it pushes
# is checked with review-agent --recheck (review_recheck), whose pass writes <findings file>, then review_handoff; its
# refusal naming --next counts the round (review_rounds), and --next runs the full round. A stop before a
# pass (a wait that ends other than idle, a refused tell, no fix pushed) writes <findings file> with head:
# and stopped: lines and no ## Findings: no pass. Each stop, and each stop on a moved head (head moved:),
# sends the story's conductor (story_conductor) a stop note. A head that moves under a round (pushed past
# the start head before any findings, a worktree whose HEAD moved by the review's end, or review --head's
# refusal) is followed instead (follow_moved): the green step on it, then review-agent --next, in the
# same session; --next refused twice on one head for the worktree ends it with a head moved: stop. A
# worktree with uncommitted changes at the start head is no moved head, and the builder is still at
# work in it. What the gates found stands (they read GitHub and the PR's merges, never the worktree),
# but round 1's tests under review_verify = full, which the agent runs in the worktree, may have read
# those changes, so the agent drops what they found, waits for the builder and
# checks again: it reviews that head again, as the same round, when the worktree is clean at it,
# follows when HEAD moved, and stops with head moved: otherwise. Only merge's moved-head refusal, a
# step-up and those stops still write head moved:.
# Its swarm.sh calls name the project (SWARM_PROJECT), as finding_rule's.
review_brief() {
  local story="${BOARD}/stories/$1.md" rules cr sw nudge="${4%.md}.nudge.md" round="${4%.md}.round.md" stop="${4%.md}.stop.md" repo ladder="" stepped="" stepnote="" agent cond
  local fix="One that is real and inside the story is to fix: the builder fixes it, never you."
  cr="$(review_round_line "$6")"
  # The round's last gate, and the words for it where the brief names it: the PR body's codex loop, or
  # with codex = off or builder_codex = off the review bot (the binary's _review-gate bot), then, either
  # way, the PR's open review-bot threads (_review-gate threads). The second line of the review file follows it.
  local gate again="PR body check and the threads step" reread="read the PR body and the review-bot threads" botfixed="" second="when the PR body says codex was skipped, its second is that
\`codex skipped: <why>\` line."
  sw="$(printf 'SWARM_PROJECT=%q %q' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh")"
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    gate="$(binary_run _review-gate bot "$2" "$5" "${sw}" "${CODEX_OFF_FOR}" "${CODEX_OFF}")"; again="review bot step and the threads step"; reread="read the bots' comments and threads"
    second="when no bot review of $5 came in time, its second is
\`no review bot review on $5\`."
    botfixed=" Log a review bot's finding as fixed once the code it names, read at that head, no longer has what the bot raised."
  else
    gate="$(codex_loop_gate "$1" "$2" "${nudge}")"
  fi
  gate+=$'\n'"$(binary_run _review-gate threads "$2" "${sw}")"
  # From the round cap on, the round line above narrows what is to fix (review_round_line); before it,
  # demote_kinds narrows it for the kinds it lists.
  local defer="the round cap holds back (from
round ${CAP_ROUND})"
  if [[ "$6" -ge "${CAP_ROUND}" ]]; then
    fix="Under the round cap above, only a regression this PR introduces or a line now false about the
code is to fix: the builder fixes it, never you."
  elif [[ -n "${CFG_demote_kinds:-}" ]]; then
    fix="One that is real and inside the story is to fix, except one of the demoted kinds above, which is
to fix only as a regression this PR introduces or a line now false about the code: the builder fixes
it, never you."
  fi
  [[ -z "${CFG_demote_kinds:-}" ]] || defer+=" or, before that round, demote_kinds holds back (kinds ${CFG_demote_kinds//,/, })"
  # findings takes the story's repo by name; a story with no repo: is in the project's own.
  repo="$(fm "${story}" repo)"; [[ -n "${repo}" ]] || repo="$(basename "${PROJECT_DIR}")"
  agent="$(agent_name "$1")"   # the builder's herdr name, which herdr agent read takes
  cond="$(story_conductor "$1")"   # the conductor a stop is told to
  # Only with the ladder on does a wait-pr from this pane step the build up (review_red_scan), or a
  # wait --stall step up a stalled build.
  [[ -z "${CFG_escalate_ladder:-}" ]] || ladder="
  When it also prints \`stepped up: $1\`, the build's red heads handed it to the next model on the
  escalation ladder, and the head it waited on is gone: send no nudge; write ${4} with the Write tool
  holding two lines, \`head: <the head wait-pr waited on>\` and \`head moved: <that stepped up: line>\`,
  then stop. When it prints \`step-up failed: $1\` instead, the builder was closed and no new one runs,
  so no nudge can reach it: write ${4} with the Write tool holding \`head: <the head wait-pr waited
  on>\`, a \`## Findings\` heading with that \`step-up failed:\` line as its one item, and a
  \`## Handled by the review agent\` heading with \`none\`, then stop."
  # A stepped up: stop names no new head (the ladder's alone), so it sends no moved-head stop note.
  [[ -z "${CFG_escalate_ladder:-}" ]] || stepnote=", unless that line names a \`stepped up:\` build, whose head has not moved (the
new builder's push gets its review from watch)"
  [[ -z "${CFG_escalate_ladder:-}" ]] || stepped=" When it prints \`stepped up: $1\`, the stalled build went to
the next model on the escalation ladder, and when it prints \`stepping up: $1\`, another step-up or a
restart of it is running: in both cases, wait on it the same way. A build stepped up after this
round's findings were told has none of them in its handover brief (that brief pastes ${4}, which
holds no findings to fix): once the new builder is idle, send it ${round} as a nudge, which is no
round (write ${nudge} as below holding what ${round} holds, then \`${sw} tell $1 nudge ${nudge}\`),
and wait for its fix with \`${sw} wait --stall --past <HEAD before the tell> $1\`, as below."
  cat <<EOF
Review $2, the PR of story $1, at its head $5, in this worktree. Never edit, commit or push here:
the builder changes the code. Merge only as the pass step below says. The files you write are
${4}, ${round} and, to nudge the builder, ${nudge}.

$(guard_rule "\`${sw} wait --stall <slug>\`, for a fix \`${sw} wait --stall --past <sha> <slug>\`, \`${sw} wait-pr <PR URL>\` and, after the builder pushes, \`${sw} wait-pr --head <sha> <PR URL>\`")

The story touches: $(fm "${story}" touches)

Its **Done when:**
$(story_items "${story}" 'Done when')

Judge each finding against these touches and items. ${SCOPE_RULE}

Check the inputs the PR leaves open before any round passes. Read the PR body (\`gh pr view $2
--json body --jq .body\`) and each file its description names. This check reads that text, never
the diff. When it says a value or resource the change needs is undecided, left for the lead, or made
by nothing yet, find the story under ${BOARD}/stories/ that supplies it, and check that the \`depends_on:\` of ${story} names that story. When no story supplies
it, or $1 does not depend on the one that does, the PR does not pass, whatever else holds: stop with
\`stopped: <the input> is not supplied by any story $1 depends on\`, as below.
$(review_stack_note "$1" "$3")
To wait for the builder, run \`${sw} wait --stall $1\` in the background and wait for it to exit,
never a loop of your own. It prints \`idle\`, or \`done\` for a builder with no Claude session, once
the builder's turn has ended.${stepped} When it ends any other way (\`stalled:\`, \`stuck:\`, a timeout
or an error), stop with what it printed, as below: the builder is then the conductor's or the lead's
to act on.

A wait for a fix, at each place this brief names one, is that wait with \`--past <head>\` added,
<head> the full sha the fix goes on top of. After a tell, <head> is what \`git rev-parse HEAD\` prints
just before the tell goes, or, for a queued tell, just before you wait for its delivery, once the
builder's turn has ended: a push the builder made before it had the tell is no fix of it, and would
end the wait at once, while one it makes as the delivery lands must still end it. It ends every way the wait above does, and also exits 0
with \`pushed <sha>\` as soon as this worktree is clean at a new commit <sha> that is the PR's head,
while the builder's turn may still be running. On \`pushed <sha>\`, go on at once with <sha> as the
head the builder pushed, as this brief says for a pushed head: its turn need not have ended, and
read its pane (\`herdr agent read ${agent} --source recent-unwrapped\`) for any finding it declined.
On \`idle\` or \`done\`, go on as after the wait above. Every other wait on the builder is the plain
wait above. Before a tell it must be: a tell sent once the builder's turn has ended goes at once,
not queued, and the wait before a queued tell's delivery check must not end on a push, or the queued
tell would land on a head it was not about.

A tell to a busy builder is queued, not refused: it prints \`queued: ${agent} (busy); delivered when
its turn ends, so do not tell it again\` and exits 0, and its queue's check sends it once the
builder's turn has ended (a findings tell counts its round then, not before). After a queued tell,
wait for the builder as above, then for the delivery, with this one command in the background
(Bash run_in_background), waiting for it to exit, never a loop of your own:
\`for i in \$(seq 90); do ls ${PROJECT_DIR}/.swarm/tells/${agent}.findings* 2>/dev/null | grep -qv -e '\.sent\$' -e undelivered || break; [ -e ${PROJECT_DIR}/.swarm/tells/${agent}.findings.undelivered.md ] && break; sleep 10; done; ls ${PROJECT_DIR}/.swarm/tells/\`
(for a queued nudge, \`nudge\` in place of \`findings\`, in both places). The tell is
${PROJECT_DIR}/.swarm/tells/${agent}.<kind> while queued, then a \`.sending.<token>\` and a
\`.claimed.<token>\` mark of that name while on its way (the check looks once a minute). The
command ends once only its \`.sent\` mark is left, which means the builder has it; when
\`${agent}.<kind>.undelivered.md\` appears, which means the check dropped the tell, which
\`wait --lead\` tells the lead: stop with that, as below; or after 15 minutes with the marks still
there: a check that has not looked for 10 minutes counts as stopped, and \`wait --lead\` then hands
its tells to the lead: stop with \`stopped: the queued <kind> tell was not delivered in 15 minutes\`,
as below. Once only \`.sent\` is left, see what the
delivery did before you wait on the builder, since a delivery of findings that holds the story for
the lead or steps the build up leaves \`.sent\` too: when ${story} now has a \`held_for:\` line, stop
with \`held for the lead: <that line>\`, as below; when ${PROJECT_DIR}/.swarm/events.tsv gained an
\`escalate\` line for $1 since your tell whose outcome starts \`ok (findings-\`, the delivery stepped
the build up with the findings in its handover brief: tell it nothing, and wait for the new builder's
fix with \`${sw} wait --stall --past <HEAD before the delivery> $1\`, as above. Otherwise the builder has the tell: wait for its fix with
\`${sw} wait --stall --past <HEAD before the delivery> $1\`, as above.

${4} is read as a finished review of the head on its \`head:\` line the moment it exists, so write it
only when a round passes, or when you stop. To stop before a round passes, write ${4} with the Write
tool holding two lines, \`head: <the PR's head as you last saw it>\` and \`stopped: <why: what tell or
wait printed, or that no fix was pushed>\`. Then tell the conductor, which reads no review file: after
\`rm -f ${stop}\`, write ${stop} with the Write tool holding one line, \`review-$1 stopped on <that
head>: <the stopped: line's why>\`, and run \`${sw} tell ${cond} note ${stop}\`. Reply with the same,
and stop: with no \`## Findings\` heading it is no pass, and the conductor takes the story from there.
When that tell fails (no conductor runs for the story), your reply's first line says so: the lead
takes it.
When a wait or merge you run in the background is killed, or exits without any of the endings this
brief names for it, run the same command again once. If that run ends the same way too, stop with
\`stopped: <the command> ended twice with no answer: <what it printed last>\`, as above.
After a pass, that stop leaves the pass file as it is and sends only the stop note, as this brief
says for a merge that fails.
Never end your turn on a question or a list of choices: no one reads your pane, so a question waits
there for good. Where you would ask, decide by this brief, or stop as above.
A stop on a moved head, wherever this brief has you write ${4} with a
\`head moved:\` line, sends the conductor the same stop note once ${4} is written, its why that
\`head moved:\` line${stepnote}: watch's \`checks finished\` line for the new head may have come while you were
still in this session, when the conductor's start was refused, so the note is what starts its review.
A head that moves under a round you are in is followed in this session instead, at each place this
brief says to follow it. To follow a moved head, write no review file for the head you were on, run the
green step below on the new head, then \`review-agent --next\`, which prints this round again on
the new head (or the next round, when findings went out since), and do that round: its dropped-lines
check and ${again} again, then triage. When --next refuses because the worktree is not at the PR's
head or has uncommitted changes, the builder is still at work: wait for its fix with
\`${sw} wait --stall --past <the head the green step ran on> $1\`, as above, then follow again from
the green step. A second such refusal on the same head ends the follow: write ${4} with
the Write tool holding two lines, \`head: <the head you were on>\` and \`head moved: <that refusal
line>\`, then stop. When --next refuses any other way, stop with what it printed, as above.

Before you review, wait for the PR's checks to go green. Run \`${sw} wait-pr $2\` in the
background and wait for it to exit, never a loop of your own; it prints the head it waits on first.
- Exit 0: the head counts green only once you have triaged what \`${sw} findings ${repo} ${2##*/}\`
  prints: the notes on every check run, whatever its conclusion, and the PR's open code-scanning
  alerts. Nudge the builder with each real one. Rebut the rest with a reason in the PR
  (\`gh pr comment $2 --body '<the reason>'\`), unless a comment there already rebuts it: scanners
  often flag a name, not a value. Never dismiss an alert.
  GitHub's runner-migration notice (a runner image such as \`ubuntu-latest\` moving to a new
  version) is not about the PR and is not a finding: never nudge, rebut or log it.
- Exit 1 (a red check) or a conflict: nudge the builder, naming the red check or the base to merge in.${ladder}
- Its other exit 2s print why. On a timeout or no check runs, read the checks once (\`gh pr checks $2\`):
  nudge the builder when a workflow never started, else run wait-pr again. On a gh error, run it again.
To nudge the builder, first remove any earlier nudge file (\`rm -f ${nudge}\`: the Write tool refuses
to overwrite a file this session has not read), then write ${nudge} with the Write tool, naming what
to fix, and run \`${sw} tell $1 nudge ${nudge}\` (never findings, which count as a review round).
When tell prints \`queued:\`, the nudge goes when the builder's turn ends: do as above. After each
nudge, wait for the builder's fix with \`${sw} wait --stall --past <HEAD before the tell> $1\`,
as above, then wait for green again on the head it pushed. A wait on a
head the builder has just pushed is \`${sw} wait-pr --head <that head, from git rev-parse HEAD> $2\`:
right after a push GitHub can still report the old head, which the plain wait-pr would call green.
That HEAD is this worktree's commit, pushed or not: when wait-pr exits 2 with \`the PR's head is
<X>, not <sha>\`, the PR never got the head you named (a push that did not land): never wait on
<X> instead; nudge the builder naming both shas, so it pushes again, then wait for it and run
wait-pr --head again on its HEAD, which a push alone does not change. The green step runs once per
round: on the first head, then on the head the builder pushes after each findings tell. Each run is
bounded: at most two nudges, and at most two heads that wait-pr calls red. Write the not-green
file, which ends the green step, when the builder goes idle without a commit (\`git rev-parse HEAD\`
is still the head you waited on) after a nudge that asked for a fix (after one that asked for a
push, run wait-pr --head on that HEAD first, as above, and only a second miss ends the step), when
wait-pr ends the same way twice, when the second red head would need a nudge, or when the head
after your second nudge is not green. The not-green file is ${round}, written
with the Write tool after \`rm -f ${round}\`: \`head: <the head wait-pr waited on last>\`, then a
\`## Findings\` heading with one line for the builder, \`wait-pr: not green: <the red check, the
conflict, or what wait-pr printed last>\`, then a \`## Handled by the review agent\` heading with
\`none\`. Its one finding is to fix, from ci: send it to the builder as findings, as below, and log it as any finding
to fix. Once a head is green and
triaged with nothing to nudge, review it as below when it is $5. When the builder pushed past $5
before any findings or wording nudge went to it, that head has had no review:
$(follow_moved "$1" "$2" "${sw}"); once findings went to it, run
\`review-agent --next\` on the green head, and once a wording nudge did, \`review-agent --recheck\`
first, as below.

$(dropped_lines_rule "$2" "$5" "$3" "$4")

${gate}
${cr}

When the review is done, check that \`git rev-parse HEAD\` still prints $5 and \`git status --porcelain\`
prints nothing. If HEAD moved, the worktree moved under you, so this review is of a head the PR no
longer has: drop its findings, wait for the builder as above, and
$(follow_moved "$1" "$2" "${sw}").
If HEAD is still $5 but the worktree has uncommitted changes, the PR's head has not moved: the builder
is at work in it. The gates read GitHub and the PR's merges, never the worktree, so what they found
for $5 still holds. The tests this round's line may let you run read the worktree, so drop what they
found. Wait for the builder as above, then check again. If HEAD moved by then, follow it as just said.
If the worktree is clean at $5, review $5 again in this session, as the same round: ${reread}
again and run what this round's line has you run, then make this check again. Otherwise write ${4} with the Write tool holding two lines,
\`head: $5\` and \`head moved: <what changed>\`, then stop.

Otherwise, fix or decline each finding. ${fix} Decline the rest, each with its reason: nit for a nit, an edge case or a
low-value point, wrong for a mistaken one, out-of-scope for a point only a change to a file outside
the touches can fix, deferred for a real one inside the story that ${defer}, and, for a point declined in an earlier round, the reason it was declined with
then. Rebut the declined ones in the PR, in one comment:
\`gh pr comment $2 --body '<each declined finding and its reason>'\`. Log each declined one now, as
below; log each one to fix only once the builder has pushed, as below. A finding's round is $6 on
this first review, then the round \`review-agent --next\` prints.

Then write the review with the Write tool, in one go.
Its first line is \`head: $5\`; ${second} Under a \`## Findings\` heading,
one line per finding to fix: its reviewer (ci, or conductor for a dropped line), file:line, and the
finding; with
none, say so. Under a \`## Handled by the review agent\` heading, the same for each finding you
declined, with its reason, and for each point a reviewer raised that only a change to a file
outside the touches can fix, marked out of scope; with none, say so. Use no \`## Declined\` or
\`## Out of scope\` heading: you have logged and rebutted those already.

$(review_handoff "$1" "$2" "$4" "$5" "${sw}")

With findings to fix, write it to ${round} instead, after \`rm -f ${round}\` (the Write tool refuses
to overwrite a file this session has not read), and never to ${4}, which would end the round as a
finished review. When every finding to fix is wording (a comment, doc or error-text line that
misstates the code) and each cites the one file:line it rewrites, send them as a wording nudge in
place of the findings tell below: a nudge is no round, so the ladder does not move. Write ${nudge} as
above holding what ${round} holds, wait for the builder as above, run \`${sw} tell $1 nudge ${nudge}\`,
and from there go on as below for a findings tell, a \`queued:\` one included: once the nudge is
sent, wait for the fix with \`${sw} wait --stall --past <HEAD before the tell> $1\`, as above.
Otherwise wait before you tell, so the findings go at once and count their round now:
wait for the builder as above, then run \`${sw} tell $1 findings ${round}\`. When tell prints
\`queued:\` (the builder took a turn meanwhile), do as above, and tell it nothing more. When tell
says another step-up or a restart of it is running, wait the same way, then tell it again. When tell says the
build went to the next model (a step-up), that model has the findings in its handover brief: never
tell them again, and wait on it as below. When tell fails but says the findings count as delivered
or as a round, herdr sent them: never tell them as findings again. When it also says to read the
builder's pane, read it (\`herdr agent read ${agent} --source recent-unwrapped\`), and if they never
arrived, send them as a nudge, which is no round: write ${nudge} as above holding what ${round}
holds, and run \`${sw} tell $1 nudge ${nudge}\`. Then wait on it as below. When tell says $1 is held
for the lead, that its step-up failed partway, or refuses for any other reason, stop with what it
printed, as above. Once the findings are sent, wait for the fix with
\`${sw} wait --stall --past <HEAD before the tell> $1\`, as above. Then read the builder's reply
(\`herdr agent read ${agent} --source recent-unwrapped\`). When \`git rev-parse HEAD\`
is still the head you reviewed (no fix was committed), and the builder declined each finding you
sent with a reason you accept, the round passes on that head, as one with nothing to fix does: log
each as declined, with \`--because "<the builder's reason, one line>"\`, rebut them in the PR as above, in one comment with each finding and the builder's
reason, and do the pass step above on that head, its review listing them under
\`## Handled by the review agent\` with those reasons. When HEAD is still the same otherwise, stop with
\`no fix pushed: <the builder's reply, in one line>\`, as above. When HEAD moved, run the green step
above on it, with wait-pr --head as there: its first line names the head it waits on, so once it
has run on that head the PR has it (a push that did not land ends it with \`the PR's head is <X>,
not <sha>\`, as there). Log nothing before then: a fix in this worktree is not on the PR until the
push lands. With the PR at that head, log each finding you sent from the gates on it, never from its
diff: a red check or a conflict as fixed once the green step finds that head green, and a dropped line
as fixed once a later round's dropped-lines check no longer prints it, as that check says.${botfixed} Log one as
declined, with the reason that fits and \`--because "<the builder's reason, one line>"\`, when the
builder declined it with a reason you accept; rebut those in the PR as
above, in one comment with each finding and the builder's reason. One it did neither to, or
declined with a reason you do not accept, is not logged; the next round raises it again if it still
holds. Once that head is green and triaged with nothing to nudge, after a wording nudge run
\`${sw} review-agent --recheck $1 $2 <the head you reviewed> <each file:line ${round} cites>\`, each
path relative to the repo root (never under the worktree's path), which counts no round. When it prints \`wording recheck passed\`, it has written ${4}, a pass of the head it
names: do the pass step above from \`Then hand the PR on\`, with that head in place of $5. When it
says CI has not finished or to run it again, do that. When it refuses naming \`review-agent --next\`
(the diff changes more than those lines, say), a full round is due, and the refusal counts the
round the nudge did not. Then, or after a findings tell, run
\`${sw} review-agent --next $1 $2\` and do the round it prints (its gates again, and no codex):
review, check the head, triage, and send its findings as above, until a round passes or you stop.

$(finding_rule)
EOF
  rules="$(project_rules)"
  [[ -z "${rules}" ]] || printf '\n%s\n' "${rules}"
}

# stack_start <story> <repo-dir> <worktree> <parents> — a stacked story's worktree, on story/<slug> at
# the first parent's branch, with each other parent's branch merged in. A parent's branch is its open
# PR's head (the binary's _reader parent-branch: the newest open PR of those on story/<p> and in its
# prs: line), fetched from origin. When a parent has no open PR, its PRs cannot be told apart or its
# branch cannot be fetched, the story goes back to blocked (in BOARD_STATE_DIR, as unblock's) and
# nothing is made, after a line saying why. A parent whose merge conflicts is left out: the
# merge is aborted and the worktree stays on the parents merged so far; its code reaches the child
# through the base once its PR merges. Any other failed merge leaves no worktree or branch, and says
# what the parent was merged into and why (merge_clash). For the brief it sets STACK_PRS to every
# parent's PR URL, STACK_MERGED to the parents merged in (the first among them) and STACK_LEFT to a
# line per left-out parent (`<p>: conflicts with <q> in <files>`). STACK_ON is the stacked event's
# outcome, which it records: `ok (on <merged>)`, with `; left <p>: conflicts with <q> in <files>` per
# left-out parent before the `)` (stacked_parents reads both parts). .swarm/stack/<slug> is made to hold
# the branches of the parents merged in, and no earlier build's (`_stack-allow set`): the branches the
# guard lets the builder merge. A failed write says so on stderr and starts the build all the same.
stack_start() {
  local story="$1" src="$2" wt="$3" slug p pr br got why merged on files i q sign=() allow=() ps=() refs=()
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_sign_commits}" != true ]] || sign=(-S)
  slug="$(basename "${story}" .md)"; STACK_PRS=""; STACK_LEFT=""
  for p in $4; do
    # `<PR URL> <branch>` on its last line; on a failure, the reason on stderr, or nothing for no open PR.
    if ! got="$(binary_run _reader parent-branch "${src}" "${p}" 2>&1)"; then
      set_status "${story}" blocked
      got="${got##*$'\n'}"; got="${got#"swarm: _reader parent-branch: "}"
      [[ -n "${got}" ]] || die "${slug}: ${p} has no open PR on story/${p} (or git or gh cannot reach it), so ${slug} is blocked again and nothing was made"
      die "${slug}: ${got}; ${slug} is blocked again and nothing was made"
    fi
    got="${got##*$'\n'}"; pr="${got%% *}"; br="${got#* }"
    if ! git -C "${src}" fetch -q origin "+refs/heads/${br}:refs/remotes/origin/${br}" 2>/dev/null; then
      set_status "${story}" blocked
      die "${slug}: ${p}'s open PR ${pr} is on ${br}, which git cannot fetch from origin, so ${slug} is blocked again and nothing was made"
    fi
    STACK_PRS+="${STACK_PRS:+ }${pr}"; ps+=("${p}"); refs+=("origin/${br}")
  done
  # No upstream: a plain push must never reach the parent's branch.
  git -C "${src}" worktree add -q --no-track -b "story/${slug}" "${wt}" "${refs[0]}"
  merged="${refs[0]}"; on="${ps[0]}"; allow=("${refs[0]#origin/}")
  for ((i = 1; i < ${#ps[@]}; i++)); do
    p="${ps[i]}"
    if why="$(git -C "${wt}" merge -q --no-edit ${sign[@]+"${sign[@]}"} "${refs[i]}" 2>&1)"; then
      merged+=" ${refs[i]}"; on+=" ${p}"; allow+=("${refs[i]#origin/}"); continue
    fi
    why="$(merge_clash "${wt}" "${refs[i]}" "${merged}" "${why##*$'\n'}")"
    # A conflict (files git left unmerged, as merge_clash read them, and a merge to abort): leave p out
    # and go on. merge_clash's line is then `<p's ref> and <q's ref> conflict in <files>`, and q is the
    # parent whose ref that is.
    files="$(git -C "${wt}" diff --name-only --diff-filter=U)"
    if [[ -n "${files}" ]] && git -C "${wt}" merge --abort 2>/dev/null; then
      why="${why#"${refs[i]} and "}"; why="${why%% conflict in *}"
      for ((q = 0; q < i; q++)); do [[ "${refs[q]}" != "${why}" ]] || { why="${ps[q]}"; break; }; done
      STACK_LEFT+="${STACK_LEFT:+$'\n'}${p}: conflicts with ${why} in ${files//$'\n'/, }"
      continue
    fi
    git -C "${src}" worktree remove --force "${wt}"; git -C "${src}" branch -q -D "story/${slug}"
    die "${slug}: ${why}; no worktree or branch was made"
  done
  STACK_MERGED="${on}"; STACK_ON="ok (on ${on}${STACK_LEFT:+; left ${STACK_LEFT//$'\n'/; left }})"
  record_event stacked "${slug}" "${STACK_ON}"
  # The guard (hooks/merge-guard.sh) lets the builder merge the branches its Stacked line may name: those
  # of the parents merged in, never one left out. In a subshell, so a binary that cannot run fails only this.
  # set, not add: an earlier build's record named parents this start may have left out.
  why="$( (binary_run _stack-allow set "${slug}" "${allow[@]}") 2>&1)" \
    || echo "${slug}: could not record ${on} in .swarm/stack/${slug} (${why##*$'\n'}), so the guard refuses a merge of their branches that its Stacked line names" >&2
}

# stack_brief <base> — build_story's stacked lines for the brief, from stack_start's STACK_MERGED,
# STACK_LEFT and STACK_PRS: the branches it starts on, a line per left-out parent saying its code
# arrives through <base> once its PR merges, and to open the PR against <base> with Merge after every
# parent's PR.
stack_brief() {
  local l
  printf '%s\n' "This story is stacked: your branch starts on the branches of ${STACK_MERGED}, whose PRs are still open."
  while IFS= read -r l; do
    [[ -z "${l}" ]] || printf '%s\n' "${l%%:*} is left out, as its branch${l#*:}: its code is not in yours. It reaches your branch through \`$1\` once its PR merges, when \`swarm.sh status\` says to merge \`origin/$1\` in."
  done <<< "${STACK_LEFT}"
  printf '%s\n' "Open your PR against \`$1\` all the same, with \`Merge after ${STACK_PRS}\` in its body."
}

# merge_clash <worktree> <ref> <merged refs> <git's last line> — why merging <ref> failed in
# <worktree>: the first of <merged refs> that changes a file the merge left unmerged, and those files;
# with none unmerged, what it was merged into and git's line.
merge_clash() {
  local r files other=""
  files="$(git -C "$1" diff --name-only --diff-filter=U)"
  [[ -n "${files}" ]] || { echo "cannot merge $2 into ${3// / + } (${4})"; return; }
  for r in $3; do
    # A here-string, not a pipe: grep -q can exit first, and pipefail would read that as no match.
    if grep -qFx -f <(printf '%s\n' "${files}") <<< "$(git -C "$1" diff --name-only "$(git -C "$1" merge-base "${r}" "$2")" "${r}")"; then
      other="${r}"; break
    fi
  done
  echo "$2 and ${other:-${3%% *}} conflict in ${files//$'\n'/, }"
}

# touches_overlap <slug> [strict] [skip] — warn on stderr for each story of another epic (no epic counts as
# another) that is open, in review, held (held_by:, its PR open) or with its builder open, and whose
# touches overlap <slug>'s, but for the story [skip], which <slug> stacks on (clash_parent); with
# strict, die naming it. builder_state runs only for overlapping ready stories (touches_rows finds
# them; no other status can have a builder). When it is unknown, or touches_rows fails, strict
# refuses and plain mode warns that it cannot tell.
touches_overlap() {
  local slug="$1" strict="${2:-}" skip="${3:-}" rows other epic status entry state msg
  if ! rows="$(touches_rows "${slug}")"; then
    msg="cannot read the board's touches, so cannot tell whether another epic's open story overlaps ${slug}; retry ${slug} once they can be read"
    [[ -z "${strict}" ]] || die "${slug}: ${msg}"
    echo "warning: ${msg}" >&2; return 0
  fi
  while IFS=$'\t' read -r other epic status entry; do
    [[ -z "${skip}" || "${other}" != "${skip}" ]] || continue
    case "${status}" in
      review|held) state=open ;;
      ready) state="$(builder_state "${other}" </dev/null)" ;;
      *) continue ;;
    esac
    case "${state}" in
      open) msg="${other} (epic ${epic}) is open and touches ${entry}; start ${slug} after it merges"
            # Its merge waits on the user (money_walk), maybe for days.
            [[ -z "$(money_walk "${other}")" ]] || msg+=" (costs money)" ;;
      unknown) msg="cannot tell whether the builder of ${other} (epic ${epic}), which touches ${entry}, is open (herdr cannot list its agents); retry ${slug}" ;;
      *) continue ;;
    esac
    [[ -z "${strict}" ]] || die "${slug}: ${msg}"
    echo "warning: ${msg}" >&2
  done <<< "${rows}"
}

# touches_rows <slug> — a line per story of another epic (no epic counts as another) whose touches
# clash with <slug>'s: slug, epic (none for no epic), status (held for a story with held_by:; both read
# from its state file first; - for none) and its clashing entries. <slug>'s depends_on parents, and the
# stories that name <slug> in theirs, are left out: a stacked story starts on its parents' branches. The
# binary's _touches-rows entry reads the board (cmd/swarm/touches_rows.go); internal/touchesrows' Rows,
# Entries and Overlap give the rules: how touches are split, when two entries clash, and that a list
# file never does. It fails, printing no row, when it cannot read the board or <slug> has no story.
touches_rows() { binary_run _touches-rows "$1"; }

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
# close that cause takes. The causes are close_agent's; reading them is the goal spike's.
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

# herdr_workspaces — herdr's workspaces, one "<id>\t<label>\t<cwd>\t<others>" line each. A workspace has no cwd
# of its own in herdr, so it is the cwd of its first pane in herdr's pane list: the conductor's, a
# review agent's, a lead agent's or the pane at PROJECT_DIR next_pane keeps ahead of a lead agent's
# outside the project, or, while new, the placeholder's epic_workspace made it with. A pane in a story
# worktree of this project's repo (<project>-wt/<slug>) counts as the project's, so a workspace whose
# conductor pane has gone is still its own; one in any other story worktree (<repo>-wt/<slug>, whose
# project it does not say) is skipped. With no pane left, empty. <others> is 1 when any pane not
# skipped is in a dir other than the project's (another project's), else 0. Fails when herdr gives no
# workspace list, or no pane list while it has a workspace.
herdr_workspaces() {
  local ws panes='{"result":{"panes":[]}}'
  ws="$(herdr workspace list 2>/dev/null)" || return 1
  if [[ "$(json "len(d['result']['workspaces'])" <<< "${ws}")" != 0 ]]; then
    panes="$(herdr pane list 2>/dev/null)" || return 1
  fi
  # The two lists go on stdin with a NUL between them, never as variables: Linux refuses one past
  # 131,072 bytes, and this runs before every command.
  python3 -I -c '
import json, os, sys
ws, panes = sys.stdin.buffer.read().decode("utf-8", "surrogateescape").split("\0")
cwd, others = {}, set()
for p in json.loads(panes)["result"]["panes"]:
    d = (p.get("cwd") or "").rstrip("/"); parent = os.path.dirname(d)
    if parent == sys.argv[1] + "-wt":
        d = sys.argv[1]
    elif d != sys.argv[1] and parent.endswith("-wt"):
        continue
    if d:
        w = p.get("workspace_id") or p.get("pane_id", "").split(":")[0]
        cwd.setdefault(w, d)
        if d != sys.argv[1]:
            others.add(w)
for w in json.loads(ws)["result"]["workspaces"]:
    i = w["workspace_id"]
    print("%s\t%s\t%s\t%d" % (i, w.get("label") or "", cwd.get(i, ""), i in others))' "${PROJECT_DIR}" \
    < <(printf '%s\0%s' "${ws}" "${panes}")
}

# project_label [<herdr_workspaces lines>] — this project's part of its workspace labels: its dir's
# name, with -<path_hash> after it only when herdr has a workspace labelled `<that name> · ...` whose
# cwd is another dir (/a/app's is app, then /b/app's is app-<hash>). It returns 1, printing nothing, when
# herdr gives no list or the hash it needs cannot be worked out.
project_label() {
  local base list="${1-}" h
  base="$(basename "${PROJECT_DIR}")"
  [[ $# -gt 0 ]] || list="$(herdr_workspaces)" || return 1
  if P="${base}${WORKSPACE_SEP}" D="${PROJECT_DIR}" awk -F'\t' 'index($2, ENVIRON["P"]) == 1 && $3 != "" && $3 != ENVIRON["D"] { f = 1 } END { exit !f }' <<< "${list}"; then
    h="$(path_hash)" || return 1
    printf '%s-%s' "${base}" "${h}"
  else
    printf '%s' "${base}"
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
# gives no list or no new workspace, or the project's path hash cannot be worked out.
epic_workspace() {
  local label="$1" list base own h want ws tab no_hash
  list="$(herdr_workspaces)" || { echo "conduct: herdr gave no workspace or pane list, so the workspace for ${label} could not be found"; return 1; }
  base="$(basename "${PROJECT_DIR}")"
  # With the list given, project_label fails only on the hash.
  no_hash="conduct: the binary could not work out this project's path hash, so the workspace for ${label} could not be found"
  h="$(path_hash)" || { echo "${no_hash}"; return 1; }
  own="$(project_label "${list}")" || { echo "${no_hash}"; return 1; }
  own+="${WORKSPACE_SEP}${label}"
  for want in "${own}" "${base}${WORKSPACE_SEP}${label}" "${base}-${h}${WORKSPACE_SEP}${label}" "${label}"; do
    ws="$(W="${want}" D="${PROJECT_DIR}" B="${label}" awk -F'\t' '$2 == ENVIRON["W"] && $3 == ENVIRON["D"] && ($2 != ENVIRON["B"] || $4 == 0) { print $1; exit }' <<< "${list}")"
    [[ -z "${ws}" ]] || { printf '%s\t%s\t\n' "${ws}" "${want}"; return; }
  done
  read -r ws tab <<< "$(herdr workspace create --label "${own}" --cwd "${PROJECT_DIR}" --no-focus \
    | json "d['result']['workspace']['workspace_id']+' '+d['result']['tab']['tab_id']")"
  [[ -n "${ws}" ]] || { echo "conduct: herdr could not create the workspace ${own}"; return 1; }
  printf '%s\t%s\t%s\n' "${ws}" "${own}" "${tab}"
}

# path_hash — 6 hex characters of a checksum of the project's path, which tell two dirs of one name apart,
# and no newline. The binary's _path-hash works them out (internal/pathhash, POSIX cksum's CRC mod 2^24),
# as the binary's own backlog conductor name and its swarms entry do. A failed run prints nothing and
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
start_conductor() {
  local epic="$1" epic_file="${BOARD}/epics/$1.md" label prompt ws wslabel placeholder out inbox err names tab name report why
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
    # Its workspace would be the lead's own agents' (next_pane's lead_agents_workspace).
    [[ "${label}" != "${LEAD_AGENTS_LABEL}" ]] \
      || die "conduct: ${epic} would take the lead's agents' workspace, <project>${WORKSPACE_SEP}${LEAD_AGENTS_LABEL}; rename the epic, or its parent:"
  fi
  # Before the brief, the old report's removal and the workspace, so a refusal changes nothing.
  if why="$(merge_rule_stop)"; then die "${why}"; fi
  require_claude
  if [[ "$1" == --backlog ]]; then names="$(epic_env "")"; else names="$(epic_env "${epic}")"; fi || die "${names}"
  name="$(conductor_name "${epic}")"; free_agent_name "${name}"   # a name held elsewhere leaves the report be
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
  inbox="$(conductor_inbox "${name}")"; rm -f "${inbox}.md" "${inbox}.reading.md" "${inbox}.woke" "${inbox}.later" "${inbox}.upgrade"   # a stale .lock note_lock clears itself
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
