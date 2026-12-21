# shellcheck shell=bash
# diff_fixtures_review_rounds.sh — tests/diff_run.sh's fixtures for the review round,
# `swarm.sh _review-round <slug>`: review_round (bin/lib/build.sh's review_rounds), one more than the
# findings rounds of a story's build since its last build start. Each fixture writes events.tsv for a few
# slugs, one per case of one of review_rounds' rules, and runs _review-round on each in turn, so its stdout
# is one round per slug. It reads events.tsv alone and makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets. diff_empty_project is tests/diff_fixtures_cmds.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# rr_project <slug>... — diff_empty_project's project, with events.tsv from rr_line, and the command that
# runs the tree's swarm.sh _review-round on each <slug>.
rr_project() {
  diff_empty_project
  # swarm.sh and the command lead the inner bash's words, as diff_run.sh's missing-command skip reads them,
  # so a stage run from a tag with no _review-round skips the fixture.
  # shellcheck disable=SC2016 # the inner bash expands $1, $2 and $s
  FX_CMD=(bash -c 'sw="$1" cmd="$2"; shift 2; for s in "$@"; do bash "${sw}" "${cmd}" "${s}" || echo "exit $?"; done' _ \
    "${TREE}/bin/swarm.sh" _review-round "$@")
}

# rr_line <slug> <command> <outcome>... — append one events.tsv line of <slug> per <command> <outcome> pair.
rr_line() {
  local s="$1"; shift
  while [[ $# -ge 2 ]]; do
    printf '2026-12-01T09:00:00Z\t%s\t%s\tw:1\t%s\n' "$1" "${s}" "$2" >> "${ROOT}/proj/.swarm/events.tsv"
    shift 2
  done
}

# RR_TWO: a build start and two ok findings tells, round 3.
RR_TWO=(story ok tell:findings ok tell:findings ok)
# RR_KEPT: keep_build's kept line, then that close's own line.
RR_KEPT=(kept "ok (https://github.com/o/proj/pull/9)" close:stalled ok)

# A story start after a kept close keeps the count (a 3); one with no kept line (b) starts it again; a
# kept line whose close line has not come yet (c) keeps it too.
fx_review_round_kept() {
  rr_project a b c
  rr_line a "${RR_TWO[@]}" "${RR_KEPT[@]}" story ok tell:findings ok
  rr_line b "${RR_TWO[@]}" close ok story ok
  rr_line c "${RR_TWO[@]}" kept "ok (https://github.com/o/proj/pull/9)" story ok
}

# After a kept close, a later ok close (a), reset (b) or drop (c) line starts the count again at the next
# story start; a close that failed (d) does not.
fx_review_round_reset() {
  rr_project a b c d
  rr_line a "${RR_TWO[@]}" "${RR_KEPT[@]}" close ok story ok
  rr_line b "${RR_TWO[@]}" "${RR_KEPT[@]}" reset "ok (re-scoped)" story ok
  rr_line c "${RR_TWO[@]}" "${RR_KEPT[@]}" drop ok story ok
  rr_line d "${RR_TWO[@]}" "${RR_KEPT[@]}" close "failed (herdr could not close the pane)" story ok
}

# After a kept close, a reconcile that reopened the story (its PR closed unmerged) starts the count again
# (a); a reconcile with another outcome (b) does not.
fx_review_round_reopened() {
  rr_project a b
  rr_line a "${RR_TWO[@]}" "${RR_KEPT[@]}" reconcile "ok (reopened)" story ok
  rr_line b "${RR_TWO[@]}" "${RR_KEPT[@]}" reconcile "ok (done)" story ok
}

# The tells a round counts: an ok tell or findings tell, and one herdr sent the brief to though its reply
# failed; not a failed one, nor a nudge, and none before the last story start.
fx_review_round_tells() {
  rr_project a b
  rr_line a tell:findings ok story ok tell ok tell:findings ok \
    tell:findings "failed (herdr sent it the brief, and no turn started)" \
    tell:findings "failed (no such agent)" tell:nudge ok
  rr_line b story ok tell:findings "failed (herdr sent it the brief, and no turn started)"
}

# A findings step-up counts as a round (a); a step-up on another trigger, or one that failed, does not (b).
fx_review_round_stepup() {
  rr_project a b
  rr_line a story ok tell:findings ok escalate "ok (findings-2: sonnet -> opus)"
  rr_line b story ok escalate "ok (stalled: sonnet -> opus)" escalate "failed (findings-2: sonnet -> opus)"
}

# A wording recheck refused with a full round due counts as the round once per review start: the second
# refusal in one round (a) counts nothing, a refusal after --next (a again) counts once more, one before
# any review start (b) counts nothing, and an ok recheck or one refused for another reason (c) counts none.
fx_review_round_recheck() {
  local full="failed (the diff changes more than those lines: a full round is due: swarm.sh review-agent --next s https://github.com/o/proj/pull/9)"
  rr_project a b c
  rr_line a story ok review-agent ok review-agent:recheck "${full}" review-agent:recheck "${full}" \
    review-agent:next ok review-agent:recheck "${full}"
  rr_line b story ok review-agent:recheck "${full}"
  rr_line c story ok review-agent ok review-agent:recheck ok review-agent:recheck "failed (CI is still running)"
}

# Outcomes with a key=value tail (append_event's " ~~ " fields): the tail never counts as the outcome, so
# an ok story, tell and kept line still count (a), and a tail that says ok after a failed tell does not (b).
fx_review_round_tail() {
  rr_project a b
  rr_line a "story" "ok ~~ model=sonnet version=0.48.5" tell:findings "ok ~~ round=1" \
    "${RR_KEPT[@]}" story "ok ~~ model=opus" tell:findings "ok ~~ round=2 version=0.48.5"
  rr_line b story ok tell:findings "failed (no such agent) ~~ note=ok"
}
