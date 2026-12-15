#!/usr/bin/env bash
# merge_requeue_test.sh — a merge queue that drops a PR on a test the PR does not touch: swarm.sh merge
# requeues the same head once (queue_flake in bin/lib/merge.sh, the binary's _ci-gate requeue), and a
# second dequeue, or a failing file the PR changes, stops as a dequeue always has. A board-only PR is
# requeued though its head ran no test, and a code PR whose head did not run the file is not. On
# merge_fixture.sh, as merge_queue_test.sh is.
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

# The fixture's gh answers everything but the reads requeue adds: a job's log (${FX}/log.<job>, its
# reads counted in log.<job>.n, failing past ${FX}/log.<job>.max), run 900 (${FX}/run.900) and its
# workflow's text (${FX}/ci.yml). This gh answers those and hands the rest to the fixture's.
mv "${ROOT}/bin/gh" "${ROOT}/bin/gh-fixture"
cat > "${ROOT}/bin/gh" <<STUB
#!/usr/bin/env bash
FX="${FX}"; LOG="${ROOT}/gh.log"
STUB
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  "api --allow-escape-sequences repos/o/r/actions/jobs/"*/logs)
    echo "$*" >> "${LOG}"; j="${3#repos/o/r/actions/jobs/}"; j="${j%/logs}"
    n=$(( $(cat "${FX}/log.${j}.n" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${FX}/log.${j}.n"
    if [ -e "${FX}/log.${j}.max" ] && [ "${n}" -gt "$(cat "${FX}/log.${j}.max")" ]; then echo "gh: read past its max" >&2; exit 1; fi
    cat "${FX}/log.${j}" ;;
  "api repos/o/r/actions/runs/900") echo "$*" >> "${LOG}"; cat "${FX}/run.900" ;;
  *"repos/o/r/contents/.github/workflows/ci.yml?ref="*) echo "$*" >> "${LOG}"; cat "${FX}/ci.yml" ;;
  *) exec "$(dirname "$0")/gh-fixture" "$@" ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# jobrun <name> <conclusion> <job> — an Actions check run of run 900 with that job's URL.
jobrun() {
  printf '{"name":"%s","status":"completed","conclusion":"%s","html_url":"https://github.com/o/r/actions/runs/900/job/%s"}' "$1" "$2" "$3"
}
# stamped <line>... — the lines as a job's log holds them, a timestamp first.
stamped() { printf '2026-12-09T06:24:14.9964726Z %s\n' "$@"; }

FLAKY=tests/upgrade_detached_test.sh
REASON=failed_checks
# rfresh — a merge queue on main, and a merge group whose test-shard (3) failed on ${FLAKY} alone,
# with test, the job that needs every shard, red after it; the PR changes only bin/x.sh. On the
# head, test-shard (1) ran ${FLAKY} green.
rfresh() {
  fresh; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
  echo '[{"filename":"bin/x.sh","status":"modified"}]' > "${FX}/files"
  checks "${FX}/${G}.checks" "$(jobrun "test-shard (3)" failure 11)" "$(jobrun test failure 12)" "$(jobrun shellcheck success 13)"
  statuses "${FX}/${G}.status"
  checks "${FX}/${H1}.checks" "$(jobrun "test-shard (1)" success 21)" "$(jobrun test success 22)"
  stamped "ok   tests/a_test.sh 3s" "FAIL ${FLAKY} 136s" "---- ${FLAKY}" "FAIL a start that hangs is cut off" > "${FX}/log.11"
  stamped "Run [ RESULT = success ]" "##[error]Process completed with exit code 1." > "${FX}/log.12"
  stamped "ok   ${FLAKY} 120s" > "${FX}/log.21"
  printf 'name: CI\non:\n  merge_group:\njobs:\n  test-shard:\n    runs-on: ubuntu-latest\n  test:\n    needs: test-shard\n    if: always()\n' > "${FX}/ci.yml"
  # GitHub's queue branch ends with the base's commit the group was built on, not the PR's head.
  printf '{"event":"merge_group","head_branch":"gh-readonly-queue/main/pr-7-%s","head_sha":"%s","path":".github/workflows/ci.yml"}\n' "${M}" "${G}" > "${FX}/run.900"
}
DEQUEUED="merge s dequeued (${REASON}): test-shard (3) (failure) https://github.com/o/r/actions/runs/900/job/11; test (failure) https://github.com/o/r/actions/runs/900/job/12"

# The queue drops it on ${FLAKY}, which the PR does not touch and which passed on its head: requeued once,
# and the second run merges.
rfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "${REASON}"
qread "${FX}/queue.3" OPEN true null "${G}" -; qread "${FX}/queue.4" MERGED false null - "${M}"
merge "${URL}"
is "a flake: exits 0" 0 "${rc}"
is "a flake: requeued once, then merged" "merge s requeued (flake: ${FLAKY})|merge s ok" "$(events | grep '^merge ' | paste -sd'|' -)"
is "a flake: the same head enqueued twice" 2 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"
check "a flake: says it requeued and why" said "requeued: #7 at 1111111, once: the merge queue's run failed only on ${FLAKY}"
check "a flake: the merge lock is freed again after the second enqueue" bash -c "! ls -d '${P}'/.swarm/merge-*.lock 2>/dev/null"

# main goes red (its head TIP's lint) while the PR is queued: the flake's second enqueue reads the base
# again under the lock, so the PR is refused and enqueued once. If the requeue skipped that read, it
# would enqueue again and merge.
rfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "${REASON}"
qread "${FX}/queue.3" OPEN true null "${G}" -; qread "${FX}/queue.4" MERGED false null - "${M}"
checks "${FX}/tip-red" "$(run lint completed failure)"; echo "cp '${FX}/tip-red' '${FX}/${TIP}.checks'" > "${FX}/on-checks.${G}"
merge "${URL}"
is "a base gone red while queued: exits non-zero" 1 "${rc}"
check "a base gone red while queued: the requeue names the red base" said "main is red at ${TIP:0:7}: lint (failure)"
is "a base gone red while queued: enqueued once" 1 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"

# A second failure on the same file: the second dequeue stops as a dequeue always has. The log reads
# stop after the first judgement's, so a second requeue's read would fail rather than loop.
rfresh; echo 1 > "${FX}/log.11.max"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "${REASON}"
qread "${FX}/queue.3" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false null - - "${REASON}"
merge "${URL}"
is "a second failure: exits non-zero" 1 "${rc}"
is "a second failure: the queue's run judged once" 1 "$(cat "${FX}/log.11.n")"
is "a second failure: one requeue, then today's dequeue line" "merge s requeued (flake: ${FLAKY})|${DEQUEUED}" "$(events | grep '^merge ' | paste -sd'|' -)"

# A failing file the PR changes: never requeued.
rfresh; echo "[{\"filename\":\"${FLAKY}\",\"status\":\"modified\"}]" > "${FX}/files"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false null - - "${REASON}"
merge "${URL}"
is "a file the PR changes: exits non-zero" 1 "${rc}"
is "a file the PR changes: no requeue, today's dequeue line" "${DEQUEUED}" "$(events | grep '^merge ' | paste -sd'|' -)"
check "a file the PR changes: says why it did not requeue" said "not requeued: #7 changes ${FLAKY}, which failed"
is "a file the PR changes: enqueued once" 1 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"

# A code PR whose head did not run ${FLAKY}: never requeued, as nothing shows it passed there.
rfresh; stamped "ok   tests/a_test.sh 3s" > "${FX}/log.21"; stamped "Run [ RESULT = success ]" > "${FX}/log.22"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false null - - "${REASON}"
merge "${URL}"
is "a code PR, the file not run on its head: exits non-zero" 1 "${rc}"
check "a code PR, the file not run on its head: says why it did not requeue" said "not requeued: ${FLAKY} did not pass on the head 1111111"
is "a code PR, the file not run on its head: enqueued once" 1 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"

# rbfresh — rfresh for a board-only PR, which changes only its story file, so CI ran no test on its
# head: no job there ran ${FLAKY}.
rbfresh() {
  rfresh; echo '[{"filename":"docs/stories/s.md","status":"modified"}]' > "${FX}/files"
  stamped "board-only: true (every path is under docs/)" > "${FX}/log.21"
}

# The queue drops a board-only PR on ${FLAKY}: requeued once all the same, and the second run merges.
rbfresh; qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "${REASON}"
qread "${FX}/queue.3" OPEN true null "${G}" -; qread "${FX}/queue.4" MERGED false null - "${M}"
merge "${URL}"
is "a board-only PR: exits 0" 0 "${rc}"
is "a board-only PR: requeued once, then merged" "merge s requeued (flake: ${FLAKY})|merge s ok" "$(events | grep '^merge ' | paste -sd'|' -)"
is "a board-only PR: the same head enqueued twice" 2 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"
check "a board-only PR: says it requeued and why" said "requeued: #7 at 1111111, once: the merge queue's run failed only on ${FLAKY}, which #7 cannot have broken: it changes only the board's files"

# A board-only PR dropped twice: the second dequeue stops as a dequeue always has.
rbfresh; echo 1 > "${FX}/log.11.max"
qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" OPEN false null - - "${REASON}"
qread "${FX}/queue.3" OPEN true null "${G}" -; qread "${FX}/queue" OPEN false null - - "${REASON}"
merge "${URL}"
is "a board-only PR dropped twice: exits non-zero" 1 "${rc}"
is "a board-only PR dropped twice: the queue's run judged once" 1 "$(cat "${FX}/log.11.n")"
is "a board-only PR dropped twice: one requeue, then today's dequeue line" "merge s requeued (flake: ${FLAKY})|${DEQUEUED}" "$(events | grep '^merge ' | paste -sd'|' -)"
is "a board-only PR dropped twice: enqueued twice" 2 "$(grep -cxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log")"

finish merge-requeue
