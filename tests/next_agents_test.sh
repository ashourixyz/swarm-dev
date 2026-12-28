#!/usr/bin/env bash
# next_agents_test.sh — next_test.sh's cases on the agents next reads: a conductor's wait, a builder's
# session state for tell and its goal, the conductors next starts or holds back over a report, and
# next run by an agent.
# shellcheck disable=SC2153,SC2154 # next_fixture.sh sets out, STEPS and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
fails=0
# The claude stub goes first on PATH, so no run here reaches the real claude.
STUB_BIN="$(mktemp -d)"; trap 'stop_test_group; rm -rf "${STUB_BIN}"' EXIT
export CLAUDE_CONFIG_DIR="${STUB_BIN}/claude-config"   # under its own root, so parallel runs share no ~/.claude
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
export PATH="${STUB_BIN}:${PATH}"
# shellcheck source=next_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/next_fixture.sh"

# The stub lists this project's conductor (and its retired name) in panes the state records, as
# next_pane does: wait addresses an agent by this project's pane, never by a bare name. herdr says
# `done` for both and is never asked for a Claude conductor's state: that is its session's, recorded
# in agents.tsv (sess-c1) and read from the claude stub's fixture.
# shellcheck disable=SC2016 # the stub's $1/$2/$3 are its own arguments, written literally
stub() { # [api-error | api-stop] — the pane: an API error with a reply after it, or one it stopped on
  {
    echo '#!/bin/sh'
    echo 'case "$1 $2" in'
    echo "  \"agent prompt\") echo \"\$*\" >> '${dir}/prompts' ;;"
    echo 'esac'
    echo 'case "$1 $2" in'
    echo "  \"agent list\") echo '{\"result\":{\"agents\":[{\"name\":\"conduct-e1\",\"agent_status\":\"done\",\"pane_id\":\"w:1\"},{\"name\":\"conduct-e1-done\",\"agent_status\":\"done\",\"pane_id\":\"w:2\"}]}}' ;;"
    case "${1:-}" in
      api-error) printf '%s\n' "  \"agent read\") printf '%s\\n' '⏺ API Error: overloaded' '⏺ Carrying on.' ;;" ;;
      api-stop) printf '%s\n' "  \"agent read\") printf '%s\\n' '⏺ API Error: overloaded' ;;" ;;
    esac
    echo '  "agent wait"|"agent prompt") case "$3" in w:1|w:2) ;; *) echo "{\"error\":\"not this project'"'"'s pane: $3\"}"; exit 1 ;; esac ;;'
    echo 'esac'
    echo 'case "$1 $2" in "agent list"|"agent read") ;; *)'
    echo "  echo '{\"result\":{\"agent\":{\"agent_status\":\"done\"}}}' ;;"
    echo 'esac'
  } > "${dir}/bin/herdr"
  chmod +x "${dir}/bin/herdr"
}
session() { # <status> [waitingFor] — the conductor's session, as `claude agents --json` lists it
  echo "[{\"sessionId\":\"sess-c1\",\"status\":\"$1\"${2:+,\"waitingFor\":\"$2\"}}]" > "${dir}/claude.json"
}
waitc() { (cd "${dir}" && HERDR_ENV=1 CLAUDE_STUB_AGENTS="${dir}/claude.json" CLAUDE_PROJECTS_DIR="${dir}/projects" PATH="${dir}/bin:${PATH}" bash "${SWARM}" wait "$@"); }
# `wait` on a conductor: idle without a report is not settled. It returns once the report lands.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories bin .swarm/briefs .swarm/state && touch .swarm/briefs/conduct-e1.md && printf 'w:1 conduct-e1\nw:2 conduct-e1-done\n' > .swarm/state/e1)
printf '2026-10-13\tconduct\tconduct-e1\tclaude\topus\thigh\tsess-c1\n' > "${dir}/.swarm/agents.tsv"
stub; session idle
(sleep 2; echo report > "${dir}/.swarm/conduct-e1.report.md") &
got="$(SWARM_CONDUCTOR_POLL=1 waitc conduct-e1 20000)"
reported=no; [[ -f "${dir}/.swarm/conduct-e1.report.md" ]] && reported=yes
wait
if [[ "${got}" == idle && "${reported}" == yes ]]; then
  echo "ok   wait on a conductor whose session is idle holds until its report"; else
  echo "FAIL wait on a conductor whose session is idle holds until its report: got '${got}', report there on return: ${reported}"; fails=$((fails + 1)); fi
rm -f "${dir}/.swarm/conduct-e1.report.md"

# A conductor waiting on a prompt has settled: wait returns at once and says what it waits on.
session waiting "permission prompt"; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=5 waitc conduct-e1 20000)"
if [[ "${got}" == "waiting: permission prompt" && $((SECONDS - start)) -lt 5 ]]; then
  echo "ok   wait on a conductor waiting on a prompt returns at once, naming it"; else
  echo "FAIL wait on a conductor waiting on a prompt returns at once, naming it: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi

# A conductor whose session has no entry has exited: wait returns gone at once.
echo '[]' > "${dir}/claude.json"; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=5 waitc conduct-e1 20000)"
if [[ "${got}" == gone && $((SECONDS - start)) -lt 5 ]]; then
  echo "ok   wait on a conductor whose session is gone returns at once"; else
  echo "FAIL wait on a conductor whose session is gone returns at once: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
session idle

# A conductor whose transcript ends on an expired login will not report until the user's /login:
# wait returns auth at once, naming it. The fixture is a real transcript's shape, ids replaced.
fixture="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/fixtures/login-expired.jsonl"
mkdir -p "${dir}/projects/p"; cp "${fixture}" "${dir}/projects/p/sess-c1.jsonl"; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=5 waitc conduct-e1 20000 2>"${dir}/wait.err")"
if [[ "${got}" == auth && $((SECONDS - start)) -lt 5 ]] && grep -q "conduct-e1: its login expired" "${dir}/wait.err"; then
  echo "ok   wait on a conductor whose login expired returns auth at once, naming it"; else
  echo "FAIL wait on a conductor whose login expired returns auth at once, naming it: got '${got}' after $((SECONDS - start))s, stderr: $(cat "${dir}/wait.err")"; fails=$((fails + 1)); fi
# next says so too: its step stays `wait` (which returns auth at once), its why names auth and /login.
nextc() {
  local o rc=0
  o="$(cd "${dir}" && HERDR_ENV=1 CLAUDE_STUB_AGENTS="${dir}/claude.json" CLAUDE_PROJECTS_DIR="${dir}/projects" PATH="${dir}/bin:${PATH}" bash "${SWARM}" next)" || rc=$?
  record_step "${o}"; printf '%s\n' "${o}"; return "${rc}"
}
got="$(nextc)"
if [[ "${got}" == "wait conduct-e1"$'\n'"auth: the conductor conduct-e1 stopped on an expired login; run /login"* ]]; then
  echo "ok   next names auth and /login for a conductor whose login expired"; else
  echo "FAIL next names auth and /login for a conductor whose login expired: got '${got}'"; fails=$((fails + 1)); fi
# A busy session (background shells open) whose turn stopped on an API error, behind an expired login:
# auth too, as wait returns it, never "wait resumes it".
stub api-stop; session busy
got="$(nextc)"
if [[ "${got}" == "wait conduct-e1"$'\n'"auth: the conductor conduct-e1 stopped on an expired login; run /login"* ]]; then
  echo "ok   next names auth for a busy conductor stopped on an API error behind an expired login"; else
  echo "FAIL next names auth for a busy conductor stopped on an API error behind an expired login: got '${got}'"; fails=$((fails + 1)); fi
stub; session idle
# Only an idle session (or one stopped on an API error) is auth, as in wait: with the session gone there is nothing to resume.
echo '[]' > "${dir}/claude.json"
got="$(nextc)"
if [[ "${got}" == "wait conduct-e1"$'\n'"the conductor conduct-e1 is still working"* ]]; then
  echo "ok   next does not say auth for a conductor whose session is gone"; else
  echo "FAIL next does not say auth for a conductor whose session is gone: got '${got}'"; fails=$((fails + 1)); fi
session idle
# After an ordinary turn (the same transcript without the auth entry) it is waited on, as below.
grep -v authentication_failed "${fixture}" > "${dir}/projects/p/sess-c1.jsonl"
got="$(nextc)"
if [[ "${got}" == "wait conduct-e1"$'\n'"the conductor conduct-e1 is still working"* ]]; then
  echo "ok   next does not say auth once the conductor's last turn is an ordinary one"; else
  echo "FAIL next does not say auth once the conductor's last turn is an ordinary one: got '${got}'"; fails=$((fails + 1)); fi

# A conductor that never reports does not hang `wait`: the timeout bounds the whole wait.
start=${SECONDS}
got="$(waitc conduct-e1 2000)"
if [[ "${got}" == idle && $((SECONDS - start)) -le 10 ]]; then
  echo "ok   wait on a conductor that never reports ends at its timeout"; else
  echo "FAIL wait on a conductor that never reports ends at its timeout: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi

# A conductor has no story, so it is never nudged, even with an API error on its pane that a later
# reply followed (its last turn did not stop on it): idle with no report, wait polls on until the timeout.
stub api-error; rm -f "${dir}/prompts"
start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=1 waitc conduct-e1 4000 2>/dev/null)"
if [[ "${got}" == idle && $((SECONDS - start)) -ge 4 && ! -e "${dir}/prompts" ]]; then
  echo "ok   an idle conductor with no report is not nudged, and wait returns at the timeout"; else
  echo "FAIL an idle conductor with no report is not nudged, and wait returns at the timeout: got '${got}' after $((SECONDS - start))s, prompts: $(cat "${dir}/prompts" 2>/dev/null)"; fails=$((fails + 1)); fi

# A conductor that stopped (herdr done, an empty prompt, its log's turn over, no background task) writes
# no report until someone prompts it: wait --idle returns idle at once, where it held for the hour on
# 2026-12-09. A live background task (one whose launch names no output file stays live) still holds it to
# its timeout, and so does a plain wait with no --idle.
stub; session idle; cp "${dir}/projects/p/sess-c1.jsonl" "${dir}/sess-c1.saved"
turn_end='{"type":"assistant","message":{"content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}}'
printf '%s\n' "${turn_end}" > "${dir}/projects/p/sess-c1.jsonl"; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=5 waitc --idle conduct-e1 20000 2>/dev/null; echo "exit $?")"
if [[ "${got}" == "idle"$'\n'"exit 0" && $((SECONDS - start)) -lt 5 ]]; then
  echo "ok   wait --idle on a stopped conductor with no report returns idle at once"; else
  echo "FAIL wait --idle on a stopped conductor with no report returns idle at once: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
# Claude Code can read the session busy (a task that ended with no notice) or give no state: the
# stopped turn ends it all the same, printing herdr's done.
for st in busy unknown; do
  if [[ "${st}" == busy ]]; then session busy; else rm -f "${dir}/claude.json"; fi
  start=${SECONDS}
  got="$(SWARM_CONDUCTOR_POLL=5 waitc --idle conduct-e1 20000 2>/dev/null; echo "exit $?")"
  if [[ "${got}" == "done"$'\n'"exit 0" && $((SECONDS - start)) -lt 5 ]]; then
    echo "ok   wait --idle on a stopped conductor whose session reads ${st} returns done at once"; else
    echo "FAIL wait --idle on a stopped conductor whose session reads ${st} returns done at once: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
done
session idle; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=1 waitc conduct-e1 3000 2>/dev/null)"
if [[ "${got}" == idle && $((SECONDS - start)) -ge 3 ]]; then
  echo "ok   a plain wait on a stopped conductor still holds for its report"; else
  echo "FAIL a plain wait on a stopped conductor still holds for its report: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
{
  echo '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}'
  echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}'
  echo "${turn_end}"
} > "${dir}/projects/p/sess-c1.jsonl"; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=1 waitc --idle conduct-e1 3000 2>/dev/null)"
if [[ "${got}" == idle && $((SECONDS - start)) -ge 3 ]]; then
  echo "ok   wait --idle on a conductor with a live background task still waits to its timeout"; else
  echo "FAIL wait --idle on a conductor with a live background task still waits to its timeout: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
session busy; start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=1 waitc --idle conduct-e1 3000 2>/dev/null; echo "exit $?")"
if [[ "${got}" == "busy"$'\n'"exit 1" && $((SECONDS - start)) -ge 3 ]]; then
  echo "ok   wait --idle on a busy conductor with a live background task still waits to its timeout"; else
  echo "FAIL wait --idle on a busy conductor with a live background task still waits to its timeout: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
session idle
cp "${dir}/sess-c1.saved" "${dir}/projects/p/sess-c1.jsonl"; rm -f "${dir}/sess-c1.saved"

# `wait --until-report` has no deadline: it holds past any timeout until the report lands, and
# returns at once on waiting or auth. The no-nudge checks are regression guards: wait never prompts a
# conductor for an earlier API error on its pane (the api-error stub above); only a last turn that
# stopped on one is resumed.
quiet() { [[ ! -e "${dir}/prompts" ]] && ! grep -qE 'nudge|resume' "${dir}/.swarm/events.tsv" 2>/dev/null; }
rm -f "${dir}/prompts" "${dir}/.swarm/events.tsv"; start=${SECONDS}
(sleep 4; echo report > "${dir}/.swarm/conduct-e1.report.md") &
got="$(SWARM_CONDUCTOR_POLL=1 waitc --until-report conduct-e1 2>/dev/null; echo "exit $?")"
reported=no; [[ -f "${dir}/.swarm/conduct-e1.report.md" ]] && reported=yes
wait
if [[ "${got}" == "idle"$'\n'"exit 0" && "${reported}" == yes && $((SECONDS - start)) -ge 4 ]] && quiet; then
  echo "ok   wait --until-report on an idle conductor holds until its report, and never nudges"; else
  echo "FAIL wait --until-report on an idle conductor holds until its report, and never nudges: got '${got}' after $((SECONDS - start))s, report: ${reported}, prompts: $(cat "${dir}/prompts" 2>/dev/null)"; fails=$((fails + 1)); fi
rm -f "${dir}/.swarm/conduct-e1.report.md"
# Busy across several 1 s slices: a slice that ends busy waits again, not returns.
session busy; start=${SECONDS}
(sleep 3; echo report > "${dir}/.swarm/conduct-e1.report.md"; session idle) &
got="$(SWARM_CONDUCTOR_SLICE_MS=1000 SWARM_CONDUCTOR_POLL=1 waitc --until-report conduct-e1 2>/dev/null; echo "exit $?")"
reported=no; [[ -f "${dir}/.swarm/conduct-e1.report.md" ]] && reported=yes
wait
if [[ "${got}" == "idle"$'\n'"exit 0" && "${reported}" == yes && $((SECONDS - start)) -ge 3 ]]; then
  echo "ok   wait --until-report on a busy conductor waits across slices until it reports"; else
  echo "FAIL wait --until-report on a busy conductor waits across slices until it reports: got '${got}' after $((SECONDS - start))s, report: ${reported}"; fails=$((fails + 1)); fi
rm -f "${dir}/.swarm/conduct-e1.report.md"
# A slice that runs out with the session unknown (claude agents --json failing) waits again too.
rm -f "${dir}/claude.json"; start=${SECONDS}
(sleep 3; echo report > "${dir}/.swarm/conduct-e1.report.md"; session idle) &
got="$(SWARM_CONDUCTOR_SLICE_MS=1000 SWARM_CONDUCTOR_POLL=1 waitc --until-report conduct-e1 2>/dev/null; echo "exit $?")"
reported=no; [[ -f "${dir}/.swarm/conduct-e1.report.md" ]] && reported=yes
wait
if [[ "${got}" == "idle"$'\n'"exit 0" && "${reported}" == yes && $((SECONDS - start)) -ge 3 ]]; then
  echo "ok   wait --until-report on a conductor of unknown state waits across slices until it reports"; else
  echo "FAIL wait --until-report on a conductor of unknown state waits across slices until it reports: got '${got}' after $((SECONDS - start))s, report: ${reported}"; fails=$((fails + 1)); fi
rm -f "${dir}/.swarm/conduct-e1.report.md"
# A herdr wait that fails other than by timing out is not a slice running out: it ends the wait.
mv "${dir}/bin/herdr" "${dir}/bin/herdr.real"
# shellcheck disable=SC2016 # the stub's $1/$2/$@ are its own arguments, written literally
printf '#!/bin/sh\n[ "$1 $2" = "agent wait" ] && { echo "{\\"error\\":\\"socket closed\\"}" >&2; exit 1; }\nexec "%s" "$@"\n' "${dir}/bin/herdr.real" > "${dir}/bin/herdr"
chmod +x "${dir}/bin/herdr"; session busy; start=${SECONDS}
got="$(cd "${dir}" && SWARM_CONDUCTOR_SLICE_MS=10000 HERDR_ENV=1 CLAUDE_STUB_AGENTS="${dir}/claude.json" CLAUDE_PROJECTS_DIR="${dir}/projects" PATH="${dir}/bin:${PATH}" \
  perl -e 'alarm 30; exec @ARGV' bash "${SWARM}" wait --until-report conduct-e1 2>/dev/null; echo "exit $?")"   # a slice well above startup; alarm: a retry loop fails, not hangs
mv "${dir}/bin/herdr.real" "${dir}/bin/herdr"
if [[ "${got}" == "busy"$'\n'"exit 1" && $((SECONDS - start)) -lt 10 ]]; then
  echo "ok   wait --until-report on a busy conductor ends when herdr's wait fails"; else
  echo "FAIL wait --until-report on a busy conductor ends when herdr's wait fails: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
session waiting "permission prompt"
got="$(SWARM_CONDUCTOR_POLL=1 waitc --until-report conduct-e1 2>/dev/null || true)"
if [[ "${got}" == "waiting: permission prompt" ]] && quiet; then
  echo "ok   wait --until-report on a conductor waiting on a prompt returns it, and never nudges"; else
  echo "FAIL wait --until-report on a conductor waiting on a prompt returns it, and never nudges: got '${got}'"; fails=$((fails + 1)); fi
session idle; cp "${fixture}" "${dir}/projects/p/sess-c1.jsonl"
got="$(SWARM_CONDUCTOR_POLL=1 waitc --until-report conduct-e1 2>/dev/null || true)"
if [[ "${got}" == auth ]] && quiet; then
  echo "ok   wait --until-report on a conductor whose login expired returns auth, and never nudges"; else
  echo "FAIL wait --until-report on a conductor whose login expired returns auth, and never nudges: got '${got}'"; fails=$((fails + 1)); fi
grep -v authentication_failed "${fixture}" > "${dir}/projects/p/sess-c1.jsonl"
got="$(waitc --until-report s1 2>&1; echo "exit $?")"
if [[ "${got}" == *"only on a conductor (conduct-<epic>)"* && "${got}" == *"exit 1" ]]; then
  echo "ok   wait --until-report on a builder fails naming conductors"; else
  echo "FAIL wait --until-report on a builder fails naming conductors: got '${got}'"; fails=$((fails + 1)); fi
# /swarm's wait step runs the deadline-free wait, so an epic over an hour is not cut short.
# shellcheck disable=SC2016 # the backticks are literal Markdown
step="$(sed -n '/^   - `wait <agent>`:/,/^     If any `wait` here/p' "$(dirname "${SWARM}")/../commands/swarm.md")"
if [[ "${step}" == *"swarm.sh wait --until-report <agent>"* && "${step}" != *"an hour"* ]]; then
  echo "ok   commands/swarm.md's wait step runs wait --until-report, with no hour"; else
  echo "FAIL commands/swarm.md's wait step runs wait --until-report, with no hour: got '${step}'"; fails=$((fails + 1)); fi
flat="$(tr -s ' \n' '  ' <<< "${step}")"   # wrapping-proof
if [[ "${flat}" == *"also: lead"* && "${flat}" == *"while the wait runs"* ]]; then
  echo "ok   commands/swarm.md's wait step runs each also: lead story while the wait runs"; else
  echo "FAIL commands/swarm.md's wait step does not run the also: lead stories"; fails=$((fails + 1)); fi

# A conductor of the same name started by another project is refused, never waited on.
printf 'w:9 other\n' > "${dir}/.swarm/state/e1"; stub
got="$(waitc conduct-e1 3000 2>&1; echo "exit $?")"
if [[ "${got}" == *"no agent this project started"* && "${got}" == *"exit 1" ]]; then
  echo "ok   wait refuses another project's conductor of the same name"; else
  echo "FAIL wait refuses another project's conductor of the same name: got '${got}'"; fails=$((fails + 1)); fi
printf 'w:1 conduct-e1\nw:2 conduct-e1-done\n' > "${dir}/.swarm/state/e1"

# A retired conductor (renamed <name>-done) is not waited on for a report. agents.tsv has no line
# for that name, so herdr answers for it.
start=${SECONDS}
got="$(SWARM_CONDUCTOR_POLL=5 waitc conduct-e1-done 20000)"
if [[ "${got}" == "done" && $((SECONDS - start)) -lt 5 ]]; then
  echo "ok   wait on a retired conductor returns at once"; else
  echo "FAIL wait on a retired conductor returns at once: got '${got}' after $((SECONDS - start))s"; fails=$((fails + 1)); fi
rm -rf "${dir}"

# A retired conductor (renamed <name>-done) is finished: next must not wait on it.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories bin)
printf '#!/bin/sh\necho %s\n' "'{\"result\":{\"agents\":[{\"name\":\"conduct-e1-done\",\"agent_status\":\"idle\"}]}}'" > "${dir}/bin/herdr"
chmod +x "${dir}/bin/herdr"
got="$(cd "${dir}" && HERDR_ENV=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" next)"; record_step "${got}"; got="${got%%$'\n'*}"
if [[ "${got}" == "done" ]]; then echo "ok   a retired conductor is not waited on"; else
  echo "FAIL a retired conductor is not waited on: want 'done', got '${got}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"

# Another project's conductor runs in a pane this project never opened: next must not wait on it,
# even when this project once had a conductor of the same name in a pane of its own.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories bin .swarm/state && echo "w:1 conduct-x" > .swarm/state/tab)
printf '#!/bin/sh\necho %s\n' "'{\"result\":{\"agents\":[{\"name\":\"conduct-x\",\"agent_status\":\"working\",\"pane_id\":\"w:9\"}]}}'" > "${dir}/bin/herdr"
chmod +x "${dir}/bin/herdr"
got="$(cd "${dir}" && HERDR_ENV=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" next)"; record_step "${got}"; got="${got%%$'\n'*}"
if [[ "${got}" == "done" ]]; then echo "ok   another project's conductor is not waited on"; else
  echo "FAIL another project's conductor is not waited on: want 'done', got '${got}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"

# `tell <slug> <kind> <file>` sends an idle builder the file and exits 0, leaving no temp file behind.
# A Claude builder's state is its session's (agents.tsv's newest line for s1, then the claude stub's
# fixture), never herdr's: it queues the tell for one busy (tell_queue_test.sh follows it to delivery),
# and refuses one waiting (naming on what), gone or unknown instead of typing into it. The stub's
# `agent list` reports s1 as ${dir}/status says now, in pane $TELL_PANE. The status is a file since the
# check a queued tell leaves can outlive its case: a status in its environment would stay that case's,
# and the check would send a later case's tell by it. While ${dir}/hold exists, a check's `agent list`
# makes ${dir}/held and waits for hold to go. `agent prompt` appends what it was sent to ${dir}/sent as one record ending in a `--` line, and reports
# the agent working. With $TELL_GOAL set (a goal test), a prompt that is not a /goal makes sess-s1
# busy, as its turn starts, or $TELL_AFTER: idle (herdr said working, the session has not started)
# or waiting (on a permission prompt); a /goal's record also holds `state: <sess-s1's status>`
# as the stub saw it, and the stub appends to sess-s1's log a goal_status set entry for it, written
# now (new), an hour ago (old), or none, showing the goal on the pane instead (pane).
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories bin .swarm/state projects/p && printf 'w:1 s1\nw:2 conduct-e\n' > .swarm/state/t)
cat > "${dir}/bin/herdr" <<EOF
#!/bin/sh
case "\$1 \$2" in
  "agent list")
    if [ -f "${dir}/hold" ] && ps -o command= -p "\$PPID" | grep _tell-queue-check > /dev/null; then
      : > "${dir}/held"; while [ -f "${dir}/hold" ]; do sleep 0.1; done
    fi
    echo "{\"result\":{\"agents\":[{\"name\":\"s1\",\"agent_status\":\"\$(cat "${dir}/status")\",\"pane_id\":\"\${TELL_PANE:-w:1}\"},{\"name\":\"conduct-e\",\"agent_status\":\"working\",\"pane_id\":\"w:2\"}]}}" ;;
  "agent prompt") st=\$(sed -n 's/.*"sess-s1","status":"\([a-z]*\)".*/\1/p' "${dir}/claude.json")
    case "\$4" in
      "/goal "*) printf '%s\nstate: %s\n--\n' "\$4" "\$st" >> "${dir}/sent"
        [ "\${TELL_GOAL}" = pane ] && printf 'Goal set: %s\n' "\${4#/goal }" > "${dir}/screen"
        if [ "\${TELL_GOAL}" = new ] || [ "\${TELL_GOAL}" = old ]; then
          python3 -c 'import datetime, json, sys
t = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(hours=sys.argv[1] == "old")
print(json.dumps({"type": "attachment", "timestamp": t.isoformat(timespec="milliseconds").replace("+00:00", "Z"),
                  "attachment": {"type": "goal_status", "met": False, "sentinel": True, "condition": sys.argv[2]}}))' \
            "\${TELL_GOAL}" "\${4#/goal }" >> "${dir}/projects/p/sess-s1.jsonl"
        fi ;;
      *) printf '%s\n--\n' "\$4" >> "${dir}/sent"
        after="\${TELL_AFTER:-busy}\""; [ "\${TELL_AFTER}" = waiting ] && after='waiting","waitingFor":"permission prompt"'
        [ -z "\${TELL_GOAL}" ] || sed -i.bak "s/\"sess-s1\",\"status\":\"[a-z]*\"/\"sess-s1\",\"status\":\"\$after/" "${dir}/claude.json" ;;
    esac
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent read") cat "${dir}/screen" 2>/dev/null ;;
esac
EOF
chmod +x "${dir}/bin/herdr"
printf -- '- a finding\n' > "${dir}/findings.md"
mkdir -p "${dir}/tmp"
tsv() { printf '2026-10-13\tcode\ts1\t%s\topus\thigh\t%s\n' "$1" "$2" >> "${dir}/.swarm/agents.tsv"; }
tsession() { # <status> [waitingFor] — sess-s1's entry; `none` lists no entry for it
  if [[ "$1" == none ]]; then echo '[]'; else echo "[{\"sessionId\":\"sess-s1\",\"status\":\"$1\"${2:+,\"waitingFor\":\"$2\"}},{\"sessionId\":\"sess-old\",\"status\":\"${OLD:-idle}\"}]"; fi > "${dir}/claude.json"
}
# tellout <herdr status> <tell args...> — run tell; print its output, then "exit N".
tellout() {
  printf '%s' "$1" > "${dir}/status"; shift; rm -f "${dir}/sent"
  (cd "${dir}" && HERDR_ENV=1 TMPDIR="${dir}/tmp" TELL_GOAL="${TELL_GOAL:-}" TELL_AFTER="${TELL_AFTER:-}" CLAUDE_STUB_AGENTS="${CLAUDE_STUB_AGENTS:-${dir}/claude.json}" \
    CLAUDE_PROJECTS_DIR="${dir}/projects" SWARM_PROMPT_TIMEOUT_MS="${PTO:-2000}" SWARM_NOTE_WAKE_SECS=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" tell s1 "$@" 2>&1; echo "exit $?")
}
refused() { # <name> <want in the message> <herdr status> <tell args...>
  local name="$1" want="$2" out; shift 2
  out="$(tellout "$@")"
  if [[ "${out}" == *"${want}"* && "${out}" == *"exit 1" && ! -f "${dir}/sent" ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: got '${out}', sent: $(cat "${dir}/sent" 2>/dev/null)"; fails=$((fails + 1)); fi
}
queued() { # <name> <herdr status> <tell args...> — queued for s1's next idle: exit 0, nothing sent
  local name="$1" out; shift
  out="$(tellout "$@")"
  rm -f "${dir}/.swarm/tells/s1."{findings,nudge,resume}   # so its check ends at its next look, sending nothing
  if [[ "${out}" == "queued: s1 (busy); delivered when its turn ends, so do not tell it again"$'\n'"exit 0" && ! -f "${dir}/sent" ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: got '${out}', sent: $(cat "${dir}/sent" 2>/dev/null)"; fails=$((fails + 1)); fi
}
told() { # <name> <herdr status> <tell args...>
  local name="$1" out sent left; shift
  out="$(tellout "$@")"; sent="$(cat "${dir}/sent" 2>/dev/null || true)"; left="$(ls "${dir}/tmp")"
  if [[ "${out}" == *"exit 0" && "${sent}" == "From the conductor:"* && "${sent}" == *"- a finding"* && -z "${left}" ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: got '${out}', sent '${sent}', left '${left}'"; fails=$((fails + 1)); fi
}
tsv claude sess-s1
tsession idle; told "tell sends an idle session the findings while herdr says working, and leaves no temp file" working findings findings.md
tsession busy; queued "tell queues for a busy session while herdr says done" "done" findings findings.md
tsession waiting "permission prompt"; refused "tell refuses a waiting session, naming what it waits for" "waiting on permission prompt" idle findings findings.md
tsession none; refused "tell refuses a session that is gone" "gone" idle findings findings.md
tsession compacting; refused "tell refuses a session in a state it does not know (unknown)" "(unknown)" idle findings findings.md
tsession idle
CLAUDE_STUB_AGENTS="${dir}/no-such-file" refused "tell refuses when Claude Code cannot list its sessions (unknown)" "(unknown)" idle findings findings.md
for k in nudge resume; do told "tell takes the kind ${k}" idle "${k}" findings.md; done
# goal = N: once the findings are taken up, a findings tell sends a fresh /goal mid-turn (sess-s1 busy)
# and finds it set in sess-s1's log after the tell began; a nudge or resume tell, or goal off, sends one record.
# The events log holds one ok tell:findings line, and when the goal step fails, its failure after it.
records() { grep -c '^--$' "${dir}/sent" 2>/dev/null || true; }
# REPLY — the reply a story's brief and goal ask a builder for, as a literal: the /goal a findings tell
# sends must hold it word for word.
REPLY="When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."
goalcase() { # <name> <0: told with a goal, 1: refused naming s1> <want in the /goal or the refusal> <tell args...>
  # A refusal leaves $NREC records (2: the /goal was sent) and says the findings must not be sent again.
  # The line that counts the round ends in round=1 verdict=findings: main's ok line, or for a goal step
  # that failed, the trap's ok line for the delivery; main's failure line then has no tail.
  local name="$1" rc="$2" want="$3" out goal ev; shift 3
  : > "${dir}/projects/p/sess-s1.jsonl"; rm -f "${dir}/screen" "${dir}/.swarm/events.tsv"; tsession idle
  # WORKED: an assistant entry dated after the tell. A findings /goal goes only mid-turn, so an idle
  # session with work since is no sign it may go.
  [[ -z "${WORKED:-}" ]] || python3 -c 'import datetime, json
t = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(minutes=5)
print(json.dumps({"type": "assistant", "timestamp": t.isoformat(timespec="milliseconds").replace("+00:00", "Z"), "message": {"model": "m", "content": []}}))' > "${dir}/projects/p/sess-s1.jsonl"
  out="$(tellout idle "$@")"; ev="$(cut -f2,3,5 "${dir}/.swarm/events.tsv" | no_version | tr '\t\n' ' |')"; goal="$(sed -n '/^\/goal /,/^--$/p' "${dir}/sent" 2>/dev/null)"
  if [[ ${rc} == 0 && "${out}" == *"exit 0" && "$(records)" == 2 && "$(head -1 "${dir}/sent")" == "From the conductor:" \
        && "${goal}" == *"the conductor's review findings, sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied"*"${want}"*"or stop after 4 more turns"* && "${goal}" == *"state: busy"* \
        && -z "$(ls "${dir}/tmp")" && "${ev}" == "tell:findings s1 ok ~~ round=1 verdict=findings|" ]] \
     || [[ ${rc} == 1 && "${out}" == *"s1: ${want}"*"do not send them again"*"exit 1" && "$(records)" == "${NREC:-2}" \
           && "${ev}" == "tell:findings s1 ok ~~ round=1 verdict=findings|tell:findings s1 s1: ${want}"* && "${ev#*|}" != *" ~~ "* ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: got '${out}', events '${ev}', sent '$(cat "${dir}/sent" 2>/dev/null)'"; fails=$((fails + 1)); fi
}
onerecord() { # <name> <tell args...> — the tell sends one record, no goal
  local name="$1"; shift
  tsession idle; : "$(TELL_GOAL=new tellout idle "$@")"   # in $(), so a failing tell does not trip set -e
  if [[ "$(records)" == 1 ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: sent '$(cat "${dir}/sent" 2>/dev/null)'"; fails=$((fails + 1)); fi
}
mkdir -p "${dir}/.claude/swarm"; echo "goal = 4" > "${dir}/.claude/swarm/config"
TELL_GOAL=new goalcase "goal on: a findings tell sends the findings, then mid-turn a /goal with the story reply, and finds it set" 0 "${REPLY}" findings findings.md
TELL_GOAL=old goalcase "goal on: only a set entry older than the tell fails the tell, naming s1" 1 "the findings were delivered, but its session log shows no goal set" findings findings.md
TELL_GOAL=pane goalcase "goal on: a goal on the pane with no new entry fails the tell, naming s1" 1 "the findings were delivered, but its session log shows no goal set" findings findings.md
# The /goal goes only into a turn that has started, never into a dialog: nothing is typed otherwise.
t0=${SECONDS}
TELL_GOAL=new TELL_AFTER=waiting NREC=1 PTO=10000 goalcase "goal on: a session waiting on a prompt once the findings are taken up gets no /goal; the tell fails naming s1 and the prompt" \
  1 "the findings were delivered, but its builder is waiting on permission prompt, so no /goal was sent" findings findings.md
if (( SECONDS - t0 < 5 )); then echo "ok   goal on: a waiting session fails the tell at once, not at the timeout"; else
  echo "FAIL goal on: a waiting session fails the tell at once, not at the timeout: took $((SECONDS - t0))s"; fails=$((fails + 1)); fi
TELL_GOAL=new TELL_AFTER=idle NREC=1 goalcase "goal on: a session still idle while herdr says working gets no /goal; the tell fails naming s1" \
  1 "the findings were delivered, but its session did not read busy" findings findings.md
TELL_GOAL=new TELL_AFTER=idle NREC=1 WORKED=1 goalcase "goal on: a session idle after the findings, with work since the tell, gets no /goal; the tell fails naming s1" \
  1 "the findings were delivered, but its session did not read busy" findings findings.md
for k in nudge resume; do onerecord "goal on: a ${k} tell sends no goal" "${k}" findings.md; done
# A second findings tell right after one that set its goal: the same condition's entry from the
# first tell is older than the second tell, so with no new entry the second fails.
tsession idle; first="$(TELL_GOAL=new tellout idle findings findings.md)"; tsession idle
out="$(TELL_GOAL=pane tellout idle findings findings.md)"
if [[ "${first}" == *"exit 0" && "${out}" == *"s1: the findings were delivered, but its session log shows no goal set"*"exit 1" ]]; then echo "ok   goal on: a repeated findings tell does not count the previous tell's goal"; else
  echo "FAIL goal on: a repeated findings tell does not count the previous tell's goal: got '${out}'"; fails=$((fails + 1)); fi
rm -rf "${dir}/.claude" "${dir}/docs/stories/s1.md"
onerecord "goal off: a findings tell sends no goal" findings findings.md
refused "tell with no kind fails, listing the three" "findings, nudge or resume, not ''" idle
refused "the old form, tell <slug> <file>, fails on its kind" "findings, nudge or resume, not 'findings.md'" idle findings.md
refused "tell with an unknown kind fails, listing the three" "findings, nudge or resume, not 'review'" idle review findings.md
refused "tell with a kind and no file fails" "no such file ''" idle findings
TELL_PANE=w:77 refused "tell refuses another project's agent of the same name" "not one this project started" idle findings findings.md
# A reused name: the older line's session (sess-old) is retired; the newer line's (sess-s1) decides.
: > "${dir}/.swarm/agents.tsv"; tsv claude sess-old; tsv claude sess-s1
OLD=busy tsession idle; told "a reused name reads the newer line (older busy, newer idle): told" working findings findings.md
OLD=idle tsession busy; queued "a reused name reads the newer line (older idle, newer busy): queued" idle findings findings.md
# No session recorded ('-', as a codex agent has): herdr answers for it.
tsv codex -; tsession busy
told "tell sends an agent with no session that herdr reports as idle" idle findings findings.md
told "tell also sends one herdr reports as done" "done" findings findings.md
queued "tell queues for one herdr reports as working" working findings findings.md
refused "tell refuses one herdr reports as blocked on a prompt" "waiting on a prompt" blocked findings findings.md
# herdr giving no status (agent_field reads it as unknown): refused as unknown, never as another project's.
refused "tell refuses its own agent with no session and no herdr status as unknown" "herdr gives no state for it (unknown)" "" findings findings.md
# A check an earlier tell left, held in its look until after such a refusal, reads the state herdr gives
# then: it sends nothing, and the tell it waits with stays queued. Its look is over once it stamps .later
# again with the tell still queued: while it sends one, the tell is .sending or .claimed. The check the
# cases above left ends first, so this tell starts its own.
q="${dir}/.swarm/tells/s1"
for ((i = 0; i < 300; i++)); do [[ -e "${q}.later" ]] || break; sleep 0.2; done
tsv claude sess-s1; tsession busy; : > "${dir}/hold"
first="$(tellout idle findings findings.md)"
for ((i = 0; i < 300; i++)); do [[ ! -f "${dir}/held" ]] || break; sleep 0.2; done
tsv codex -; out="$(tellout "" findings findings.md)"
stamp="$(cut -d' ' -f1 "${q}.later" 2>/dev/null || true)"; look=held; rm -f "${dir}/hold"
for ((i = 0; i < 300; i++)); do
  [[ ! -f "${dir}/sent" ]] || break
  now="$(cut -d' ' -f1 "${q}.later" 2>/dev/null || true)"
  if [[ -f "${q}.findings" && -n "${now}" && "${now}" != "${stamp}" ]]; then look=over; break; fi
  sleep 0.2; done
if [[ -f "${dir}/held" && "${first}" == "queued: s1 (busy)"* && "${out}" == *"(unknown)"*"exit 1" && ! -f "${dir}/sent" && ${look} == over ]]; then
  echo "ok   a check held until after tell's refusal sends nothing, and its tell stays queued"; else
  echo "FAIL a check held until after tell's refusal sends nothing, and its tell stays queued: got '${first}' then '${out}', look ${look}, sent: $(cat "${dir}/sent" 2>/dev/null)"; fails=$((fails + 1)); fi
rm -f "${q}.findings"   # so the check ends at its next look
# `tell conduct-e note <file>` appends the file to the conductor's inbox while its session is busy,
# sends no prompt, and logs tell:note; a second note appends after the first. A note to a builder,
# or to a conductor this project never started, is refused and writes no inbox.
inbox="${dir}/.swarm/inbox/conduct-e.md"
printf '2026-10-13\tconduct\tconduct-e\tclaude\topus\thigh\tsess-c\n' >> "${dir}/.swarm/agents.tsv"
echo '[{"sessionId":"sess-c","status":"busy"}]' > "${dir}/claude.json"
noteout() { rm -f "${dir}/sent"; (cd "${dir}" && HERDR_ENV=1 TMPDIR="${dir}/tmp" CLAUDE_STUB_AGENTS="${dir}/claude.json" PATH="${dir}/bin:${PATH}" bash "${SWARM}" tell "$@" 2>&1; echo "exit $?"); }
printf 'first note\n' > "${dir}/n1.md"; printf 'second note\n' > "${dir}/n2.md"
out="$(noteout conduct-e note n1.md)"
if [[ "${out}" == *"noted conduct-e"*"exit 0" && "$(cat "${inbox}" 2>/dev/null)" == *"first note"* && ! -f "${dir}/sent" \
      && "$(tail -1 "${dir}/.swarm/events.tsv" | cut -f2,3,5 | no_version)" == $'tell:note\tconduct-e\tok' ]]; then echo "ok   tell note leaves a busy conductor the file in its inbox, prompts nothing, and logs tell:note ok"; else
  echo "FAIL tell note leaves a busy conductor the file in its inbox: got '${out}', inbox '$(cat "${inbox}" 2>/dev/null)', sent '$(cat "${dir}/sent" 2>/dev/null)', events '$(tail -1 "${dir}/.swarm/events.tsv")'"; fails=$((fails + 1)); fi
out="$(noteout conduct-e note n2.md)"
if [[ "${out}" == *"exit 0" && "$(grep -v '^From the lead' "${inbox}" | grep .)" == $'first note\nsecond note' ]]; then echo "ok   a second note appends after the first"; else
  echo "FAIL a second note appends after the first: got '${out}', inbox '$(cat "${inbox}")'"; fails=$((fails + 1)); fi
rm -f "${inbox}"
for who in s1 conduct-zz; do
  out="$(noteout "${who}" note n1.md)"
  want="a note goes only to a conductor"; [[ ${who} == s1 ]] || want="could not reach conduct-zz"
  if [[ "${out}" == *"${want}"*"exit 1" && ! -e "${inbox%/*}/${who}.md" \
        && "$(tail -1 "${dir}/.swarm/events.tsv" | cut -f2,3,5 | no_version)" != *ok ]]; then echo "ok   tell note refuses ${who}, writes no inbox and logs no ok"; else
    echo "FAIL tell note refuses ${who}: got '${out}', inbox '$(ls "${inbox%/*}" 2>/dev/null)'"; fails=$((fails + 1)); fi
done
out="$(noteout conduct-e bogus n1.md)"
if [[ "${out}" == *"findings, nudge or resume, not 'bogus' (or note, to a conductor)"*"exit 1" ]]; then echo "ok   an unknown kind's refusal lists note with findings, nudge and resume"; else
  echo "FAIL an unknown kind's refusal lists note with findings, nudge and resume: got '${out}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"

# conduct on a later epic sets it active in its state file, never the epic file, says so, and status
# stops listing it as waiting on you; an active epic is left as it is, silently. An epic whose state
# cannot be written stays later, conduct says so and still succeeds. herdr is a stub whose one answer
# has every field conduct reads.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p bin && item stories/s.md 'status: ready' 'kind: code' 'epic: e')
# shellcheck disable=SC2016 # the stub's own $1
printf '#!/bin/sh\n[ "$1" != --version ] || { echo "herdr 0.9.5"; exit 0; }\necho %s\n' "'{\"result\":{\"workspaces\":[{\"workspace_id\":\"w\",\"label\":\"e\"}],\"workspace\":{\"workspace_id\":\"w\"},\"tab\":{\"tab_id\":\"t0\"},\"root_pane\":{\"pane_id\":\"w:1\"},\"agent\":{\"agent_status\":\"working\"},\"agents\":[],\"panes\":[]}}'" > "${dir}/bin/herdr"
chmod +x "${dir}/bin/herdr"
conduct() { (cd "${dir}" && HERDR_ENV=1 CLAUDE_CONFIG_DIR="${dir}/cc" PATH="${dir}/bin:${PATH}" bash "${SWARM}" conduct e 2>&1); }
es="${dir}/.swarm/board-state/epics"
for st in later active; do
  (cd "${dir}" && item epics/e.md "status: ${st}"); rm -rf "${es}"
  # Its tab records go, so the next conduct starts afresh; its state stays.
  out="$(conduct)"; find "${dir}/.swarm/state" -maxdepth 1 -type f -exec rm -f {} +
  said=no; grep -q '^epic e: status later -> active (in .swarm/board-state)$' <<< "${out}" && said=yes
  # The whole output, then grep: grep -q can close the pipe on status, which fails under pipefail.
  waits=no; grep -q 'later epic: e' <<< "$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status)" && waits=yes
  got="$(sed -n 's/^status: //p' "${es}/e" 2>/dev/null)|$(sed -n 's/^status: //p' "${dir}/docs/epics/e.md")|${said}|${waits}"
  want="|active|no|no"; [[ ${st} == later ]] && want="active|later|yes|no"
  if [[ "${got}" == "${want}" ]]; then echo "ok   conduct on a ${st} epic leaves it active (active|said|waits on you: ${got})"; else
    echo "FAIL conduct on a ${st} epic: want '${want}', got '${got}': ${out}"; fails=$((fails + 1)); fi
done
(cd "${dir}" && item epics/e.md "status: later"); rm -rf "${es}"; mkdir -p "${es}"; chmod a-w "${es}"
out="$(conduct; echo "exit $?")"; chmod u+w "${es}"
got="$(sed -n 's/^status: //p' "${dir}/docs/epics/e.md")|$(ls "${es}")"; rm -rf "${dir}/.swarm/state"
if [[ "${got}" == "later|" && "${out}" == *"epic e: could not write its state in "*"/.swarm/board-state/epics, so it is still later"*"exit 0" ]]; then
  echo "ok   conduct on a later epic it cannot write leaves it later, says so, and exits 0"; else
  echo "FAIL conduct on a later epic it cannot write: got '${got}': ${out}"; fails=$((fails + 1)); fi
# The same when the epic's state folder cannot be made (board-state cannot be written): conduct tests
# set_fm in an if, where set -e is off, so set_fm must fail by itself.
(cd "${dir}" && item epics/e.md "status: later"); rm -rf "${es}"; chmod a-w "${es%/*}"
out="$(conduct; echo "exit $?")"; chmod u+w "${es%/*}"
waits=no; grep -q 'later epic: e' <<< "$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status)" && waits=yes
got="${waits}|$(ls "${es}" 2>/dev/null || true)"   # no folder: the write never made it
if [[ "${got}" == "yes|" && "${out}" == *"epic e: could not write its state in "*", so it is still later"*"exit 0" ]]; then
  echo "ok   conduct whose state folder cannot be made leaves the epic later, says so, and exits 0"; else
  echo "FAIL conduct whose state folder cannot be made: got '${got}': ${out}"; fails=$((fails + 1)); fi
# The same when the epic's lock is held: set_fm dies after SWARM_LOCK_WAIT, and conduct says why.
rm -rf "${dir}/.swarm/state"; (cd "${dir}" && item epics/e.md "status: later"); rm -rf "${es}"; mkdir -p "${es}/e.lock"
echo "$$ 2026-12-08T09:08:00Z" > "${es}/e.lock/holder"   # held by this test, which runs
out="$(SWARM_LOCK_WAIT=1 conduct; echo "exit $?")"
waits=no; grep -q 'later epic: e' <<< "$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status)" && waits=yes
if [[ "${waits}" == yes && "${out}" == *"epic e: could not write its state in "*", so it is still later; set status: active by hand, with agreed: <today> in the same edit (board state: "*"/e.lock is still there after 1s"*"exit 0" ]]; then
  echo "ok   conduct whose epic lock is held leaves the epic later, says why, and exits 0"; else
  echo "FAIL conduct whose epic lock is held: waits on you '${waits}': ${out}"; fails=$((fails + 1)); fi
rm -rf "${dir}"

# next with an epic's conductor working and a ready story with no epic starts the backlog's conductor
# (conduct, against a herdr stub that logs each call and lists the agents it started), and still waits
# on the epic's. While the backlog report is newer than every story and epic, it starts none and says why.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p bin .swarm/state && item epics/e1.md 'status: active' \
  && item stories/s1.md 'status: review' 'kind: code' 'epic: e1' && item stories/b1.md 'status: ready' 'kind: code')
echo "w:7 conduct-e1" > "${dir}/.swarm/state/tab"; echo "conduct-e1 w:7" > "${dir}/agents"
printf '#!/bin/sh\nA="%s"\n' "${dir}/agents" > "${dir}/bin/herdr"
cat >> "${dir}/bin/herdr" <<'STUB'
echo "$*" >> "$A.log"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:8"}}}' ;;
  "agent start") echo "$3 w:8" >> "$A" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, ($3 == "" ? "working" : $3), $2 }
                     END { print "]}}" }' "$A" ;;
  "agent read") cat "$A.screen.$3" 2>/dev/null ;;
esac
STUB
chmod +x "${dir}/bin/herdr"
nextb() {
  local o rc=0
  : > "${dir}/agents.log"
  o="$(cd "${dir}" && HERDR_ENV=1 CLAUDE_CONFIG_DIR="${dir}/cc" PATH="${dir}/bin:${PATH}" bash "${SWARM}" next 2>/dev/null)" || rc=$?
  record_step "${o}"; printf '%s\n' "${o}"; return "${rc}"
}
# collected <conductor>: the lead collected its report (collect ends with swarm.sh close, logged ok).
collected() { printf '%s\tclose\t%s\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" >> "${dir}/.swarm/events.tsv"; }
echo report > "${dir}/.swarm/conduct-backlog.report.md"; touch -t 202001010000 "${dir}"/docs/stories/* "${dir}"/docs/epics/* "${dir}/docs/stories" "${dir}/docs/epics"
collected "$(cd "${dir}" && bash "${SWARM}" _conductor backlog)"
out="$(nextb)"
if [[ "${out%%$'\n'*}" == "wait conduct-e1" && "${out}" == *"no backlog conductor started: no story or epic changed after"* ]] \
    && ! grep -q '^agent start' "${dir}/agents.log"; then
  echo "ok   next with the backlog report newer than the board starts no backlog conductor, says why, and waits"; else
  echo "FAIL next with the backlog report newer than the board: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
# A state write for s1, epic e1's story, as state_set makes it (its file, a lock made and removed
# beside it): no change to the backlog's stories, so the stop holds.
mkdir -p "${dir}/.swarm/board-state/stories"; echo "status: review" > "${dir}/.swarm/board-state/stories/s1"
mkdir "${dir}/.swarm/board-state/stories/s1.lock"; rmdir "${dir}/.swarm/board-state/stories/s1.lock"
out="$(nextb)"
if [[ "${out}" == *"no backlog conductor started: no story or epic changed after"* ]] && ! grep -q '^agent start' "${dir}/agents.log"; then
  echo "ok   next after another epic's state write keeps the backlog's stop"; else
  echo "FAIL next after another epic's state write: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
rm "${dir}/.swarm/conduct-backlog.report.md"
out="$(nextb)"
if [[ "${out%%$'\n'*}" == "wait conduct-e1" && "${out}" == *"started: conduct-backlog-"*"(swarm.sh conduct --backlog)"* ]] \
    && grep -q '^agent start conduct-backlog-' "${dir}/agents.log"; then
  echo "ok   next with an epic conductor working and a ready story with no epic starts the backlog conductor and still waits"; else
  echo "FAIL next with a ready story with no epic and no backlog conductor: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
out="$(nextb)"
if [[ "${out%%$'\n'*}" == "wait conduct-e1" && "${out}" != *"conduct --backlog"* ]] && ! grep -q '^agent start' "${dir}/agents.log"; then
  echo "ok   next with the backlog conductor running starts no second one"; else
  echo "FAIL next with the backlog conductor running: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
# A report that lists b1 under not started: while b1's worktree is still there (its build died) stops
# a new backlog conductor even once the board has changed.
echo "conduct-e1 w:7" > "${dir}/agents"; mkdir -p "${dir}-wt/b1"
echo "not started: b1 (build died)" > "${dir}/.swarm/conduct-backlog.report.md"; touch -t 202001010000 "${dir}/.swarm/conduct-backlog.report.md"; touch "${dir}/docs/stories/b1.md"
out="$(nextb)"
if [[ "${out%%$'\n'*}" == "wait conduct-e1" && "${out}" == *"no backlog conductor started: "*" lists b1 under not started: and its worktree is still there"* ]] \
    && ! grep -q '^agent start' "${dir}/agents.log"; then
  echo "ok   next with a died build of b1 in the backlog report starts no backlog conductor and says why"; else
  echo "FAIL next with a died build of b1 in the backlog report: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
# conduct-e1 works, but conduct-e3, also this project's, stopped on an API error: a backlog conductor
# started now would stop on it too.
rm -rf "${dir}-wt" "${dir}/.swarm/conduct-backlog.report.md"; echo "w:9 conduct-e3" >> "${dir}/.swarm/state/tab"
printf 'conduct-e1 w:7\nconduct-e3 w:9 idle\n' > "${dir}/agents"
printf '%s\n' '⏺ API Error: Connection dropped (ECONNRESET)' > "${dir}/agents.screen.w:9"
out="$(nextb)"
if [[ "${out%%$'\n'*}" == "wait conduct-e1" && "${out}" == *"no conductor started: conduct-e3 stopped on an API error"* ]] \
    && ! grep -q '^agent start' "${dir}/agents.log"; then
  echo "ok   next while another conductor is stopped on an API error starts no conductor"; else
  echo "FAIL next while another conductor is stopped on an API error: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
# Epic e2's conductor has reported and gone, and no story or epic changed since: a new one would stop
# as it did. The backlog's starts (its earlier tab forgotten: the stub opens only new tabs).
rm "${dir}/agents.screen.w:9" "${dir}"/.swarm/state/conduct-backlog-*; echo "conduct-e1 w:7" > "${dir}/agents"
(cd "${dir}" && item epics/e2.md 'status: active' && item stories/s2.md 'status: ready' 'kind: code' 'epic: e2' \
  && item stories/s6.md 'status: blocked' 'kind: code' 'epic: e2' 'depends_on: [gone]')
touch -t 202001010000 "${dir}"/docs/stories/* "${dir}"/docs/epics/* "${dir}/docs/stories" "${dir}/docs/epics"; echo report > "${dir}/.swarm/conduct-e2.report.md"
# Nobody collected it, and its pane is gone: no conductor starts over it; the lead reads it first.
out="$(nextb)"
if [[ "${out}" == *"no conductor started: conduct-e2 is gone, and nobody collected "*"/.swarm/conduct-e2.report.md; read it, then delete it"* ]] \
    && ! grep -q '^agent start conduct-e2 ' "${dir}/agents.log"; then
  echo "ok   next with an uncollected report and no pane starts no conductor over it, and names the report"; else
  echo "FAIL next with an uncollected report and no pane: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
rm "${dir}"/.swarm/state/conduct-backlog-*; echo "conduct-e1 w:7" > "${dir}/agents"; collected conduct-e2
out="$(nextb)"
if [[ "${out}" == *"no conductor for epic e2 started: no story or epic changed after"* && "${out}" == *"started: conduct-backlog-"* ]] \
    && ! grep -q '^agent start conduct-e2 ' "${dir}/agents.log"; then
  echo "ok   next with an epic's report newer than the board starts no conductor for it, and says why"; else
  echo "FAIL next with an epic's report newer than the board: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
# unblock readies s6 (its dependency is gone) in .swarm/board-state, not in its file: a board change
# after the report all the same, so next starts e2's conductor. The report is put back for below.
# next compares a state file with the report in whole seconds, so the write waits for the next second.
sleep 1
(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" unblock >/dev/null 2>&1)
out="$(nextb)"
if [[ "${out}" != *"no conductor for epic e2 started"* ]] && grep -q '^agent start conduct-e2 ' "${dir}/agents.log"; then
  echo "ok   next after unblock readies a story of an epic whose report is older starts its conductor"; else
  echo "FAIL next after unblock readies a story of an epic whose report is older: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
echo report > "${dir}/.swarm/conduct-e2.report.md"
# conduct-e2 is still in its pane and has written its report, which the lead has not collected: no
# conductor starts over it, though s2 changed since. conduct-e5's name is held by another project's
# agent (a pane this project never opened). e4's start fails (its parent: is not a slug); the
# backlog's, in the same run, still prints its started: line above the warnings.
(cd "${dir}" && item epics/e4.md 'status: active' 'parent: Not_A_Slug' && item stories/s4.md 'status: ready' 'kind: code' 'epic: e4' \
  && item epics/e5.md 'status: active' && item stories/s5.md 'status: ready' 'kind: code' 'epic: e5')
rm "${dir}"/.swarm/state/conduct-backlog-*; printf 'conduct-e1 w:7\nconduct-e2 w:10 working\nconduct-e5 w:99\n' > "${dir}/agents"
echo "w:10 conduct-e2" >> "${dir}/.swarm/state/tab"; touch "${dir}/docs/stories/s2.md"; rm -f "${dir}/.swarm/events.tsv"
out="$(nextb)"
if [[ "${out}" == *"no conductor started: conduct-e2 has reported; read "*"/.swarm/conduct-e2.report.md and relay it, then swarm.sh close conduct-e2"* ]] && ! grep -q '^agent start conduct-e2 ' "${dir}/agents.log" \
    && [[ -f "${dir}/.swarm/conduct-e2.report.md" ]]; then
  echo "ok   next with a reported conductor in its pane starts none over its report, and names its report and close"; else
  echo "FAIL next with a reported conductor in its pane: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
if [[ "${out}" == *"no conductor started: another project's agent holds the name conduct-e5"* ]] && ! grep -q '^agent start conduct-e5 ' "${dir}/agents.log"; then
  echo "ok   next with a conductor's name held by another project's agent starts none, and says so"; else
  echo "FAIL next with a conductor's name held by another project's agent: '${out}', herdr: $(grep '^agent start' "${dir}/agents.log")"; fails=$((fails + 1)); fi
if [[ "${out}" == *"started: conduct-backlog-"*"warning: swarm.sh conduct e4 failed"*"warning: starting conductors for ready work failed"* ]]; then
  echo "ok   next with one start failing keeps the started: lines of the others"; else
  echo "FAIL next with one start failing: '${out}'"; fails=$((fails + 1)); fi
# Each start is logged as a dispatched swarm.sh conduct logs it: ok, or its die line.
ev="$(awk -F'\t' '$2 == "conduct" { print $3 " " $5 }' "${dir}/.swarm/events.tsv" 2>/dev/null | no_version)"
if grep -qx -- "--backlog ok" <<< "${ev}" && grep -qx "e4 e4: bad parent 'Not_A_Slug'" <<< "${ev}"; then
  echo "ok   next logs each conductor start, ok or its die line, in events.tsv"; else
  echo "FAIL next's conductor starts in events.tsv: '${ev}'"; fails=$((fails + 1)); fi
# Run as an agent (a conductor, with its allowlisted env), a failed start is the lead's to retry.
out="$(cd "${dir}" && SWARM_AGENT=conduct-e1 HERDR_ENV=1 CLAUDE_CONFIG_DIR="${dir}/cc" PATH="${dir}/bin:${PATH}" bash "${SWARM}" next 2>/dev/null)"; record_step "${out}"
if [[ "${out}" == *"warning: swarm.sh conduct e4 failed ("*"); the lead's swarm.sh next starts it"* && "${out}" != *"run it yourself"* ]]; then
  echo "ok   next run by an agent leaves a failed start to the lead's next"; else
  echo "FAIL next run by an agent, one start failing: '${out}'"; fails=$((fails + 1)); fi
rm -rf "${dir}" "${dir}-wt"

# next_test.sh's step checks read only its own cases' steps. A step a case here reached that has no arm
# in commands/swarm.md fails here (missing_arms), with no ok line of its own.
# shellcheck disable=SC2207 # steps are single words
seen=($(sort -u "${STEPS}"))
missing="$(missing_arms "${SWARM%/bin/swarm.sh}/commands/swarm.md" "${seen[@]+"${seen[@]}"}")"
if [[ -n "${missing}" ]]; then echo "FAIL steps recorded from next with no arm in commands/swarm.md: ${missing//$'\n'/ }"; fails=$((fails + 1)); fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
