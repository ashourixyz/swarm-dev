#!/usr/bin/env bash
# wait_lead_test.sh — swarm.sh wait --lead: it returns once the lead's queue gains a held or escalated
# story, printing one line per new item and logging one lead-woken line each; at its timeout it prints
# one timeout: line and exits 1 (wait --lead 0, a single read, prints nothing), and any other failure
# prints one wait-failed: line. None of those is a queue item. What it last saw is kept across runs, and
# a new run takes over from an earlier one, which prints one replaced: line. A builder stopped on an
# expired login, or on "Your computer went to sleep mid-response", gets the poll's line or resume.
# wait_lead_review_test.sh, wait_lead_agents_test.sh, wait_lead_lines_test.sh and cmd/swarm's
# moved_lead_queue_*_test.go hold the rest of its cases.
# gh, herdr and ps are stubs on PATH (wait_lead_fixture.sh).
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
# The run's first herdr agent list takes 2.5 s, so its first read is later than a fixed wait after start would be.
fresh; escalated x; echo 2.5 > "${FX}/herdr.slow"
start 20000
check "a story held before it started does not wake it" nothing_yet
held x paused
check "an escalated story held since returns within two polls" returned 25
check "it prints held: <slug> (<cause>) and exits 0" test "$(out)|$(rc)" == "held: x (paused)|0"
check "it logs one lead-woken line for it" test "$(events)" == "lead-woken x"
rm -f "${FX}/herdr.slow"

# --- what lands between two runs wakes the second at once: on its first read. Its next is 60 s later, so a run
# that ends within 25 s made no second one, however long a loaded machine takes to log, print and exit.
again; held y paused
start SWARM_LEAD_POLL=60 60000
check "an item that appears between two runs wakes the second at once" returned 250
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

# .swarm/lead is unwritable, so the pid file cannot be made there.
fresh; mkdir -p "${P}/.swarm/lead"; chmod a-w "${P}/.swarm/lead"
lead 20000 &
lpid=$!
check "when the pid file cannot be made, it stops instead of spinning" returned 30
check "it says it cannot write the pid file" grep -q 'cannot write .*/lead/pid' "${ROOT}/out"
check "a lock it cannot take prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
stop; chmod u+w "${P}/.swarm/lead"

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
# The wait command refuses --past with --lead before the loop runs, under the --lead form's exit lines.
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

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
