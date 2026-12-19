# shellcheck shell=bash
# tell_queue_fixture.sh — sourced by tell_queue_test.sh, tell_queue_reach_test.sh and tell_lock_test.sh, so that none
# runs long: a project, the stubs, and the helpers their cases use. A file that sources it first sets
# HERE, SWARM, ROOT (its own mktemp root), p and Q, and exports HOME and CLAUDE_CONFIG_DIR under ROOT
# (sleep_scale_test reads each test file for that). herdr and claude are stubs on PATH. herdr lists the
# agents in ${ROOT}/agents (`<name> <pane> <status>`) and logs each prompt to ${ROOT}/keys.log; claude
# agents --json prints ${ROOT}/claude.json, which holds b1's session sb.
# shellcheck disable=SC2034,SC2153,SC2154 # the files that source it set ROOT, p and the rest, and use these variables
# until <test...> — wait (60 s at most) until <test> succeeds.
until_ok() { local i; for ((i = 0; i < 300; i++)); do "$@" && return 0; sleep 0.2; done; return 1; }
# live_later — a check a queued tell left is still running: a .later whose pid runs, or a check still
# starting (its pid not yet written: -). A .later whose check a case killed holds nothing, so settle
# does not wait the whole 60 s on it.
live_later() {
  local l pid
  for l in "${Q}"/*.later; do
    [[ -e "${l}" ]] || continue
    pid=""; read -r _ _ pid < "${l}" || true
    [[ "${pid}" =~ ^[0-9]+$ ]] || return 0
    ! kill -0 "${pid}" 2>/dev/null || return 0
  done
  return 1
}
# settle — wait (60 s at most) for the check a queued tell left to end: it removes its .later, then lets
# go of the queue's lock, which the next case may take itself.
settle() { local i; for ((i = 0; i < 300; i++)); do live_later || compgen -G "${Q}/*.lock" >/dev/null || return 0; sleep 0.2; done; }
# drain — empty the queue, so a check still running ends at its next look, then settle. A check left
# waiting on a busy builder would otherwise hold settle for its whole 60 s.
drain() { rm -f "${Q}"/*.findings "${Q}"/*.nudge "${Q}"/*.resume; settle; }
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
mkdir -p "${HOME}" "${ROOT}/bin" "${CLAUDE_PROJECTS_DIR}/p"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
case "$1 $2" in
  "agent list") [ ! -f "$F/listfail" ] || exit 1
    # With childfail, a queued tell's own delivery (its tell's file is a swarm-tell-queued copy) finds no agents.
    if [ -f "$F/childfail" ] && ps -o command= -p "$PPID" | grep swarm-tell-queued > /dev/null; then exit 1; fi
    # With childreplace, a newer tell replaces it on its way (its .sending goes) as its delivery fails.
    if [ -f "$F/childreplace" ] && ps -o command= -p "$PPID" | grep swarm-tell-queued > /dev/null; then rm -f "$F"/proj/.swarm/tells/b1.findings.sending.*; exit 1; fi
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
    { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
    END { print "]}}" }' "$F/agents"
    # With movepane, a new b1 holds the name in w:10 from the next read on: the read after a delivery's own.
    if [ -f "$F/movepane" ]; then rm -f "$F/movepane"; echo "b1 w:10 idle" > "$F/agents"; fi ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(awk -v p="$3" '$2 == p { print $3 }' "$F/agents")" ;;
  "agent prompt") case "$*" in *"fix round A"*) while [ -f "$F/promptslow" ]; do sleep 0.1; done ;; esac   # that tell stays on its way until the test lets its prompt through; any other prompt goes at once
    echo "$*" >> "$F/keys.log"   # logged once herdr has it, after any stall: keys.log's order is the order herdr got them
    if [ -f "$F/blocked" ]; then echo '{"error":{"code":"agent_blocked"}}' >&2; exit 1; fi   # refused before anything was sent
    [ -f "$F/nosend" ] || echo '{"result":{"agent":{"agent_status":"working"}}}'
    [ ! -f "$F/goalwait" ] || echo '[{"sessionId": "sb", "status": "waiting", "waitingFor": "permission prompt"}]' > "$F/claude.json" ;;
  "agent read") echo "${TQ_CALLER:--} | $*" >> "$F/reads.log"   # TQ_CALLER: lead for wait --lead's own reads
    # A tell run with TQ_CALLER=slow stalls here, after it read the builder busy, while readslow exists.
    [ "${TQ_CALLER:-}" != slow ] || while [ -f "$F/readslow" ]; do sleep 0.1; done ;;
esac
EOF
# ps: the real one, except that a process list (-A) keeps only this run's processes (their command
# lines name ${ROOT}): another test on the machine telling its own b1 would make b1 here look busy to
# wait --lead's resend_busy.
# shellcheck disable=SC2016 # the stub's own shell expands $*
printf '#!/bin/sh\ncase " $* " in *" -A "*) %s "$@" | grep -F "%s"; exit 0 ;; esac\nexec %s "$@"\n' \
  "$(command -v ps)" "${ROOT}" "$(command -v ps)" > "${ROOT}/bin/ps"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/claude" "${ROOT}/bin/ps"

mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"
git -C "${p}" init -q
printf 'w:9 b1\nw:10 b1\n' > "${p}/.swarm/state/b1"   # both panes this project opened, as start_agent records them
printf '2026-10-27\tcode\tb1\tclaude\topus\thigh\tsb\n' > "${p}/.swarm/agents.tsv"

# state <busy|idle> [pane] — b1 in [pane] (w:9), its session and herdr's status both <busy|idle>; - for
# no b1 at all (its pane closed).
state() {
  if [[ "${2:-w:9}" == - ]]; then : > "${ROOT}/agents"; echo '[]' > "${ROOT}/claude.json"; return; fi
  echo "[{\"sessionId\": \"sb\", \"status\": \"$1\"}]" > "${ROOT}/claude.json"
  echo "b1 ${2:-w:9} $([[ "$1" == busy ]] && echo working || echo idle)" > "${ROOT}/agents"
}
# fresh — a new case: no prompts, events, queue or lead line, the last check ended (drained).
fresh() { drain; rm -rf "${Q}" "${p}/.swarm/lead" "${p}/.swarm/events.tsv" "${LOG}"; : > "${ROOT}/keys.log"; : > "${ROOT}/reads.log"; }
# tell <text> — tell b1 findings (or ${KIND}) holding <text>; its output, then `rc=<exit>`. With
# VIA="<pane> <from> <token>", as the check runs it to deliver a queued tell. With TQ_CALLER=slow, one
# the stub stalls in its pane read while ${ROOT}/readslow exists.
tell() {
  local rc=0 out m
  m="$(mktemp "${ROOT}/msg.XXXXXX")"; echo "$1" > "${m}"
  out="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=1 SWARM_TELL_QUEUED="${VIA:-}" \
    TQ_CALLER="${TQ_CALLER:-}" PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tell b1 "${KIND:-findings}" "${m}" 2>&1)" || rc=$?
  printf '%s rc=%s' "${out}" "${rc}"
}
prompts() { grep -c '^agent prompt ' "${ROOT}/keys.log" || true; }
sent() { grep -qF -- "$1" "${ROOT}/keys.log" && echo yes || echo no; }
# EVENT_AWK: outcome($5) is an events.tsv outcome without its key=value tail (a refusal's state=): the
# text before the first " ~~ ", which append_event writes between the two.
EVENT_AWK='function outcome(s,  i) { i = index(s, " ~~ "); return i ? substr(s, 1, i - 1) : s }'
# outcomes — the outcome of each tell:findings line for b1 in events.tsv, in order, joined by |.
outcomes() { awk -F'\t' "${EVENT_AWK}"' $2 == "tell:findings" && $3 == "b1" { printf "%s%s", (n++ ? "|" : ""), outcome($5) }' "${p}/.swarm/events.tsv" 2>/dev/null; }
# rounds — b1's findings rounds as the tell counts them (internal/tellrounds' FindingsTold): its tell:findings lines logged ok, or
# whose outcome says herdr sent them, read without the round= verdict= tail.
rounds() { awk -F'\t' '$2 == "tell:findings" && $3 == "b1" { o = $5; sub(/ ~~ .*/, "", o); if (o == "ok" || o ~ /herdr sent it the brief/) n++ } END { print n + 0 }' "${p}/.swarm/events.tsv" 2>/dev/null; }
# verdicts — b1's tell:findings lines whose tail carries verdict=findings
verdicts() { awk -F'\t' '$2 == "tell:findings" && $3 == "b1" && $5 ~ / ~~ .*verdict=findings/ { n++ } END { print n + 0 }' "${p}/.swarm/events.tsv" 2>/dev/null; }
LOG="${CLAUDE_PROJECTS_DIR}/p/sb.jsonl"   # b1's session log
lead() { (cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 TQ_CALLER=lead PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" wait --lead 0 2>&1) || true; }
QUEUED="queued: b1 (busy); delivered when its turn ends, so do not tell it again"
REPLACED="replaced: b1's findings tell, by a newer one sent or queued meanwhile; not sent"
# U — where a dropped tell waits for the lead (the binary's _tell-strays, run by wait --lead).
U="${Q}/b1.findings.undelivered"
