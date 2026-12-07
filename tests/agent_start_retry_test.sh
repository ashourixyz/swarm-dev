#!/usr/bin/env bash
# agent_start_retry_test.sh — an agent's start when herdr refuses a step because it found no agent or
# pane yet, as it does under load (#688). herdr is a stub on PATH that logs every call's argv in
# herdr.log. With a number N in promptnf, the next N `agent prompt` calls fail as agent_not_found,
# sending nothing; with N in startnf, the next N `agent start` calls fail as pane_not_found; with N in
# startbusy, the next N fail as agent_pane_busy. The cases: a brief refused twice, then sent; a brief
# refused three times, which fails as today; the same two for herdr agent start; a refusal of another
# kind, which keeps its one retry.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
# No .claude.json here, so require_trusted lets the agents start.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
p="${ROOT}/proj"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

cat > "${STUB_BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
take() { k=$(cat "$H/$1" 2>/dev/null || echo 0); [ "$k" -gt 0 ] || return 1; echo $((k - 1)) > "$H/$1"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")       next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane run")         ;;
  "pane wait-output") ;;   # the shell printed clean_env's marker
  "agent start")      if take startnf; then echo "{\"error\":{\"code\":\"pane_not_found\",\"message\":\"pane $7 not found\"}}" >&2; exit 1; fi
                      if take startbusy; then echo '{"error":{"code":"agent_pane_busy","message":"pane is busy"}}' >&2; exit 1; fi
                      echo "$3 $7" >> "$H/agents" ;;
  "agent prompt")     if take promptnf; then echo '{"error":{"code":"agent_not_found","message":"agent not found"}}' >&2; exit 1; fi
                      echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "pane close")       echo "$3" >> "$H/closed" ;;
  "tab list")         echo '{"result":{"tabs":[]}}' ;;
  "pane list")        echo '{"result":{"panes":[]}}' ;;
  "agent list")       awk -v closed=" $(cat "$H/closed" 2>/dev/null | tr '\n' ' ') " 'BEGIN { printf "{\"result\":{\"agents\":[" }
                           index(closed, " " $2 " ") { next }
                           { printf "%s{\"name\":\"%s\",\"agent_status\":\"working\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
esac
EOF
printf '#!/bin/sh\necho "[]"\n' > "${STUB_BIN}/gh"
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"
mkdir -p "${ROOT}/home"

run() {
  (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUB_BIN}:${PATH}" HOME="${ROOT}/home" \
    SWARM_SLEEP_SCALE=0.01 bash "${SWARM}" "$@" 2>&1)
}
mkdir -p "${p}/.claude/swarm"; : > "${p}/.claude/swarm/config"
"${GIT[@]}" -C "${p}" init -q
echo "brief" > "${ROOT}/brief.md"
: > "${ROOT}/herdr.log"

# start <name> <knob> <n>... — swarm.sh agent <name> as a conductor in a tab of its own, with each stub
# <knob> set to its <n>. Sets rc, out (its output), log (its herdr calls), starts and prompts (how many
# herdr agent start and agent prompt calls it made) and last (its last line of output).
start() {
  local name="$1" n; shift
  rm -f "${ROOT}/promptnf" "${ROOT}/startnf" "${ROOT}/startbusy"
  while [[ $# -gt 1 ]]; do echo "$2" > "${ROOT}/$1"; shift 2; done
  n="$(wc -l < "${ROOT}/herdr.log")"
  rc=0; out="$(run agent "tab-${name}" "${name}" "${p}" conduct "${ROOT}/brief.md")" || rc=$?
  log="$(tail -n +"$((n + 1))" "${ROOT}/herdr.log")"
  starts="$(grep -c '^agent start ' <<< "${log}" || true)"
  prompts="$(grep -c '^agent prompt ' <<< "${log}" || true)"
  last="$(tail -1 <<< "${out}")"
}

# --- The brief refused as agent_not_found twice, then sent: the agent starts, in its one pane.
start brief-two promptnf 2
check "a brief refused twice as agent_not_found: rc 0, one agent start, three sends" "0|1|3" "${rc}|${starts}|${prompts}"
check "and stderr says each retry, with its longer wait" "yes|yes" \
  "$(has "swarm: brief-two: herdr found no agent to send the brief to, and sent nothing; sending it again in 3 s (retry 1 of 2)" "${out}")|$(has "sending it again in 6 s (retry 2 of 2)" "${out}")"
check "and it ends on the started line" "brief-two w:$(cat "${ROOT}/n") claude:" "${last%%opus*}"

# --- The brief refused three times: the start fails with today's message.
start brief-three promptnf 3
check "a brief refused three times as agent_not_found: rc 1, three sends" "1|3" "${rc}|${prompts}"
check "and it dies with today's message" "swarm: brief-three: herdr did not send it the brief (agent_not_found); see herdr agent read brief-three" "${last}"

# --- herdr agent start refused as pane_not_found twice, then started: three tries in the same pane.
start start-two startnf 2
check "an agent start refused twice as pane_not_found: rc 0, three agent starts, one send" "0|3|1" "${rc}|${starts}|${prompts}"
check "and stderr says each retry, with its longer wait" "yes|yes" \
  "$(has "swarm: start-two: herdr found no agent or pane to start it in; trying again in 3 s (try 2 of 3)" "${out}")|$(has "trying again in 6 s (try 3 of 3)" "${out}")"

# --- herdr agent start refused three times: the start fails with today's message, its pane closed.
start start-three startnf 3
pane="w:$(cat "${ROOT}/n")"
check "an agent start refused three times: rc 1, three agent starts, no send, its pane closed" "1|3|0|yes" \
  "${rc}|${starts}|${prompts}|$(grep -qx "pane close ${pane}" <<< "${log}" && echo yes || echo no)"
check "and it dies with today's message" \
  "swarm: start-three: herdr could not start the agent: {\"error\":{\"code\":\"pane_not_found\",\"message\":\"pane ${pane} not found\"}}" "${last}"

# --- A refusal of another kind (agent_pane_busy) keeps its one retry: two agent starts, then the die.
start start-busy startbusy 3
check "an agent start refused twice as agent_pane_busy: rc 1, two agent starts, no not-found retry line" "1|2|no" \
  "${rc}|${starts}|$(grep -q 'herdr found no agent' <<< "${out}" && echo yes || echo no)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
