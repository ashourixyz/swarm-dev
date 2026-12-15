#!/usr/bin/env bash
# merge_main_ci_test.sh — merge_test.sh's cases on the wait for main's CI after the merge: a red required
# check's failed jobs rerun once, each run's own rerun, workflows that have no run yet or that path filters
# keep off the merge commit, and reads of main's CI that fail or come back cut short; through a merge
# queue, the queue's run on the pushed commit standing for CI on main; on a board outside a git repo,
# the fix-main story's repo: line, and one story for two reds. On merge_fixture.sh, as merge_test.sh is.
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

# test red in run 99, attempt 1: its failed jobs are rerun once, and the rerun (rerun.99) writes attempt 2.
red_test() { # <conclusion of the rerun> — test red in run 99; its rerun ends <conclusion>
  required_test
  checks "${FX}/${M}.checks" '{"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/99/job/5"}'
  wfruns "${FX}/${M}.runs" "{\"id\":99,\"run_attempt\":1,\"name\":\"ci\",\"status\":\"completed\",\"conclusion\":\"failure\",\"path\":\".github/workflows/ci.yml\",\"head_sha\":\"${M}\",\"html_url\":\"https://github.com/o/r/actions/runs/99\"}"
  echo completed > "${FX}/run.99.status"
  printf 'test\tRun tests\t2026-10-18T10:00:01.1Z FAIL tests/codex_test.sh\n' > "${FX}/run.99.log"
  cat > "${FX}/rerun.99" <<EOF
printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"$1","html_url":"https://github.com/o/r/actions/runs/99/job/6"}]}' > "${FX}/${M}.checks"
printf '{"total_count":1,"workflow_runs":[{"id":99,"run_attempt":2,"name":"ci","status":"completed","conclusion":"$1","path":".github/workflows/ci.yml","head_sha":"${M}","html_url":"https://github.com/o/r/actions/runs/99"}]}' > "${FX}/${M}.runs"
EOF
}
red_test success; merge "${URL}"
is "a required check red once, green on its rerun: exits 0" 0 "${rc}"
check "a required check red once, green on its rerun: reran run 99's failed jobs once" \
  test "$(grep -c '^run rerun 99 --failed --repo o/r$' "${ROOT}/gh.log")" = 1
check "a required check red once, green on its rerun: flaky line with attempt 1's FAIL line" \
  said "flaky: test (FAIL tests/codex_test.sh), green on rerun"
check "a required check red once, green on its rerun: attempt 1's log read, with no wait on the run's status" \
  bash -c "grep -qF 'run view 99 --repo o/r --attempt 1 --log-failed' '${ROOT}/gh.log' && ! grep -q 'run view 99 --repo o/r --json status' '${ROOT}/gh.log'"
check "a required check red once, green on its rerun: a flake logged, no fix-main" \
  and_logged '^flake s test https://github.com/o/r/actions/runs/99: FAIL tests/codex_test.sh$' bash -c "! grep -q fix-main '${ROOT}/out' && [ ! -e '${FM}' ]"
# With no required checks every check counts, the run ci too: green on its rerun, it is flaky as well.
red_test success; echo '[]' > "${FX}/rules"; merge "${URL}"
check "no required checks, test and its run red once, green on their rerun: flaky" \
  bash -c "[ ${rc} = 0 ] && grep -q '^flaky: test; ci (' '${ROOT}/out'"
red_test failure; merge "${URL}"
is "a required check red twice: exits non-zero" 1 "${rc}"
check "a required check red twice: reran once, no flake" \
  bash -c "[ \"\$(grep -c '^run rerun 99' '${ROOT}/gh.log')\" = 1 ] && ! grep -q '^flake' <(cut -f2 '${P}/.swarm/events.tsv')"
check "a required check red twice: fix-main says the rerun failed too, with the CI output" \
  bash -c "grep -qx 'fix-main: test (failure) on ${M:0:7}' '${ROOT}/out' && grep -qF \"  note: Run 99's failed jobs were rerun once, and the rerun failed too\" '${ROOT}/out' \
    && grep -qF \"note: Run 99's failed jobs were rerun once, and the rerun failed too\" '${FM}'"
# A 5xx on a rerun is a missed poll: the rerun is tried again, and goes green.
red_test success; : > "${FX}/rerun-502"; merge "${URL}"
check "a 5xx on a rerun: tried again, green, flaky, no fix-main" \
  bash -c "[ ${rc} = 0 ] && [ \"\$(grep -c '^run rerun 99' '${ROOT}/gh.log')\" = 2 ] && grep -q '^flaky: test (FAIL' '${ROOT}/out' && [ ! -e '${FM}' ]"
# A known red is red when the wait runs out: its rerun still running, or never started for a 5xx.
red_test success
echo "printf '{\"total_count\":1,\"check_runs\":[%s]}' '$(job test queued '' 99/job/6)' > '${FX}/${M}.checks'
printf '{\"total_count\":1,\"workflow_runs\":[{\"id\":99,\"run_attempt\":2,\"name\":\"ci\",\"status\":\"in_progress\",\"path\":\".github/workflows/ci.yml\",\"head_sha\":\"${M}\"}]}' > '${FX}/${M}.runs'" > "${FX}/rerun.99"
merge SWARM_MERGE_CI_SECONDS=0.5 SWARM_MERGE_POLL=0.25 "${URL}"
check "a rerun still running when the wait runs out: red, naming the rerun under way, fix-main" \
  and_logged '^main-ci s red test (failure)' bash -c "[ ${rc} = 1 ] && grep -qF \"note: A rerun of run 99's failed jobs is under way\" '${FM}'"
red_test success; : > "${FX}/rerun-502.keep"; merge SWARM_MERGE_CI_SECONDS=0.5 SWARM_MERGE_POLL=1 "${URL}"
check "a rerun that only meets 5xx until the wait runs out: red, fix-main" \
  and_logged '^main-ci s red test (failure)' bash -c "[ ${rc} = 1 ] && [ -e '${FM}' ]"
# --- A board outside a git repo. Story s names no repo:, so the fix-main story names the red repo's folder,
# or swarm.sh story finds no repo for it. With no ancestry to judge two reds by, a second red takes the
# open story into its own, so one story holds both.
M2=eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee   # a second red merge commit
red_at() { # <sha> <run> — the merge commit is <sha>, test red in run <run> there, and red again on its rerun
  echo "$1" > "${FX}/oid"
  checks "${FX}/$1.checks" "$(job test completed failure "$2/job/5")"; statuses "${FX}/$1.status"
  wfruns "${FX}/$1.runs" "{\"id\":$2,\"run_attempt\":1,\"name\":\"ci\",\"status\":\"completed\",\"conclusion\":\"failure\",\"path\":\".github/workflows/ci.yml\",\"head_sha\":\"$1\",\"html_url\":\"https://github.com/o/r/actions/runs/$2\"}"
  echo completed > "${FX}/run.$2.status"
  printf 'test\tRun tests\t2026-10-18T10:00:01.1Z FAIL tests/run%s_test.sh\n' "$2" > "${FX}/run.$2.log"
  cat > "${FX}/rerun.$2" <<EOF
printf '{"total_count":1,"check_runs":[%s]}' '$(job test completed failure "$2/job/6")' > "${FX}/$1.checks"
printf '{"total_count":1,"workflow_runs":[{"id":$2,"run_attempt":2,"name":"ci","status":"completed","conclusion":"failure","path":".github/workflows/ci.yml","head_sha":"$1","html_url":"https://github.com/o/r/actions/runs/$2"}]}' > "${FX}/$1.runs"   # vacuous-test: ok, the heredoc fills in the run id
EOF
}
# The project is no clone while its .git waits beside it; the red repo o/r is r, beside the project.
required_test; red_at "${M}" 99; mv "${P}/.git" "${ROOT}/proj.git"; merge "${URL}"
check "a board outside a git repo: the fix-main story's repo: line names the red repo, r" grep -qx 'repo: r' "${FM}"
echo OPEN > "${FX}/state"; echo null > "${FX}/mergecommit"; item s "status: review" "prs: ${URL}"; red_at "${M2}" 98
# The two merges race: the second passes red_base before the first's story is written, which lands while
# the second waits on CI (on-merge). With the first story on the board, red_base refuses the second merge.
mv "${FM}" "${ROOT}/fm-first.md"; echo "mv '${ROOT}/fm-first.md' '${FM}'" > "${FX}/on-merge"; merge "${URL}"
F2="${P}/docs/stories/fix-main-${M2:0:7}.md"
(cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next > "${ROOT}/next.out" 2>&1) || true
mv "${ROOT}/proj.git" "${P}/.git"
is "a second red on the same repo and base: one fix-main story, the newer red's" "fix-main-${M2:0:7}.md" \
  "$(cd "${P}/docs/stories" && echo fix-main-*.md)"
check "a second red: its story holds both reds and both FAIL lines, the newer first" \
  bash -c "grep -qF 'CI on main at ${M2} is red' '${F2}' && grep -qxF '## Also red at ${M:0:7}' '${F2}' && grep -qF 'CI on main at ${M} is red' '${F2}' \
    && [ \"\$(grep -x 'FAIL tests/run9[89]_test.sh' '${F2}' | paste -sd' ' -)\" = 'FAIL tests/run98_test.sh FAIL tests/run99_test.sh' ]"
check "a second red: the first story retires as moved, saying so" \
  and_logged "^fix-main fix-main-${M:0:7} retired: moved into fix-main-${M2:0:7}\$" said "retired: fix-main-${M:0:7} (moved into fix-main-${M2:0:7}"
check "a second red: next names the newer red's story first" grep -qx "fix-main fix-main-${M2:0:7}" "${ROOT}/next.out"
rm -rf "${P}/docs/stories/done"   # what the board outside a repo kept of s and the first story
# A board outside the project's repo, the project the red repo's clone: its own folder, proj, not r.
required_test; red_at "${M}" 99; mkdir -p "${ROOT}/board/stories"; mv "${S}" "${ROOT}/board/stories/s.md"
printf '%s\n' "merge = agent" "board_dir = ${ROOT}/board" > "${P}/.claude/swarm/config"; merge "${URL}"
check "a board outside the project's repo, the project the red repo: the fix-main story's repo: line names the project's folder" \
  grep -qx 'repo: proj' "${ROOT}/board/stories/fix-main-${M:0:7}.md"
rm -rf "${ROOT}/board"
# Each run gets its own rerun: lint (run 98) goes red only after test's run 99 was rerun.
required_test; echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"lint"}]}}]' > "${FX}/rules"
checks "${FX}/${M}.checks" "$(job test completed failure 99/job/5)" "$(job lint in_progress '' 98/job/1)"
echo "printf '{\"total_count\":2,\"check_runs\":[%s,%s]}' '$(job test completed success 99/job/6)' '$(job lint completed failure 98/job/1)' > '${FX}/${M}.checks'" > "${FX}/rerun.99"
echo "printf '{\"total_count\":2,\"check_runs\":[%s,%s]}' '$(job test completed success 99/job/6)' '$(job lint completed success 98/job/2)' > '${FX}/${M}.checks'" > "${FX}/rerun.98"
merge "${URL}"
is "a second run red after the first was rerun: exits 0" 0 "${rc}"
check "a second run red after the first was rerun: each run rerun once, each flaky" \
  bash -c "grep -qx 'run rerun 99 --failed --repo o/r' '${ROOT}/gh.log' && grep -qx 'run rerun 98 --failed --repo o/r' '${ROOT}/gh.log' \
    && [ \"\$(grep -c '^run rerun' '${ROOT}/gh.log')\" = 2 ] && grep -q '^flaky: test ' '${ROOT}/out' && grep -q '^flaky: lint ' '${ROOT}/out'"
fresh; checks "${FX}/${M}.checks" "$(run test in_progress)"; start=${SECONDS}
merge SWARM_MERGE_CI_SECONDS=0.5 SWARM_MERGE_POLL=0.25 "${URL}"
is "pending main: exits non-zero" 1 "${rc}"
check "pending main: within 10 s" test $((SECONDS - start)) -lt 10
check "pending main: main-ci s timeout" logged '^main-ci s timeout'
is "pending main: one merge line" 1 "$(merge_lines)"
fresh; wfruns "${FX}/${M}.runs"; merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
is "a workflow with no run on the merge commit: exits non-zero" 1 "${rc}"
check "a workflow with no run on the merge commit: main-ci timeout naming it" logged '^main-ci s timeout (.github/workflows/ci.yml (no run'
fresh; wfruns "${FX}/${M}.runs" "$(run ci completed success "${H2}")"; merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
check "a green run on another SHA does not count: main-ci timeout" logged '^main-ci s timeout'
# A fast workflow is green before a slower one has a run; the slow one then fails.
fresh; workflows ci slow; wfruns "${FX}/${M}.runs.1" "$(run ci completed success)"
wfruns "${FX}/${M}.runs" "$(run ci completed success)" "$(run slow completed failure)"; merge "${URL}"
is "a slow workflow failing after a fast green one: exits non-zero" 1 "${rc}"
check "a slow workflow failing after a fast green one: main-ci red names it" logged '^main-ci s red slow (failure)'
fresh; workflows ci tags; printf 'on:\n  push:\n    tags: [v*]\n' > "${FX}/wf.tags.yml"; merge "${URL}"
is "a tag-only workflow is not waited for" 0 "${rc}"
# Path filters, against the files the PR changes (docs/stories/s.md).
paths() { # <name> <key> <pattern> — workflow <name> also runs on push to main, filtered by <key>
  workflows ci "$1"; printf 'on:\n  push:\n    branches: [main]\n    %s:\n      - %s\n' "$2" "$3" > "${FX}/wf.$1.yml"
}
fresh; paths code paths 'bin/**'; merge "${URL}"
is "a workflow whose paths the PR misses is not waited for" 0 "${rc}"
fresh; paths nodocs paths-ignore 'docs/**'; merge "${URL}"
is "a workflow whose paths-ignore covers every file the PR changes is not waited for" 0 "${rc}"
fresh; paths docs paths "'docs/**'"; merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
check "a workflow whose paths the PR touches is waited for: main-ci timeout" logged '^main-ci s timeout (.github/workflows/docs.yml (no run'
fresh; paths go paths "'**/*.go'"; echo '[{"filename":"main.go"}]' > "${FX}/files"; merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
check "**/ matches a file at the root: main-ci timeout" logged '^main-ci s timeout (.github/workflows/go.yml (no run'
fresh; workflows ci multi; printf 'on:\n  push:\n    branches: [\n      main ]\n' > "${FX}/wf.multi.yml"; merge "${URL}"
check "a [list] over several lines is not skipped: main-ci error naming it" logged '^main-ci s error .github/workflows/multi.yml'
fresh; workflows ci multi; printf 'on: [pull_request,\n  push]\n' > "${FX}/wf.multi.yml"; merge "${URL}"
check "an on: [list] over several lines is not skipped: main-ci error naming it" logged '^main-ci s error .github/workflows/multi.yml'
fresh; paths flat paths "'docs/*'"; merge "${URL}"
is "* stops at /: docs/* does not cover docs/stories/s.md" 0 "${rc}"
# The compare at the pinned head lists all 101 (protected_hold reads the files there), while the PR's
# files API lists one, so ci_gate main cannot tell which paths the PR changes.
fresh; paths code paths 'bin/**'; echo 101 > "${FX}/nfiles"
{ printf '{"files":[{"filename":"docs/stories/s.md","status":"modified"}'; for i in $(seq 2 101); do printf ',{"filename":"docs/f%s.md","status":"modified"}' "${i}"; done; echo ']}'; } > "${FX}/compare.main"
merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
check "with not every file listed, a path-filtered workflow is waited for" logged '^main-ci s timeout (.github/workflows/code.yml (no run'
fresh; touch "${FX}/no-merge-commit"; merge "${URL}"
is "no merge commit: exits non-zero" 1 "${rc}"
is "no merge commit: one merge line, unconfirmed, no main-ci" \
  "merge s unconfirmed (MERGED, no merge commit): gh pr merge ran, but ${URL} does not read as merged; check it by hand" "$(events)"
fresh; touch "${FX}/stays-open"; merge "${URL}"
is "a merge that leaves the PR open: unconfirmed, never 'not merged', no main-ci" \
  "merge s unconfirmed (OPEN): gh pr merge ran, but ${URL} does not read as merged; check it by hand" "$(events)"
check "a merge that leaves the PR open: it read the PR back 5 times" test "$(grep -c '^pr view 7 --repo o/r --json state,mergeCommit' "${ROOT}/gh.log")" = 5
check "a merge that leaves the PR open: says check it by hand" said "check it by hand"
fresh; echo 1 > "${FX}/readback-fails"; merge "${URL}"
is "a read-back that fails once, then reads MERGED: the ok path" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
fresh; touch "${FX}/merge-then-fail"; merge "${URL}"
is "pr merge exits 1 but the PR reads MERGED: the ok path" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
# The merge commit needs no check run of its own when no workflow is expected on it, but ok waits
# out the grace for checks that appear just after the push.
fresh; rm "${FX}/workflows"; checks "${FX}/${M}.checks"; wfruns "${FX}/${M}.runs"; merge "${URL}"
is "no expected workflow and no runs on the merge commit: main-ci ok" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
fresh; rm "${FX}/workflows"; wfruns "${FX}/${M}.runs"; checks "${FX}/${M}.checks.1"
checks "${FX}/${M}.checks" "$(run ext completed failure)"; merge SWARM_MERGE_CI_GRACE=5 "${URL}"
is "nothing expected, a red check appearing within the grace: exits non-zero" 1 "${rc}"
check "nothing expected, a red check appearing within the grace: main-ci red names it" logged '^main-ci s red ext (failure)'
fresh; rm "${FX}/workflows"; checks "${FX}/${M}.checks"; wfruns "${FX}/${M}.runs"; merge SWARM_MERGE_CI_GRACE=1 SWARM_MERGE_POLL=0.2 "${URL}"
is "nothing at all through the grace: main-ci ok" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "nothing at all through the grace: read more than once" test "$(cat "${FX}/${M}.checks.n")" -gt 1
# A truncated contents answer is a missed read too.
fresh; echo '[{"name":' > "${FX}/workflows.1"; merge "${URL}" # vacuous-test: ok, cut off on purpose
is "one unreadable .github/workflows listing between good reads: main-ci ok" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
fresh; echo '[{"name":"ci.yml"}]' > "${FX}/workflows.1"; merge "${URL}"
is "one listing missing its keys between good reads: main-ci ok" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
# A failed read is a missed poll; three in a row end the wait.
fresh; checks "${FX}/${M}.checks.1" "$(run test in_progress)"; touch "${FX}/${M}.checks.2.fail"; merge "${URL}"
is "one failed read between pending and green: main-ci ok" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
fresh; touch "${FX}/${M}.checks.1.fail" "${FX}/${M}.checks.2.fail" "${FX}/${M}.checks.3.fail"; merge "${URL}"
is "three failed reads in a row: exits non-zero" 1 "${rc}"
check "three failed reads in a row: main-ci error" logged '^main-ci s error .*3 reads in a row failed'
fresh; workflows ci comma; printf "on:\n  push:\n    paths: ['data/a,b.csv']\n" > "${FX}/wf.comma.yml"; merge "${URL}"
check "a quoted entry holding a comma is not split: main-ci error naming it" logged '^main-ci s error .github/workflows/comma.yml: .*comma is not read'
for v in "*branches" "[main, *other]" "&b [main]"; do
  fresh; workflows ci alias; printf 'on:\n  push:\n    branches: %s\n' "${v}" > "${FX}/wf.alias.yml"; merge "${URL}"
  check "an anchor or alias (branches: ${v}) is not read as a glob: main-ci error naming it" logged '^main-ci s error .github/workflows/alias.yml'
done
fresh; workflows ci alias; printf 'on:\n  push:\n    branches:\n      - *b\n' > "${FX}/wf.alias.yml"; merge "${URL}"
check "an alias in a block list is not read as a glob: main-ci error naming it" logged '^main-ci s error .github/workflows/alias.yml'
fresh; workflows ci star; printf "on:\n  push:\n    branches: ['*']\n" > "${FX}/wf.star.yml"; merge SWARM_MERGE_CI_SECONDS=0.5 "${URL}"
check "a quoted '*' is a glob, not an alias: the workflow is waited for" logged '^main-ci s timeout (.github/workflows/star.yml (no run'

# --- Through a merge queue, the queue's run on the commit it pushed (${M}) may stand for CI on main:
# the binary's _ci-gate queue-main says so, and merge waits on no ci_gate main.
B40=dddddddddddddddddddddddddddddddddddddddd   # main before the queue's push of ${M}
# gjob <name> <status> <conclusion> — a check run on ${M} in the merge queue's check suite (501).
gjob() { printf '{"name":"%s","status":"%s","conclusion":"%s","html_url":"https://github.com/o/r/runs/%s","check_suite":{"id":501},"app":{"id":15368}}' "$@" "$1"; }
# qcover_fx — on top of fresh: a merge queue on main (its entries empty, for --release) that requires
# test; the queue's run of ci.yml green on ${M}, test with it; its push of ${M} onto ${B40}, changing
# the PR's file. The PR reads in the queue once, then merged at ${M}.
qcover_fx() {
  echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1","entries":{"totalCount":0,"nodes":[]}}}}}' > "${FX}/mq"
  echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
  checks "${FX}/${G}.checks" "$(run test completed success)"; statuses "${FX}/${G}.status"
  checks "${FX}/${M}.checks" "$(gjob test completed success)"
  wfruns "${FX}/mgruns" "{\"id\":601,\"name\":\"ci\",\"path\":\".github/workflows/ci.yml\",\"head_sha\":\"${M}\",\"event\":\"merge_group\",\"status\":\"completed\",\"conclusion\":\"success\",\"check_suite_id\":501}"
  printf '[{"before":"%s","after":"%s","activity_type":"merge_queue_merge"}]\n' "${B40}" "${M}" > "${FX}/activity"
  echo "{\"files\":$(cat "${FX}/files")}" > "${FX}/compare.${B40}...${M}"
  qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - "${M}"
}
qcover() { fresh; qcover_fx; }
# pushonly — release.yml on main too, run on a push to main alone: the queue never runs it.
pushonly() { workflows ci release; printf 'name: release\non:\n  push:\n    branches: [main]\n' > "${FX}/wf.release.yml"; }
# prun <file> <status> [conclusion] — <file> holds one push run of release.yml on ${M}, pushed to main.
prun() {
  local c=null; [[ -z "${3:-}" ]] || c="\"$3\""
  wfruns "$1" "{\"id\":700,\"name\":\"release\",\"path\":\".github/workflows/release.yml\",\"head_sha\":\"${M}\",\"head_branch\":\"main\",\"event\":\"push\",\"status\":\"$2\",\"conclusion\":${c},\"html_url\":\"https://github.com/o/r/actions/runs/700\"}"
}
asked_queue() { grep -qF "event=merge_group" "${ROOT}/gh.log"; }   # the merge ran queue-main
main_waited() { grep -qF "actions/runs?head_sha=${M}&per_page=100" "${ROOT}/gh.log"; }   # ci_gate main read CI on ${M}
QOK='main-ci: ok (queue run on aaaaaaa)'

qcover; pushonly; prun "${FX}/wfruns.release.yml.1" in_progress; prun "${FX}/wfruns.release.yml" completed success
merge "${URL}"
is "queue run covers main: exits 0" 0 "${rc}"
check "queue run covers main: prints ${QOK}" grep -qxF "${QOK}" "${ROOT}/out"
is "queue run covers main: logs it" "merge s ok|main-ci s ok (queue run on aaaaaaa)|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "queue run covers main: polls the push-only release.yml until green, and no workflow the queue ran" \
  bash -c "[ \"\$(grep -cF 'actions/workflows/release.yml/runs?head_sha=${M}&event=push' '${ROOT}/gh.log')\" = 2 ] \
    && ! grep -qF 'actions/workflows/ci.yml/runs' '${ROOT}/gh.log' && ! grep -qF 'actions/runs?head_sha=${M}&per_page=100' '${ROOT}/gh.log'"
qcover; rm "${S}"; merge --board "${URL}"
check "a covered --board merge: ${QOK}, then its ready_tell step" \
  bash -c "[ ${rc} = 0 ] && grep -qxF '${QOK}' '${ROOT}/out' && grep -qF 'no conductor started for ${URL}: the board' '${ROOT}/out'"
# The fix's own PR (fix_pr), as no other story PR merges while the red's fix is open.
qcover; fix_pr; printf '2026-10-18T10:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "${H2}" >> "${P}/.swarm/events.tsv"
item "fix-main-${H2:0:7}" "status: ready" "kind: code"; merge "${URL}"
check "a covered merge after a red main: main-green, and its unstarted fix-main story retired" \
  and_logged "^main-green ${M} o/r main ${H2}\$" bash -c "grep -qxF '${QOK}' '${ROOT}/out' && [ ! -e '${P}/docs/stories/fix-main-${H2:0:7}.md' ]"
# A queue that does not stand for main, or a push-only run that goes red, waits as a direct merge does:
# the same CI lines and exit as the same merge with no queue.
ci_lines() { grep -E '^(main-ci|warning|fix-main):' "$1" | paste -sd'|' - || true; }
QOUT="${ROOT}/queued.out"; QLOG="${ROOT}/queued.gh.log"; QRC=0   # as_direct's queued merge: its output, gh calls and exit
as_direct() { # <case> <setup> — the queued merge, after <setup>, waits for CI on main as the direct one does
  qcover; "$2"; merge "${URL}"; QRC="${rc}"; cp "${ROOT}/out" "${QOUT}"; cp "${ROOT}/gh.log" "${QLOG}"
  check "$1: asked the queue, then waited for CI on main itself, with no warning about the queue" \
    bash -c "grep -qF 'event=merge_group' '${QLOG}' && grep -qF 'actions/runs?head_sha=${M}&per_page=100' '${QLOG}' && ! grep -qF 'could not tell' '${QOUT}'"
  qcover; "$2"; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"; merge "${URL}"
  is "$1: the CI lines and exit of a direct merge" "${rc}|$(ci_lines "${ROOT}/out")" "${QRC}|$(ci_lines "${QOUT}")"
}
no_group_red() { wfruns "${FX}/mgruns"; checks "${FX}/${M}.checks" "$(gjob test completed failure)"; }
as_direct "no merge_group run on the commit, test red there" no_group_red
check "no merge_group run on the commit, test red there: red and fix-main, as today" \
  bash -c "[ ${QRC} = 1 ] && grep -q '^main-ci: red test (failure)' '${QOUT}' && grep -qxF 'fix-main: test (failure) on aaaaaaa' '${QOUT}'"
push_red() {
  pushonly; prun "${FX}/wfruns.release.yml.1" in_progress; prun "${FX}/wfruns.release.yml" completed failure
  checks "${FX}/${M}.checks" "$(gjob test completed success)" "$(run release completed failure)"
  wfruns "${FX}/${M}.runs" "$(run ci completed success)" "$(run release completed failure)"
}
as_direct "a push-only run pending, then red" push_red
check "a push-only run pending, then red: polled it twice, then main-ci ok with its warning, as today" \
  bash -c "[ \"\$(grep -cF 'actions/workflows/release.yml/runs' '${QLOG}')\" = 2 ] && grep -qxF 'main-ci: ok' '${QOUT}' \
    && grep -q '^warning: release (failure) .* is red on main, which does not require it' '${QOUT}'"
# A queue-main that fails (the binary's entry exits 2): merge says so, then waits for CI on main itself.
# shellcheck disable=SC2016 # $1 and $2 are the stub's, expanded when it runs
printf '#!/bin/sh\n[ "$1 $2" != "_ci-gate queue-main" ] || { echo "queue-main broke" >&2; exit 2; }\nexec "%s" "$@"\n' "${SWARMDEV_BIN:?}" > "${ROOT}/broken-swarm"
chmod +x "${ROOT}/broken-swarm"; qcover; merge SWARMDEV_BIN="${ROOT}/broken-swarm" "${URL}"
check "queue-main failing: a warning naming its exit and line, then CI on main as before" \
  bash -c "[ ${rc} = 0 ] && grep -qx 'main-ci: ok' '${ROOT}/out' \
    && grep -qxF \"warning: could not tell whether the merge queue's run on aaaaaaa stands for CI on main (exit 2: queue-main broke), so merge waits for CI there itself\" '${ROOT}/out'"
qcover; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"; merge "${URL}"
check "a direct merge, with a queue run on its commit that would cover main: never asks, waits for CI on main" \
  bash -c "[ ${rc} = 0 ] && grep -qx 'main-ci: ok' '${ROOT}/out' && ! grep -qE 'event=merge_group|/activity\\?' '${ROOT}/gh.log'"
# --release through a covered queue, in the plugin's own repo: its tag v1.3.0 on ${M}, the five files
# uploaded and prerelease there. release_upgrade sees a green main and updates the plugin.
release_origin
release_pr; qcover_fx; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"
printf '{"object":{"sha":"%s"}}' "${M}" > "${FX}/tagref"; printf '{"object":{"sha":"%s"}}' "${M}" > "${FX}/preref"
l=""; for a in SHA256SUMS swarm-darwin-amd64 swarm-darwin-arm64 swarm-linux-amd64 swarm-linux-arm64; do l+="${l:+,}{\"name\":\"${a}\",\"state\":\"uploaded\"}"; done
echo "{\"assets\":[${l}],\"draft\":false}" > "${FX}/release"; rm -f "${ROOT}/claude.log"
merge --release "${OWN}" < /dev/null
is "a covered --release merge: ${QOK}, then release_upgrade updates the plugin" \
  "0|yes|plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" \
  "${rc}|$(grep -qxF "${QOK}" "${ROOT}/out" && echo yes)|$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"

finish "merge main CI"
