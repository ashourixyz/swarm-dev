# shellcheck shell=bash
# diff_fixtures_longest.sh — tests/diff_run.sh's fixtures for longest_child (bin/lib/agents.sh), the
# `; longest-running: ...` end of wait --stall's stalled line. Each wait fixture runs
# `swarm.sh wait --stall s-hung 3000` on a builder with no sign of life for 46 minutes, over a stub ps
# that prints a fixed process tree and a herdr stub whose process info names the pane's shell. So the
# line a base names through bin/lib/longest_child.py is compared with the one a head names through the
# binary's _longest-child entry, and so is the incident line wait logs in events.tsv. The pid in each
# is masked as <pid> by the run; the program names and minutes are compared as they are. Each makes
# herdr's process-info call, so FX_CALLS names it. fx_longest_child_body runs the entry alone, for
# tests/nopy_test.sh. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LONGEST_SNAP: how a Bash tool shell's command line starts.
LONGEST_SNAP='/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh 2>/dev/null || true && eval'
# LONGEST_SESSION: the builder's session id, in agents.tsv, claude agents --json and its log's name.
LONGEST_SESSION=sess-hung

# longest_ago <seconds> — the time that many seconds ago, as an ISO stamp with milliseconds.
longest_ago() {
  python3 -I -c 'import time, sys; t = time.time() - int(sys.argv[1]); print(time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(t)) + ".000Z")' "$1"
}

# longest_tree [line]... — ps's tree: the pane's shell (100), the agent (200), an MCP server, its
# worker and caffeinate, then the lines given.
longest_tree() {
  printf '%s\n' '  100     1  02:00:00 -zsh' "  200   100  02:00:00 claude --session-id ${LONGEST_SESSION}" \
    '  250   200  01:59:30 node mcp-server.js' '  260   250  01:50:00 node worker.js' '  270   200     02:00 caffeinate -i -t 300' \
    "$@" > "${ROOT}/ps.tree"
}

# longest_hung — longest_tree with two Bash tool shells: 330, a run_in_background server started 90
# minutes ago, and the newer 300, the foreground call, whose make lint (given a token) runs
# scripts/lint.sh, which runs the hung sleep (400). make lint is no test run, so the builder can stall.
longest_hung() {
  longest_tree "  300   200     45:03 ${LONGEST_SNAP} 'make lint GH_TOKEN=SEKRIT'" '  310   300     45:02 make lint GH_TOKEN=SEKRIT' \
    '  320   310     45:01 bash scripts/lint.sh' '  400   320     45:00 sleep 2700' \
    "  330   200  01:30:00 ${LONGEST_SNAP} 'node server.js'" '  331   330  01:29:59 node server.js'
}

# longest_project <seconds> — the project, its builder s-hung in pane w:7 whose story started 2 hours
# ago, its session log's last own work (a Bash tool call) <seconds> ago, the stubs, and the command.
# The seconds are 10 past a whole minute, so the stalled line's minutes hold while the run starts.
# The tree's binary is built here, where a git checkout builds it, so the wait does not.
longest_project() {
  P="${ROOT}/proj"
  local projects="${ROOT}/claude-config/projects/p" stubs="${ROOT}/stub-bin"
  mkdir -p "${P}/.swarm/state" "${P}/docs/stories" "${projects}" "${stubs}"
  git -C "${P}" init -q
  touch "${P}/docs/stories/README.md"
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# s-hung\n' > "${P}/docs/stories/s-hung.md"
  printf 'w:7 s-hung\n' > "${P}/.swarm/state/s-hung"
  printf '2026-10-22\tcode\ts-hung\tclaude\topus\thigh\t%s\n' "${LONGEST_SESSION}" > "${P}/.swarm/agents.tsv"
  printf '%sZ\tstory\ts-hung\tw:me\tok\n' "$(longest_ago 7200 | cut -c1-19)" > "${P}/.swarm/events.tsv"
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}\n' \
    "$(longest_ago "$1")" > "${projects}/${LONGEST_SESSION}.jsonl"
  printf '[{"sessionId":"%s","status":"busy"}]' "${LONGEST_SESSION}" > "${ROOT}/agents.json"
  longest_stubs "${stubs}"
  # shellcheck disable=SC2016 # the inner bash expands $1
  ! tree_runs "${TREE}" _longest-child \
    || bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${stubs}:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_STALL_POLL_MS=1000
    "SWARM_WAIT_STARTED=$(( $(date +%s) - 7200 ))" "CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects"
    "CLAUDE_STUB_AGENTS=${ROOT}/agents.json" "PS_TREE=${ROOT}/ps.tree")
  longest_wait_script
  FX_CMD=(bash "${ROOT}/wait.sh" "${TREE}/bin/swarm.sh")
  FX_CALLS=("herdr pane process-info")
}

# longest_wait_script — write ${ROOT}/wait.sh <swarm.sh>: run `<swarm.sh> wait --stall s-hung 3000` in
# the cwd and exit as it did, its stdout and stderr passed through. The epoch second that pane_check
# writes after the pane's checksum in .swarm/panes/s-hung, which differs between two runs, becomes
# <epoch>.
longest_wait_script() {
  cat > "${ROOT}/wait.sh" <<'WAIT'
#!/usr/bin/env bash
rc=0
bash "$1" wait --stall s-hung 3000 || rc=$?
[[ ! -f .swarm/panes/s-hung ]] || perl -pi -e 's/\t\d+\t/\t<epoch>\t/' .swarm/panes/s-hung
exit "${rc}"
WAIT
}

# longest_stubs <dir> — a ps that prints ${PS_TREE} for the tree read and each line's pid and first
# word for the name read, and nothing at all with PS_FAIL set; a claude whose agents --json prints
# ${CLAUDE_STUB_AGENTS}; and herdr's stub, whose process-info names shell 100 for pane w:7 and prints
# nothing with ${ROOT}/no-info there.
longest_stubs() {
  cat > "$1/ps" <<'STUB'
#!/bin/sh
[ -z "${PS_FAIL:-}" ] || exit 1
case "$*" in
  *comm=*) while read -r pid _ _ word _; do echo "${pid} ${word}"; done < "${PS_TREE}" ;;
  *) cat "${PS_TREE}" ;;
esac
STUB
  cat > "$1/claude" <<'STUB'
#!/bin/sh
case "$*" in
  "agents --json") cat "${CLAUDE_STUB_AGENTS}" ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
STUB
  cat > "${ROOT}/herdr-stub" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") echo '{"result":{"agents":[{"name":"s-hung","agent_status":"working","pane_id":"w:7"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:7"}]}}' ;;
  "pane process-info") [ -e "${ROOT}/no-info" ] && exit 0
    [ "\$4" = w:7 ] && echo '{"result":{"process_info":{"pane_id":"w:7","shell_pid":100}}}' ;;
  "agent read") echo '⏺ Running the lint.' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "$1/ps" "$1/claude" "${ROOT}/herdr-stub"
}

# Its last own work 46 minutes ago, a moment before the foreground shell started: the hung sleep under
# make lint and lint.sh is named, by program name and never by argument.
fx_longest_child() { longest_project 2770; longest_hung; }

# Its last own work 40 minutes ago, after every tool shell started: the builder is hung outside Bash,
# and the old background server is not named.
fx_longest_child_background() { longest_project 2410; longest_hung; }

# No tool shell under the pane, only caffeinate and the MCP servers: none named, and why.
fx_longest_child_no_tool() { longest_project 2770; longest_tree; }

# herdr's process info printing nothing: none named, and why.
fx_longest_child_no_info() { longest_project 2770; longest_hung; : > "${ROOT}/no-info"; }

# ps failing: none named, and why.
fx_longest_child_no_ps() { longest_project 2770; longest_hung; FX_ENV+=(PS_FAIL=1); }

# For tests/nopy_test.sh: `swarm.sh _longest-child` alone, on a stub ps with a hung sleep under make
# test under the tool shell. Its stdout, stderr and exit are dropped, and a tree with no
# bin/ported/_longest-child runs nothing, so both trees match; nopy_test.sh checks it starts no
# python3.
fx_longest_child_body() {
  diff_empty_project
  mkdir -p "${ROOT}/stub-bin"
  longest_stubs "${ROOT}/stub-bin"
  longest_tree "  300   200     45:03 ${LONGEST_SNAP} 'make test'" '  310   300     45:02 make test' \
    '  320   310     45:01 bash scripts/test.sh' '  400   320     45:00 sleep 2700'
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" "PS_TREE=${ROOT}/ps.tree")
  if tree_runs "${TREE}" _longest-child; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
    # shellcheck disable=SC2016 # the inner bash expands $1 and $2
    FX_CMD=(bash -c 'bash "$1/bin/swarm.sh" _longest-child "$2" "" > /dev/null 2>&1; exit 0' _ "${TREE}" \
      '{"result":{"process_info":{"pane_id":"w:7","shell_pid":100}}}')
  else
    FX_CMD=(true)
  fi
}
