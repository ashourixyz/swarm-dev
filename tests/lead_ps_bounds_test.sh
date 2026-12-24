#!/usr/bin/env bash
# lead_ps_bounds_test.sh — wait --lead's three ps reads each end within 10 s, and a cut read fails as a ps
# that failed does: the poll's process list (-A -ww -o command=) cut, the resend pass reads no pane and
# leaves .swarm/lead/resend as it was; the fix-main runs' read (-A -ww -o pid=,command=) cut, a red base row
# with a live run keeps its row and pid and no fix-main starts; the pid file's holder read (cmd/swarm/pid_lock.go's, -A
# -ww -o pid=,command= too) cut,
# the pid file of a live stand-in wait --lead is taken over with no USR1 sent to it. Each lever of wait_lead_fixture.sh's
# ps stub hangs one form for 60 s and logs each read it hangs; each run takes at least 10 s and at most
# 10 s for each read logged, plus 15 s. Each case runs once with its lever off first, to show the run
# would have read the pane, started a run, or stopped the stand-in.
# gh, herdr and ps are stubs on PATH (wait_lead_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""; spid=""
trap 'stop; fix_stop; [[ -z "${spid}" ]] || kill -KILL "${spid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"

# hung <lever> [VAR=value]... <timeout-ms> — lead with ${FX}/<lever> set, removed when the run ends; the
# run's seconds in secs, and the reads the stub hung in cuts.
secs=0; cuts=0
hung() {
  local lever="$1" t; shift
  rm -f "${ROOT}/ps.cut"; : > "${FX}/${lever}"
  t=${SECONDS}; lead "$@"; secs=$((SECONDS - t))
  rm -f "${FX:?}/${lever}"
  cuts=$(( $(wc -l < "${ROOT}/ps.cut" 2>/dev/null || echo 0) ))
}
# bounded — the last hung run hung at least one read, and took at least 10 s and at most 10 s for each
# read the stub hung, plus 15 s.
bounded() { (( cuts >= 1 && secs >= 10 && secs <= 10 * cuts + 15 )) || { echo "  ${secs} s, ${cuts} reads hung"; return 1; }; }
resent() { cat "${P}/.swarm/lead/resend" 2>/dev/null || true; }
pane_reads() { grep -c '^agent read w:p1 ' "${ROOT}/herdr.log" 2>/dev/null || true; }

# --- the poll's process list: an idle builder whose brief sits unsent in its box. The name is this run's own,
# since the resend pass's busy check reads the whole machine's ps, where a swarm.sh naming it elsewhere would skip it.
RA="lpsb$$"; SID=11111111-2222-3333-4444-555555555555
resend_board() {
  fresh "merge = human"
  printf 'w:c conduct-e\nw:p1 %s\n' "${RA}" > "${P}/.swarm/state/e"
  printf '2026-10-26\tcode\t%s\tclaude\topus\thigh\t%s\n' "${RA}" "${SID}" > "${P}/.swarm/agents.tsv"
  mkdir -p "${CLAUDE_CONFIG_DIR}/projects/proj"; : > "${CLAUDE_CONFIG_DIR}/projects/proj/${SID}.jsonl"
  printf '%s\tstory\t%s\t-\tok\n' "$(perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 120))')" "${RA}" \
    > "${P}/.swarm/events.tsv"
  printf '{"result":{"agents":[%s,{"name":"%s","agent_status":"idle","pane_id":"w:p1"}]}}\n' \
    '{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}' "${RA}" > "${FX}/agents"
  printf '╭───╮\n│ Claude Code │\n╰───╯\n\n────\n❯ [Pasted text #1 +40 lines]\n────\n' > "${FX}/pane.w:p1"
}
resend_board
lead CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" 0
check "ps answering, the resend pass reads the idle builder's pane" test "$(pane_reads)" -ge 1
check "and writes .swarm/lead/resend" test -n "$(resent)"
resend_board
before="$(resent)"
hung ps.hang.cmd CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" 0
check "ps -A -ww -o command= hung, the resend pass reads no pane" test "$(pane_reads)" == 0
check "and leaves .swarm/lead/resend as it was" test "$(resent)" == "${before}"
check "and the run ends within 10 s a hung read, plus 15 s" bounded
rm -f "${P}/.swarm/agents.tsv" "${P}/.swarm/state/e" "${FX}/agents" "${FX}/pane.w:p1"
printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"

# --- the fix-main runs: o/r's main red at B1, with a fix-main run alive, waiting on fix_main's lock.
B1=3333333333333333333333333333333333333333
git -C "${P}" remote add origin https://github.com/o/r.git
fresh; echo main > "${FX}/default"; echo "${B1}" > "${FX}/base.main"
printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"%s"}]}\n' \
  https://github.com/o/r/actions/runs/99/job/1 > "${FX}/${B1}.checks"
LOCK="${P}/.swarm/fix-main.o-r-main.lock"
mkdir -p "${LOCK}"; echo "$$ 2026-12-08T09:08:00Z" > "${LOCK}/holder"
fix_runs() { local n; n="$(grep -c '^run ' "${P}/.swarm/lead/fix-main-${B1:0:7}.log" 2>/dev/null)" || true; echo "${n:-0}"; }
fix_row() { grep -F " ${B1} " "${P}/.swarm/lead/fixes" 2>/dev/null || true; }
lead SWARM_LOCK_WAIT=60 0
check "a red head starts one fix-main run" test "$(fix_runs)" == 1
row="$(fix_row)"; read -r _ _ _ _ _ fpid _ <<< "${row}"
check "whose row names its live pid" kill -0 "${fpid:-0}"
again
hung ps.hang.pidcmd SWARM_LOCK_WAIT=60 0
check "ps -A -ww -o pid=,command= hung, the row stays as it was" test "$(fix_row)" == "${row}"
check "and its run lives" kill -0 "${fpid:-0}"
check "and no fix-main starts" test "$(fix_runs)" == 1
check "and the run ends within 10 s a hung read, plus 15 s" bounded
fix_stop; rm -rf "${LOCK}"
git -C "${P}" remote remove origin; rm -f "${FX}"/base.* "${FX}/default"

# --- the pid file's holder read (internal/pidlock's Lead, through cmd/swarm/pid_lock.go's ps read): a live stand-in
# wait --lead holds the pid file. No red base is there, so the fix-main runs read no ps. It ignores USR1 but logs each one, so
# with ps answering the run stops it by KILL, 5 s on.
# standin — start the stand-in, its command line holding swarm.sh wait --lead, and name it in the pid file.
standin() {
  rm -f "${ROOT}/usr1"
  perl -e 'my $p = $ARGV[0]; $SIG{USR1} = sub { open(my $f, ">>", $p) or return; print $f "usr1\n"; close $f }; sleep 1 while 1' \
    "${ROOT}/usr1" swarm.sh wait --lead &
  spid=$!
  mkdir -p "${P}/.swarm/lead"; echo "${spid}" > "${P}/.swarm/lead/pid"
}
fresh; standin
lead 0
check "ps answering, the run stops the earlier one" grep -qF "stopping the earlier run (pid ${spid})" "${ROOT}/out"
check "which got a USR1" test -s "${ROOT}/usr1"
wait "${spid}" 2>/dev/null || true; spid=""
fresh; standin
hung ps.hang.pidcmd 0
check "ps -A -ww -o pid=,command= hung, the run takes the pid file over without stopping the stand-in" \
  bash -c "! grep -q 'earlier run' '${ROOT}/out' && [[ \"\$(cat '${P}/.swarm/lead/pid' 2>/dev/null)\" != '${spid}' ]]"
check "which got no USR1" test ! -e "${ROOT}/usr1"
check "and lives" kill -0 "${spid}"
check "and the run ends within 10 s a hung read, plus 15 s" bounded
kill -KILL "${spid}" 2>/dev/null || true; wait "${spid}" 2>/dev/null || true; spid=""

[[ ${fails} -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all passed"
