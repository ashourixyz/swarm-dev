# shellcheck shell=bash
# diff_fixtures_review_rounds.sh — tests/speed_run.sh's fixtures for the review round,
# `swarm.sh _review-round <slug>`: one more than the findings rounds of a story's build since its last
# build start. Each fixture writes events.tsv for a few
# slugs, one per case of one of the round's rules, and runs _review-round on each in turn, so its stdout
# is one round per slug. It reads events.tsv alone and makes no gh or herdr call, so FX_CALLS names none.
# The body fixture review_rounds_body is for tests/nopy_test.sh too: it runs the binary's _review-round,
# _review-rounds and _decline-only-round straight, with the frame they read, on a tree with their markers,
# and bash's review_round, review_rounds and decline_only_round, cut from the tree's bin/lib, on one without.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets. diff_empty_project is tests/diff_fixtures_cmds.sh's.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# rr_project <slug>... — diff_empty_project's project, with events.tsv from rr_line, and the command that
# runs the tree's swarm.sh _review-round on each <slug>.
rr_project() {
  diff_empty_project
  # swarm.sh and the command lead the inner bash's words, as speed_run.sh's missing-command skip reads them,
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

# RR_BODY: the body's program. Its words: bin or bash, then the tree's binary or the file of its bash
# functions, then the project, then the line it ends on. It prints each read's output and exit status on
# a line, then that line.
# shellcheck disable=SC2016 # the program expands its own names
RR_BODY='how="$1" run="$2" p="$3" done_line="$4"
if [[ "${how}" == bin ]]; then
  rd() { env -i PATH="${PATH}" SWARMDEV_PROJECT="${p}" SWARMDEV_EVENTS_LOG="${p}/.swarm/events.tsv" "${run}" "$@"; }
else
  source "${run}"; EVENTS_LOG="${p}/.swarm/events.tsv"; PROJECT_DIR="${p}"
  rd() { case "$1" in _review-round) review_round "$2" ;; _review-rounds) review_rounds "$2" ;; *) decline_only_round "$2" "$3" ;; esac; }
fi
look() { local out rc=0; out="$(rd "$@")" || rc=$?; printf "%s: %s exit=%s\n" "$*" "${out}" "${rc}"; }
for s in a b c d e f g; do look _review-round "${s}"; look _review-rounds "${s}"; done
for s in b c d e f; do look _decline-only-round "${s}" aaa1; done
look _decline-only-round g aaa1
printf "%s\n" "${done_line}"'
RR_DONE="review rounds read"

# RR_FOUND: a build start, a review start and a findings tell, round 2 started on round 1.
RR_FOUND=(story ok review-agent "ok ~~ round=1" tell:findings ok)
