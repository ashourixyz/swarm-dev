#!/usr/bin/env bash
# merge_queue_test.sh — merge_test.sh's cases on a merge queue on the base: enqueue the pinned head, wait
# for the queue, no main-ci wait. On merge_fixture.sh, as merge_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# origin's default branch is main, tagged v1.2.0, with the retro file a 1.3.0 release needs (as
# merge_rules_test.sh sets it up for --release).
release_origin

# --- A merge queue on the base: enqueue the pinned head, wait for the queue, no main-ci wait.
qfresh() {
  fresh; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
  checks "${FX}/${G}.checks" "$(run test completed success)" "$(run lint completed failure)"; statuses "${FX}/${G}.status"
}
# auto_off / dequeued_it — the PR's auto-merge was turned off / it was taken out of the queue.
auto_off() { grep -q "disablePullRequestAutoMerge" "${ROOT}/gh.log"; }
dequeued_it() { grep -q "dequeuePullRequest" "${ROOT}/gh.log"; }
LINT="lint (failure) https://github.com/o/r/runs/lint"
qfresh; qread "${FX}/queue.1" OPEN false "${WAITING}" - -; qread "${FX}/queue.2" OPEN true null "${G}" -
qread "${FX}/queue.3" MERGED false null - "${M}"; merge "${URL}"
is "queue: exits 0" 0 "${rc}"
check "queue: enqueued with --auto pinned to the head, no method" grep -qxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log"
check "queue: no direct merge" bash -c "! grep -E -- '^pr merge .*--(squash|merge|rebase)' '${ROOT}/gh.log'"
is "queue: merge ok, then CI on the merge commit, then reconcile" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "queue: says it is queued, then that it merged through the queue" bash -c "grep -qF 'queued: s #7 (head 1111111)' '${ROOT}/out' && grep -qF 'merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa)' '${ROOT}/out'"
qfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "MERGE_QUEUE_STATUS_CHECK_FAILED"
merge "${URL}"
is "dequeue: exits non-zero" 1 "${rc}"
check "dequeue: names the failing check on the merge group's commit" said "dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): ${LINT}"
is "dequeue: one merge line naming the check, no reconcile" "merge s dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): ${LINT}" "$(events)"
check "dequeue: the story stays on the board" test -e "${S}"
# In and out of the queue between two reads: the group commit is found from its merge_group run.
qfresh; qread "${FX}/queue.1" OPEN false "${WAITING}" - -; qread "${FX}/queue.2" OPEN false null - - "MERGE_QUEUE_STATUS_CHECK_FAILED"
printf '{"workflow_runs":[{"head_branch":"gh-readonly-queue/main/pr-7-%s-%s","head_sha":"%s","created_at":"%s"}]}\n' "${H1}" "${M}" "${G}" "$(now)" > "${FX}/mgruns"
merge "${URL}"
check "a dequeue between two reads: names the check on the group commit its run names" said "dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): ${LINT}"
# In and out before the first read: a removal since the enqueue is a dequeue, not "never queued".
qfresh; qread "${FX}/queue" OPEN false null - - "MERGE_CONFLICT"; merge "${URL}"
is "a removal before the first read: one dequeue line naming GitHub's reason" "merge s dequeued (MERGE_CONFLICT): no red check on the head 1111111" "$(events)"
# A removal from an earlier enqueue is not this one's reason.
qfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false null - - "AN_OLD_REASON" 2020-01-01T00:00:00Z
merge "${URL}"
check "an earlier enqueue's removal: not its reason" said "dequeued (no reason given): ${LINT}"
# A batch: the queue merged #7 and a PR after it in one push, at M2. The push-only runs are on M2,
# none on #7's own merge commit, which is not waited on.
M2=cccccccccccccccccccccccccccccccccccccccc
qfresh; rm -f "${FX}/${M}.checks" "${FX}/${M}.runs"
printf '{"commit":{"sha":"%s"}}\n' "${M2}" > "${FX}/basehead"; echo '{"status":"ahead"}' > "${FX}/compare"
checks "${FX}/${M2}.checks" "$(run test completed success)"; statuses "${FX}/${M2}.status"
wfruns "${FX}/${M2}.runs" "$(run ci completed success "${M2}")"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - "${M}"; merge "${URL}"
is "two PRs merged in one push: CI waited on at the pushed commit that holds this merge" "0|merge s ok|main-ci s ok" \
  "${rc}|$(events | head -2 | paste -sd'|' -)"
# A red main after a queued merge: main-ci red, reconcile, and a failure, as for a direct merge.
qfresh; checks "${FX}/${M}.checks" "$(run test completed success)" "$(run e2e completed failure)"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - "${M}"; merge "${URL}"
check "a red main after a queued merge: main-ci red, reconcile still runs, exits non-zero" \
  bash -c "[[ ${rc} -eq 1 ]] && grep -q 'main-ci	s	.*red .*e2e (failure)' '${P}/.swarm/events.tsv' && grep -q 'reconcile	s	.*ok (finished)' '${P}/.swarm/events.tsv'"
# Dropped from the queue while auto-merge still reads on: a dequeue at once, and auto-merge turned off.
qfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false "${WAITING}" - - "MERGE_QUEUE_STATUS_CHECK_FAILED"
merge SWARM_MERGE_CI_SECONDS=1 "${URL}"
is "dropped from the queue with auto-merge still on: a dequeue naming the check, auto-merge off" \
  "merge s dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): ${LINT}; auto-merge is off" "$(events)"
# An earlier run's dequeue (its stop(), seconds before this enqueue) is not this one's.
qfresh; qread "${FX}/queue.1" OPEN false null - - "MANUAL" "$(ago)"; qread "${FX}/queue.2" OPEN true null "${G}" -
qread "${FX}/queue.3" MERGED false null - "${M}"; merge "${URL}"
is "an earlier run's dequeue seconds before this enqueue: not this one's, and it merges" "0|merge s ok" "${rc}|$(events | head -1)"
# One read out of the queue, before GitHub says merged, is not a dequeue.
qfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - -
qread "${FX}/queue.3" MERGED false null - "${M}"; merge "${URL}"
is "out of the queue for one read before it reads merged: not a dequeue" "0|merge s ok" "${rc}|$(events | head -1)"
# Merged before its merge commit shows: read again, then merge ok and reconcile.
qfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - -
qread "${FX}/queue.3" MERGED false null - "${M}"; merge "${URL}"
is "merged before its merge commit shows: reads again, merge ok, then reconcile" "0|merge s ok|main-ci s ok|reconcile s ok (finished)" "${rc}|$(events | paste -sd'|' -)"
# Waiting its turn is not CI time: four reads queued behind others, past a 1 s CI deadline, then its
# own group runs and merges. Waiting has the queue's own bound, six deadlines.
qfresh; for i in 1 2 3 4; do QSTATE=QUEUED qread "${FX}/queue.${i}" OPEN true null - -; done
qread "${FX}/queue.5" OPEN true null "${G}" -; qread "${FX}/queue.6" MERGED false null - "${M}"
merge SWARM_MERGE_CI_SECONDS=1 SWARM_MERGE_POLL=0.5 "${URL}"
is "waiting its turn past the CI deadline: still merges, nothing dequeued" "0|merge s ok|no" \
  "${rc}|$(events | head -1)|$(grep -q 'mutation(' "${ROOT}/gh.log" && echo yes || echo no)"
# The group's checks stay queued for a runner past MERGE_CI_SECONDS (0.3 s here, four reads 0.4 s apart), then
# pass: GitHub ends that wait, not merge, so the PR stays in the queue and merges.
qfresh; checks "${FX}/${G}.checks" "$(run test queued)"; for i in 1 2 3 4; do qread "${FX}/queue.${i}" OPEN true "${WAITING}" "${G}" -; done
qread "${FX}/queue.5" MERGED false null - "${M}"
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.4 "${URL}"
is "a group's checks queued past MERGE_CI_SECONDS, then green: merges" "0|merge s ok" "${rc}|$(events | head -1)"
check "a group's checks queued past MERGE_CI_SECONDS: never dequeued, auto-merge never turned off" \
  bash -c "! grep -qE 'disablePullRequestAutoMerge|dequeuePullRequest' '${ROOT}/gh.log'"
# GitHub drops it at the queue's own limit instead: a dequeue with GitHub's reason, naming what was unfinished.
qfresh; checks "${FX}/${G}.checks" "$(run test queued)"; for i in 1 2 3; do qread "${FX}/queue.${i}" OPEN true null "${G}" -; done
qread "${FX}/queue.4" OPEN false null - - "checks_timed_out"
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.4 "${URL}"
is "a group GitHub times out: exits non-zero" 1 "${rc}"
check "a group GitHub times out: a dequeue with its reason, naming the unfinished check" logged "^merge s dequeued (checks_timed_out): test (queued)"
# A group taken apart (a PR ahead failed) after the turn bound has passed: it waits its turn afresh.
# Seven reads, each a rebuilt group, take it past the 1.8 s bound.
qfresh; for i in 1 2 3 4 5 6 7; do qread "${FX}/queue.${i}" OPEN true null "c$(printf '%039d' "${i}")" -; done
QSTATE=QUEUED qread "${FX}/queue.8" OPEN true null - -; qread "${FX}/queue.9" MERGED false null - "${M}"
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.4 "${URL}"
is "a group taken apart after the turn bound passed: waits its turn afresh, and merges" "0|merge s ok" "${rc}|$(events | head -1)"
qfresh; QSTATE=QUEUED qread "${FX}/queue" OPEN true "${WAITING}" - -
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.3 "${URL}"
check "waiting its turn past the queue's own bound: a timeout, out of the queue" \
  logged "^merge s unconfirmed (timeout (waiting its turn in the merge queue)): #7 did not merge; auto-merge is off and it is out of the merge queue$"
# A first read that lags the enqueue is not a dequeue; READ_TRIES reads never queued are.
qfresh; qread "${FX}/queue.1" OPEN false null - -; qread "${FX}/queue.2" OPEN true null "${G}" -; qread "${FX}/queue.3" MERGED false null - "${M}"
merge "${URL}"; is "a first read before the queue shows it: still merges" 0 "${rc}"
qfresh; qread "${FX}/queue" OPEN false null - -; merge "${URL}"
is "never read as queued: exits non-zero" 1 "${rc}"
check "never read as queued: unconfirmed, not a dequeue" logged "^merge s unconfirmed (never read as queued or waiting for auto-merge)"
check "never read as queued: auto-merge off and out of the queue all the same" \
  bash -c "grep -q disablePullRequestAutoMerge '${ROOT}/gh.log' && grep -q dequeuePullRequest '${ROOT}/gh.log'"
# gh failing on the enqueue: read the PR back, and wait on it if GitHub queued it (or it already was).
qfresh; touch "${FX}/auto-fails"; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - "${M}"
merge "${URL}"; is "an enqueue that errors, but the PR reads queued: waits and merges" 0 "${rc}"
check "an enqueue that errors: no queued line, says it reads the PR back" bash -c "! grep -qF 'queued: s #7' '${ROOT}/out' && grep -qF 'reading #7 back' '${ROOT}/out'"
check "an enqueue that errors: still says the base has a merge queue, the line the conductor keys on" said "merge queue: main has one, so #7 goes through it"
qfresh; touch "${FX}/auto-fails"; qread "${FX}/queue" OPEN false null - -; merge "${URL}"
is "an enqueue that errors and never queues: exits non-zero" 1 "${rc}"
check "an enqueue that errors and never queues: says gh failed" logged "^merge s gh pr merge --auto failed: gh: HTTP 502"
# The head is read on every poll: one that moves stops the wait and turns auto-merge off.
qfresh; qread "${FX}/queue.1" OPEN false "${WAITING}" - -; QHEAD="${H2}" qread "${FX}/queue.2" OPEN false "${WAITING}" - -
merge "${URL}"
is "a head that moves while queued: exits non-zero" 1 "${rc}"
check "a head that moves while queued: names both heads" said "the head is 2222222, not 1111111, the head that was checked; auto-merge is off: review the new head"
check "a head that moves while queued: auto-merge turned off" auto_off
# A merge at another head: said and logged, never merge ok, no auto-merge call, but reconciled.
qfresh; QHEAD="${H2}" qread "${FX}/queue" MERGED false null - "${M}"; merge "${URL}"
is "a merge of another head: exits non-zero" 1 "${rc}"
is "a merge of another head: logged as one, then reconciled" \
  "merge s merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "a merge of another head: says so" said "merge: #7 merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa): review what merged"
check "a merge of another head: no auto-merge or dequeue call" bash -c "! grep -qE 'mutation\(|--disable-auto' '${ROOT}/gh.log'"
# A timeout: auto-merge off and out of the queue, as the last read showed them. (A group that never ends
# is stopped at the whole wait's limit: tests/merge_waiter_test.sh.)
qfresh; QSTATE=QUEUED qread "${FX}/queue" OPEN true "${WAITING}" - -
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.3 "${URL}"
is "a queue that never merges: exits non-zero" 1 "${rc}"
check "a queue that never merges: both calls made" bash -c "grep -q disablePullRequestAutoMerge '${ROOT}/gh.log' && grep -q dequeuePullRequest '${ROOT}/gh.log'"
qfresh; touch "${FX}/mutation.fail"; QSTATE=QUEUED qread "${FX}/queue" OPEN true null - -
merge SWARM_MERGE_CI_SECONDS=0.3 SWARM_MERGE_POLL=0.3 "${URL}"
check "a timeout whose dequeue fails: names it, and says to do it by hand" \
  bash -c "grep -qF 'dequeuePullRequest failed (gh api graphql' '${ROOT}/out' && grep -qF 'take it out of the merge queue and turn auto-merge off by hand' '${ROOT}/out'"
# term_merge <text> — merge in the background, TERM it once gh.log holds <text> (then mark it sent,
# ${FX}/termed), and wait for it. A TERM that is lost ends at the whole wait's limit, 60 s here, as a
# failed check: no shorter limit ends a wait on a running merge group.
term_merge() {
  local mpid
  (cd "${P}" && exec env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=1 \
    SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_WAIT_LIMIT=60 bash "${SWARM}" merge "${URL}" > "${ROOT}/out" 2>&1) &
  mpid=$!
  for _ in $(seq 100); do grep -qF -- "$1" "${ROOT}/gh.log" && break; sleep 0.1; done
  kill -TERM "${mpid}"; : > "${FX}/termed"; rc=0; wait "${mpid}" || rc=$?
}
# Three failed reads after one that showed auto-merge only: both undone, as GitHub may have queued it since.
qfresh; qread "${FX}/queue.1" OPEN false "${WAITING}" - -; touch "${FX}/queue.2.fail" "${FX}/queue.3.fail" "${FX}/queue.4.fail"
merge "${URL}"
check "three failed reads after one with auto-merge only: auto-merge off and out of the queue" \
  logged "^merge s unconfirmed (error .*): #7 did not merge; auto-merge is off and it is out of the merge queue$"
# A TERM the moment queued starts catching signals is a stop (7) that stops the PR: internal/merge's
# TestQueuedTakesASignalAsItStartsCatchingAsAStop.
# queue_rc: a merge ci_gate printed stands, whatever status a signal left; nothing else is changed.
# shellcheck source=/dev/null
# shellcheck disable=SC2034 # merge.sh reads PROJECT_DIR as it loads
qrc() { (PROJECT_DIR="${P}"; . "${REPO}/bin/lib/merge.sh"; queue_rc "$@"); }
# Which fix-main story retire_fixes retires, read by commit ancestry: tests/retire_fixes_ancestry_test.sh.
# unit <dir> — a board in <dir> for merge.sh's functions alone, its gh-free helpers stubbed (sourced
# in the caller's subshell).
# shellcheck disable=SC2034 # merge.sh's functions read these
unit() {
  PROJECT_DIR="$1"
  # shellcheck source=/dev/null
  . "${REPO}/bin/lib/agents.sh"   # first, as swarm.sh loads it: EVENT_OUTCOME_AWK, which merge.sh's readers use
  BOARD="$1/board"; EVENTS_LOG="$1/events.tsv"; BOARD_IN_REPO=0; SWARM_HOME="${REPO}"; MERGE_TARGET=s
  rm -rf "$1"; mkdir -p "${BOARD}/stories"
}
red_at() { printf '2026-10-18T10:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "$1" >> "${EVENTS_LOG}"; : > "${BOARD}/stories/fix-main-${1:0:7}.md"; }
A40=$(printf 'a%.0s' $(seq 1 40)); B40=$(printf 'b%.0s' $(seq 1 40)); G40=$(printf 'c%.0s' $(seq 1 40))
# Codex's sequence: clear_red_main reads CI for red A, and meanwhile fix_main logs red B. The green
# clears nothing, so B and its fix stay.
# shellcheck disable=SC2034 # merge.sh's functions read these
cx="$(
  unit "${ROOT}/cx"; red_at "${A40}"; : > "${BOARD}/stories/fix-main-${B40:0:7}.md"
  # shellcheck source=/dev/null
  . "${REPO}/bin/lib/merge.sh"
  # shellcheck disable=SC2317,SC2329
  fm() { echo ready; }
  # shellcheck disable=SC2317,SC2329
  one_off_started() { return 1; }
  # shellcheck disable=SC2317,SC2329
  delete_item() { rm "$1"; }
  # shellcheck disable=SC2317,SC2329
  record_event() { printf 'T\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${EVENTS_LOG}"; }
  # shellcheck disable=SC2317,SC2329
  state_lock() { mkdir "$1"; }
  # shellcheck disable=SC2317,SC2329
  state_unlock() { rmdir "$1"; }
  # shellcheck disable=SC2317,SC2329
  within() { printf '2026-10-18T10:00:01Z\tmain-red\t%s\t-\to/r main test (failure)\n' "${B40}" >> "${EVENTS_LOG}"; }
  clear_red_main "o/r main" "${G40}" "green" > /dev/null
  echo "$(red_mains | cut -d' ' -f1)|$(cut -f2 "${EVENTS_LOG}" | paste -sd, -)|$([ -e "${BOARD}/stories/fix-main-${B40:0:7}.md" ] && echo kept)"
)"
is "a red main logged while clear_red_main reads CI: no main-green, and the newer red and its fix stay" "${B40}|main-red,main-red|kept" "${cx}"
# main-green clears the red it names alone; one naming no red (an older record) clears its key.
# shellcheck disable=SC2034 # merge.sh's functions read these
rm_="$(
  unit "${ROOT}/rm"; red_at "${A40}"; red_at "${B40}"
  # shellcheck source=/dev/null
  . "${REPO}/bin/lib/merge.sh"
  printf '2026-10-18T11:00:00Z\tmain-green\t%s\t-\to/r main %s\n' "${G40}" "${A40}" >> "${EVENTS_LOG}"; one="$(red_mains | cut -d' ' -f1)"
  printf '2026-10-18T11:00:00Z\tmain-green\t%s\t-\to/r main %s\n' "${G40}" "${B40}" >> "${EVENTS_LOG}"; two="$(red_mains | cut -d' ' -f1)"
  red_at "${A40}"; printf '2026-10-18T11:00:00Z\tmain-green\t%s\t-\to/r main\n' "${G40}" >> "${EVENTS_LOG}"
  echo "${one}|${two}|$(red_mains | cut -d' ' -f1)"
)"
is "red_mains: a main-green naming an older red leaves the newer one; naming it, or no red, clears it" "${B40}||" "${rm_}"
# fix_main's lock is freed once, inside it: the next run's lock, taken as this run's subshell ends,
# stays. A .swarm/ it cannot make stops it before it writes anything.
# shellcheck disable=SC2034 # merge.sh's functions read these
tl="$(
  unit "${ROOT}/tl"
  # shellcheck source=/dev/null
  . "${REPO}/bin/lib/merge.sh"
  # shellcheck disable=SC2317,SC2329
  record_event() { :; }
  # shellcheck disable=SC2317,SC2329
  retire_fixes() { :; }
  # shellcheck disable=SC2317,SC2329
  state_lock() { mkdir "$1"; }
  # shellcheck disable=SC2317,SC2329
  state_unlock() { rmdir "$1"; }
  lock="$(fix_lock "o/r main")"
  ( fix_main o/r "${A40}" main "e2e (failure)" > /dev/null; mkdir "${lock}" )
  kept="$([ -d "${lock}" ] && echo kept || echo gone)"; rmdir "${lock}" 2>/dev/null || true
  rm -rf "${PROJECT_DIR}/.swarm"; : > "${PROJECT_DIR}/.swarm"; rm -f "${BOARD}"/stories/*
  frc=0; ( fix_main o/r "${B40}" main "e2e (failure)" > /dev/null ) || frc=$?
  echo "${kept}|${frc}|$(find "${BOARD}/stories" -type f | wc -l | tr -d ' ')"
)"
is "fix_main frees its own lock once, and a .swarm/ it cannot make stops it unwritten" "kept|1|0" "${tl}"
is "a printed merge stands over a signal's status, and nothing else does" "0|0|143|7" \
  "$(qrc 143 "merged ${M}")|$(qrc 3 "merged ")|$(qrc 143 "merged at head 2222222, not 1111111, the head that was checked (merge commit none)")|$(qrc 7 "stopped by SIGTERM")"
# A TERM while it waits on the queue, or during the enqueue: auto-merge off and out of the queue
# before it exits.
qfresh; qread "${FX}/queue" OPEN true null "${G}" -; term_merge isInMergeQueue
check "a TERM while queued: auto-merge off and out of the queue, logged as unconfirmed" \
  logged "^merge s unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue$"
qfresh; touch "${FX}/queue-sleeps"; qread "${FX}/queue" OPEN true null "${G}" -; term_merge isInMergeQueue
check "a TERM before any read of the queue: stopped by its number, logged as unconfirmed" \
  logged "^merge s unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue$"
qfresh; touch "${FX}/auto-sleeps"; qread "${FX}/queue" OPEN true null "${G}" -; term_merge "--auto"
check "a TERM during the enqueue: auto-merge off and out of the queue, logged as unconfirmed" \
  logged "^merge s unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue$"
# gate_merge — queue_merge alone, in a shell of its own, on a stand-in for ci_gate that catches TERM as the
# real one does: it marks ${ROOT}/gate-up once it can, takes GATE_STOP seconds to stop, marks
# ${ROOT}/gate-stopped, and gives up after 3 s with no TERM. LOOK runs in merge_look, the last step before
# the fork.
cat > "${ROOT}/slow-gate" <<'EOF'
#!/usr/bin/env perl
sub mark { open(my $h, ">", "$ENV{GATE_DIR}/$_[0]") or die }
$SIG{TERM} = sub { $SIG{TERM} = "IGNORE"; select(undef, undef, undef, $ENV{GATE_STOP}); mark("gate-stopped");
  print "stopped by SIGTERM\nauto-merge is off\n"; exit 7 };
mark("gate-up");
select(undef, undef, undef, 0.1) for 1 .. 30;
print "never stopped\nauto-merge is on\n"; exit 3;
EOF
chmod +x "${ROOT}/slow-gate"
cat > "${ROOT}/gate-merge" <<'EOF'
set -euo pipefail
. "${REPO}/bin/lib/merge.sh"
gate_bin() { echo "${GATE_DIR}/slow-gate"; }; gh() { :; }; scaled() { echo "$1"; }
ci_gate() { echo "auto-merge is off"; }; merge_fail() { echo "$1"; exit 1; }
merge_look() { eval "${LOOK}"; echo "on 60"; }
MERGE_TARGET=s; MERGE_LEFT=60; QUEUE_FREE=""; queue_merge 7 o/r "$1" main
EOF
gate_merge() { PROJECT_DIR="${P}" REPO="${REPO}" GATE_DIR="${ROOT}" GATE_STOP="${GATE_STOP:-0}" LOOK="${LOOK:-:}" "$@" bash "${ROOT}/gate-merge" "${H1}"; }
STOPPED="unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off"
# A TERM that lands between the enqueue and ci_gate's start reaches ci_gate: bash drops one sent to a
# child it has just forked, so queue_merge repeats it. Eight times, as one TERM alone is lost in most
# runs, not in all.
# shellcheck disable=SC2016 # $$ is the merge shell's own
early="$(for _ in 1 2 3 4 5 6 7 8; do LOOK='kill -TERM "$$"' gate_merge env 2>/dev/null || true
done | grep -v '^queued:' | sort | uniq -c | sed 's/^ *//')"
is "a TERM between the enqueue and ci_gate's start: stops the PR, every time" "8 ${STOPPED}" "${early}"
# A TERM to the whole group, and more while ci_gate stops the PR (1.5 s here), end queue_term's sleep too:
# merge still waits for the stop, and says what it did.
rm -f "${ROOT}/gate-up" "${ROOT}/gate-stopped"
( GATE_STOP=1.5 gate_merge in_new_group > "${ROOT}/group.out" 2>/dev/null ) & gpid=$!
for _ in $(seq 100); do [ ! -e "${ROOT}/gate-up" ] || break; sleep 0.1; done
for _ in 1 2 3 4; do kill -TERM -- "-${gpid}" 2>/dev/null || true; sleep 0.25; done
wait "${gpid}" || true
is "TERMs to the group while ci_gate stops the PR: merge waits for the stop, and says so" "stopped|${STOPPED}" \
  "$([ -e "${ROOT}/gate-stopped" ] && echo stopped || echo cut)|$(grep -v '^queued:' "${ROOT}/group.out" || true)"
stop_group "${gpid}" || true
# A queue read that a spent GraphQL budget refused is waited out until the reset, the PR left queued
# with auto-merge on: the read does not count as failed (internal/merge/queued_rate.go). The binary
# reads `gh api rate_limit` with no --jq, so ${FX}/rate_limit is gh's whole answer. Its sleep is real
# time, so these waits are real.
# rate_spent <seconds> — the first queue read fails on a spent GraphQL budget that resets <seconds>
# from now; RATE_AT is that reset as the wait line names it.
rate_spent() {
  local reset
  reset=$(( $(date +%s) + $1 ))
  echo "GraphQL: API rate limit already exceeded for user ID 1." > "${FX}/queue.1.fail"
  printf '{"resources":{"core":{"remaining":4000,"limit":5000,"reset":%s},"graphql":{"remaining":0,"limit":5000,"reset":%s}}}\n' \
    "${reset}" "${reset}" > "${FX}/rate_limit"
  RATE_AT="$(python3 -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(int(sys.argv[1]))))' "${reset}")"
}
# bg_merge [VAR=value]... — merge in the background, as merge does; mpid is its pid, the $$ its claim names.
bg_merge() {
  (cd "${P}" && exec env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_READ_WAIT=0 \
    SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=5 SWARM_RELEASE_WAIT=0 "$@" bash "${SWARM}" merge "${URL}" > "${ROOT}/out" 2>&1) &
  mpid=$!
}
rate_line() { said "rate limited: GitHub's GraphQL budget resets at ${RATE_AT}; #7 stays queued with auto-merge on, and a push is seen only after the wait; waiting until then"; }
# saw_wait — merge's output has the wait line: looked for every 0.1 s until it shows, merge ends or 60 s pass.
saw_wait() { for _ in $(seq 600); do rate_line && return 0; kill -0 "${mpid}" 2>/dev/null || break; sleep 0.1; done; rate_line; }
queue_reads() { grep -c isInMergeQueue "${ROOT}/gh.log" || true; }
starts() { [[ "$1" == "$2"* ]]; }   # starts <text> <prefix>
# Part 1: the budget resets 15 s on, and the next read is MERGED at the same head. While merge waits,
# a claim of the PR from another pid (this test's) refuses, naming that merge.
qfresh; rm -rf "${P}/.swarm/merge-waiters"; rate_spent 15; qread "${FX}/queue.2" MERGED false null - "${M}"
t0=${SECONDS}; bg_merge SWARM_MERGE_POLL=0
check "a spent budget on a queue read: says it waits until the reset, the PR still queued" saw_wait
claim="$(cd "${P}" && env -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" _merge-waiter claim o/r 7 "$$" "merge ${URL}" 2>&1)" || true
rc=0; wait "${mpid}" || rc=$?; part1=$((SECONDS - t0))
is "a spent budget waited out: exits 0" 0 "${rc}"
check "a spent budget waited out: merges the head that was checked" said "merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa)"
check "a spent budget waited out: auto-merge never turned off, never dequeued" bash -c "! grep -qE 'disablePullRequestAutoMerge|dequeuePullRequest' '${ROOT}/gh.log'"
is "a spent budget waited out: two queue reads, the refused one and the merged one, none during the wait" 2 "$(queue_reads)"
check "a claim from another pid during the wait: refuses, naming the merge that waits" \
  starts "${claim}" "held another swarm.sh merge already waits on ${URL} (pid ${mpid}, swarm.sh merge ${URL}, since "
# Part 2: the budget resets 60 s on, and the whole wait's limit, 10 s, runs out during that wait: merge
# ends on merge_look's limit line, with auto-merge off and the PR out of the queue.
qfresh; rm -rf "${P}/.swarm/merge-waiters"; rate_spent 60; qread "${FX}/queue" OPEN true "${WAITING}" "${G}" -
t0=${SECONDS}; bg_merge SWARM_MERGE_POLL=1 SWARM_MERGE_WAIT_LIMIT=10
check "the whole wait's limit during a reset wait: says it waits until the reset" saw_wait
rc=0; wait "${mpid}" || rc=$?; part2=$((SECONDS - t0))
is "the whole wait's limit during a reset wait: exits non-zero" 1 "${rc}"
check "the whole wait's limit during a reset wait: ends on the limit line, and what the stop did" \
  logged "^merge s timed out: this run has waited on ${URL} for .*, past merge's limit of 10s on the whole wait; nothing was merged: run this swarm.sh merge again; auto-merge is off and it is out of the merge queue$"
check "the whole wait's limit during a reset wait: both stop calls made" bash -c "grep -q disablePullRequestAutoMerge '${ROOT}/gh.log' && grep -q dequeuePullRequest '${ROOT}/gh.log'"
is "the whole wait's limit during a reset wait: two queue reads, the refused one and the stop's own, none during the wait" 2 "$(queue_reads)"
is "the whole wait's limit during a reset wait: ends at the limit, not at the reset 60 s on" yes "$( (( part2 < 40 )) && echo yes || echo no)"
echo "rate-limit wait case: part 1 took ${part1} s, part 2 ${part2} s"
# A null repository on the queue read is a failed read, tried again, not a crash.
fresh; echo '{"data":{"repository":null}}' > "${FX}/mq.1"; merge "${URL}"
is "a null repository on the queue read: read again, then merges" "0|2" "${rc}|$(grep -c mergeQueue "${ROOT}/gh.log")"
# --release on a base with a merge queue, merge_admin off, whose read of the queue's entries finds
# none (this stub answers it as the queue read): refused, naming the read, with no merge, no enqueue
# and never --admin. tests/merge_release_queue_test.sh has the release that joins the queue.
release_pr; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"; echo '[{"type":"merge_queue"}]' > "${FX}/rules"
merge --release "${URL}"
refused "--release on a base with a merge queue, merge_admin off" "--release: cannot read the merge queue on main (an answer with no queue entries), so #7 was not enqueued"
check "--release on a base with a merge queue, merge_admin off: never passes --admin" bash -c "! grep -q -- '--admin' '${ROOT}/gh.log'"
# A queue that cannot be read (three tries) refuses: a direct merge would enqueue unwatched.
fresh; touch "${FX}/mq.fail"; merge "${URL}"
refused "a queue that cannot be read" "could not read whether main has a merge queue"
is "a queue that cannot be read: tried three times" 3 "$(grep -c mergeQueue "${ROOT}/gh.log")"
# The review rule's own settings: thread resolution, and merge methods that leave out the one used.
fresh "merge_admin = on"; echo '[{"type":"pull_request","parameters":{"required_review_thread_resolution":true}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, the review rule's required_review_thread_resolution" "pull_request's required_review_thread_resolution"
fresh "merge_admin = on"; echo '[{"type":"pull_request","parameters":{"required_review_thread_resolution":false,"allowed_merge_methods":["merge","rebase"]}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, allowed_merge_methods without squash" "allowed_merge_methods (merge, rebase, not squash)"
fresh "merge_admin = on"; echo '[{"type":"pull_request","parameters":{"allowed_merge_methods":["squash"]}}]' > "${FX}/rules"; merge "${URL}"
is "merge_admin = on, allowed_merge_methods with squash: exits 0" 0 "${rc}"
# Classic fields outside the known-safe set are refused, whatever their name.
fresh "merge_admin = on"; echo '{"required_widget_review":{"enabled":true},"allow_force_pushes":{"enabled":true}}' > "${FX}/branch"
merge "${URL}"; refused "merge_admin = on, an unknown classic field enabled" "branch protection required_widget_review, which --admin would skip"
check "merge_admin = on, an unknown classic field: not allow_force_pushes, which is safe" bash -c "! grep -q allow_force_pushes '${ROOT}/out'"
fresh "merge_admin = on"; echo '{"required_widget_review":{"enabled":false},"enforce_admins":{"enabled":true}}' > "${FX}/branch"; merge "${URL}"
is "merge_admin = on, an unknown classic field disabled: exits 0" 0 "${rc}"
# Branch protection's 404 is unprotected only when GitHub says so; Not Found (no access) refuses.
fresh "merge_admin = on"; rm "${FX}/branch.404"
merge "${URL}"; refused "merge_admin = on, branch protection Not Found" "Not Found (HTTP 404)"


finish merge-queue
