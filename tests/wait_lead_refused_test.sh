#!/usr/bin/env bash
# wait_lead_refused_test.sh — every way swarm.sh merge refuses a reviewed story PR reaches the lead in
# swarm.sh wait --lead within one poll, under merge = agent, while the story's conductor runs in a pane
# of the project's own and has written no report (issue 2032). Each case is one `wait --lead 0`, a poll
# that reads the queue once, after a priming poll that notes the board as it stood.
# (a) A refusal the review agent sends its conductor as a stop note (bin/lib/build.sh's review_handoff):
#     the head not green twice, the head moved, the base merged in red or conflicting, and the PR not
#     marked ready. The tell reached the running conductor (its .told marker), and the note gets its
#     stopped: line on the first poll past the stop grace, none before (internal/prqueue/stops.go's
#     StopLines). If StopLines hid a note told to a running conductor again, as it did before
#     stopped-line-told, (a) goes red.
# (b) A held: refusal, for which the agent writes no stop note but a passed on note to its conductor:
#     costs money, a protected path, a protected-path check that could not read the files or could not
#     run, and dropped base lines. Each gets a merge: line from the review rows on its first poll
#     (internal/prqueue/review.go's ReviewItems), and no stopped: line.
# Under merge = human, a PR that waits on the user's merge gets its merge: line and no stopped: line,
# even with a stop note on record.
# gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh); herdr lists conduct-e in pane w:c,
# which .swarm/state/e names as the project's.
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"

R="${P}/.swarm/reviews"; ST="${P}/.swarm/board-state/stories"
STOP="${R}/s.stop.md"
# refused <config line> <status> [front matter]... — a fresh board under <config line> whose story s,
# of epic e, is built (ready) with PR 7 at the green head H, which a priming poll notes; then the review
# agent's review puts s at <status>, so the case's poll prints only what the refusal adds.
refused() {
  fresh "$1"
  rm -rf "${R}" "${P}/.swarm/board-state" "${P}/docs/epics"; mkdir -p "${R}" "${ST}" "${P}/docs/epics"
  printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
  item s "kind: code" "status: ready" "epic: e" "prs: ${URL}" "${@:3}"
  lead 0; again
  item s "kind: code" "status: $2" "epic: e" "prs: ${URL}" "${@:3}"
  [[ "$2" != review ]] || printf '2026-12-15T00:00:00Z\treview\ts\t-\tok (%s)\n' "${URL}" > "${P}/.swarm/events.tsv"
}
# merge_line <outcome> — swarm.sh merge's refusal of s as events.tsv holds it (merge_fail).
merge_line() { printf '2026-12-15T00:01:00Z\tmerge\ts\tw:r\t%s\n' "$1" >> "${P}/.swarm/events.tsv"; }
# stop_note <line> — the review agent's stop note for s, just written, and its tell to conduct-e, which runs.
stop_note() { echo "$1" > "${STOP}"; echo conduct-e > "${STOP%.md}.told"; }
stopped() { echo "stopped: s ($1), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note ${STOP}"; }
# stop_case <name> <status> <merge outcome or -> <note> — (a): no line while the note is inside the stop
# grace, then its stopped: line alone on the first poll past it.
stop_case() {
  refused "merge = agent" "$2"
  [[ "$3" == - ]] || merge_line "$3"
  stop_note "$4"
  lead 0
  check "(a) $1: no line while the stop note is inside the grace" test "$(out)|$(rc)" == "|1"
  touch -t 202612150000 "${STOP}" "${STOP%.md}.told"
  again; lead 0
  check "(a) $1: its stopped: line, alone, on the first poll past the grace" test "$(out)|$(rc)" == "$(stopped "$4")|0"
}
# held_case <name> <merge outcome> <merge: line> [front matter]... — (b): the passed on note the agent
# tells conduct-e, and the item's merge: line alone on the first poll, with no stopped: line.
held_case() {
  refused "merge = agent" review "${@:4}"
  merge_line "$2"
  echo "review-s passed on ${H}: held: ${2%% ~~ *}" > "${R}/s.held.md"
  [[ -z "${PROT:-}" ]] || printf 'protected: %s %s %s %s\n' "${URL}" "${H}" "$(date +%s)" "${PROT}" > "${ST}/s"
  again; lead 0
  check "(b) $1: its merge: line, alone, on the first poll" test "$(out)|$(rc)" == "$3|0"
}

# --- (a) the stop-note refusals, under merge = agent with conduct-e running.
stop_case "the head not green twice" review "the head ${H:0:7} is not green: test pending ~~ version=x" \
  "review-s stopped on ${H}: merge: the head ${H:0:7} is not green: test pending"
stop_case "the head moved" review "the head of ${URL} is ${H2:0:7}, not ${H:0:7}, and the read of its merges said nothing: review the new head" \
  "review-s stopped on ${H2}: head moved: ${H2}"
stop_case "the base merged in red" review "base merged, red: ${URL} is red: test failed" \
  "review-s stopped on ${H2}: merge: base merged, red: ${URL} is red: test failed"
stop_case "the base merged in conflicting" review "base merged, conflict: ${URL} conflicts with main" \
  "review-s stopped on ${H}: merge: base merged, conflict: ${URL} conflicts with main"
stop_case "the PR not marked ready" ready - \
  "review-s stopped on ${H}: not marked ready: ${URL} is left a draft, as a review bot's thread on it is unresolved"

# --- (b) the held: refusals, under merge = agent with conduct-e running.
PROT="" held_case "costs money" "held: s costs money; the user merges it ~~ hold=money" "merge: s ${URL}" "costs: money"
PROT=".github/workflows/ci.yml" held_case "a protected path" \
  "held: s changes .github/workflows/ci.yml, which only the user merges; the user merges it ~~ hold=protected" \
  "merge: s ${URL} (held: changes .github/workflows/ci.yml; exit: the user merges it)"
PROT="unreadable: gh: HTTP 502" held_case "a protected check that could not read the files" \
  "held: s (its files at ${H:0:7} could not be read: gh: HTTP 502, so whether it changes a path only the user merges is unknown); the user merges it ~~ hold=protected" \
  "merge: s ${URL} (held: its files could not be read: gh: HTTP 502; exit: the user merges it)"
PROT="unreadable: the protected-path check could not run" held_case "a protected check that failed" \
  "held: s (the protected-path check on its files at ${H:0:7} exited 2, so whether it changes a path only the user merges is unknown); the user merges it ~~ hold=protected" \
  "merge: s ${URL} (held: its files could not be read: the protected-path check could not run; exit: the user merges it)"
PROT="dropped base lines: 2, first a.sh: x" held_case "dropped base lines" \
  "held: s (dropped base lines: 2, first a.sh: x); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand ~~ hold=dropped-lines" \
  "merge: s ${URL} (held: dropped base lines: 2, first a.sh: x; exit: the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand)"

# --- under merge = human, a PR that waits on the user's merge: its merge: line, and no stopped: line for
# a stop note on record past the grace.
refused "merge = human" review
stop_note "review-s stopped on ${H}: merge: the head ${H:0:7} is not green: test pending"
touch -t 202612150000 "${STOP}" "${STOP%.md}.told"
lead 0
check "merge = human: a PR awaiting the user's merge gets its merge: line and no stopped: line" test "$(out)|$(rc)" == "merge: s ${URL}|0"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
