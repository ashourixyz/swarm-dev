#!/usr/bin/env bash
# wait_poll_loop_test.sh — wait --stall on a working builder, with herdr's event stream on a socket,
# starts a fixed number of processes however many slices it waits through: the binary's _poll-loop
# runs every quiet slice in one process. Every program the wait could start from PATH is a wrapper
# that logs its start, and so is the swarm binary (SWARMDEV_BIN). A stub herdr CLI and claude, a fake
# herdr socket and Claude Code's session file make the builder busy and working throughout.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# A Unix socket's path has a short limit (104 bytes on macOS), so the socket gets a short folder of its own.
SOCK_DIR="$(mktemp -d /tmp/wpl.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'stop_test_group; rm -rf "${ROOT}" "${SOCK_DIR}"' EXIT
fails=0
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

P="${ROOT}/proj"
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp"
mkdir -p "${P}/docs/stories" "${P}/.swarm/state" "${CLAUDE_CONFIG_DIR}/sessions" "${CLAUDE_PROJECTS_DIR}/p" "${TMPDIR}" \
  "${ROOT}/stub" "${ROOT}/count"
git -C "${P}" init -q
touch "${P}/docs/stories/README.md"
printf -- '---\nstatus: ready\nkind: code\n---\n\n# s-poll\n' > "${P}/docs/stories/s-poll.md"
printf 'w1:p9 s-poll\n' > "${P}/.swarm/state/s-poll"
printf '%s\tcode\ts-poll\tclaude\topus\thigh\tsess-poll\n' "$(date +%F)" > "${P}/.swarm/agents.tsv"
: > "${P}/.swarm/events.tsv"
echo '{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"role":"assistant","content":"working"}}' \
  > "${CLAUDE_PROJECTS_DIR}/p/sess-poll.jsonl"
# Claude Code's list and its session file both say busy; the file's process is this test's, which runs.
printf '[{"sessionId":"sess-poll","status":"busy"}]' > "${ROOT}/claude.json"
printf '{"pid":%d,"sessionId":"sess-poll","status":"busy","kind":"interactive"}\n' "$$" > "${CLAUDE_CONFIG_DIR}/sessions/$$.json"

LOG="${ROOT}/starts.log"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/stub/claude-real"
printf '#!/bin/sh\necho claude >> "%s"\nexec "%s" "$@"\n' "${LOG}" "${ROOT}/stub/claude-real" > "${ROOT}/stub/claude"
# herdr's CLI: s-poll works in pane w1:p9 on a working screen. agent wait, which only a wait with no
# stream runs, sleeps out its timeout.
cat > "${ROOT}/stub/herdr" <<STUB
#!/bin/sh
echo "herdr \$1 \$2" >> "${LOG}"
STUB
cat >> "${ROOT}/stub/herdr" <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"s-poll","agent_status":"working","pane_id":"w1:p9"}]}}' ;;
  "agent read") echo 'working' ;;
  "agent wait") sleep "$(awk -v ms="$5" 'BEGIN { printf "%.3f", ms / 1000 }')"
    echo '{"error":{"code":"timeout","message":"timed out waiting for agent status"}}' >&2; exit 1 ;;
  *) exit 1 ;;
esac
STUB
chmod +x "${ROOT}/stub/claude" "${ROOT}/stub/claude-real" "${ROOT}/stub/herdr"

# Each program the wait could start from PATH: a wrapper that logs its name, then runs the real one.
for prog in python3 python sleep date git gh ps mktemp cat rm awk perl find cksum tr head tail sed cut grep mv \
  mkdir basename dirname wc sort uniq env touch ls stat jq printf timeout kill tee xargs; do
  real="$(command -v "${prog}" 2>/dev/null)" || continue
  [[ "${real}" == /* ]] || continue
  printf '#!/bin/sh\necho %s >> "%s"\nexec "%s" "$@"\n' "${prog}" "${LOG}" "${real}" > "${ROOT}/count/${prog}"
  chmod +x "${ROOT}/count/${prog}"
done
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL make test builds the binary into SWARMDEV_BIN"; exit 1; }
# shellcheck disable=SC2016 # $1 and $@ are the wrapper's own, expanded when it runs
printf '#!/bin/sh\necho "swarm $1" >> "%s"\nexec "%s" "$@"\n' "${LOG}" "${SWARMDEV_BIN}" > "${ROOT}/count/swarm"
chmod +x "${ROOT}/count/swarm"

# herdr's socket: every subscription acked and held open, agent.get says working, agent.read gives a
# working screen. It logs each request's method.
cat > "${ROOT}/server.py" <<'PY'
import json, socketserver, sys, threading, time
path, log = sys.argv[1], sys.argv[2]
flip = int(sys.argv[3]) if len(sys.argv) > 3 else 0   # from the flip-th agent.get on, the pane holds another name
blink = len(sys.argv) > 4   # the 2nd and 3rd agent.read show another screen, then the first comes back
gets, reads, lock = 0, 0, threading.Lock()
class H(socketserver.StreamRequestHandler):
    def handle(self):
        global gets, reads
        line = self.rfile.readline()
        if not line:
            return
        req = json.loads(line)
        m = req.get("method")
        with open(log, "a") as f:
            f.write(f"{m}\n")
        if m == "events.subscribe":
            out = {"id": req["id"], "result": {"type": "subscription_started"}}
        elif m == "agent.get":
            with lock:
                gets += 1
                renamed = flip and gets >= flip
                if renamed and gets == flip:
                    with open(log, "a") as f:
                        f.write(f"flip {int(time.time())}\n")
            name = "someone-else" if renamed else "s-poll"
            out = {"id": req["id"], "result": {"agent": {"pane_id": "w1:p9", "name": name, "agent_status": "working"}}}
        elif m == "agent.read":
            with lock:
                reads += 1
                other = blink and reads in (2, 3)
            text = "other\n" if other else "working\n"
            out = {"id": req["id"], "result": {"type": "agent_read", "read": {"pane_id": "w1:p9", "text": text}}}
        else:
            out = {"id": req["id"], "error": {"code": "unknown_method"}}
        self.wfile.write((json.dumps(out) + "\n").encode())
        self.wfile.flush()
        self.rfile.readline()   # held open until the client hangs up
socketserver.ThreadingUnixStreamServer.daemon_threads = True
socketserver.ThreadingUnixStreamServer.handle_error = lambda *a: None
socketserver.ThreadingUnixStreamServer(path, H).serve_forever()
PY
SOCK="${SOCK_DIR}/h.sock"
python3 "${ROOT}/server.py" "${SOCK}" "${ROOT}/socket.log" &
for _ in $(seq 100); do [[ -S "${SOCK}" ]] && break; sleep 0.1; done
check "the fake herdr socket is up" test -S "${SOCK}"

SLICE_MS=100
# waitfor <slices> [<socket>] — wait --stall on s-poll for that many slices, with herdr's socket at
# <socket> (default the fake one); print "<exit>:<output>" and keep the starts it logged in starts.<slices>.
# Each wait starts the pane's clock afresh, as one on a new builder does, unless KEEP_PANE is set.
waitfor() {
  local rc=0 out
  : > "${LOG}"; : > "${ROOT}/socket.log"
  [[ -n "${KEEP_PANE:-}" ]] || rm -rf "${P}/.swarm/panes"
  out="$(cd "${P}" || exit 1; HERDR_ENV=1 HERDR_SOCKET_PATH="${2:-${SOCK}}" SWARM_STALL_POLL_MS="${SLICE_MS}" \
    CLAUDE_STUB_AGENTS="${ROOT}/claude.json" SWARMDEV_BIN="${ROOT}/count/swarm" PATH="${ROOT}/stub:${ROOT}/count:${PATH}" \
    bash "${SWARM}" wait --stall s-poll $(($1 * SLICE_MS)) 2>&1)" || rc=$?
  cp "${LOG}" "${ROOT}/starts.$1"; cp "${ROOT}/socket.log" "${ROOT}/socket.$1"
  echo "${rc}:${out}"
}

# The waits are longer than their polls: a slow machine spends seconds starting the wait, and the
# slices start once it has. The subscription counts say how many polls each ran. When the short wait
# polled under 10 times, the machine took most of it to start, and the pair runs again, three times
# as long.
for SHORT in 80 240; do
  LONG=$((SHORT * 2))
  short="$(waitfor "${SHORT}")"
  long="$(waitfor "${LONG}")"
  s1="$(grep -c '^events.subscribe$' "${ROOT}/socket.${SHORT}" || true)"; s2="$(grep -c '^events.subscribe$' "${ROOT}/socket.${LONG}" || true)"
  [[ "${s1}" -lt 10 ]] || break
  echo "the short wait polled ${s1} times in ${SHORT} slices: again, three times as long"
done
check "a short wait on a working builder times out busy" test "${short}" == "1:busy"
check "a long wait on a working builder times out busy" test "${long}" == "1:busy"
# The slices ran on the socket: one subscription each (the first and the last may be cut short).
check "the long wait polled herdr's stream 30 times or more past the short one" test "${s2}" -ge $((s1 + 30))
n_short="$(wc -l < "${ROOT}/starts.${SHORT}" | tr -d ' ')"; n_long="$(wc -l < "${ROOT}/starts.${LONG}" | tr -d ' ')"
echo "process starts: ${n_short} over ${s1} polls, ${n_long} over ${s2}"
[[ "${n_short}" -eq "${n_long}" ]] || diff <(sort "${ROOT}/starts.${SHORT}" | uniq -c) <(sort "${ROOT}/starts.${LONG}" | uniq -c) || true
# If someone put a fork back in a quiet slice (herdr's CLI, claude, python3's now_ms, sleep, the binary
# per pass), the long wait starts 30 or more processes more than the short one, and this goes red.
check "30 or more polls more start no more processes" test "${n_short}" -eq "${n_long}"
check "the wait never ran herdr agent wait" test "$(grep -c '^herdr agent wait$' "${ROOT}/starts.${LONG}" || true)" -eq 0
# With no socket, the wait is as it was: herdr agent wait is its wake-up.
none="$(waitfor 30 "${SOCK_DIR}/none.sock")"
check "with no socket, the wait still times out busy" test "${none}" == "1:busy"
echo "with no socket: $(wc -l < "${ROOT}/starts.30" | tr -d ' ') process starts, $(grep -c '^herdr agent wait$' "${ROOT}/starts.30" || true) of them herdr agent wait"
check "with no socket, herdr agent wait is the wake-up" test "$(grep -c '^herdr agent wait$' "${ROOT}/starts.30" || true)" -ge 1

# The pane's clock: pane_check's record holds an older screen, last changed 20 minutes ago, under stall_minutes (30). The loop
# reads the screen from its first slice, and the pane is renamed some 20 slices later, which hands back.
# The screen never changed while the loop read it, so the change pane_check finds is from before its
# first read: pane_check times it from then, not from the hand-back.
FLIP_SOCK="${SOCK_DIR}/f.sock"
python3 "${ROOT}/server.py" "${FLIP_SOCK}" "${ROOT}/socket.log" 40 &
for _ in $(seq 100); do [[ -S "${FLIP_SOCK}" ]] && break; sleep 0.1; done
mkdir -p "${P}/.swarm/panes"
printf '0 0\t%s\t\n' "$(( $(date +%s) - 20 * 60 ))" > "${P}/.swarm/panes/s-poll"
renamed="$(KEEP_PANE=1 waitfor 150 "${FLIP_SOCK}")"
flipped="$(awk '$1 == "flip" { print $2 }' "${ROOT}/socket.150")"
at="$(cut -f2 "${P}/.swarm/panes/s-poll")"
echo "the pane was renamed at ${flipped:-never}; pane_check's record says it changed at ${at}"
check "a renamed pane's wait still times out busy: the herdr list it reads still names s-poll" test "${renamed}" == "1:busy"
# If pane_check took the hand-back's own time, as it did before the loop, the record would say the
# pane changed at or after the rename, and this goes red.
check "pane_check times the change from the loop's first read, before the rename" test -n "${flipped}" -a "${at}" -lt "${flipped:-0}"

# A screen that changes and changes back: pane_check's record holds the screen herdr's CLI shows, last
# changed 20 minutes ago, under stall_minutes (30). The loop sees another screen on its 2nd and 3rd
# reads, then the first again, and the rename hands back. pane_check finds the screen it last saw,
# with the checksum the loop last read, so it takes the loop's clock: the pane last changed during this
# wait, not 20 minutes ago.
BLINK_SOCK="${SOCK_DIR}/b.sock"
python3 "${ROOT}/server.py" "${BLINK_SOCK}" "${ROOT}/socket.log" 40 blink &
for _ in $(seq 100); do [[ -S "${BLINK_SOCK}" ]] && break; sleep 0.1; done
printf '%s\t%s\t\n' "$(printf '%s' working | cksum)" "$(( $(date +%s) - 20 * 60 ))" > "${P}/.swarm/panes/s-poll"
began="$(date +%s)"
blinked="$(KEEP_PANE=1 waitfor 150 "${BLINK_SOCK}")"
at="$(cut -f2 "${P}/.swarm/panes/s-poll")"
echo "the wait began at ${began}; pane_check's record says the pane changed at ${at}; the wait gave: ${blinked}"
check "a pane that changed back: the wait still times out busy" test "${blinked}" == "1:busy"
# If pane_check went by its checksum alone, the record would still say 20 minutes ago, and this goes red.
check "pane_check takes the loop's clock for a screen that changed and came back" test "${at}" -ge "${began}"

# A newer record: while the loop runs, another reader (status) finds the pane changed and writes a
# newer time, here one in 2100. pane_check then finds the loop's screen and takes the newer of the
# two times. If it took the loop's clock over the record, it would put back 20 minutes ago, and
# this goes red.
NEWER=4102444800
NEWER_SOCK="${SOCK_DIR}/n.sock"
python3 "${ROOT}/server.py" "${NEWER_SOCK}" "${ROOT}/socket.log" 40 &
for _ in $(seq 100); do [[ -S "${NEWER_SOCK}" ]] && break; sleep 0.1; done
printf '%s\t%s\t\n' "$(printf '%s' working | cksum)" "$(( $(date +%s) - 20 * 60 ))" > "${P}/.swarm/panes/s-poll"
# The other reader writes once the loop has read the screen three times: its clock is the old record's.
( for _ in $(seq 600); do
    if [[ "$(grep -c '^agent.read$' "${ROOT}/socket.log" 2>/dev/null || true)" -ge 3 ]]; then
      printf '%s\t%s\t\n' "$(printf '%s' working | cksum)" "${NEWER}" > "${P}/.swarm/panes/s-poll"; exit 0
    fi
    sleep 0.1
  done ) &
newer="$(KEEP_PANE=1 waitfor 150 "${NEWER_SOCK}")"
at="$(cut -f2 "${P}/.swarm/panes/s-poll")"
echo "pane_check's record says the pane changed at ${at}; the wait gave: ${newer}"
check "a newer record: the wait still times out busy" test "${newer}" == "1:busy"
check "pane_check keeps a newer time another reader wrote while the loop ran" test "${at}" -eq "${NEWER}"

# An idle builder: wait_agent reads its pane once more after settle, outside it, on the same record.
# If pane_check read settle's pane_seen or pane_sum bare, swarm.sh's set -u would end that wait on an
# unbound variable, and this goes red.
printf '[{"sessionId":"sess-poll","status":"idle"}]' > "${ROOT}/claude.json"
idle="$(KEEP_PANE=1 waitfor 20)"
check "an idle builder's wait reads its pane after settle and returns idle" test "${idle%%:*}:${idle##*[:$'\n']}" == "0:idle"
check "an idle builder's wait names no unbound variable" test "$(grep -c 'unbound variable' <<< "${idle}" || true)" -eq 0

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all checks passed"
