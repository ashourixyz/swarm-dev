#!/usr/bin/env bash
# wait_lead_outage_test.sh — an agent whose turn ended on a network error (ENOTFOUND, prompt_lines'
# outage kind): wait --lead resumes it once the network answers, once per stop, and not while it does
# not; and a resume tell goes to it at once, with herdr still showing it working, once the network answers.
# The network is a stub: ANTHROPIC_BASE_URL names a port on 127.0.0.1 that a listener holds (up) or that
# nothing holds (down). gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""; npid=""
trap 'stop; fix_stop; [[ -z "${npid}" ]] || kill "${npid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"

# The stub network's port: one the kernel gave a socket, closed again, so nothing holds it until net_up.
PORT="$(python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
export ANTHROPIC_BASE_URL="http://127.0.0.1:${PORT}"
# A provider or proxy in the shell would be dialled in the stub's place.
unset CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY HTTPS_PROXY https_proxy HTTP_PROXY http_proxy
# net_up — a listener on PORT: the network answers. The kernel takes each connection; none is read.
net_up() {
  python3 -I -c 'import socket, sys, time
s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", int(sys.argv[1]))); s.listen(16); print("up", flush=True); time.sleep(600)' "${PORT}" > "${ROOT}/net.out" 2>&1 &
  npid=$!
  for ((i = 0; i < 100; i++)); do grep -qx up "${ROOT}/net.out" 2>/dev/null && return 0; sleep 0.1; done
  echo "the stub network did not start" >&2; return 1
}
# net_down — stop the listener: the network does not answer.
net_down() { [[ -z "${npid}" ]] || { kill "${npid}" 2>/dev/null || true; wait "${npid}" 2>/dev/null || true; }; npid=""; }

# The agent: a name of this run's own, since resend_busy reads the whole machine's ps.
OA="wlo$$"
OUTAGE_LIST="{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"agent_status\":\"working\",\"pane_id\":\"w:c\"},{\"name\":\"${OA}\",\"agent_status\":\"idle\",\"pane_id\":\"w:p9\"}]}}"
OUTAGE_LINE="prompt: ${OA} (outage), exit: none, wait --lead resumed it (swarm.sh tell ${OA} resume <file>)"
DOWN_LINE="prompt: ${OA} (api-error), exit: herdr agent read ${OA}, then tell the user what it shows"
# outage_pane — the pane on the stop four agents sat on through the 2026-12-08 outage.
outage_pane() {
  printf '%s\n' '⏺ Earlier output.' '❯ Read the brief and follow it.' '⏺ Running the tests.' \
    "⏺ API Error: Can't reach the API server (ENOTFOUND)" '' '────────' '❯ ' '────────' > "${FX}/pane.w:p9"
}
# resumes — the tell:resume lines for the agent and the agent prompts herdr took, once the last resume
# wait --lead started has ended (30 s at most).
resumes() {
  local pid i
  read -r pid _ 2>/dev/null < "${P}/.swarm/lead/resume/${OA}.pid" || pid=""
  for ((i = 0; i < 300; i++)); do if [[ -z "${pid}" ]] || ! ps -p "${pid}" > /dev/null 2>&1; then break; fi; sleep 0.1; done
  echo "$(grep -c "^tell:resume ${OA}" <<< "$(events)" || true)|$(grep -c '^agent prompt w:p9' "${ROOT}/herdr.log" 2>/dev/null || true)"
}

# --- wait --lead: no resume while the network is down, one once it answers.
fresh "merge = human"
echo "w:p9 ${OA}" > "${P}/.swarm/state/${OA}"; echo "${OUTAGE_LIST}" > "${FX}/agents"; outage_pane
lead 0
check "outage: with the network down, the lead gets the api-error line" grep -qxF "${DOWN_LINE}" <<< "$(out)"
check "outage: and no resume goes" test "$(resumes)" == "0|0"
again; lead 0
check "outage: nor on the next poll while it stays down" test "$(resumes)" == "0|0"
net_up; again; lead 0
check "outage: once the network answers, the lead gets the resumed line" grep -qxF "${OUTAGE_LINE}" <<< "$(out)"
check "outage: and one resume tell, which reached its pane" test "$(resumes)" == "1|1"
check "outage: the tell says the turn ended on a network error" grep -qF "ended on a network error" "${P}/.swarm/lead/resume/${OA}.md"
again; lead 0
check "outage: the next poll, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
check "outage: and prints no new line" test -z "$(out)"

# --- tell: a resume goes at once while herdr still shows the agent working, once the network answers.
tell_resume() {
  echo "Carry on." > "${ROOT}/resume.md"
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me \
    bash "${SWARM}" tell "${OA}" resume "${ROOT}/resume.md" 2>&1) || true
}
echo "${OUTAGE_LIST/\"idle\"/\"working\"}" > "${FX}/agents"
check "tell: a resume to an agent herdr shows working, on the network error stop, goes at once" \
  test "$(tell_resume)" == "told ${OA}"
net_down
check "tell: while the network is down, it is queued as busy" \
  grep -qF "queued: ${OA} (busy)" <<< "$(tell_resume)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all passed"
