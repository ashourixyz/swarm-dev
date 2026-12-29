# shellcheck shell=bash
# diff_fixtures_herdr_events.sh — tests/diff_run.sh's fixtures for herdr_events (bin/lib/agents.sh), the
# wait on herdr's event stream for an agent with no Claude session. Each runs `swarm.sh wait cx <ms>` in
# a project whose agent cx works in pane w:7, with HERDR_SOCKET_PATH naming a socket server the
# command's own wrapper starts first, by python3's absolute path. A base tree runs bin/lib/herdr_events.py;
# a head tree with the binary's _herdr-events entry (its marker under bin/ported/) runs that. A herdr stub
# answers the CLI: cx in w:7, working, in herdr's agent list, and idle to herdr agent wait (the poll). The
# poll's --timeout is what the stream left of the step, a number no two runs share, so the wrapper puts
# a herdr of its own first on PATH that writes it as <ms> and runs the shim. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# he_server <file> — write the fake herdr socket, newline-delimited JSON, to <file>. Its arguments are
# <socket> <mode>. agent.get says cx works, or, once a settle event went out, what the event said.
# events.subscribe is acknowledged, then a moment later gets another pane's event and then the mode's:
# idle (cx's pane.agent_status_changed to idle), closed (cx's pane_closed, the lifecycle envelope) or
# blocked (agent.get blocked from the start, so no event is needed). Mode close accepts each connection
# and closes it unread. Mode busy sends another pane's close events with no pause until the client hangs
# up, so every read of the stream has a line at once.
he_server() {
  cat > "$1" <<'EOF'
import json, socket, socketserver, sys, time
path, mode = sys.argv[1], sys.argv[2]
agent = {"status": "blocked" if mode == "blocked" else "working"}
class H(socketserver.StreamRequestHandler):
    def handle(self):
        if mode == "close":
            return
        req = json.loads(self.rfile.readline())
        out = lambda o: (self.wfile.write((json.dumps(o) + "\n").encode()), self.wfile.flush())
        if req["method"] == "agent.get":
            out({"id": req["id"], "result": {"agent": {"pane_id": "w:7", "agent_status": agent["status"]}}})
            return
        out({"id": req["id"], "result": {"type": "subscription_started"}})
        if mode == "busy":
            self.connection.setsockopt(socket.SOL_SOCKET, socket.SO_SNDBUF, 4 << 20)
            block = (json.dumps({"event": "pane_closed", "data": {"type": "pane_closed", "pane_id": "w:8", "workspace_id": "w"}}) + "\n") * 1000
            while True:
                self.wfile.write(block.encode()); self.wfile.flush()
        time.sleep(0.3)
        out({"event": "pane.agent_status_changed", "data": {"pane_id": "w:8", "workspace_id": "w", "agent_status": "idle"}})
        if mode == "idle":
            agent["status"] = "idle"
            out({"event": "pane.agent_status_changed", "data": {"pane_id": "w:7", "workspace_id": "w", "agent_status": "idle"}})
        elif mode == "closed":
            out({"event": "pane_closed", "data": {"type": "pane_closed", "pane_id": "w:7", "workspace_id": "w"}})
        time.sleep(30)
socketserver.ThreadingUnixStreamServer.daemon_threads = True
socketserver.ThreadingUnixStreamServer.handle_error = lambda *a: None   # a client that hung up first
socketserver.ThreadingUnixStreamServer(path, H).serve_forever()
EOF
}

# he_wrapper <file> — write the command's wrapper to <file>. Its arguments are <python3> <server> <mode>
# and then the command. It starts the server in <mode> on a socket in a short folder of its own under
# /tmp (a Unix socket path has a short limit, 104 bytes on macOS), waits for the socket, runs the command
# with HERDR_SOCKET_PATH naming it and the --timeout normalizer first on PATH, then stops the server by
# its pid, removes the folder and exits with the command's code.
he_wrapper() {
  cat > "$1" <<'EOF'
#!/usr/bin/env bash
py="$1" server="$2" mode="$3"; shift 3
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
dir="$(mktemp -d /tmp/swarm-hev.XXXXXX)" || exit 1
"${py}" "${server}" "${dir}/h.sock" "${mode}" & pid=$!
for ((i = 0; i < 100; i++)); do [[ -S "${dir}/h.sock" ]] && break; sleep 0.05; done
rc=0; HERDR_SOCKET_PATH="${dir}/h.sock" PATH="${here}/norm:${PATH}" "$@" || rc=$?
kill "${pid}" 2>/dev/null; wait "${pid}" 2>/dev/null
rm -rf "${dir}"
exit "${rc}"
EOF
  mkdir -p "${ROOT}/norm"
  cat > "${ROOT}/norm/herdr" <<'EOF'
#!/usr/bin/env bash
# The poll's --timeout, the milliseconds the stream left, becomes <ms>; every other argument stays.
# Then the diff run's herdr shim, which HERDR_BIN_PATH names, logs the call and runs the stub.
args=(); ms=""
for a in "$@"; do
  if [[ "${ms}" == next && "${a}" =~ ^[0-9]+$ ]]; then args+=("<ms>"); else args+=("${a}"); fi
  ms=""; [[ "${a}" != --timeout ]] || ms=next
done
exec "${HERDR_BIN_PATH:?the diff run names its herdr shim}" "${args[@]}"
EOF
  chmod +x "${ROOT}/norm/herdr"
}

# he_project — the project at ${ROOT}/proj with agent cx in pane w:7 and no session recorded, the herdr
# and claude stubs, the server and the wrapper, and the command's cwd there. The tree's binary is built
# here, where a git checkout builds it, so the command does not spend its time on the build.
he_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  echo "w:7 cx" > "${P}/.swarm/state/wait-cx"
  # Its own claude stub, as tests/diff_run_test.sh runs the fixtures on a copy without
  # tests/claude_stub.sh: `agents --json` lists no session, and any other call fails.
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\necho "[]"\n' > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/bin/claude"
  cat > "${ROOT}/herdr-stub" <<'EOF'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"cx","agent_status":"working","pane_id":"w:7"}]}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent read") ;;
  *) echo '{"result":{}}' ;;
esac
EOF
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
  he_server "${ROOT}/server.py"
  he_wrapper "${ROOT}/run.sh"
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
}

# he_wait <mode> <ms> — `swarm.sh wait cx <ms>` on the server in <mode>.
he_wait() {
  he_project
  FX_CMD=(bash "${ROOT}/run.sh" "$(command -v python3)" "${ROOT}/server.py" "$1" bash "${TREE}/bin/swarm.sh" wait cx "$2")
}

# cx's idle event, which agent.get confirms: wait returns idle at once, with no poll.
fx_herdr_events_idle() { he_wait idle 20000; FX_CALLS=(); }
# cx's pane closes: wait returns gone at once, with no poll.
fx_herdr_events_closed() { he_wait closed 20000; FX_CALLS=(); }
# herdr closes each connection unread: the stream fails, and wait polls herdr agent wait for what is left.
fx_herdr_events_close() { he_wait close 20000; FX_CALLS=("herdr agent wait"); }
# Another pane's events keep the stream busy to the timeout: wait times out, with no poll.
fx_herdr_events_busy() { he_wait busy 1500; FX_CALLS=(); }

# For tests/nopy_list.txt: `swarm.sh _herdr-events` on a server that reports cx blocked, which the
# wrapper starts by python3's absolute path, out of nopy's reach, with stdout, stderr and the exit status
# dropped. A tree with no bin/ported/_herdr-events runs nothing, so both trees match; tests/nopy_test.sh
# reads that the entry starts no python3.
fx_herdr_events_body() {
  he_project
  if tree_runs "${TREE}" _herdr-events; then
    # shellcheck disable=SC2016 # the inner bash's own $1 and HERDR_SOCKET_PATH
    FX_CMD=(bash "${ROOT}/run.sh" "$(command -v python3)" "${ROOT}/server.py" blocked
      bash -c 'bash "$1" _herdr-events "${HERDR_SOCKET_PATH}" w:7 20000 > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh")
  else
    FX_CMD=(true)
  fi
}
