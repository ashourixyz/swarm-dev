#!/usr/bin/env bash
# wait_lead_review_test.sh — wait_lead_test.sh's cases on review items: with merge = human a review item
# whose PR head is green wakes it, printing one line for it, under each merge mode; and under
# merge = human, a reviewed PR whose HLD grants merge reaches the lead.
# gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; [[ -z "${tpid}" ]] || kill "${tpid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"
# WAKE: how long a run that must end is given, in returned's tenths of a second. A heads pass makes about ten
# calls, and takes several seconds on a loaded runner. RUN_MS: a run's own timeout, longer than that.
WAKE=300
RUN_MS=60000
# --- review items, by merge mode.
fresh "merge = human"; checks failure; item r "kind: code" "status: review" "prs: ${URL}"
start "${RUN_MS}"
sleep 1
check "with merge = human, a review story whose head is red does not wake it" nothing_yet
checks success
check "once its head is green, it wakes" returned "${WAKE}"
check "it prints merge: <slug> <PR URL>" test "$(out)|$(rc)" == "merge: r ${URL}|0"
check "it logs lead-woken for the review story" test "$(events)" == "lead-woken r"

# A green check run is not all green needs: pr.yml, which every pull_request runs, has no run on the head,
# so the heads pass does not count it green until it has a green one (its ci_gate head gets the PR's base,
# number and file count, as wait-pr does). If the heads pass drops them, the item wakes it at once.
fresh "merge = human"; checks failure; mkdir -p "${FX}/wf"; printf 'name: pr\non: pull_request\n' > "${FX}/wf/pr.yml"
item r "kind: code" "status: review" "prs: ${URL}"
start "${RUN_MS}"
checks success; must "it polled" polls 2
check "with merge = human, a review story whose green head has no run of a pull_request workflow does not wake it" nothing_yet
check "the heads pass does not count that head green" grep -qxF "red merge: r ${URL}" "${P}/.swarm/lead/heads"
printf '{"total_count":1,"workflow_runs":[{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"completed","conclusion":"success"}]}\n' "${H}" > "${FX}/runs"
check "once that workflow's pull_request run on the head is green, it wakes" returned "${WAKE}"
check "it prints merge: <slug> <PR URL>, once that run is green" test "$(out)|$(rc)" == "merge: r ${URL}|0"

# A workflow read that hangs: the heads pass's ci_gate head runs within SWARM_LEAD_PRS_WAIT, as its read of
# the PR's head does, and a read cut off there is unread, never red, so it wakes no one and the next poll comes.
# The limit is 10 s, so the read of the head gets its answer, and the hang 120 s. If the call loses its
# bound, the first heads pass waits out the hang: start gives up on it after 60 s, and no verdict is written.
fresh "merge = human"; mkdir -p "${FX}/wf"; printf 'name: pr\non: pull_request\n' > "${FX}/wf/pr.yml"; touch "${FX}/wf.hang"
item r "kind: code" "status: review" "prs: ${URL}"
t0=${SECONDS}; start SWARM_LEAD_PRS_WAIT=10 120000
check "a workflow read that hangs: the first heads pass ends at the limit, not after the hang" test $((SECONDS - t0)) -lt 50
check "a workflow read that hangs: ci_gate reached the workflow file's read" grep -q 'contents/.github/workflows/pr.yml' "${ROOT}/gh.log"
check "a workflow read that hangs: the heads verdict is unread, not red" grep -qxF "unread merge: r ${URL}" "${P}/.swarm/lead/heads"
check "a workflow read that hangs: the next poll reads the head again" polls 2
check "a workflow read that hangs: it does not wake it" nothing_yet
stop

# Each gh pr view takes 1.3 s, longer than the 1 s between polls: the cases below wait for reads (start,
# polls), not for time.
fresh "merge = human"; echo 1.3 > "${FX}/view.slow"; item r "kind: code" "status: review" "prs: ${URL}"
start 120000
must "it polled" polls 3
check "ci_gate reads a green head once, however many polls" test "$(grep -c "${H}/check-runs" "${ROOT}/gh.log")" == 1
echo "${H2}" > "${FX}/head"; must "it polled" polls 2
check "a new head is read again" test "$(grep -c "${H2}/check-runs" "${ROOT}/gh.log")" == 1
touch "${FX}/view.fail"; must "it polled" polls 2; rm -f "${FX}/view.fail"; must "it polled" polls 2
check "a green review item whose head cannot be read for a poll does not wake it after" nothing_yet
check "a cached green head outlives a poll that could not read it" test "$(grep -c "${H2}/check-runs" "${ROOT}/gh.log")" == 1
stop

# The heads pass: PR heads are read on a run's first read and then once every SWARM_LEAD_HEADS_EVERY
# seconds (30 here: room for two polls on a loaded runner), and the polls between read only .swarm/lead/heads.
fresh "merge = human"; checks failure; item r "kind: code" "status: review" "prs: ${URL}"
start SWARM_LEAD_HEADS_EVERY=30 90000
n=$(grep -c '' "${ROOT}/gh.log")
checks success
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "the polls between two heads passes make no gh call" test "$(grep -c '' "${ROOT}/gh.log")" == "${n}"
check "a head that turned green after a heads pass does not wake it before the next pass" nothing_yet
check "it wakes on the next heads pass" returned 600
check "the wake came from that pass, the head's second read, and printed merge:" test "$(reads)|$(out)|$(rc)" == "2|merge: r ${URL}|0"
stop

# A green verdict is dropped once its item leaves review: back in review with a red head before the next
# pass, it waits for that pass instead of waking on the old verdict.
fresh "merge = human"; item r "kind: code" "status: review" "prs: ${URL}"
lead 1000   # a first run only records what it saw: merge: r is in LEAD_SEEN
again; start SWARM_LEAD_HEADS_EVERY=30 90000
check "the run's first heads pass found r green" grep -qxF "green merge: r ${URL}" "${P}/.swarm/lead/heads"
item r "kind: code" "status: ready" "prs: ${URL}"
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
echo "${H2}" > "${FX}/head"; checks failure "${H2}"; item r "kind: code" "status: review" "prs: ${URL}"
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "an item back in review with a red head before the next pass does not wake it" nothing_yet
stop

# A heads pass that fails keeps the verdicts the last good pass wrote, so the queue keeps its merge: line and wakes
# no one again for it. SWARMDEV_BIN is a script that exits 1 on _lead-heads, noting the call, and runs the real
# binary for every other entry. If lead_heads emptied .swarm/lead/heads on a failure, seen would lose the line.
REAL_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
# shellcheck disable=SC2016 # the stub's own sh expands $1 and $@
printf '#!/bin/sh\nif [ "$1" = _lead-heads ]; then echo x >> "%s"; exit 1; fi\nexec "%s" "$@"\n' "${ROOT}/heads-failed" "${REAL_BIN}" > "${ROOT}/fail-heads"
chmod +x "${ROOT}/fail-heads"
fresh "merge = human"; item r "kind: code" "status: review" "prs: ${URL}"
lead 1000   # a good first run only records what it saw: merge: r is in seen, its verdict green
cp "${P}/.swarm/lead/heads" "${ROOT}/heads.before"; rm -f "${ROOT}/heads-failed"
again; lead SWARMDEV_BIN="${ROOT}/fail-heads" 0
check "a failed heads pass: the run's heads pass reached _lead-heads" test -s "${ROOT}/heads-failed"
check "a failed heads pass keeps the last good pass's verdicts" cmp -s "${ROOT}/heads.before" "${P}/.swarm/lead/heads"
check "a failed heads pass keeps the merge: line the last good poll had" grep -qxF "merge: r ${URL}" "${P}/.swarm/lead/seen"
check "a failed heads pass wakes no one again for it" test "$(out)|$(rc)" == "|1"

# A story a close kept (kept:, its PR not reviewed) is listed as kept, never offered to merge, though
# its head is green; once review clears kept:, it is.
fresh "merge = human"; lead 1000   # a first run only records what it saw
again; item k "kind: code" "status: review" "prs: ${URL}" "kept: 2026-10-22 close stalled (not reviewed)"
lead 5000
check "a kept green PR wakes it as kept: <slug> <url> (not reviewed), never as merge:" \
  test "$(grep -c "^kept: k ${URL} (not reviewed)$" "${ROOT}/out")|$(grep -c '^merge: k' "${ROOT}/out")" == "1|0"
(cd "${P}" && env -u SWARM_PROJECT bash "${SWARM}" review k "${URL}" >/dev/null 2>&1) || true
again; lead 5000
check "once review k clears kept:, it is offered to merge" test "$(out)|$(rc)" == "merge: k ${URL}|0"

fresh "merge = human"; echo 1.3 > "${FX}/view.slow"; echo "${H2}" > "${FX}/head.8"; checks pending "${H2}"
item r "kind: code" "status: review" "prs: ${URL} ${URL%/*}/8"
start 120000
# start returned after the first read: it cached the first PR's green head, and the other is pending
checks failure "${H}"; checks success "${H2}"
check "it read the cached head again before it would wake" logged "${H}/check-runs" 2
must "it polled" polls 1   # the read that did it has decided
check "a cached green head that a re-run turned red does not wake it when the item's other PR goes green" nothing_yet
check "a head the fresh re-read finds red is gone from LEAD_GREEN after that poll" \
  test "$(grep -c "^${URL} ${H}$" "${P}/.swarm/lead/green")" == 0
# No longer cached, PR 7's head is read red in each poll's first pass, which then stops before PR 8: a
# fresh re-read comes only after a first pass that read PR 8 green. So PR 8 is read no more, however
# late the counts are taken.
v8=$(grep -c '^pr view 8 ' "${ROOT}/gh.log" || true)
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "the next poll makes no fresh re-read for it" test "$(grep -c '^pr view 8 ' "${ROOT}/gh.log" || true)" == "${v8}"
stop

fresh "merge = human"
start "${RUN_MS}"
item r "kind: code" "status: review" "prs: ${URL}"; item r2 "kind: code" "status: review" "prs: ${URL}"
check "two review items turning green at once wake it" returned "${WAKE}"
check "it prints both, so gh never reads the board's lines" test "$(out)" == "merge: r ${URL}"$'\n'"merge: r2 ${URL}"
stop

fresh "merge = human"
start "${RUN_MS}"
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = human, a green costs: money review story wakes it too" returned "${WAKE}"
check "it prints merge: <slug> <PR URL> for it" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"
start 4000
item r "kind: code" "status: review" "prs: ${URL}"
check "with merge = agent, a green review story does not wake it, and it times out" returned "${WAKE}"
check "with merge = agent it times out non-zero with one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "with merge = agent nothing is logged" test -z "$(events)"

fresh "merge = agent"
start "${RUN_MS}"
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = agent, a green costs: money review story wakes it: the user merges it" returned "${WAKE}"
check "it prints merge: <slug> <PR URL> for it under merge = agent" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"; mkdir -p "${P}/docs/epics"
start "${RUN_MS}"
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR that a story and its epic both list wakes it" returned "${WAKE}"
check "it prints the held PR once, under the story" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# The first item listing a held PR is not green (its other PR is red): a later one listing only it still wakes it.
fresh "merge = agent"; mkdir -p "${P}/docs/epics"; echo "${H2}" > "${FX}/head.8"; checks failure "${H2}"
start "${RUN_MS}"
item r "kind: code" "status: review" "prs: ${URL} ${URL%/*}/8" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR whose first item is not green still wakes it through a later green one" returned "${WAKE}"
check "it prints the later item" test "$(out)|$(rc)" == "merge: e ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# --- under merge = human, the lead merges a reviewed PR whose HLD grants merge:
# with review-wl-granted gone (herdr lists conduct-e only) after an ok start and its PR open, it needs the
# lead. A slug and URL no other test's processes name: a swarm.sh merge or tell on them anywhere on the
# machine would make the story look busy (the binary's _no-agent-lines reads the real ps).
fresh "merge = human"; granted "[merge]"
lead 0
check "a granted review story whose review agent went reaches wait --lead" test "$(out)|$(rc)" == \
  "no-review: wl-granted ${GURL}, exit: swarm.sh review-agent wl-granted ${GURL}, or the fallback reviewer|0"
fresh "merge = human"; granted "[epics, stories]"
lead 0
check "the same story with no merge grant (an ordinary handoff to the user) gives none" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs" "${ROOT}/proj-wt"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
