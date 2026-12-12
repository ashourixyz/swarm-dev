#!/usr/bin/env bash
# wait_lead_heads_test.sh — wait_lead_test.sh's cases on the heads a poll reads: a builder idle on findings
# told to it on an unchanged PR head (stuck:), a story file a merge deletes during a poll, a red base
# head (main-red:), and the fix-main run a poll starts for one.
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
# --- stuck: a builder idle on findings told to it on an unchanged PR head.
# Story wl-stuck is building PR 9 (head H), its builder live in pane w:b; Claude Code lists its session
# idle. stuck <head> <first seen, minutes ago> <tell, minutes ago or -> sets the PR's head, the head wait
# --lead first saw and when, and the findings tell; poll [VAR=value]... reads the queue once, as a run
# with no seen file, and prints its stuck: lines.
SURL=https://github.com/o/r/pull/9
SLINE="stuck: wl-stuck ${SURL} (findings pending 60 min), exit: swarm.sh tell wl-stuck resume <file>"
mins() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 60 * shift))' "$1"; }
stuck() {
  printf '[{"url":"%s","headRefName":"story/wl-stuck","headRefOid":"%s","mergeable":"MERGEABLE","createdAt":"%s","statusCheckRollup":[]}]\n' \
    "${SURL}" "$1" "$(mins 600)" > "${FX}/prs.json"
  mkdir -p "${P}/.swarm/lead"; echo "wl-stuck ${H} $(( $(date +%s) - 60 * $2 )) -" > "${P}/.swarm/lead/pr-heads"
  rm -f "${P}/.swarm/events.tsv"
  [[ "$3" == - ]] || printf '%s\ttell:findings\twl-stuck\tw:r\tok\n' "$(mins "$3")" > "${P}/.swarm/events.tsv"
}
poll() { rm -f "${P}/.swarm/lead/seen"; again; lead "$@" CLAUDE_STUB_AGENTS="${FX}/claude.json" 0; grep '^stuck: ' "${ROOT}/out" || true; }
fresh "merge = human"
git -C "${P}" remote add origin https://github.com/o/r.git
item wl-stuck "kind: code" "status: ready" "touches: [s.sh]"
printf 'w:b wl-stuck\n' > "${P}/.swarm/state/wl-stuck"
printf '2026-10-01\tcode\twl-stuck\tclaude\tsonnet\thigh\ts-wl-stuck\n' > "${P}/.swarm/agents.tsv"
echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"wl-stuck","agent_status":"idle","pane_id":"w:b"}]}}' > "${FX}/agents"
echo '[{"sessionId":"s-wl-stuck","status":"idle"}]' > "${FX}/claude.json"
stuck "${H}" 90 61
check "an idle builder whose findings tell is past SWARM_STUCK_MINUTES on an unchanged head is stuck:" test "$(poll)" == "${SLINE}"
check "the line names N, the threshold, never the minutes elapsed" test "$(poll SWARM_STUCK_MINUTES=30)" == "${SLINE/pending 60 /pending 30 }"
first="$(poll)"; second="$(poll)"
check "two polls in a row print the same stuck: line text" test "${first}|${second}" == "${SLINE}|${SLINE}"
check "and the head's first sighting is kept, not reset" grep -q "^wl-stuck ${H} " "${P}/.swarm/lead/pr-heads"
stuck "${H}" 90 5
check "findings told 5 minutes ago on a head seen 90 minutes ago: no stuck: line" test -z "$(poll)"
stuck "${H}" 90 61
check "the same findings told 61 minutes ago: a stuck: line" test "$(poll)" == "${SLINE}"
stuck "${H2}" 90 61
check "a head that changed since the tell: no stuck: line" test -z "$(poll)"
check "and the new head is kept as first seen now" grep -q "^wl-stuck ${H2} " "${P}/.swarm/lead/pr-heads"
stuck "${H}" 90 -
check "no findings tell and no conflict: no stuck: line" test -z "$(poll)"
stuck "${H}" 90 61; printf '%s\tstory\twl-stuck\t-\tok\n' "$(mins 30)" >> "${P}/.swarm/events.tsv"
check "findings told to a build that has since been started again: no stuck: line" test -z "$(poll)"
# The builder declined every finding and the review passed on the same head: the PR waits on its merge.
stuck "${H}" 90 61; mkdir -p "${P}/.swarm/reviews"
printf 'head: %s\n\n## Findings\n\nnone\n' "${H}" > "${P}/.swarm/reviews/wl-stuck.md"
check "findings told on a head whose review has since passed: no stuck: line" test -z "$(poll)"
rm -f "${P}/.swarm/reviews/wl-stuck.md"
# GitHub reads mergeable UNKNOWN for a while: the same head keeps the line the lead saw, a new one drops it.
stuck "${H}" 90 61; poll > /dev/null
sed -i.bak 's/"MERGEABLE"/"UNKNOWN"/' "${FX}/prs.json"; again; lead CLAUDE_STUB_AGENTS="${FX}/claude.json" 0
check "an UNKNOWN mergeable on the same head keeps the stuck: line" grep -qxF "${SLINE}" "${P}/.swarm/lead/seen"
sed -i.bak "s/${H}/${H2}/" "${FX}/prs.json"; again; lead CLAUDE_STUB_AGENTS="${FX}/claude.json" 0
check "an UNKNOWN mergeable on a new head drops it" test -z "$(grep '^stuck: ' "${P}/.swarm/lead/seen")"
rm -f "${FX}/prs.json.bak"
stuck "${H}" 90 61
echo '[{"sessionId":"s-wl-stuck","status":"busy"}]' > "${FX}/claude.json"
check "a busy builder: no stuck: line" test -z "$(poll)"
echo '[{"sessionId":"s-wl-stuck","status":"idle"}]' > "${FX}/claude.json"
# A selected test run (make test, as select-tests.sh --run execs it) under the builder's pane shell, which is this shell.
bash -c 'exec -a make perl -e "sleep 600" test' & tpid=$!
printf '{"result":{"process_info":{"pane_id":"w:b","shell_pid":%s}}}\n' "$$" > "${FX}/pi"
check "a builder whose pane runs a test suite: no stuck: line" test -z "$(poll)"
kill "${tpid}" 2>/dev/null || true; wait "${tpid}" 2>/dev/null || true; tpid=""; rm -f "${FX}/pi"
mkdir -p "${CLAUDE_CONFIG_DIR}/projects/p"
# bg_launch <minutes ago> — the builder's transcript: one background task launched that long ago, with no end.
bg_launch() {
  printf '{"type":"user","timestamp":"%s","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"bx-1"}}\n' \
    "$(python3 -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 60 * int(sys.argv[1]))))' "$1")" \
    > "${CLAUDE_CONFIG_DIR}/projects/p/s-wl-stuck.jsonl"
}
bg_launch 0
check "a builder whose transcript has a live background task: no stuck: line" test -z "$(poll)"
# Past 3 times stall_minutes (30), a task with no end, as a shell hung for good (#891), hides nothing.
bg_launch 180
check "a background task launched 3 hours ago with no end: the stuck: line is back" test "$(poll)" == "${SLINE}"
rm -rf "${CLAUDE_CONFIG_DIR}/projects/p"
check "with the task gone, the line is back" test "$(poll)" == "${SLINE}"
rm -f "${FX}/agents" "${FX}/prs.json" "${FX}/claude.json" "${P}/.swarm/state/wl-stuck" "${P}/.swarm/agents.tsv"
git -C "${P}" remote remove origin

# --- Gone story case (#691): a story file a merge deletes during a poll, between the board's list and its
# read, prints no sed: or awk: line, and the poll's other lines are as before. The race happens every
# time: first on PATH, ${ROOT}/gone/awk is the real awk, except that the first call naming ${B}/v.md
# deletes it, so the poll's first awk read of v meets a file that is gone. The queue's own reads of a story
# (held_for:, is_escalated's fm) are the binary's _lead-queue's, which reads a gone story as no value and
# starts no sed (internal/frontmatter's TestGone pins that rule).
mkdir -p "${ROOT}/gone"
for t in awk; do
  rm -f "${ROOT}/gone"/*
  printf '#!/bin/sh\nREAL="%s"; V="%s"\n' "$(command -v "${t}")" "${B}/v.md" > "${ROOT}/gone/${t}"
  cat >> "${ROOT}/gone/${t}" <<'STUB'
for a in "$@"; do [ "${a}" != "${V}" ] || rm -f "${V}"; done
exec "${REAL}" "$@"
STUB
  chmod +x "${ROOT}/gone/${t}"
  fresh; lead 0   # a first run only records what it saw
  again; held y paused; item v "kind: code" "status: ready"
  lead PATH="${ROOT}/gone:${ROOT}/bin:${PATH}" 0
  check "a story gone at the poll's first ${t} read of it: it went" test ! -e "${B}/v.md"
  check "a story gone at the poll's first ${t} read of it: no sed: or awk: line" test -z "$(grep -E '(sed|awk):' "${ROOT}/out")"
  check "a story gone at the poll's first ${t} read of it: its other lines as before" test "$(out)|$(rc)" == "held: y (paused)|0"
done
# A story made unreadable at that first awk read (lead_queue's held_for read) is not gone: that poll names it in
# awk's error, whose wording differs between awks, and ends the run with that read's status, as any failed read
# inside lead_queue does, leaving seen as the last good read left it.
rm -f "${ROOT}/gone"/*
printf '#!/bin/sh\nREAL="%s"; V="%s"\n' "$(command -v awk)" "${B}/v.md" > "${ROOT}/gone/awk"
cat >> "${ROOT}/gone/awk" <<'STUB'
for a in "$@"; do [ "${a}" != "${V}" ] || chmod 000 "${V}"; done
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/gone/awk"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again; held y paused; item v "kind: code" "status: ready"
lead PATH="${ROOT}/gone:${ROOT}/bin:${PATH}" 0
check "a story made unreadable during a poll: that poll names it" grep -qF "${B}/v.md" "${ROOT}/out"
check "a story made unreadable during a poll: one wait-failed: line for its non-zero exit" failed_nonzero
check "a story made unreadable during a poll: seen stays as the last good read left it" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
chmod 644 "${B}/v.md"
rm -rf "${ROOT}/gone"

# --- main-red cases: each heads pass reads every base's head and its CI (lead_bases), and each poll prints one
# main-red: line per red base, from events.tsv or else from what the pass wrote (_main-red-lines). The project's
# origin is o/r here, whose default branch is main. A swarm.sh merge of a PR in o/r runs throughout (the ps
# fixture), so no fix-main run starts (main_red_fix), except where a case takes it away.
B1=3333333333333333333333333333333333333333; B2=4444444444444444444444444444444444444444; B3=5555555555555555555555555555555555555555
git -C "${P}" remote add origin https://github.com/o/r.git
# merging <owner/repo> — ps lists a swarm.sh merge of PR 9 in <owner/repo>.
merging() { printf '99999 bash /x/bin/swarm.sh merge --head %s https://github.com/%s/pull/9\n' "${H}" "$1" > "${FX}/ps"; }
# based [config line]... — fresh, main the default branch, no branch on GitHub yet, no build of a fix, and a
# merge into o/r running.
based() { fresh "$@"; rm -f "${FX}"/base.* "${FX}"/*.status "${FX}/repo.fail" "${FX}/rules"; rm -rf "${ROOT}/proj-wt"; echo main > "${FX}/default"; merging o/r; }
# red_line <sha> <base> [exit] — the main-red: line for <sha> on <base> of o/r with test failed, its exit by
# default the one a red head gets while a fix-main run would write its story.
red_line() { echo "main-red: ${1:0:7} o/r $2 (test (failure)), exit: ${3:-wait for fix-main-${1:0:7}, which a fix-main run is writing and next then names first}"; }
# red_out — the main-red: lines the run printed; red_seen — those in the queue the last poll saved.
red_out() { grep '^main-red: ' "${ROOT}/out" || true; }
red_seen() { grep '^main-red: ' "${P}/.swarm/lead/seen" || true; }
# no_red_line — no main-red: line in the queue the last poll saved.
no_red_line() { ! grep -q '^main-red: ' "${P}/.swarm/lead/seen"; }
# status_only <state> <sha> — <sha>'s CI is one commit status, ci, in <state>, and no check run.
status_only() {
  echo '{"total_count":0,"check_runs":[]}' > "${FX}/$2.checks"
  printf '{"total_count":1,"statuses":[{"context":"ci","state":"%s","target_url":"u"}]}\n' "$1" > "${FX}/$2.status"
}
# test_and_build <sha> <status> [conclusion] — <sha>'s two check runs: test failed, and build in <status>.
test_and_build() {
  local c=null; [[ -z "${3:-}" ]] || c="\"$3\""
  printf '{"total_count":2,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"u"},{"name":"build","status":"%s","conclusion":%s,"html_url":"u"}]}\n' \
    "$2" "${c}" > "${FX}/$1.checks"
}
# test_and_opt <sha> — <sha>'s two check runs, both finished: test passed, and opt failed.
test_and_opt() {
  printf '{"total_count":2,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"},{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}]}\n' > "${FX}/$1.checks"
}
# woken <sha> — the lead-woken lines events.tsv holds for <sha>'s main-red: line.
woken() { grep -c "^lead-woken ${1:0:7}$" <<< "$(events)" || true; }
# logged_red <sha> [base] — the main-red line fix_main writes for a red at <sha> on o/r <base> (main) with test failed.
logged_red() { printf '%s\tmain-red\t%s\t-\to/r %s test (failure)\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${2:-main}" >> "${P}/.swarm/events.tsv"; }
# red_run <sha> — <sha>'s one check run, test, failed in Actions run 99.
red_run() {
  printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"%s"}]}\n' \
    https://github.com/o/r/actions/runs/99/job/1 > "${FX}/$1.checks"
}
# fix_runs <sha> — how many runs wait --lead started for <sha>, from their log.
fix_runs() { local n; n="$(grep -c '^run ' "${P}/.swarm/lead/fix-main-${1:0:7}.log" 2>/dev/null)" || true; echo "${n:-0}"; }
# fix_pid <sha> — the pid of <sha>'s last run, as wait --lead wrote it.
fix_pid() { awk -v s="$1" '$3 == s { print $6 }' "${P}/.swarm/lead/fixes" 2>/dev/null; }
# fix_done <sha> — true once <sha>'s last run has exited; false when it has not within 60 s, or there is none.
fix_done() {
  local i p
  p="$(fix_pid "$1")"; [[ "${p}" =~ ^[0-9]+$ ]] || return 1
  for ((i = 0; i < 600; i++)); do kill -0 "${p}" 2>/dev/null || return 0; sleep 0.1; done
  return 1
}
# fix_kill <sha> — KILL <sha>'s last run with its session, and see it gone.
fix_kill() {
  local p
  p="$(fix_pid "$1")"; [[ ! "${p}" =~ ^[0-9]+$ ]] || kill -KILL -- "-${p}" "${p}" 2>/dev/null || true
  must "the run was killed" fix_done "$1"
}
# one_of <value> <a> <b> — <value> is <a> or <b>.
one_of() { [[ "$1" == "$2" || "$1" == "$3" ]]; }
# main_reds <sha> — how many main-red lines events.tsv holds for <sha>.
main_reds() { awk -F'\t' -v s="$1" '$2 == "main-red" && $3 == s' "${P}/.swarm/events.tsv" 2>/dev/null | wc -l | tr -d ' '; }
F="${B}/fix-main-${B1:0:7}.md"

based; echo "${B1}" > "${FX}/base.main"; checks pending "${B1}"
lead 0
check "a base head whose CI is pending prints no main-red: line" test "$(out)|$(rc)" == "|1"
check "the heads pass read the default branch's head" grep -qxF "api --jq .sha repos/o/r/commits/main" "${ROOT}/gh.log"
again; test_and_build "${B1}" in_progress; lead 0
check "once its CI concludes red, the next poll prints one main-red: line naming the red check alone" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"
check "it logs lead-woken for that line" test "$(woken "${B1}")" == 1
again; test_and_build "${B1}" completed failure; lead 0
check "a red head whose other check fails later wakes no one a second time" test "$(out)|$(rc)|$(woken "${B1}")" == "|1|1"
# A run whose gh repo view fails cannot name the project's repo: the red the last pass found stands.
again; touch "${FX}/repo.fail"; lead 0; rm -f "${FX}/repo.fail"
check "a run that cannot name the repo keeps the red the last pass found, and wakes no one" \
  test "$(out)|$(rc)|$(grep -c '^main-red: ' "${P}/.swarm/lead/seen")" == "|1|1"
again; checks success "${B1}"; lead 0
check "a red the read found goes once a rerun turns the same head green" no_red_line

# The base moves to a head whose CI cannot be read (an answer that is not JSON): the red stands until it is.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"; lead 0
again; echo "${B2}" > "${FX}/base.main"; echo nope > "${FX}/${B2}.checks"; lead 0
check "a red the read found stays while the base's new head's CI cannot be read" \
  test "$(out)|$(rc)|$(red_seen)" == "|1|$(red_line "${B1}" main)"
again; checks success "${B2}"; lead 0
check "and goes once that head's CI is read green" no_red_line

based; echo "${B2}" > "${FX}/base.main"; checks success "${B2}"
lead 0
check "a green base head prints no main-red: line" test "$(out)|$(rc)" == "|1"
again; checks failure "${B2}"; lead 0
check "a head read green that a rerun turns red prints main-red: on the next poll" test "$(out)|$(rc)" == "$(red_line "${B2}" main)|0"

# A green head whose rerun is still running when the 2-hour recheck window ends: the rerun is read until it
# concludes. The window's end is the line's epoch set back, in the file the pass wrote.
based; echo "${B1}" > "${FX}/base.main"; checks success "${B1}"; lead 0
again; checks pending "${B1}"; lead 0
sed -i.bak -E 's/ [0-9]+$/ 1/' "${P}/.swarm/lead/bases" && rm -f "${P}/.swarm/lead/bases.bak"
again; checks failure "${B1}"; lead 0
check "a rerun under way on a green head is read past the recheck window: its red prints main-red:" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"

# A red main a merge logged (fix_main's main-red line and story): the exit follows the story, a later red
# head on the base adds no line, and once the base's head goes green, with no main-green written by anyone
# else, the read clears it.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
lead 0
check "a red main merge logged prints one main-red: line naming its fix-main story" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names first")|0"
again; mkdir -p "${ROOT}/proj-wt/fix-main-${B1:0:7}"; lead 0
check "once the fix-main story's build has begun, its exit is to wait for that build's merge" \
  test "$(red_out)" == "$(red_line "${B1}" main "wait for fix-main-${B1:0:7}, whose build has started, to merge")"
again; rm -rf "${ROOT}/proj-wt"; item "fix-main-${B1:0:7}" "kind: code" "status: review" "touches: [.]"; lead 0
check "a fix-main story in review keeps the exit to wait for its merge" \
  test "$(red_seen)" == "$(red_line "${B1}" main "wait for fix-main-${B1:0:7}, whose build has started, to merge")"
again; held "fix-main-${B1:0:7}" "runner down"; lead 0
check "a held fix-main story's exit sends the lead to its held: line" \
  test "$(red_out)" == "$(red_line "${B1}" main "fix-main-${B1:0:7} waits on the lead: handle its held: or escalated: line")"
again; echo "${B2}" > "${FX}/base.main"; checks failure "${B2}"; lead 0
check "a second red head on a base with a logged red adds no line of its own" \
  test "$(out)|$(rc)|$(grep -c '^main-red: ' "${P}/.swarm/lead/seen")" == "|1|1"
again; echo "${B3}" > "${FX}/base.main"; checks success "${B3}"; lead 0
check "once the base's head reads green, the read logs main-green for that red" \
  grep -qx "main-green ${B3} o/r main ${B1}" <<< "$(awk -F'\t' '{ print $2, $3, $5 }' "${P}/.swarm/events.tsv" | no_version)"
check "and the line is gone from the queue" no_red_line
check "the red's unstarted fix-main story is retired" test ! -e "${B}/fix-main-${B1:0:7}.md"

# Two logged reds, on main and dev, each with a buildable fix-main story: next names the newest (main_red), and
# the older red's exit says so.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"; echo "${B2}" > "${FX}/base.dev"; checks failure "${B2}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
item "fix-main-${B2:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B2}" dev
lead 0
check "with two buildable fix-main stories, the newest red's exit is the one next names first" \
  grep -qxF "$(red_line "${B2}" dev "build fix-main-${B2:0:7}, which next names first")" "${ROOT}/out"
check "and the older red's exit names the story next names before it" \
  grep -qxF "$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names after fix-main-${B2:0:7}")" "${ROOT}/out"

# A base that requires its test check, with a logged red: a later head whose test passes while an optional check
# fails shows the red fixed, as ci_gate fixed judges it for reconcile, so the pass clears it; that poll prints the
# head's own line for the optional check, which no story covers.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
lead 0
# With no merge running, that poll starts a fix-main run for the head, which finds it red only on the optional
# check, as ci_gate fixed reads it, so it writes no story, and no run starts for it again.
again; echo "${B2}" > "${FX}/base.main"; test_and_opt "${B2}"; rm -f "${FX:?}/ps"; lead 0
check "a head red only on a check the base does not require clears the logged red, as reconcile does" \
  grep -qx "main-green ${B2} o/r main ${B1}" <<< "$(awk -F'\t' '{ print $2, $3, $5 }' "${P}/.swarm/events.tsv" | no_version)"
check "and the red's unstarted fix-main story is retired by that pass" test ! -e "${B}/fix-main-${B1:0:7}.md"
check "the fix-main run for the optional check's red ends" fix_done "${B2}"
check "having written no story" test ! -e "${B}/fix-main-${B2:0:7}.md"
check "its log says the base does not require that check" \
  grep -qx "not required: CI on main at ${B2:0:7} is red only on checks main does not require; no fix-main story written" \
  "${P}/.swarm/lead/fix-main-${B2:0:7}.log"
again; lead 0
check "then the head's own main-red: line for the optional check has the by-hand exit" \
  test "$(red_seen)" == "main-red: ${B2:0:7} o/r main (opt (failure)), exit: fix main by hand, as no fix-main story covers it yet"
check "and no other run starts for that head" test "$(fix_runs "${B2}")" == 1

# An optional check failed while the check the base requires still runs: whether the red is one the base
# requires is not known yet, so the run writes nothing, its log ends stale:, and it counts as no run.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
printf '{"total_count":2,"check_runs":[%s,%s]}\n' '{"name":"test","status":"in_progress","conclusion":null,"html_url":"u"}' \
  '{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}' > "${FX}/${B1}.checks"
lead 0
check "with the required check still running, the run for the optional check's red ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "and logged no main-red" test "$(main_reds "${B1}")" == 0
check "its log ends stale:, as the required check has not finished" test "$(tail -n 1 "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == \
  "stale: CI on main at ${B1:0:7} has a check main requires still running; no fix-main story written"
# The next heads pass's file must be newer than the log, and bash 3.2's -nt compares whole seconds.
sleep 1; again; lead 0
check "it counts as no run: the next heads pass's run is run 1 again" \
  test "$(grep -c '^run 1 of 2,' "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == 2
must "that run ends too" fix_done "${B1}"

# A required check failed while another required check has no run yet: the red is one the base requires, so the
# run writes the story, though fixed still waits on the absent check.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"build"}]}}]' > "${FX}/rules"
lead 0
check "a required check red and another with no run: the run ends" fix_done "${B1}"
check "having written the story" test -f "${F}"
check "and logged one main-red" test "$(main_reds "${B1}")" == 1

# A required check that never reports on the base, and only an optional check red: each run ends absent:, which
# counts, so after LEAD_FIX_TRIES runs, a heads pass apart, the line is the lead's check, never an endless wait.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
printf '{"total_count":1,"check_runs":[{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}]}\n' > "${FX}/${B1}.checks"
lead 0
check "a required check with no run and only an optional one red: the run ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "its log ends absent:, naming the required check" test "$(tail -n 1 "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == \
  "absent: CI on main at ${B1:0:7} has no run yet of test, which main requires, and no check it requires has failed; no fix-main story written"
# Each next run waits for a heads pass newer than the log, and bash 3.2's -nt compares whole seconds.
sleep 1; again; lead 0
check "the next heads pass starts the second run" test "$(fix_runs "${B1}")" == 2
must "the second run ends" fix_done "${B1}"
sleep 1; again; lead 0
check "after LEAD_FIX_TRIES absent: runs the line is the lead's check, not a wait" test "$(red_seen)" == \
  "main-red: ${B1:0:7} o/r main (opt (failure)), exit: read .swarm/lead/fix-main-${B1:0:7}.log, as no run wrote fix-main-${B1:0:7}, then fix main by hand"
check "and no third run starts" test "$(fix_runs "${B1}")" == 2

# A base whose CI posts only commit statuses: no check run is needed for its head to read green.
based; echo "${B1}" > "${FX}/base.main"; status_only failure "${B1}"
lead 0
check "a base whose only CI is a failed commit status prints main-red:" test "$(out)|$(rc)" == \
  "main-red: ${B1:0:7} o/r main (ci (failure)), exit: wait for fix-main-${B1:0:7}, which a fix-main run is writing and next then names first|0"
again; status_only success "${B1}"; lead 0
check "once a rerun passes that status, with no check run, the line goes" no_red_line

based "base_branches = dev main"; echo "${B1}" > "${FX}/base.main"; echo "${B2}" > "${FX}/base.dev"
checks success "${B1}"; checks failure "${B2}"
lead 0
check "with base_branches = dev main, it reads dev, red here" test "$(out)|$(rc)" == "$(red_line "${B2}" dev)|0"
check "and reads neither the default branch nor main" bash -c "! grep -qE 'default_branch|commits/main' '${ROOT}/gh.log'"
# The default branch is trunk here, so a read of main can only come from base_branches.
based "base_branches = dev main"; echo trunk > "${FX}/default"; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
lead 0
check "with no dev on GitHub, it reads main, the next base_branches entry" test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"

# The configured base changes to one GitHub lacks: the repo's lines stand, and the branch it had is not read,
# so a red there now is no alert.
based "base_branches = dev"; echo "${B1}" > "${FX}/base.dev"; checks success "${B1}"; lead 0
again; echo 'base_branches = main' > "${P}/.claude/swarm/config"; checks failure "${B1}"; lead 0
check "a base it cannot tell is not read on the branch it had: a red there now prints nothing" test "$(out)|$(rc)" == "|1"
check "and that branch's head was read once, in the run that had it as the base" test "$(grep -c 'commits/dev' "${ROOT}/gh.log")" == 1

# Reads that keep failing warn once on stderr, at SWARM_LEAD_PRS_WARN_AFTER heads passes in a row.
based; lead 0   # main has no head on GitHub: the head read fails
check "one failed base read under SWARM_LEAD_PRS_WARN_AFTER's default of 3 warns nothing" bash -c "! grep -q '^warning: ' '${ROOT}/out'"
again; lead SWARM_LEAD_PRS_WARN_AFTER=1 0
check "a base head it cannot read warns at SWARM_LEAD_PRS_WARN_AFTER failed passes" \
  grep -qF "warning: wait --lead could not read CI on main of o/r on 1 heads passes in a row" "${ROOT}/out"
again; rm -f "${FX}/default"; lead SWARM_LEAD_PRS_WARN_AFTER=1 0
check "a base it cannot tell warns the same way" grep -qF "warning: wait --lead could not tell the base of o/r on 1 heads passes in a row" "${ROOT}/out"

based; echo "${B1}" > "${FX}/base.main"; checks pending "${B1}"
lead SWARM_LEAD_HEADS_EVERY=30 4000
check "the polls between heads passes read no base head" test "$(grep -c 'commits/main' "${ROOT}/gh.log")" == 1

# --- main-red fix cases: each poll starts swarm.sh _fix-main, detached, for a red base head that no main-red
# covers (main_red_fix), and the run writes the fix-main story (main_red_run, fix_main).

based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
built="$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names first")"
lead 0
# A run that writes the story before the poll reads the board gives the build exit at once.
check "a red head no main-red covers prints main-red:, waiting on its story or naming it" \
  one_of "$(out)|$(rc)" "$(red_line "${B1}" main)|0" "${built}|0"
check "the poll started one _fix-main run" test "$(fix_runs "${B1}")" == 1
check "the run ends" fix_done "${B1}"
check "the run wrote fix-main-<sha>" test -f "${F}"
check "and logged one main-red for that head" test "$(main_reds "${B1}")" == 1
check "the story names the failed check" grep -qx 'red: test (failure)' "${F}"
check "and its Actions run" grep -qF 'The failed runs: https://github.com/o/r/actions/runs/99.' "${F}"
# shellcheck disable=SC2016 # the backticks are the story's own
check "and says no swarm.sh merge wrote a fix for the red" grep -qF 'no `swarm.sh merge` wrote a fix-main story for' "${F}"
check "it is the project's own repo's story, with no repo: line" bash -c "! grep -q '^repo:' '${F}'"
again; lead 0
check "the next poll's one main-red: line names the story as the exit" \
  test "$(grep '^main-red: ' "${P}/.swarm/lead/seen")" == "${built}"
check "and starts no second run" test "$(fix_runs "${B1}")" == 1
check "and logs no second main-red" test "$(main_reds "${B1}")" == 1

# One check failed and another still runs: the story and main-red name the failed one alone, so a green
# base clears the red without waiting for a passed run of a check that never went red.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
printf '{"total_count":2,"check_runs":[%s,%s]}\n' \
  '{"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/99/job/1"}' \
  '{"name":"build","status":"in_progress","conclusion":null,"html_url":"u"}' > "${FX}/${B1}.checks"
lead 0
check "with a check still running, the run ends" fix_done "${B1}"
check "its story's red: line names only the failed check" grep -qx 'red: test (failure)' "${F}"
check "and so does its main-red" \
  test "$(awk -F'\t' -v s="${B1}" '$2 == "main-red" && $3 == s { print $5 }' "${P}/.swarm/events.tsv" | no_version)" == "o/r main test (failure)"

based; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
lead 0
check "with a swarm.sh merge into o/r running, the line waits on the story" test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"
check "and no run starts" test "$(fix_runs "${B1}")" == 0
merging o/rx; again; lead 0
check "a merge into another repo, o/rx, holds no run back" test "$(fix_runs "${B1}")" == 1
check "and that run ends" fix_done "${B1}"
check "having written the story" test -f "${F}"

# fix_main's lock is held, so a run waits on it and writes nothing before it is killed.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
mkdir -p "${P}/.swarm/fix-main.o-r-main.lock"; echo "$$ 2026-12-08T09:08:00Z" > "${P}/.swarm/fix-main.o-r-main.lock/holder"
lead SWARM_LOCK_WAIT=60 0
check "a run starts" test "$(fix_runs "${B1}")" == 1
again; lead SWARM_LOCK_WAIT=60 0
check "a poll while it runs starts no second run" test "$(fix_runs "${B1}")" == 1
fix_kill "${B1}"
check "killed before it writes, it leaves no story" test ! -e "${F}"
again; lead SWARM_LOCK_WAIT=60 0
check "the next poll starts the run again" test "$(fix_runs "${B1}")" == 2
check "and the line, unchanged, wakes no one" test "$(out)|$(rc)" == "|1"
check "the log says the killed run failed" grep -qx 'wait --lead: run 1 of 2 ended with no main-red logged: it failed' \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
fix_kill "${B1}"
again; lead 0
check "after two failed runs the line names the lead's check" test "$(out)|$(rc)" == \
  "$(red_line "${B1}" main "read .swarm/lead/fix-main-${B1:0:7}.log, as no run wrote fix-main-${B1:0:7}, then fix main by hand")|0"
check "and no third run starts" test "$(fix_runs "${B1}")" == 2
check "the log says the second run failed too" grep -qx 'wait --lead: run 2 of 2 ended with no main-red logged: it failed' \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
rm -r "${P}/.swarm/fix-main.o-r-main.lock"

# A merge's fix_main logs the red while a run waits on the lock: once it has the lock, the run writes nothing.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
mkdir -p "${P}/.swarm/fix-main.o-r-main.lock"; echo "$$ 2026-12-08T09:08:00Z" > "${P}/.swarm/fix-main.o-r-main.lock/holder"
lead SWARM_LOCK_WAIT=60 0
printf '%s\tmain-red\t%s\t-\to/r main test (failure)\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "${B1}" >> "${P}/.swarm/events.tsv"
rm -r "${P}/.swarm/fix-main.o-r-main.lock"
check "a run whose red a merge logged while it waited ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "and no second main-red" test "$(main_reds "${B1}")" == 1

# The base moved after the pass read it: the run writes nothing, and the polls before the next heads pass
# start no other run and count no failure.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"; echo "${B2}" > "${FX}/base.main.run"
# Seen already, so the run's polls go on: its first read wakes no one.
mkdir -p "${P}/.swarm/lead"; printf '%s\n' "held: h (paused)" "$(red_line "${B1}" main)" > "${P}/.swarm/lead/seen"
start SWARM_LEAD_HEADS_EVERY=3600 120000
check "a run that finds the base moved since the pass ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "its log says why" grep -qx "stale: main is at ${B2:0:7} now, not ${B1:0:7}; no fix-main story written" \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
s="$(seen_id)"; must "a poll read after the run" first_read "${s}"; s="$(seen_id)"; must "and another" first_read "${s}"
check "the polls before the next heads pass start no second run" test "$(fix_runs "${B1}")" == 1
check "nor name the lead's check" bash -c "! grep -q '^main-red: .*, exit: read ' '${P}/.swarm/lead/seen'"
stop
git -C "${P}" remote remove origin; rm -f "${FX}"/base.* "${FX}/default" "${FX}"/*.status

# --- The run's memory: the heads pass runs the binary for its open-PR and base reads (open_story_prs,
# lead_bases and lead_nwo, each a bash wrapper of the binary's entry), and bash keeps what the binary hands
# back across the run's passes (LEAD_REPOS and the rest), so each repo's owner/name costs one gh repo view a
# run. A second repo, rx, is a later story's, with its clone under repos_dir.
git -C "${P}" remote add origin https://github.com/o/r.git
git init -q "${ROOT}/repos/rx"; git -C "${ROOT}/repos/rx" remote add origin https://github.com/o/rx.git
# views <repo> — the gh repo view calls in gh's log that name o/<repo>'s origin as lead_nwo does (fix_main makes
# one of its own, with no -q).
views() { grep -cxF "repo view https://github.com/o/$1.git --json nameWithOwner -q .nameWithOwner" "${ROOT}/gh.log" || true; }
fresh "repos_dir = ${ROOT}/repos"; item wl-rx "kind: code" "status: later" "repo: rx"
echo main > "${FX}/default"; echo "${B1}" > "${FX}/base.main"; checks success "${B1}"
lead 0
check "a run names each repo once: one gh repo view of o/r and one of o/rx" test "$(views r)|$(views rx)" == "1|1"
# Seen already, so the second run's polls go on, each a heads pass.
rm -f "${ROOT}/gh.log"; again; lead 3500
check "a second run's polls are heads passes" test "$(grep -c '^pr list -R o/r ' "${ROOT}/gh.log")" -ge 2
check "that run makes its own repo view of each, one for all its polls" test "$(views r)|$(views rx)" == "1|1"
# A fix-main run is a process of its own (swarm.sh _fix-main), whose memory starts empty: it names its repo
# with its own repo view and reads that repo's head again.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"; rm -f "${ROOT}/gh.log"
lead 0
must "the fix-main run ends" fix_done "${B1}"
check "the fix-main run names its repo itself: a repo view beside the pass's" test "$(views r)" == 2
check "and reads o/r's head with it, as the pass did" test "$(grep -c '^api --jq .sha repos/o/r/commits/main$' "${ROOT}/gh.log")" == 2
check "and writes the story" test -f "${F}"

# A binary whose _open-story-prs fails (a stand-in that runs the real one for everything else): the heads
# pass keeps LEAD_PRS as the last good pass wrote it, so its conflict: and unmerged: lines stand, though the
# PRs gh would list now are gone.
fresh "merge = agent"; rm -rf "${P}/.swarm/reviews"; mkdir -p "${P}/.swarm/reviews"; checks success "${B1}"
item wl-u "kind: code" "status: review" "prs: ${URL}"; item wl-c "kind: code" "status: ready"
printf 'head: %s\n\n## Findings\n\nnone\n' "${H}" > "${P}/.swarm/reviews/wl-u.md"
perl -e 'my $t = time - 36000; utime $t, $t, @ARGV' "${P}/.swarm/reviews/wl-u.md"
printf '[{"url":"%s","headRefName":"story/wl-u","headRefOid":"%s","mergeable":"MERGEABLE","createdAt":"%s","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]},%s]\n' \
  "${URL}" "${H}" "$(mins 600)" \
  "$(printf '{"url":"https://github.com/o/r/pull/8","headRefName":"story/wl-c","headRefOid":"%s","mergeable":"CONFLICTING","createdAt":"%s","statusCheckRollup":[]}' "${H2}" "$(mins 600)")" \
  > "${FX}/prs.json"
lead 0
pr_seen() { grep -E '^(conflict|unmerged): ' "${P}/.swarm/lead/seen" || true; }
lines="$(pr_seen)"
must "a good pass prints the conflict: and unmerged: lines" grep -q '^conflict: wl-c ' <<< "${lines}"
must "a good pass prints the unmerged: line" grep -q '^unmerged: wl-u ' <<< "${lines}"
cp "${P}/.swarm/lead/prs" "${ROOT}/prs.before"
# shellcheck disable=SC2016 # the stand-in's own sh expands $1 and $@
printf '#!/bin/sh\necho "$1" >> "%s"\n[ "$1" != _open-story-prs ] || exit 1\nexec "%s" "$@"\n' "${ROOT}/bad-bin.log" "${SWARMDEV_BIN}" > "${ROOT}/bad-bin"
chmod +x "${ROOT}/bad-bin"
echo '[]' > "${FX}/prs.json"; again; lead SWARMDEV_BIN="${ROOT}/bad-bin" 0
must "the poll ran the stand-in's _open-story-prs" grep -qx _open-story-prs "${ROOT}/bad-bin.log"
check "a poll whose _open-story-prs fails keeps the conflict: and unmerged: lines" test "$(pr_seen)" == "${lines}"
check "and LEAD_PRS as the last good pass wrote it" cmp -s "${ROOT}/prs.before" "${P}/.swarm/lead/prs"
again; lead 0
check "the next pass that reads drops both" test -z "$(pr_seen)"
rm -rf "${P}/.swarm/reviews" "${FX}/prs.json" "${ROOT}/repos"
git -C "${P}" remote remove origin; rm -f "${FX}"/base.* "${FX}/default"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
