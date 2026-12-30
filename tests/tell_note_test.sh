#!/usr/bin/env bash
# tell_note_test.sh — `tell conduct-<epic> note <file>` writes the note to the conductor's inbox and,
# when the conductor's turn has ended (idle, or busy only with background jobs: its session log ends
# on an assistant entry that ended its turn, system entries aside; its session is agents.tsv's when
# herdr lists none, as herdr 0.9.5 does; with none recorded either, herdr's working stands), sends it
# one prompt to process the inbox as its brief says (via <inbox>.reading.md) and end its turn,
# leaving its waits alone. One mid-turn gets the note and no prompt. One prompt a minute at most (SWARM_NOTE_WAKE_SECS, 8 here, more than one tell takes on a loaded machine), per conductor: a second
# note within it, after the conductor took the inbox to read it too, or two at once (each prompt
# takes a second with ${ROOT}/slow), send one prompt now; a deferred check sends one more once the
# minute is up while the inbox is still there, which also retries a prompt that was dropped (one
# sent inside a pending check's minute too, at the end of its own), and sends none once the inbox
# was read. A lock a killed tell left is cleared; one held is warned of. A
# prompt that fails (${ROOT}/promptfail) warns, with no die line, and lets the next note prompt. No
# prompt goes to a conductor paused for upgrade's handover (<inbox>.upgrade), though the note lands. A
# note to one that wrote its report is refused, naming the exit, and leaves no file. A deferred check wakes the conductor that holds the name
# when it fires, never one a new conduct replaced. It outlives the note's sender: with the sender's whole
# process group killed, or its folder removed, before the check is due, a conductor idle by then gets one
# prompt, and none once it has read its inbox. herdr and claude are stubs on PATH: herdr lists the
# conductor from ${ROOT}/agents ("<name> <pane> <session> [<herdr status>]", working by default) and logs each agent prompt to
# ${ROOT}/prompts.log; claude agents --json prints ${ROOT}/claude.json.
# A conductor herdr reads done whose session Claude Code reads busy, its log past the turn's end (a
# check-in on its shell), with only its own background swarm.sh watch live, is between turns: one
# prompt (issue 1502). With a background make test live beside it, it is busy: no prompt.
# Last, a builder told findings while herdr's screen reads it idle for every settle read of the first
# try and done only after them (plan-hld-command's tells, 2026-10-24), its log already holding the same
# findings from an earlier tell. It gets one prompt, logged ok, when its session shows it took them by
# the second settle read ($F/takes): it turns busy, or its log gets them as a pasted prompt (a short
# turn between two reads). Its session shows no sign of them with only another tell's prompt
# (othertell), a Task subagent's entry holding the findings' line (sidechain), a tool result holding it
# (toolresult) or an automated prompt holding it (notice): sent once more, and the done read after
# takes it. herdr idle on every read (never): sent twice, and the tell fails, not taken up.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
p="${ROOT}/o'proj"   # an apostrophe in the path, which the deferred check's trap must survive
# settle — wait (20 s at most) for the deferred check a note left to finish.
settle() { local i; for ((i = 0; i < 100; i++)); do compgen -G "${p}/.swarm/inbox/*.later" >/dev/null || return 0; sleep 0.2; done; }
trap 'settle; stop_groups "${ROOT}/groups"; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json" SWARM_NOTE_WAKE_SECS=8
mkdir -p "${ROOT}/bin" "${CLAUDE_PROJECTS_DIR}/p"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude-stub"
# Claude Code 2.1 exits 1 from a folder that was removed.
cat > "${ROOT}/bin/claude" <<'EOF'
#!/bin/sh
[ -d "$(/bin/pwd -P 2>/dev/null)" ] || exit 1
exec "$0-stub" "$@"
EOF
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
case "$1 $2" in
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
    { s = $3 == "-" ? "" : sprintf(",\"agent_session\":{\"value\":\"%s\"}", $3)
      printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"%s}", (NR > 1 ? "," : ""), $1, (NF > 3 ? $4 : "working"), $2, s }
    END { print "]}}" }' "$F/agents" ;;
  "agent prompt") [ ! -f "$F/promptfail" ] || exit 1; [ ! -f "$F/slow" ] || sleep 1; echo "$*" >> "$F/prompts.log" ;;
  "agent get") n=$(($(cat "$F/gets" 2>/dev/null || echo 0) + 1)); echo "${n}" > "$F/gets"
    if [ "${n}" -eq 3 ]; then case "$(cat "$F/takes" 2>/dev/null)" in
      busy) echo '[{"sessionId": "sb", "status": "busy"}]' > "$F/claude.json" ;;
      prompt) l='{"type":"user","message":{"content":"<pasted_content id=\"x\">\nFrom the conductor:\n\nstart s2 first\n</pasted_content>"}}' ;;
      othertell) l='{"type":"user","message":{"content":"From the conductor:\n\nreview round 9"}}' ;;
      sidechain) l='{"type":"user","isSidechain":true,"message":{"content":"From the conductor:\n\nstart s2 first"}}' ;;
      toolresult) l='{"type":"user","message":{"content":[{"type":"tool_result","content":"start s2 first"}]}}' ;;
      notice) l='{"type":"user","message":{"content":"<task-notification>start s2 first</task-notification>"}}' ;;
    esac; [ -z "${l:-}" ] || printf '%s\n' "${l}" >> "$F/claude-config/projects/p/sb.jsonl"; fi
    if [ "${n}" -le 4 ] || [ "$(cat "$F/takes" 2>/dev/null)" = never ]; then echo '{"result":{"agent":{"agent_status":"idle"}}}'
    else echo '{"result":{"agent":{"agent_status":"done","completion_seq":9}}}'; fi ;;
esac
EOF
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/claude" "${ROOT}/bin/claude-stub"

mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"
git -C "${p}" init -q
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e.md"
echo "w:7 conduct-e" > "${p}/.swarm/state/tab"   # its pane, as start_agent records one
echo "conduct-e w:7 sc" > "${ROOT}/agents"
BASE="${p}/.swarm/inbox/conduct-e"; INBOX="${BASE}.md"
echo "start s2 first" > "${ROOT}/note"

# state <status> — Claude Code's status for the conductor's session, once the last deferred check is
# done; fresh: no inbox, stamp or prompt.
state() {
  settle
  echo "[{\"sessionId\": \"sc\", \"status\": \"$1\"}]" > "${ROOT}/claude.json"
  rm -rf "${p}/.swarm/inbox" "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl"; : > "${ROOT}/prompts.log"
}
note() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tell conduct-e note "${ROOT}/note" 2>&1); }
prompts() { grep -c 'agent prompt w:7' "${ROOT}/prompts.log" || true; }
notes() { grep -c '^start s2 first$' "${INBOX}" 2>/dev/null || true; }
said() { grep -c "$1" "${ROOT}/prompts.log" || true; }

state idle
check "an idle conductor: tell says it noted it and prompted it" "noted conduct-e, and prompted it to read its inbox now" "$(note)"
check "an idle conductor: the note is in its inbox" 1 "$(notes)"
check "an idle conductor: it is sent one prompt" 1 "$(prompts)"
check "the prompt points it at its brief's .reading.md steps" 1 "$(said "mv the inbox to ${BASE}.reading.md")"
check "the prompt has it start what unblock --startable prints" 1 "$(said "Then run swarm.sh unblock --startable e and start each story it prints as startable:")"
check "the prompt has it end its turn and leave its waits alone" 1 "$(said "Then end your turn, leaving any wait or watch you have running alone; start one only if none runs")"
note >/dev/null
check "a second note within a minute: both are in the inbox" 2 "$(notes)"
check "a second note within a minute: no second prompt" 1 "$(prompts)"
settle
check "a second note within a minute: one deferred prompt once the minute is up" 2 "$(prompts)"
check "the deferred check removes its .later" no "$([[ -e "${BASE}.later" ]] && echo yes || echo no)"

state idle
note >/dev/null
mv "${INBOX}" "${BASE}.reading.md"   # the conductor takes the inbox to read it
note >/dev/null
check "a second note within a minute, after the conductor took the inbox: no second prompt" 1 "$(prompts)"
settle
check "a second note within a minute, after the conductor took the inbox: one deferred prompt" 2 "$(prompts)"

state idle
note >/dev/null; settle
check "a dropped prompt (inbox still there): retried once the minute is up" 2 "$(prompts)"

state busy
note >/dev/null   # mid-turn: no wake, and a check due a minute from now
sleep 2; echo "[{\"sessionId\": \"sc\", \"status\": \"idle\"}]" > "${ROOT}/claude.json"
note >/dev/null   # its turn has ended: woken, inside the check's minute
check "a wake inside a pending check's minute: sent" 1 "$(prompts)"
settle
check "a wake inside a pending check's minute: retried at the end of its own minute" 2 "$(prompts)"

state idle
note >/dev/null; rm -f "${INBOX}"; settle   # the conductor read it
check "a conductor that read its inbox: no retry" 1 "$(prompts)"

state idle; touch "${ROOT}/slow"
note >/dev/null & note >/dev/null & wait
rm -f "${ROOT}/slow"
check "two notes at once: both are in the inbox" 2 "$(notes)"
check "two notes at once: one prompt" 1 "$(prompts)"

state idle; mkdir -p "${BASE}.lock"; touch -t 202001010000 "${BASE}.lock"   # left by a killed tell
note >/dev/null
check "a lock a killed tell left: cleared, and the note prompts" "1 no" "$(prompts) $([[ -e "${BASE}.lock" ]] && echo yes || echo no)"

state idle; mkdir -p "${BASE}.lock"   # another tell holds it
out="$(note)"
rmdir "${BASE}.lock"
check "a held lock: tell warns" 1 "$(grep -c "warning: conduct-e was not prompted to read its inbox (${BASE}.lock is held)" <<< "${out}" || true)"
check "a held lock: the note is in its inbox, and no prompt" "1 0" "$(notes) $(prompts)"

state idle; touch "${ROOT}/promptfail"
out="$(note)"
rm -f "${ROOT}/promptfail"
check "a prompt that fails: tell warns" 1 "$(grep -c "warning: conduct-e was not prompted to read its inbox; it reads it after its wait" <<< "${out}" || true)"
check "a prompt that fails: no die line" 0 "$(grep -c '^swarm: ' <<< "${out}" || true)"
check "a prompt that fails: its stamp is taken back" no "$([[ -e "${BASE}.woke" ]] && echo yes || echo no)"
note >/dev/null
check "a prompt that fails: the next note prompts" 1 "$(prompts)"

state busy
check "a conductor mid-turn: tell says it noted it" "noted conduct-e" "$(note)"
check "a conductor mid-turn: the note is in its inbox" 1 "$(notes)"
check "a conductor mid-turn: no prompt" 0 "$(prompts)"
settle
check "a conductor mid-turn: no deferred prompt" 0 "$(prompts)"

state busy
echo '{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn"}}' > "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl"
note >/dev/null
check "busy only with background jobs (its turn ended): the note is in its inbox" 1 "$(notes)"
check "busy only with background jobs (its turn ended): one prompt" 1 "$(prompts)"

# A live conductor idle between turns with background shells (Claude Code 2.1.311): the end_turn
# entry, then a stop_hook_summary and a turn_duration system entry, and nothing more while they run.
# herdr (0.9.5) lists no agent_session ("-" in ${ROOT}/agents), so its session is agents.tsv's.
state busy
echo "conduct-e w:7 -" > "${ROOT}/agents"
printf '2026-10-26\tconduct\tconduct-e\tclaude\topus\thigh\tsc\n' > "${p}/.swarm/agents.tsv"
cat > "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl" <<'EOF'
{"type":"assistant","isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":"x"}],"stop_reason":"end_turn"}}
{"type":"system","subtype":"stop_hook_summary","isSidechain":false,"hookCount":0,"hookInfos":[],"hookErrors":[],"preventedContinuation":false,"stopReason":"","hasOutput":false,"level":"info","toolUseID":"t1"}
{"type":"system","subtype":"turn_duration","isMeta":false,"isSidechain":false,"durationMs":0,"messageCount":0}
EOF
note >/dev/null
check "background shells after end_turn, no session from herdr: one prompt" 1 "$(prompts)"

state busy   # the same conductor mid-turn: a tool call waits on its result
printf '%s\n' '{"type":"assistant","isSidechain":false,"message":{"role":"assistant","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{}}],"stop_reason":"tool_use"}}' > "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl"
note >/dev/null; settle
check "a tool call waiting on its result, no session from herdr: no prompt" 0 "$(prompts)"

state busy   # no session recorded either (a codex agent, or '-'): herdr's working stands, though a log ends its turn
printf '2026-10-26\tconduct\tconduct-e\tcodex\tdefault\thigh\t-\n' > "${p}/.swarm/agents.tsv"
printf '%s\n' '{"type":"assistant","isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":"x"}],"stop_reason":"end_turn"}}' > "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl"
note >/dev/null; settle
check "no session from herdr or agents.tsv, herdr working: no prompt" 0 "$(prompts)"
echo "conduct-e w:7 sc" > "${ROOT}/agents"; rm -f "${p}/.swarm/agents.tsv"

# between <command> — the conductor's log: a background Bash call of <command> launched, its turn's
# end, then a check-in on the shell with no <status>, which ends neither the task nor the log's turn.
between() {
  printf '%s\n' \
    '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t9","name":"Bash","input":{"command":"'"$1"'","run_in_background":true}}],"stop_reason":"tool_use"}}' \
    '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t9","content":"Command running in background with ID: b9"}]},"toolUseResult":{"backgroundTaskId":"b9"}}' \
    '{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}' \
    '{"type":"user","message":{"content":"<task-notification><task-id>b9</task-id></task-notification>"}}' \
    > "${CLAUDE_PROJECTS_DIR}/p/sc.jsonl"
}
state busy
echo "conduct-e w:7 sc done" > "${ROOT}/agents"
printf '2026-12-08\tconduct\tconduct-e\tclaude\topus\thigh\tsc\n' > "${p}/.swarm/agents.tsv"
between "swarm.sh watch --epic e"
check "herdr done, only its swarm.sh watch live: tell says it noted it and prompted it" "noted conduct-e, and prompted it to read its inbox now" "$(note)"
check "herdr done, only its swarm.sh watch live: one prompt" 1 "$(prompts)"
state busy
between "make test"
check "herdr done, a make test live: tell says it noted it, and no more" "noted conduct-e" "$(note)"; settle
check "herdr done, a make test live: the note is in its inbox" 1 "$(notes)"
check "herdr done, a make test live: no prompt" 0 "$(prompts)"
echo "conduct-e w:7 sc" > "${ROOT}/agents"; rm -f "${p}/.swarm/agents.tsv"

state idle; touch "${p}/.swarm/conduct-e.report.md"
rc=0; out="$(note)" || rc=$?; settle
rm -f "${p}/.swarm/conduct-e.report.md"
check "a conductor that wrote its report: tell exits 1" 1 "${rc}"
check "a conductor that wrote its report: tell names the exit" 1 "$(grep -c "read the report, run swarm.sh close conduct-e, then swarm.sh conduct e, and send the note" <<< "${out}" || true)"
check "a conductor that wrote its report: no inbox" "" "$(compgen -G "${p}/.swarm/inbox/*" || true)"
check "a conductor that wrote its report: no prompt" 0 "$(prompts)"

state idle; mkdir -p "${p}/.swarm/inbox"; touch "${BASE}.upgrade"
note >/dev/null; settle
check "a conductor paused for upgrade's handover: the note is in its inbox" 1 "$(notes)"
check "a conductor paused for upgrade's handover: no prompt" 0 "$(prompts)"

state idle
note >/dev/null
echo "w:8 conduct-e" > "${p}/.swarm/state/tab"; echo "conduct-e w:8 sc" > "${ROOT}/agents"   # a new conduct took the name
settle
check "a conductor replaced before the deferred check: the old pane is not prompted again" 1 "$(prompts)"
check "a conductor replaced before the deferred check: the new one is" 1 "$(grep -c "agent prompt w:8" "${ROOT}/prompts.log" || true)"

# told — the note told to the conductor from this folder, its check due 5 s on.
told() { env SWARM_PROJECT="${p}" HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=5 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tell conduct-e note "${ROOT}/note"; }
# gone <group|folder> — a note told to the conductor mid-turn, its sender gone before the check is due:
# the sender's process group killed, as its pane's close does, or the folder it told from removed, as a
# merge removes its story's worktree. The conductor's turn then ends.
gone() {
  local i
  state busy; rm -f "${ROOT}/sent"; mkdir -p "${ROOT}/from"
  if [[ "$1" == folder ]]; then
    (cd "${ROOT}/from" && rmdir "${ROOT}/from" && told) > /dev/null 2>&1
  else
    # shellcheck disable=SC2016 # the inner bash expands it
    (cd "${ROOT}/from" && export -f told && export p ROOT SWARM && in_new_group bash -c 'told; : > "${ROOT}/sent"; exec sleep 60' > /dev/null 2>&1) &
    group_record "$!" "${ROOT}/groups"
    for ((i = 0; i < 100; i++)); do [[ ! -e "${ROOT}/sent" ]] || break; sleep 0.2; done
    stop_group "$!" "${ROOT}/groups"
  fi
  check "a note whose sender's $1 is gone: in the inbox, a check pending, no prompt yet" "1 yes 0" "$(notes) $([[ -e "${BASE}.later" ]] && echo yes || echo no) $(prompts)"
  echo "[{\"sessionId\": \"sc\", \"status\": \"idle\"}]" > "${ROOT}/claude.json"
}
echo "conduct-e w:7 sc" > "${ROOT}/agents"; echo "w:7 conduct-e" > "${p}/.swarm/state/tab"
for how in group folder; do
  gone "${how}"; settle
  check "a note whose sender's ${how} is gone: one prompt once the check is due" 1 "$(prompts)"
done
gone group; rm -f "${INBOX}"; settle   # the conductor read it
check "a note whose sender's group is gone, its inbox read: no prompt, and the check ended" "0 no" "$(prompts) $([[ -e "${BASE}.later" ]] && echo yes || echo no)"

# sender <pane> — the header, less its time, of a note told from <pane> ("" for no HERDR_PANE_ID).
sender() {
  state busy
  (export HERDR_PANE_ID="$1"; [[ -n "$1" ]] || unset HERDR_PANE_ID; note >/dev/null)
  sed -n '1s/ ([0-9TZ:-]*):$//p' "${INBOX}"
}
echo "conduct-e w:7 sc" > "${ROOT}/agents"; echo "w:7 conduct-e" > "${p}/.swarm/state/tab"
printf 'w:5 conductor\n' > "${p}/.swarm/state/f"   # as the conduct entry's start records epic f's
printf 'w:6 review-s1\nw:4 conduct-x\n' > "${p}/.swarm/state/s1"
printf '2026-12-18\tconduct\tconduct-f\tclaude\topus\thigh\tsf\n2026-12-18\treview\treview-s1\tclaude\topus\thigh\tsr\n2026-12-18\tcode\tconduct-x\tclaude\topus\thigh\tsx\n' > "${p}/.swarm/agents.tsv"
printf 'conduct-f w:5 -\nreview-s1 w:6 -\nconduct-x w:4 -\n' >> "${ROOT}/agents"
check "a note from a conductor's pane: headed with its name" "From conduct-f" "$(sender w:5)"
check "a note from a review agent's pane: headed with its name" "From review-s1" "$(sender w:6)"
check "a note from the pane of a builder named conduct-x: headed as the lead's" "From the lead" "$(sender w:4)"
check "a note from a pane no record names: headed as the lead's" "From the lead" "$(sender w:1)"
check "a note with no HERDR_PANE_ID: headed as the lead's" "From the lead" "$(sender "")"
rm -f "${p}/.swarm/agents.tsv" "${p}/.swarm/state/f" "${p}/.swarm/state/s1"; echo "conduct-e w:7 sc" > "${ROOT}/agents"

settle
echo "w:9 b1" > "${p}/.swarm/state/b1"; echo "b1 w:9 sb" >> "${ROOT}/agents"
printf '2026-10-24\tcode\tb1\tclaude\topus\thigh\tsb\n' >> "${p}/.swarm/agents.tsv"
for how in busy:1:ok prompt:1:ok othertell:2:ok sidechain:2:ok toolresult:2:ok notice:2:ok never:2:taken; do
  want="${how#*:}" how="${how%%:*}" end="${want#*:}" want="${want%%:*}"
  echo "${how}" > "${ROOT}/takes"; rm -f "${ROOT}/gets"; : > "${ROOT}/prompts.log"
  printf '%s\n' '{"type":"user","message":{"content":"From the conductor:\n\nstart s2 first"}}' > "${CLAUDE_PROJECTS_DIR}/p/sb.jsonl"   # an earlier tell's
  echo '[{"sessionId": "sb", "status": "idle"}]' > "${ROOT}/claude.json"
  out="$(cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 SWARM_SLEEP_SCALE=0.01 SWARM_PROMPT_TIMEOUT_MS=15000 PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" tell b1 findings "${ROOT}/note" 2>&1)" || true
  check "findings to a builder whose session shows ${how} while herdr read it idle: sent ${want} time(s)" "${want}" "$(grep -c 'agent prompt w:9' "${ROOT}/prompts.log" || true)"
  check "findings to a builder whose session shows ${how} while herdr read it idle: no warning" no \
    "$(grep -q "did not show the turn start" <<< "${out}" && echo yes || echo no)"
  if [[ "${end}" == ok ]]; then
    check "findings to a builder whose session shows ${how} while herdr read it idle: told, and logged ok" "yes|ok" \
      "$(grep -qx "told b1" <<< "${out}" && echo yes || echo no)|$(awk -F'\t' '$2 == "tell:findings" && $3 == "b1" { o = $5; sub(/ ~~ .*/, "", o) } END { print o }' "${p}/.swarm/events.tsv")"
  else
    check "findings to a builder whose session never shows them, herdr idle throughout: the tell fails, not taken up" yes \
      "$(awk -F'\t' '$2 == "tell:findings" && $3 == "b1" { o = $5 } END { print o }' "${p}/.swarm/events.tsv" | grep '^b1: the brief was not taken up: herdr sent it the brief twice' > /dev/null && echo yes || echo no)"
    check "findings herdr sent and never saw taken up count a round: the failure line ends in round= and verdict=findings" yes \
      "$(awk -F'\t' '$2 == "tell:findings" && $3 == "b1" { o = $5 } END { print o }' "${p}/.swarm/events.tsv" | no_version | grep -E ' ~~ round=[0-9]+ verdict=findings$' > /dev/null && echo yes || echo no)"
  fi
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
