#!/usr/bin/env bash
# merge_ci_budget_test.sh — swarm.sh merge's wait for CI on the base (ci_gate main) stays inside the
# GitHub API budget: merge hands the wait its poll cap, and when several merges wait at once, an older
# one leaves the wait to the newest merge whose commit holds it. The reads' back-off while nothing
# changes is internal/merge's TestMainWaitBacksOffInsideTheBudget.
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

# --- merge hands its wait for CI on the base its poll cap (SWARM_MERGE_POLL_MAX), and keeps a record of
# a story merge's wait under .swarm/main-waits while it waits; a --board merge waits on its own commit
# and keeps none. Each merge runs in the background with CI on ${M} pending until the test flips it
# green, once the wait has read it twice. A spy on the binary (SWARMDEV_BIN) logs ci_gate main's
# arguments, for the cap, and runs the real one. internal/merge's TestMainWaitBacksOffInsideTheBudget
# checks the wait's back-off on a simulated clock.
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this test through make test, which builds one"; exit 1; }
mkdir -p "${ROOT}/spy"
# shellcheck disable=SC2016 # expanded when the spy runs
printf '#!/bin/sh\ncase "$1 $2" in "_ci-gate main") printf "[%%s]" "$@" >> "%s"; echo >> "%s" ;; esac\nexec "%s" "$@"\n' \
  "${ROOT}/spy.log" "${ROOT}/spy.log" "${SWARMDEV_BIN}" > "${ROOT}/spy/swarm"
chmod +x "${ROOT}/spy/swarm"
# main_reads — the wait's reads of the check runs on ${M} so far.
main_reads() { grep -c "commits/${M}/check-runs" "${ROOT}/gh.log" || true; }
recorded() { compgen -G "${P}/.swarm/main-waits/*.json" > /dev/null; }
# pending_merge [arg]... — merge [arg]... ${URL} in the background, CI on ${M} pending; once the wait has
# read it twice (60 s at most), sets rec to the wait records then on disk ("none" for none, else each
# record's repo, sha and pr), flips CI green, and waits for the merge; sets rc.
pending_merge() {
  rm -rf "${P}/.swarm/main-waits"; : > "${ROOT}/spy.log"; rm -f "${ROOT}/rc"
  checks "${FX}/${M}.checks" "$(run test in_progress)"
  ( merge SWARMDEV_BIN="${ROOT}/spy/swarm" PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0.2 SWARM_MERGE_POLL_MAX=0.4 SWARM_MERGE_CI_SECONDS=60 \
      "$@" "${URL}"; echo "${rc}" > "${ROOT}/rc" ) &
  local pm=$! i
  for i in $(seq 600); do [[ $(main_reads) -lt 2 ]] || break; sleep 0.1; done
  [[ ${i} -lt 600 ]] || echo "warning: the wait read CI on ${M:0:7} under twice in 60 s"
  rec=none
  if recorded; then
    rec="$(cat "${P}/.swarm/main-waits/"*.json | python3 -I -c 'import json, sys
print(" ".join("%s %s %s" % (r["repo"], r["sha"], r["pr"]) for r in map(json.loads, sys.stdin)))')"
  fi
  checks "${ROOT}/green" "$(run test completed success)"; mv "${ROOT}/green" "${FX}/${M}.checks"
  wait "${pm}" || true; rc=$(cat "${ROOT}/rc" 2>/dev/null || echo none)
}
fresh; pending_merge
is "a story merge: exits 0" 0 "${rc}"
is "a story merge: its pending wait keeps one record, of its repo, commit and PR" "o/r ${M} 7" "${rec}"
check "a story merge: its wait gets the cap" grep -q '\]\[0\.4\]\[[^]]*\]$' "${ROOT}/spy.log"
check "a wait leaves no record behind" bash -c "[ -z \"\$(ls -A '${P}/.swarm/main-waits' 2>/dev/null)\" ]"
fresh; rm "${S}"; pending_merge --board
is "a --board merge: exits 0" 0 "${rc}"
is "a --board merge: its pending wait keeps no record" none "${rec}"
check "a --board merge: its wait gets the cap" grep -q '\]\[0\.4\]\[[^]]*\]$' "${ROOT}/spy.log"

# --- Two merges' waits at once: A (${M}) merged first, B newer and holding it. A leaves the wait to
# B and exits naming it; B's red prints fix-main: once, from B's merge alone.
B=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb; URL2=https://github.com/o/r/pull/8
fresh
checks "${FX}/${M}.checks" "$(run test in_progress)"; wfruns "${FX}/${M}.runs" "$(run ci in_progress "" "${M}")"
rm -rf "${ROOT}/fxb"; cp -R "${FX}" "${ROOT}/fxb"; echo "${B}" > "${ROOT}/fxb/oid"
checks "${ROOT}/fxb/${B}.checks" "$(run test in_progress)"; statuses "${ROOT}/fxb/${B}.status"
wfruns "${ROOT}/fxb/${B}.runs" "$(run ci in_progress "" "${B}")"
# B's compare with A says B is behind it: only A's wait may leave. A's compare with B is the stub's
# default, ahead.
echo '{"status":"behind","ahead_by":0,"behind_by":1}' > "${ROOT}/fxb/compare.${B}...${M}"
item t "status: review" "prs: ${URL2}"; item d "status: blocked" "depends_on: [s]"
racer() { # <fixtures> <url> <out>
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0.2 \
    SWARM_MERGE_POLL_MAX=0.4 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=40 SWARM_LOCK_WAIT=30 \
    STUB_FX="$1" bash "${SWARM}" merge "$2" > "$3" 2>&1) &
}
racer "${FX}" "${URL}" "${ROOT}/outa"; pa=$!; racer "${ROOT}/fxb" "${URL2}" "${ROOT}/outb"; pb=$!
for _ in $(seq 600); do kill -0 "${pa}" 2>/dev/null || break; sleep 0.1; done
ra=0; wait "${pa}" || ra=$?
# Only now does B's CI go red, so B's wait was still running when A's left it.
checks "${ROOT}/fxb/red" "$(run e2e completed failure)"; mv "${ROOT}/fxb/red" "${ROOT}/fxb/${B}.checks"
rb=0; wait "${pb}" || rb=$?
is "two waits: A's merge exits 0, its CI left to B's" 0 "${ra}"
check "two waits: A's wait exits naming B's commit and PR" grep -qxF "main-ci: covered by ${B:0:7} (PR #8)" "${ROOT}/outa"
check "two waits: A's note names d, the story it made ready, as after a green main" grep -qF "ready now: d" "${ROOT}/outa"
check "two waits: A logs main-ci covered by B" logged "^main-ci s covered by ${B:0:7} (PR #8)$"
check "two waits: A read the compare with B once" test "$(grep -c "compare/${M}...${B}" "${ROOT}/gh.log")" = 1
is "two waits: B's red merge exits 1" 1 "${rb}"
is "two waits: one fix-main: line across both merges" 1 "$(cat "${ROOT}/outa" "${ROOT}/outb" | grep -c '^fix-main:' || true)"
check "two waits: B's merge prints it, naming B's red check and commit" grep -qF "fix-main: e2e (failure) on ${B:0:7}" "${ROOT}/outb"
check "two waits: no record left behind" bash -c "[ -z \"\$(ls -A '${P}/.swarm/main-waits' 2>/dev/null)\" ]"
rm -rf "${ROOT}/fxb"

# --- A live wait on an older commit, one this merge's commit is ahead of, covers nothing: the merge
# keeps its own wait and prints its own fix-main:. The record is this test shell's, so its pid is live.
OLD=cccccccccccccccccccccccccccccccccccccccc
fresh
checks "${FX}/${M}.checks.1" "$(run test in_progress)"; checks "${FX}/${M}.checks" "$(run e2e completed failure)"
echo '{"status":"behind","ahead_by":0,"behind_by":1}' > "${FX}/compare.${M}...${OLD}"
mkdir -p "${P}/.swarm/main-waits"
printf '{"repo":"o/r","base":"main","sha":"%s","pr":"9","pid":%s,"want":[".github/workflows/ci.yml"]}\n' "${OLD}" "$$" \
  > "${P}/.swarm/main-waits/${OLD}-$$.json"
merge "${URL}"
rm -f "${P}/.swarm/main-waits/${OLD}-$$.json"
check "a live wait on an older commit: the merge reads the compare with it" grep -qF "compare/${M}...${OLD}" "${ROOT}/gh.log"
check "a live wait on an older commit: the merge keeps its wait and prints its own fix-main:" said "fix-main: e2e (failure) on ${M:0:7}"
check "a live wait on an older commit: the merge is not covered" bash -c "! grep -qF 'covered by' '${ROOT}/out'"

# --- A records folder this wait cannot write to, holding another wait's record: the wait goes on with
# no record of its own, says so, still reads the other record, and prints its own fix-main:.
fresh
checks "${FX}/${M}.checks.1" "$(run test in_progress)"; checks "${FX}/${M}.checks" "$(run e2e completed failure)"
echo '{"status":"behind","ahead_by":0,"behind_by":1}' > "${FX}/compare.${M}...${OLD}"
mkdir -p "${P}/.swarm/main-waits"
printf '{"repo":"o/r","base":"main","sha":"%s","pr":"9","pid":%s,"want":[".github/workflows/ci.yml"]}\n' "${OLD}" "$$" \
  > "${P}/.swarm/main-waits/${OLD}-$$.json"
chmod a-w "${P}/.swarm/main-waits"; merge "${URL}"; chmod u+w "${P}/.swarm/main-waits"
rm -f "${P}/.swarm/main-waits/${OLD}-$$.json"
check "an unwritable records folder: the merge says it cannot record its wait" said "warning: cannot record this wait in ${P}/.swarm/main-waits"
check "an unwritable records folder: the wait goes on alone and prints its own fix-main:" said "fix-main: e2e (failure) on ${M:0:7}"

finish "merge CI budget"
