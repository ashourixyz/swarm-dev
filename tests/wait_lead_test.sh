#!/usr/bin/env bash
# wait_lead_test.sh — swarm.sh wait --lead: it returns once the lead's queue gains a held or escalated
# story, or with merge = human a review item whose PR head is green, printing one line per new item and
# logging one lead-woken line each; at its timeout it prints one timeout: line and exits 1 (wait --lead 0, a
# single read, prints nothing), and any other failure prints one wait-failed: line. None of those is a queue
# item. What it last saw is kept across runs, and a new run takes over from an earlier one, which prints one
# replaced: line. A review agent whose start was cut short is started again by the poll alone, within its
# three tries, through a real swarm.sh review-agent. A live builder whose newest signer incident is
# sign-blocked and whose worktree is dirty gets a sign-blocked: line, with the signers stubbed to show
# the poll calls none. wait_lead_heads_test.sh and wait_lead_lines_test.sh hold the rest of its cases.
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
# --- held and escalated stories.
# The run takes its lock 2.5 s late, so its first read is later than a fixed wait after start would be.
fresh; escalated x; echo 2.5 > "${FX}/ln.slow"
start 20000
check "a story held before it started does not wake it" nothing_yet
held x paused
check "an escalated story held since returns within two polls" returned 25
check "it prints held: <slug> (<cause>) and exits 0" test "$(out)|$(rc)" == "held: x (paused)|0"
check "it logs one lead-woken line for it" test "$(events)" == "lead-woken x"
rm -f "${FX}/ln.slow"

# --- what lands between two runs wakes the second at once.
again; held y paused
start 20000
check "an item that appears between two runs wakes the second at once" returned 5
check "the second run prints only that item" test "$(out)|$(rc)" == "held: y (paused)|0"

# --- one run at a time: a new one takes over.
fresh
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_LEAD_POLL=1 bash "${SWARM}" wait --lead 20000 \
  > "${ROOT}/out.a" 2>&1 && echo 0 > "${ROOT}/rc.a" || echo $? > "${ROOT}/rc.a") 2>/dev/null &
apid=$!; must "the earlier run read the board once" first_read ""
# The new run is waited on itself: the earlier one rewrites seen every poll, so start would return on that.
lead 20000 &
lpid=$!
saw() { local i; for ((i = 0; i < 600; i++)); do grep -q "$1" "${ROOT}/out" 2>/dev/null && return 0; sleep 0.1; done; return 1; }
must "the new run took over" saw 'stopping the earlier run'
for ((i = 0; i < 50; i++)); do [[ ! -e "${ROOT}/rc.a" ]] || break; sleep 0.1; done
check "a new wait --lead stops the earlier one within 5 s" test -e "${ROOT}/rc.a"
check "the earlier one prints one replaced: line and exits 143, as a TERM would" \
  test "$(cat "${ROOT}/out.a")|$(cat "${ROOT}/rc.a")" == "replaced: a newer wait --lead watches now|143"
wait "${apid}" 2>/dev/null || true
must "the new run read the board once" first_read "$(seen_id)"
check "the new one says it took over" grep -q 'stopping the earlier run' "${ROOT}/out"
alive() { ps -p "$(cat "$1" 2>/dev/null || echo 0)" > /dev/null 2>&1; }
check "the new one holds the pid file" alive "${P}/.swarm/lead/pid"
held z paused
check "the new one watches" returned 25
check "the new one prints what landed" test "$(grep -v '^swarm:' "${ROOT}/out")" == "held: z (paused)"
check "its pid file is gone once it returns" test ! -e "${P}/.swarm/lead/pid"
check "the replaced: line is no queue item: not in seen, not logged" no_exit_lines
# A TERM from anything but a newer run (a tool's timeout, a kill by hand) is no replacement: nothing else
# watches, so the run says it failed, and the lead starts it again.
fresh
start 20000
# A run that never took its lock has no pid file: that is one FAIL below, not an abort of the whole file.
held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
check "the run holds the pid file" test -n "${held_pid}"
[[ -z "${held_pid}" ]] || kill -TERM "${held_pid}" 2>/dev/null || true
check "a TERM from outside ends the run within 5 s" returned 50
check "it prints one wait-failed: exit 143 line, no replaced: line, and exits 143" failed_with 143
check "it prints no replaced: line" test "$(grep -c '^replaced: ' "${ROOT}/out")" == 0

fresh; touch "${FX}/ln.fail"
lead 20000 &
lpid=$!
check "when the pid file cannot be made, it stops instead of spinning" returned 30
check "it says it cannot write the pid file" grep -q 'cannot write .*/lead/pid' "${ROOT}/out"
check "a lock it cannot take prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
stop; rm -f "${FX}/ln.fail"

# --- a run's first read with no .swarm/lead/seen: a LEAD_QUIET kind is saved unprinted, any other line prints.
# fresh holds h; s waits on d, which it shares no file with, so next has an idle: line for s.
fresh "merge = human"
item s "kind: code" "status: blocked" "depends_on: [d]" "touches: [a.sh]"
item d "kind: code" "status: ready" "touches: [b.sh]"
IDLE="idle: s waits on d but shares no touches part with it and needs nothing from it"
lead 0
check "a held: line prints nothing on a run's first read" test -z "$(grep '^held: ' "${ROOT}/out")"
check "an idle: line prints nothing on a run's first read" test -z "$(grep '^idle: ' "${ROOT}/out")"
check "with nothing else, that first read wakes no one" test "$(out)|$(rc)" == "|1"
check "it saves both lines as seen" test "$(grep -cxF -e "held: h (paused)" -e "${IDLE}" "${P}/.swarm/lead/seen")" == 2
# A started story with a worktree and a builder record, whose builder closed and is not listed: a
# no-agent: line, which is no LEAD_QUIET kind.
rm -rf "${P}/.swarm/lead"; again
item wl-quiet "kind: code" "status: ready" "touches: [c.sh]"
mkdir -p "${ROOT}/proj-wt/wl-quiet"; printf '2026-10-01\tcode\twl-quiet\tclaude\tsonnet\thigh\ts-wl-quiet\n' > "${P}/.swarm/agents.tsv"
printf '%s\t%s\twl-quiet\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" story "$(date -u +%Y-%m-%dT%H:%M:%SZ)" close >> "${P}/.swarm/events.tsv"
lead 0
check "a no-agent: line prints on a run's first read, alone" test "$(out)|$(rc)" == \
  "no-agent: wl-quiet, exit: swarm.sh restart wl-quiet, or swarm.sh hold wl-quiet <reason>|0"
rm -rf "${P}/.swarm/events.tsv" "${P}/.swarm/agents.tsv" "${ROOT}/proj-wt"

# --- a builder stopped on "Not logged in · Please run /login" (prompt_lines' login exit). On Bedrock /login
# renews nothing and a resume keeps the dead token, so the exit closes the pane and restarts the ready
# story, whose new builder takes the lead's live token; without Bedrock it is the /login and resume.
LOGIN_LIST='{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"wl-login","agent_status":"blocked","pane_id":"w:p9"}]}}'
fresh "merge = human"
item wl-login "kind: code" "status: ready" "touches: [d.sh]"
mkdir -p "${ROOT}/proj-wt/wl-login"; printf '2026-10-01\tcode\twl-login\tclaude\tsonnet\thigh\ts-wl-login\n' > "${P}/.swarm/agents.tsv"
echo "w:p9 wl-login" > "${P}/.swarm/state/wl-login"; echo "${LOGIN_LIST}" > "${FX}/agents"
printf '❯ Read the brief and follow it.\n⏺ Not logged in · Please run /login\n\n────────\n❯ \n────────\n' > "${FX}/pane.w:p9"
lead CLAUDE_CODE_USE_BEDROCK=1 0
check "on Bedrock a ready story's logged-out builder gets the pane close and restart" grep -qxF \
  "prompt: wl-login (login), exit: herdr pane close w:p9 then swarm.sh restart wl-login, or swarm.sh hold wl-login <reason>" <<< "$(out)"
check "on Bedrock the login exit names no /login" test -z "$(grep -F /login <<< "$(out)")"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK= 0
check "without Bedrock the same builder gets the /login exit" grep -qxF \
  "prompt: wl-login (login), exit: the user runs /login, then swarm.sh tell wl-login resume <file>" <<< "$(out)"
# A builder whose story is in review, which restart refuses, goes to the user: closing its pane would leave
# no route back. Any other agent (a review agent) is started again by the lead's restart rule.
item wl-login "kind: code" "status: review" "touches: [d.sh]"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK=true 0
check "on Bedrock a logged-out builder of a story in review goes to the user" grep -qxF \
  "prompt: wl-login (login), exit: tell the user: /login renews no Bedrock token, and no command starts a fresh builder for a story that is not ready" <<< "$(out)"
printf '2026-10-01\treview\twl-login\tclaude\tsonnet\thigh\ts-wl-login\n' > "${P}/.swarm/agents.tsv"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK=1 0
check "on Bedrock a logged-out agent that is no builder is started again by the restart rule" grep -qxF \
  "prompt: wl-login (login), exit: start wl-login again by the restart rule in commands/swarm.md, which closes its pane first" <<< "$(out)"
rm -rf "${P}/.swarm/agents.tsv" "${P}/.swarm/state/wl-login" "${FX}/agents" "${FX}/pane.w:p9" "${ROOT}/proj-wt"

# --- an agent whose turn stopped on "Your computer went to sleep mid-response" (prompt_lines' sleep kind):
# wait --lead resumes it itself, once per stop, with a detached swarm.sh tell <agent> resume, which logs
# its tell:resume line and sends herdr one agent prompt. The agent has no session on record, so the tell
# reads herdr's idle and sends at once.
# The agent: a name of this run's own, since resend_busy reads the whole machine's ps, where another run's
# resume tell to the same name would make this agent look busy.
SL="wls$$"
SLEEP_LIST="{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"agent_status\":\"working\",\"pane_id\":\"w:c\"},{\"name\":\"${SL}\",\"agent_status\":\"idle\",\"pane_id\":\"w:p8\"}]}}"
SLEEP_LINE="prompt: ${SL} (sleep), exit: none, wait --lead resumed it (swarm.sh tell ${SL} resume <file>)"
# sleep_pane [line] — the pane on the sleep stop, "Resend your message to try again" in its input box;
# with <line>, that prompt above the stop (a resume the agent took before it stopped there again).
sleep_pane() {
  printf '%s\n' '⏺ Earlier output.' '❯ Read the brief and follow it.' ${1:+"❯ $1"} '⏺ Running the tests.' \
    '⏺ API Error: Your computer went to sleep mid-response. The response above may be incomplete.' '' \
    '────────' '❯ Resend your message to try again' '────────' > "${FX}/pane.w:p8"
}
# resumes — the tell:resume lines for the agent and the agent prompts herdr took, once the last resume
# wait --lead started has ended (30 s at most).
resumes() {
  local pid i
  read -r pid _ 2>/dev/null < "${P}/.swarm/lead/resume/${SL}.pid" || pid=""
  for ((i = 0; i < 300; i++)); do if [[ -z "${pid}" ]] || ! ps -p "${pid}" > /dev/null 2>&1; then break; fi; sleep 0.1; done
  echo "$(grep -c "^tell:resume ${SL}" <<< "$(events)" || true)|$(grep -c '^agent prompt w:p8' "${ROOT}/herdr.log" 2>/dev/null || true)"
}
fresh "merge = human"
echo "w:p8 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST}" > "${FX}/agents"; sleep_pane
lead 0
check "sleep: an agent on the sleep stop gets the resumed line" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
check "sleep: and one resume tell, which reached its pane" test "$(resumes)" == "1|1"
check "sleep: the tell sends the text that says the machine slept" grep -qF "went to sleep mid-response" "${P}/.swarm/lead/resume/${SL}.md"
check "sleep: and that text ends with the resume's time, so no two resumed turns read the same" \
  grep -qE ' \([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\)$' "${P}/.swarm/lead/resume/${SL}.md"
again; lead 0
check "sleep: the next poll, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
check "sleep: and prints no new line" test -z "$(out)"
# Text typed in the input box (or a footer that changes) is no new turn: still no second tell.
perl -pi -e 's/^❯ Resend your message to try again$/❯ Resend your message to try again, typed/' "${FX}/pane.w:p8"
again; lead 0
check "sleep: new text in the input box, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
# The pane scrolls while the agent sits on the same stop: an older line goes off its top, then the prompt
# above the stop does too. Neither is a new turn: no second tell.
sleep_pane; sed -i.bak 1d "${FX}/pane.w:p8"; rm -f "${FX}/pane.w:p8.bak"
again; lead 0
check "sleep: a line scrolled off the pane's top, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
sleep_pane; sed -i.bak 1,2d "${FX}/pane.w:p8"; rm -f "${FX}/pane.w:p8.bak"
again; lead 0
check "sleep: the stop's prompt scrolled off the pane, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
# An overlapping poll whose read of the pane is gone (no sum), on the same stop once its resume has run.
mkdir -p "${P}/.swarm/lead/resume"
first="$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)"; read -r fpid fstop _ <<< "${first}"
echo "${fpid} ${fstop}" > "${P}/.swarm/lead/resume/${SL}.pid"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a resume on record with no pane sum still counts for that stop" test "$(resumes)" == "1|1"
echo "${first}" > "${P}/.swarm/lead/resume/${SL}.pid"
# The resume went on a read whose window had lost the prompt; a later read shows it again: the same stop.
sleep_pane; read -r fpid fstop fsum <<< "${first}"; fsum="${fsum%%/*}/-/${fsum##*/}"
echo "${fpid} ${fstop} ${fsum}" > "${P}/.swarm/lead/resume/${SL}.pid"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a prompt back in the read, after a resume on a read without it, sends no second tell" test "$(resumes)" == "1|1"
echo "${first}" > "${P}/.swarm/lead/resume/${SL}.pid"
sleep_pane
# The resume taken up: a poll sees it working, which ends the stop. A second sleep stop gets one more.
echo "${SLEEP_LIST/\"${SL}\",\"agent_status\":\"idle\"/\"${SL}\",\"agent_status\":\"working\"}" > "${FX}/agents"
again; lead 0
echo "${SLEEP_LIST}" > "${FX}/agents"; sleep_pane "wait --lead: the machine this swarm runs on went to sleep"
again; lead 0
check "sleep: a second sleep stop after the resume gets one more tell" test "$(resumes)" == "2|2"
check "sleep: and its resumed line again" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# A poll that overlapped that one, while a new wait --lead took over, read the same stop on the same pane
# before the record of it was written (no stuck record, no line seen): the resume has run, so it sends none.
first="$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: an overlapping poll on the same stop and pane starts no second resume" test \
  "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(resumes)|$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)" == "1|2|2|${first}"
# That overlapping poll's line said the resume could not start (another poll held the lock) while the
# other poll sent it: the next poll gives the resumed line in its place.
grep -v "^prompt: ${SL} " "${P}/.swarm/lead/seen" > "${P}/.swarm/lead/seen.tmp" || true
echo "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, which wait --lead could not start" >> "${P}/.swarm/lead/seen.tmp"
mv "${P}/.swarm/lead/seen.tmp" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a could-not-start line gives way to the resumed line once the resume is on record" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# The resumed turn hit the sleep error again before it did any work of its own, and no poll saw it at work:
# the same own-work time, but its pane shows the resume's prompt above a new error. It gets one more.
sleep_pane "wait --lead: resumed again"
again; lead 0
check "sleep: a new stop on a changed pane with no new work gets one more resume" test "$(resumes)" == "3|3"
check "sleep: and wakes the lead with its resumed line again" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# A resume whose tell ended without sending it (here herdr's list failed inside the tell): the next poll of
# the same stop names the tell for the lead to run, once.
echo "tell: ${SL} was not told: herdr could not list its agents; tell it again" > "${P}/.swarm/lead/resume/${SL}.out"
again; lead 0
check "sleep: a resume whose tell did not go gives the lead the tell to run" grep -qxF \
  "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, since wait --lead's resume did not go (${P}/.swarm/lead/resume/${SL}.out)" <<< "$(out)"
again; lead 0
check "sleep: and the poll after it is quiet" test -z "$(out)"
# A resume whose tell failed after herdr may have sent it: the lead reads the pane before it tells again.
echo "${SL}: it may or may not have the brief: herdr sent it the brief once, then the read failed; it was not sent again, see herdr agent read ${SL}" > "${P}/.swarm/lead/resume/${SL}.out"
again; lead 0
check "sleep: a resume herdr may have sent has the lead read the pane before it tells again" grep -qxF \
  "prompt: ${SL} (sleep), exit: herdr agent read ${SL}, then swarm.sh tell ${SL} resume <file> only if it is still on the sleep stop, since wait --lead's resume may have reached it (${P}/.swarm/lead/resume/${SL}.out)" <<< "$(out)"
# prompts — the agent prompts herdr took for the agent's pane, with no wait on a tell.
prompts() { grep -c '^agent prompt w:p8' "${ROOT}/herdr.log" 2>/dev/null || true; }
# A new stop while a resume's tell for an earlier stop still runs (a live pid, this shell's): nothing is
# sent, and the lead gets the tell to run. The same live tell for this stop is the resume.
before="$(prompts)"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"; echo "$$ 1999" > "${P}/.swarm/lead/resume/${SL}.pid"
again; lead 0
check "sleep: a new stop behind a tell for an earlier one sends nothing and names the tell" test \
  "$(grep -cxF "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, which wait --lead could not start" <<< "$(out)")|$(prompts)" == "1|${before}"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"; echo "$$ -" > "${P}/.swarm/lead/resume/${SL}.pid"
again; lead 0
check "sleep: a live tell for the same stop counts as its resume" test "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(prompts)" == "1|${before}"
# Another poll starting a resume of it holds the lock: this one starts none.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen" "${P}/.swarm/lead/resume/${SL}.pid"; mkdir "${P}/.swarm/lead/resume/${SL}.lock"
again; lead 0
check "sleep: with the resume lock held, nothing is sent" test "$(grep -c "which wait --lead could not start" <<< "$(out)")|$(prompts)" == "1|${before}"
rmdir "${P}/.swarm/lead/resume/${SL}.lock"
# A sleep stop first seen while a swarm.sh wait naming the agent runs (in the fixture ps) is that wait's
# to resume, so the poll sends nothing. Once the wait has gone with the stop still there, the next poll
# resumes it: no resume is on record for that stop.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen" "${P}/.swarm/lead/resume/${SL}.pid"
echo "bash /x/bin/swarm.sh wait ${SL}" > "${FX}/ps"
again; lead 0
check "sleep: a stop a running wait hides gets no resume from wait --lead" test "$(out)|$(test -e "${P}/.swarm/lead/resume/${SL}.pid" && echo pid)" == "|"
rm -f "${FX}/ps"
again; lead 0
check "sleep: once that wait has gone, the next poll resumes it" test \
  "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(test -e "${P}/.swarm/lead/resume/${SL}.pid" && echo pid)" == "1|pid"
resumes > /dev/null
# The agent started again in a new pane, under the same name, and stopped on the same screen before any
# work of its own: a new stop there, so it gets its own resume, sent to that pane.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
echo "w:p7 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST//w:p8/w:p7}" > "${FX}/agents"; cp "${FX}/pane.w:p8" "${FX}/pane.w:p7"
again; lead 0; resumes > /dev/null
check "sleep: an agent started again in a new pane gets its own resume there" test "$(grep -c '^agent prompt w:p7' "${ROOT}/herdr.log")" == 1
echo "w:p8 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST}" > "${FX}/agents"; rm -f "${FX}/pane.w:p7"
# An ordinary idle prompt: an empty input box after a finished turn.
rm -rf "${P}/.swarm/lead" "${P}/.swarm/events.tsv" "${ROOT}/herdr.log"
printf '%s\n' '❯ Read the brief and follow it.' '⏺ Done: the PR is open.' '' '────────' '❯ ' '────────' > "${FX}/pane.w:p8"
again; lead 0
check "sleep: an agent at an ordinary idle prompt gets no tell" test "$(resumes)" == "0|0"
check "sleep: and no prompt: line" test -z "$(grep -F "prompt: ${SL}" <<< "$(out)")"
rm -rf "${P}/.swarm/state/${SL}" "${FX}/agents" "${FX}/pane.w:p8"

fresh; lead 0900
check "a timeout with a leading zero is decimal, not octal; 900 ms rounds up to 1 min" test "$(out)|$(rc)" == "$(timed_out 1)|1"
fresh; lead 0; again; lead 0
check "wait --lead 0 with no change prints nothing and exits 1" test "$(out)|$(rc)" == "|1"

# --- SWARM_LEAD_POLL and the timeout.
fresh; lead SWARM_LEAD_POLL=0 1000
check "SWARM_LEAD_POLL=0 is refused" grep -q 'SWARM_LEAD_POLL is whole seconds, at least 1' "${ROOT}/out"
check "SWARM_LEAD_POLL=0 prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; lead 12s
check "a timeout that is no number is refused" grep -q "the timeout is in milliseconds, not '12s'" "${ROOT}/out"
check "it prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
# The wait command refuses --past with --lead before wait_lead runs: its traps go on first (lead_traps).
fresh; lead 0 --past abc
check "--past with --lead is refused by the wait command" grep -q 'it takes no --lead' "${ROOT}/out"
check "a refusal before wait_lead prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; lead SWARM_LEAD_HEADS_EVERY=0 1000
check "SWARM_LEAD_HEADS_EVERY=0 is refused" grep -q 'SWARM_LEAD_HEADS_EVERY is whole seconds, at least 1' "${ROOT}/out"
check "SWARM_LEAD_HEADS_EVERY=0 prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; t0=${SECONDS}; lead SWARM_LEAD_POLL=30 2000
check "the last sleep stops at the timeout, not a full poll later" test $((SECONDS - t0)) -le 4 -a "$(rc)" == 1
check "it prints the timeout: line" test "$(out)" == "$(timed_out 1)"

fresh; item c "kind: code" "status: ready"
start 20000
item c "kind: lead" "status: ready" "escalated_from: code"
check "a story turned lead with escalated_from: and no held_for: wakes it" returned 25
check "it prints escalated: <slug>" test "$(out)|$(rc)" == "escalated: c|0"

# --- review items, by merge mode.
fresh "merge = human"; checks failure; item r "kind: code" "status: review" "prs: ${URL}"
start 20000
sleep 1
check "with merge = human, a review story whose head is red does not wake it" nothing_yet
checks success
check "once its head is green, it wakes" returned 25
check "it prints merge: <slug> <PR URL>" test "$(out)|$(rc)" == "merge: r ${URL}|0"
check "it logs lead-woken for the review story" test "$(events)" == "lead-woken r"

# A green check run is not all green needs: pr.yml, which every pull_request runs, has no run on the head,
# so the heads pass does not count it green until it has a green one (heads_green's ci_gate head gets the
# PR's base, number and file count, as wait-pr does). If heads_green drops them, the item wakes it at once.
fresh "merge = human"; checks failure; mkdir -p "${FX}/wf"; printf 'name: pr\non: pull_request\n' > "${FX}/wf/pr.yml"
item r "kind: code" "status: review" "prs: ${URL}"
start 20000
checks success; must "it polled" polls 2
check "with merge = human, a review story whose green head has no run of a pull_request workflow does not wake it" nothing_yet
check "the heads pass does not count that head green" grep -qxF "red merge: r ${URL}" "${P}/.swarm/lead/heads"
printf '{"total_count":1,"workflow_runs":[{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"completed","conclusion":"success"}]}\n' "${H}" > "${FX}/runs"
check "once that workflow's pull_request run on the head is green, it wakes" returned 25
check "it prints merge: <slug> <PR URL>, once that run is green" test "$(out)|$(rc)" == "merge: r ${URL}|0"

# A workflow read that hangs: heads_green's ci_gate head runs within SWARM_LEAD_PRS_WAIT, as pr_head's
# read does, and a read cut off there is unread, never red, so it wakes no one and the next poll comes.
# The limit is 10 s, so pr_head's own read gets its answer, and the hang 120 s. If the call loses its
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
start 20000
item r "kind: code" "status: review" "prs: ${URL}"; item r2 "kind: code" "status: review" "prs: ${URL}"
check "two review items turning green at once wake it" returned 25
check "it prints both, so gh never reads the board's lines" test "$(out)" == "merge: r ${URL}"$'\n'"merge: r2 ${URL}"
stop

fresh "merge = human"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = human, a green costs: money review story wakes it too" returned 25
check "it prints merge: <slug> <PR URL> for it" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"
start 4000
item r "kind: code" "status: review" "prs: ${URL}"
check "with merge = agent, a green review story does not wake it, and it times out" returned 60
check "with merge = agent it times out non-zero with one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "with merge = agent nothing is logged" test -z "$(events)"

fresh "merge = agent"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = agent, a green costs: money review story wakes it: the user merges it" returned 25
check "it prints merge: <slug> <PR URL> for it under merge = agent" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"; mkdir -p "${P}/docs/epics"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR that a story and its epic both list wakes it" returned 25
check "it prints the held PR once, under the story" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# The first item listing a held PR is not green (its other PR is red): a later one listing only it still wakes it.
fresh "merge = agent"; mkdir -p "${P}/docs/epics"; echo "${H2}" > "${FX}/head.8"; checks failure "${H2}"
start 20000
item r "kind: code" "status: review" "prs: ${URL} ${URL%/*}/8" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR whose first item is not green still wakes it through a later green one" returned 25
check "it prints the later item" test "$(out)|$(rc)" == "merge: e ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# --- under merge = human, the lead merges a reviewed PR whose HLD grants merge:
# with review-wl-granted gone (herdr lists conduct-e only) after an ok start and its PR open, it needs the
# lead. A slug and URL no other test's processes name: a swarm.sh merge or tell on them anywhere on the
# machine would make the story look busy (no_agent_busy reads the real ps).
fresh "merge = human"; granted "[merge]"
lead 0
check "a granted review story whose review agent went reaches wait --lead" test "$(out)|$(rc)" == \
  "no-review: wl-granted ${GURL}, exit: swarm.sh review-agent wl-granted ${GURL}, or the fallback reviewer|0"
fresh "merge = human"; granted "[epics, stories]"
lead 0
check "the same story with no merge grant (an ordinary handoff to the user) gives none" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs" "${ROOT}/proj-wt"

# --- sign-blocked: one line for the live builders whose newest sign-blocked or sign-clear incident is a
# sign-blocked one, whose worktree holds uncommitted work and whose last commit is the one the incident
# names. The signers are stubs on the runs' PATH that log any call to ${ROOT}/log (signer_stubs): the poll
# reads only events.tsv, herdr's list and git. git is a wrapper on the runs' PATH that logs each status
# call with its GIT_OPTIONAL_LOCKS to ${ROOT}/git-status.log, then runs the real git.
signer_stubs "${ROOT}"
# shellcheck disable=SC2016 # the stub's own $* and ${GIT_OPTIONAL_LOCKS}, expanded when it runs
printf '#!/bin/sh\ncase " $* " in *" status "*) echo "${GIT_OPTIONAL_LOCKS:-unset} $*" >> "%s" ;; esac\nexec %s "$@"\n' \
  "${ROOT}/git-status.log" "$(command -v git)" > "${ROOT}/bin/git"
chmod +x "${ROOT}/bin/git"
SB_AT=2026-10-29T10:00:00Z
SB_EXIT="(their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
# sbwt <slug> [dirty] — <slug>'s worktree with one commit at SB_AT, and with dirty an uncommitted edit on it.
sbwt() {
  local w="${ROOT}/proj-wt/$1"
  rm -rf "${w}"; mkdir -p "${w}"; git -C "${w}" init -q
  sbcommit "$1" "${SB_AT}"
  [[ -z "${2:-}" ]] || echo b >> "${w}/f"
}
# sbcommit <slug> <time> — a commit in <slug>'s worktree, committed at <time>.
sbcommit() {
  local w="${ROOT}/proj-wt/$1"
  echo "$2" > "${w}/f"; git -C "${w}" add f
  (isolate_signer "${ROOT}/sbsign" && GIT_COMMITTER_DATE="$2" git -C "${w}" -c user.name=t -c user.email=t@t commit -qm "$2")
}
# sign <slug> blocked|clear — the incident sign_held logs for <slug>'s builder, naming the commit at SB_AT.
sign() {
  local t="sign-clear: $1"; [[ "$2" == clear ]] || t="sign-blocked: $1 (unsigned work since ${SB_AT})"
  printf '%s\tincident\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${t}" >> "${P}/.swarm/events.tsv"
}
fresh; rm -f "${ROOT}"/log/*; live sb-b sb-a; sbwt sb-a dirty; sbwt sb-b dirty
sign sb-b blocked; sign sb-a clear; sign sb-a blocked
lead 0
check "two live blocked builders with uncommitted edits print one line naming both, slugs sorted" \
  test "$(out)|$(rc)" == "sign-blocked: sb-a, sb-b ${SB_EXIT}|0"
again; sign sb-a clear; lead 0
check "a sign-clear after it drops that builder: the line names the other alone" test "$(out)|$(rc)" == "sign-blocked: sb-b ${SB_EXIT}|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; sign sb-a clear; lead 0
check "a builder whose newest event is sign-clear prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; lead 0
check "a builder whose worktree is clean prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-b; sbwt sb-a dirty; sign sb-a blocked; lead 0
check "a builder not in herdr's list prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty
printf '%s\tincident\tsb-a\t-\tstalled: working 40 min\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${P}/.swarm/events.tsv"
lead 0
check "a builder with no sign-blocked event prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; lead 0; first="$(out)|$(rc)"
again; sign sb-a clear; lead 0; second="$(out)|$(rc)"
again; sign sb-a blocked; lead 0
check "blocked, clear, blocked prints the line, then nothing, then the line again" \
  test "${first}/${second}/$(out)|$(rc)" == "sign-blocked: sb-a ${SB_EXIT}|0/|1/sign-blocked: sb-a ${SB_EXIT}|0"
# A read that fails (the worktree's .git moved aside) keeps the builder the last poll's line named, and
# leaves off one it did not; a worktree that is gone drops it.
SB_LINE="sign-blocked: sb-a ${SB_EXIT}"
mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"
again; lead 0
check "a git read that fails keeps a builder the seen line names: nothing new, and the line stays" \
  test "$(out)|$(rc)|$(grep -cxF "${SB_LINE}" "${P}/.swarm/lead/seen")" == "|1|1"
rm -rf "${ROOT}/proj-wt/sb-a"; again; lead 0
check "a worktree that is gone drops it" test "$(out)|$(rc)|$(grep -c '^sign-blocked: ' "${P}/.swarm/lead/seen")" == "|1|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"; lead 0
check "a git read that fails leaves off a builder the seen line does not name" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; sbcommit sb-a 2026-10-29T10:05:00Z; echo c >> "${ROOT}/proj-wt/sb-a/f"; lead 0
check "a builder that committed since its sign-blocked incident, with a new edit and no sign-clear, prints nothing" \
  test "$(out)|$(rc)" == "|1"
check "no poll called gpg, gpg-connect-agent, ssh-add or ssh-keygen" test -d "${ROOT}/log" -a -z "$(ls -A "${ROOT}/log")"
check "every git status in a worktree ran with GIT_OPTIONAL_LOCKS=0" \
  test "$(awk '/proj-wt\/sb-a status --porcelain/ { print $1 }' "${ROOT}/git-status.log" | sort -u)" == 0
rm -f "${FX}/agents" "${ROOT}"/bin/gpg "${ROOT}"/bin/gpg-connect-agent "${ROOT}"/bin/ssh-add "${ROOT}"/bin/ssh-keygen "${ROOT}/bin/git"
rm -rf "${ROOT}/proj-wt" "${ROOT}/log" "${ROOT}/stub" "${ROOT}/sbsign" "${ROOT}/git-status.log"; printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"

# --- a conductor that reported with agent work left: reported:, with conduct's exit (reported_lines).
# report <group> — a conductor report for <group> (an epic, or backlog), as a conductor leaves it last.
report() { echo "# conduct-$1 report" > "${P}/.swarm/conduct-$1.report.md"; }
# Each case is its own fresh board, whose held h is quiet on a run's first read, so the run prints only alerts.
RE="reported: e (1 stories still an agent's), exit: swarm.sh conduct e|0"
fresh "merge = human"; report e; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a report with a ready story of its epic prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-d]"
item wl-d "kind: code" "status: ready" "epic: other"; lead 0
check "a report with a blocked story of its epic, not lead-held, prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = agent"; report e; item wl-v "kind: code" "status: review" "epic: e"; lead 0
check "a report with a review story of its epic its review agent owns prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-l]"
item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is lead-held prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is a lead story prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-x "kind: code" "status: done" "epic: e"; lead 0
check "a report with no story left prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; rm -f "${P}/.swarm/conduct-e.report.md"; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a ready story with no report prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report backlog; item wl-r "kind: code" "status: ready"; lead 0
check "a backlog report with a ready story of no epic prints conduct --backlog's exit" test "$(out)|$(rc)" == \
  "reported: backlog (1 stories still an agent's), exit: swarm.sh conduct --backlog|0"
rm -f "${P}/.swarm/conduct-backlog.report.md"
fresh "merge = agent"; report e; item wl-r "kind: code" "status: ready" "epic: e"
item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-r]"; item wl-v "kind: code" "status: review" "epic: e"
lead 0
check "a report with three stories still an agent's counts all three" test "$(out)|$(rc)" == \
  "reported: e (3 stories still an agent's), exit: swarm.sh conduct e|0"
rm -f "${P}/.swarm/conduct-e.report.md"

# --- a review agent whose start was cut short: the poll starts its next try, within 3 tries in all.
# One board, a story per case, each ready with no prs: under epic e, whose conductor runs (so next only
# waits on it), built (its story start), its builder listed in a pane of its own, and its review starts
# on record as the case writes them. Their repo svc, beside the
# project, has a worktree for each at the PR's head, so a swarm.sh review-agent the poll runs reaches
# herdr's agent start. One poll reads every case, and a second checks that nothing more starts. Slugs
# and URLs no other test's processes name: no_agent_busy reads the real ps.
RBIN="${ROOT}/rbin"; GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
mkdir -p "${RBIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${RBIN}/claude"   # review-agent reads its version
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
# cutshort <slug> [nobrief] [prs=<url>] <command> <outcome>... — story <slug> as above (with prs: <url>),
# then these review-agent events, a pair of words each; its review brief names its PR (rurl) unless nobrief.
# An initialised board (init's README marker).
fresh; mkdir -p "${P}/.swarm/briefs" "${P}/docs/epics"; git -C "${ROOT}/svc" rev-parse HEAD > "${FX}/head"; : > "${B}/README.md"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
agents='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'; n=0
cutshort() {
  local slug="$1" brief=yes prs=(); shift
  [[ "$1" != nobrief ]] || { brief=""; shift; }
  [[ "$1" != prs=* ]] || { prs=("prs: ${1#prs=}"); shift; }
  n=$((n + 1))
  item "${slug}" "kind: code" "status: ready" "epic: e" "repo: svc" "touches: [x.sh]" ${prs[@]+"${prs[@]}"}
  printf '\n**Done when:**\n- it holds\n' >> "${B}/${slug}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${slug}" "${ROOT}/svc-wt/${slug}"
  agents+=",{\"name\":\"${slug}\",\"agent_status\":\"working\",\"pane_id\":\"w:b${n}\"}"
  printf 'w:b%s %s\n' "${n}" "${slug}" > "${P}/.swarm/state/${slug}"
  [[ -z "${brief}" ]] || printf 'Review %s, the PR of story %s, at its head x, in this worktree.\n' "$(rurl "${slug}")" "${slug}" > "${P}/.swarm/briefs/review-${slug}.md"
  printf '2026-10-29T00:00:00Z\tstory\t%s\t-\tok\n' "${slug}" >> "${P}/.swarm/events.tsv"
  while [[ $# -gt 1 ]]; do printf '2026-10-29T00:01:00Z\t%s\t%s\t-\t%s\n' "$1" "${slug}" "$2" >> "${P}/.swarm/events.tsv"; shift 2; done
}
# Started again: a start that ran nothing on try 1; a command cut off in its nap after that try
# (main_signal's interrupted line), whose PR comes from the brief though prs: still names an older one;
# a restart killed before its command logged a line, which still spends try 2.
cutshort wlr-one review-agent:try "$(began 1)" review-agent "$(ran wlr-one 1)"
cutshort wlr-cut prs=https://github.com/wl-owner/wlr-cut/pull/6 review-agent:try "$(began 1)" review-agent "$(ran wlr-cut 1)" review-agent interrupted
cutshort wlr-killed review-agent:try "$(began 1)" review-agent "$(ran wlr-killed 1)" review-agent:restart "started (try 2 of 3)"
# Never started again: three tries spent; a failure outside the retry class (no (try suffix); no PR
# known (no prs:, no brief); two restarts killed so; and try 2 begun (its brief may have gone), then
# its command interrupted.
cutshort wlr-spent review-agent:try "$(began 1)" review-agent "$(ran wlr-spent 1)" review-agent:try "$(began 2)" \
  review-agent "$(ran wlr-spent 2)" review-agent:try "$(began 3)" review-agent "$(ran wlr-spent 3)"
cutshort wlr-out review-agent:try "$(began 1)" review-agent "review-agent: review-wlr-out did not start; herdr could not start the agent: agent_name_taken"
cutshort wlr-nourl nobrief review-agent:try "$(began 1)" review-agent "$(ran wlr-nourl 1)"
cutshort wlr-twice review-agent:try "$(began 1)" review-agent "$(ran wlr-twice 1)" review-agent:restart "started (try 2 of 3)" \
  review-agent:restart "started (try 3 of 3)"
cutshort wlr-mid review-agent:try "$(began 1)" review-agent "$(ran wlr-mid 1)" review-agent:try "$(began 2)" review-agent interrupted
# Nor while another poll holds the story's restart lock (polls overlap while a new wait --lead takes
# over), or the last restart's command still runs (its pid file names a live process: this test's own).
cutshort wlr-locked review-agent:try "$(began 1)" review-agent "$(ran wlr-locked 1)"
mkdir -p "${P}/.swarm/lead/review-wlr-locked.restart.lock"
cutshort wlr-running review-agent:try "$(began 1)" review-agent "$(ran wlr-running 1)" review-agent:restart "started (try 2 of 3)"
echo "$$" > "${P}/.swarm/lead/review-wlr-running.restart.pid"
printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${FX}/agents"

# poll — one wait --lead read; a review agent it starts inherits its PATH, with the claude stub first.
poll() { again; lead PATH="${RBIN}:${ROOT}/bin:${PATH}" 0; }
# run <command>... — swarm.sh in the project, as the lead runs it, with the same stubs. A report deadline
# of 10 minutes: at 30 s, a loaded machine cuts status's herdr read, and status then shows no case at all.
run() { (cd "${P}" && env -u SWARM_PROJECT PATH="${RBIN}:${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me COLUMNS=400 SWARM_REPORT_SECONDS=600 bash "${SWARM}" "$@" 2>&1); }
# starts [slug] — herdr's agent starts, of review-<slug> or of any agent.
starts() { grep -c "^agent start ${1:+review-$1 }" "${ROOT}/herdr.log" 2>/dev/null || true; }
restarts() { awk -F'\t' '$2 == "review-agent:restart"' "${P}/.swarm/events.tsv" | wc -l | tr -d ' '; }
said() { grep "^no-review: $1[ ,]" "${ROOT}/out" || true; }
today() { echo "no-review: $1 $(rurl "$1"), exit: swarm.sh review-agent $1 $(rurl "$1"), or the fallback reviewer"; }
# revents <slug> — its review-agent lines' commands and outcomes, without the round= tail
revents() { awk -F'\t' -v s="$1" '$3 == s && $2 ~ /^review-agent/ { o = $5; sub(/ ~~ .*/, "", o); print $2 " " o }' "${P}/.swarm/events.tsv"; }

for c in next status; do run "${c}" > "${ROOT}/${c}.out" || true; done
check "next and status read every case and start no agent, logging no restart" test "$(starts)|$(restarts)" == "0|4"
check "status prints a start cut short as today" grep -qxF "  $(today wlr-one)" "${ROOT}/status.out"

poll
check "after a start that ran nothing on try 1, the poll starts try 2 and says so" test "$(said wlr-one)" == "$(again_at wlr-one 2)"
check "it ran swarm.sh review-agent detached, with its output in a file that has the agent's start" \
  grep -q '^review-wlr-one w:r[12] ' <<< "$(restarted wlr-one)"
check "herdr's log has one agent start, and the command's first try is 2 (SWARM_START_TRY), after the restart line" \
  test "$(starts wlr-one)|$(revents wlr-one | tail -3)" == "1|review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok"
check "a command cut off after try 1: the poll starts try 2, on its brief's PR" test "$(said wlr-cut)" == "$(again_at wlr-cut 2)"
check "and writes its restart line before the start's own lines; herdr's log has one agent start" \
  test "$(restarted wlr-cut > /dev/null; revents wlr-cut)|$(starts wlr-cut)" == "review-agent:try $(began 1)
review-agent $(ran wlr-cut 1)
review-agent interrupted
review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok|1"
check "a restart that left no line of its own still spent try 2: the poll starts try 3, once" \
  test "$(said wlr-killed)|$(restarted wlr-killed > /dev/null && starts wlr-killed)" == "$(again_at wlr-killed 3)|1"
check "after try 3 of 3 the poll starts nothing, and the line is as today" test "$(said wlr-spent)|$(starts wlr-spent)" == "$(today wlr-spent)|0"
check "a failure outside the retry class starts nothing, and the line is as today" test "$(said wlr-out)|$(starts wlr-out)" == "$(today wlr-out)|0"
check "with no PR URL known, nothing is started and the exit finds the PR first, as today" test "$(said wlr-nourl)|$(starts wlr-nourl)" == \
  "no-review: wlr-nourl, exit: gh pr list -R ${ROOT}/svc.git --head story/wlr-nourl, then swarm.sh review-agent wlr-nourl <PR URL>, or the fallback reviewer|0"
check "two restarts killed before a line of their own: the poll stops at 3 in all, and the line is as today" \
  test "$(said wlr-twice)|$(starts wlr-twice)" == "$(today wlr-twice)|0"
check "a restart lock another poll holds: nothing is started, and the line is as today" \
  test "$(said wlr-locked)|$(starts wlr-locked)" == "$(today wlr-locked)|0"
check "a last restart whose command still runs: no next try, and the line is as today" \
  test "$(said wlr-running)|$(starts wlr-running)" == "$(today wlr-running)|0"
check "a try cut off mid-start starts no agent and names the lead's check" test "$(said wlr-mid)|$(starts wlr-mid)" == \
  "no-review: wlr-mid $(rurl wlr-mid) (try 2 of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds review-wlr-mid (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent wlr-mid $(rurl wlr-mid), or the fallback reviewer|0"
poll
check "a second poll starts nothing more, for any case" test "$(starts)|$(restarts)" == "3|7"
rm -rf "${P}/.swarm/briefs" "${P}/.swarm/reviews" "${P}/.swarm/agents.tsv" "${P}/.swarm/state"/wlr-* "${FX}/agents" "${B}/README.md" "${P}/docs/epics"

# --- no change: a short timeout.
fresh
start 3000
check "with no change it returns at its timeout" returned 50
check "at its timeout it exits 1 and prints exactly one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "events.tsv gains no line while it waits" test -z "$(events)"
check "the timeout: line is no queue item: not in seen, not logged" no_exit_lines

# --- a failed queue read: a copy of the plugin whose lead_queue prints a line, then fails with 7. The run
# ends on that poll with lead_queue's own status and one wait-failed: line on stdout, never as a timeout,
# and seen keeps the last good read, not the failed read's line.
QF="${ROOT}/plugin-qf"; mkdir -p "${QF}"
cp -R "${SWARM%/bin/swarm.sh}/bin" "${SWARM%/bin/swarm.sh}/.claude-plugin" "${QF}/"
printf '\nlead_queue() { echo "held: qf (a partial read)"; return 7; }\n' >> "${QF}/bin/lib/lifecycle.sh"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
t0=${SECONDS}
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
  bash "${QF}/bin/swarm.sh" wait --lead 20000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
check "a poll whose lead_queue fails ends the run on that poll, with lead_queue's status" test "$(rc)" == 7 -a $((SECONDS - t0)) -le 10
check "it prints one wait-failed: line on stdout, and nothing else there" test "$(out)" == "wait-failed: exit 7, exit: swarm.sh wait --lead"
check "seen keeps the last good read, without the failed read's line" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
check "the wait-failed: line is no queue item: not in seen, not logged" no_exit_lines

# --- a failed read inside the real lead_queue, no stub: each file below cannot be read, so a $(...) in it fails
# (a die, or awk's error), and the poll ends as above, with that read's status, never on a queue missing what
# it skipped.
# failed_nonzero — failed_with, for whatever non-zero status the run exited with: the failed read's own
# (state_value's die is 1, awk's open error 2), never a timeout's 1 with its line.
failed_nonzero() { [[ "$(rc)" =~ ^[1-9][0-9]*$ ]] && failed_with "$(rc)"; }
# unread <what> <file> — make <file> unreadable after a good first read, run wait --lead, and check the run.
unread() {
  lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
  chmod 000 "$2"
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    bash "${SWARM}" wait --lead 3000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
  chmod 644 "$2"
  check "$1: one wait-failed: line for its non-zero exit, no timeout: line" failed_nonzero
  check "$1: seen stays as the last good read left it" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
}
# A story's board-state file: protected_holds' awk fails on it, and so would held_for's read (state_value's die).
fresh; mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: ready\nstatus@base: ready\n' > "${P}/.swarm/board-state/stories/h"
unread "a story's board-state file it cannot read" "${P}/.swarm/board-state/stories/h"
check "its stderr names the file" grep -q '.swarm/board-state/stories/h' "${ROOT}/err"
rm -rf "${P}/.swarm/board-state"
# An epic's board-state file: protected_holds reads it first and fails the queue. waiting_on_user's fm read of the
# epic's status, later in lead_queue, also dies on it, but inside a $(...) whose failure lead_queue never sees.
fresh; mkdir -p "${P}/docs/epics" "${P}/.swarm/board-state/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf 'status: active\nstatus@base: active\n' > "${P}/.swarm/board-state/epics/e"
unread "an epic's board-state file it cannot read" "${P}/.swarm/board-state/epics/e"
rm -rf "${P}/.swarm/board-state" "${P}/docs/epics"
# A story file: only held_for's read fails on it (get_fm's awk; protected_holds reads no story file).
fresh; unread "a story file it cannot read" "${B}/h.md"
# A state file a merge's reconcile removes between protected_holds' list and its awk is gone, not unreadable: the
# poll reads the holds again and goes on. A poll's protected_holds reads with urls= empty are the heads pass's
# (lead_heads, every poll here) and then lead_queue's: the awk stub counts them in ${ROOT}/gonest/n and removes
# the file at the second, never at the heads pass's read of the hold URLs (urls=urls).
fresh; mkdir -p "${P}/.swarm/board-state/stories" "${ROOT}/gonest"; ST_H="${P}/.swarm/board-state/stories/h"
printf 'status: ready\nstatus@base: ready\n' > "${ST_H}"
printf '#!/bin/sh\nREAL="%s"; V="%s"; N="%s"\n' "$(command -v awk)" "${ST_H}" "${ROOT}/gonest/n" > "${ROOT}/gonest/awk"
cat >> "${ROOT}/gonest/awk" <<'STUB'
u=""; v=""
for a in "$@"; do [ "${a}" != "urls=" ] || u=1; [ "${a}" != "${V}" ] || v=1; done
if [ -n "${u}" ] && [ -n "${v}" ]; then
  echo x >> "${N}"
  [ "$(wc -l < "${N}")" -ne 2 ] || rm -f "${V}"
fi
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/gonest/awk"
lead 0; again
lead PATH="${ROOT}/gonest:${ROOT}/bin:${PATH}" 0
check "a state file gone at protected_holds' read: it went at lead_queue's read" test ! -e "${ST_H}" -a "$(wc -l < "${ROOT}/gonest/n" | tr -d ' ')" == 2
check "a state file gone at protected_holds' read: the poll goes on, with nothing new" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/.swarm/board-state" "${ROOT}/gonest"

# --- INT and HUP from outside end a run as a TERM does: one wait-failed: line, the signal's exit code, and no pid
# file left. Untrapped, bash 3.2 ran its EXIT trap with the wrong $?: an INT gave `wait-failed: exit 129` and exit
# 129, a HUP no line. A job a script starts with & ignores INT, which bash cannot then trap: perl puts both back
# to the default first.
for sig in INT:130 HUP:129; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 > "${ROOT}/out" 2>&1) 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} from outside ends the run within 5 s" returned 50
  check "it prints one wait-failed: exit ${sig#*:} line and exits ${sig#*:}" failed_with "${sig#*:}"
  check "it leaves no pid file after ${sig%:*}" test ! -e "${P}/.swarm/lead/pid"
done
# A closed terminal leaves the run no stdout, so its exit line cannot be written: the run still exits with the
# signal's code, never set -e's 1 for the failed write. HUP (lead_exit's wait-failed: line) and USR1 (lead_signal's
# replaced: line) each write one.
for sig in HUP:129 USR1:143; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 >&- 2> "${ROOT}/err") 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run with no stdout read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run with no stdout holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} to a run with no stdout ends it within 5 s" returned 50
  check "${sig%:*} to a run with no stdout still exits ${sig#*:}" test "$(rc)" == "${sig#*:}"
done

# --- a running conductor does not hide a new held story, and a poll asks herdr only for its agent list.
fresh
start 20000
held n cleared-on-error
check "with a conductor running, a new held story still wakes it" returned 25
check "it prints the new held story" test "$(out)" == "held: n (cleared-on-error)"
# wait --lead 0 reads the queue exactly once.
rm -f "${ROOT}/herdr.log"; again; lead 0; again; lead 0
check "one herdr agent list per poll, no per-pane read" test "$(cat "${ROOT}/herdr.log")" == "agent list"$'\n'"agent list"

# --- close still finds a story's pane by its tab record, with that slug in wait --lead's seen file.
printf 'w:c conduct-e\nw:n n\n' > "${P}/.swarm/state/tab-n"
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me bash "${SWARM}" close n > /dev/null 2>&1) || true
check "close on a slug wait --lead saw still closes its pane" grep -qx 'pane close w:n' "${ROOT}/herdr.log"
check "and leaves wait --lead's seen file as it was" grep -qx 'held: n (cleared-on-error)' "${P}/.swarm/lead/seen"
rm -f "${P}/.swarm/state/tab-n"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
