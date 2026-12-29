# shellcheck shell=bash
# diff_fixtures_session_state.sh — tests/diff_run.sh's fixtures for session_state and recorded_session
# (bin/lib/agents.sh): the state Claude Code's `claude agents --json` gives an agent's session, as
# swarm.sh close and swarm.sh tell read it. A tree with the binary's _session-state and _session-id
# entries (their markers under bin/ported/) reads it through the binary; an older tree through its
# inline Python. Each fixture runs on diff_fixtures_cmds.sh's empty project, with one agent in pane
# w:1, a herdr stub (FX_HERDR) that lists it, and a claude stub first on PATH that prints the
# listing the fixture wrote, or fails when it wrote none. close reads the state of a conductor
# (conduct-e, no story of that name), whose refusal names it; tell reads a builder's, story-a's.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SESSION_ID: the session agents.tsv records for the agent.
SESSION_ID=aaaaaaaa-1111-2222-3333-444444444444
# SESSION_WHY: a waitingFor longer than WHY_MAX (60 characters), so the state cuts it.
SESSION_WHY='Do you want to allow   this command to run: make test TESTS=tests/a_test.sh JOBS=4 in the worktree?'

# session_project <name> <kind> <session> <herdr status> — the empty project, its agent <name> of
# <kind> (claude or codex) with <session> in pane w:1, in tab t1, and the herdr and claude stubs. herdr
# lists the agent with <herdr status> (none when it is empty), answers its pane read with a box holding
# a question, and takes a pane or tab close as closing the agent's pane. claude prints ${ROOT}/listing.json, which session_listing writes; with none it fails.
session_project() {
  diff_empty_project
  local p="${ROOT}/proj"
  mkdir -p "${p}/.swarm/state" "${ROOT}/stub-bin"
  printf 'w:1 %s\n' "$1" > "${p}/.swarm/state/tab"
  printf '2026-12-01\t%s\t%s\t%s\topus\thigh\t%s\n' "${1%%-*}" "$1" "$2" "$3" > "${p}/.swarm/agents.tsv"
  local st=""
  [[ -z "$4" ]] || st=",\"agent_status\":\"$4\""
  printf '{"result":{"agents":[{"name":"%s","pane_id":"w:1"%s}]}}\n' "$1" "${st}" > "${ROOT}/agents.json"
  printf '{"result":{"panes":[{"pane_id":"w:1","tab_id":"t1"}]}}\n' > "${ROOT}/panes.json"
  printf '╭───╮\n│ Do you want to proceed? │\n│ ❯ 1. Yes │\n╰───╯\n' > "${ROOT}/screen.txt"
  cat > "${ROOT}/herdr-stub" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") cat "${ROOT}/agents.json" ;;
  "pane list") cat "${ROOT}/panes.json" ;;
  "agent read") cat "${ROOT}/screen.txt" ;;
  "tab list") echo '{"result":{"tabs":[{"tab_id":"t1","label":"tab"}]}}' ;;
  "pane close"|"tab close") echo '{"result":{"agents":[]}}' > "${ROOT}/agents.json"
    echo '{"result":{"panes":[]}}' > "${ROOT}/panes.json" ;;
  *) exit 0 ;;
esac
STUB
  cat > "${ROOT}/stub-bin/claude" <<STUB
#!/bin/sh
[ "\$*" = "agents --json" ] && [ -f "${ROOT}/listing.json" ] && exec cat "${ROOT}/listing.json"
echo "claude stub: no listing" >&2
exit 1
STUB
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/stub-bin/claude"
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CALLS=("herdr agent list")
}

# session_listing <status> [waitingFor] — Claude Code's list, with the agent's session in <status>.
session_listing() {
  local why=""
  [[ -z "${2:-}" ]] || why=",\"waitingFor\":\"$2\""
  printf '[{"sessionId":"%s","pid":1,"status":"%s"%s}]\n' "${SESSION_ID}" "$1" "${why}" > "${ROOT}/listing.json"
}

# session_close — the command: swarm.sh close conduct-e.
session_close() { FX_CMD=(bash "${TREE}/bin/swarm.sh" close conduct-e); }

# session_tell — the command: swarm.sh tell story-a nudge <file>.
session_tell() {
  printf 'keep going\n' > "${ROOT}/nudge.md"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tell story-a nudge "${ROOT}/nudge.md")
}

# A busy conductor: the close is refused, as it is working.
fx_session_state_busy() { session_project conduct-e claude "${SESSION_ID}" working; session_listing busy; session_close; }
# An idle conductor: the close goes on and closes its tab.
fx_session_state_idle() { session_project conduct-e claude "${SESSION_ID}" idle; session_listing idle; session_close; }
# A conductor waiting on a question longer than WHY_MAX: the refusal names it, on one line and cut.
fx_session_state_waiting() {
  session_project conduct-e claude "${SESSION_ID}" blocked
  session_listing waiting "${SESSION_WHY}"
  session_close
}
# A codex builder that herdr lists with no status: herdr answers for it (herdr:unknown), so the tell is
# refused as herdr's, not Claude Code's.
fx_session_state_codex() { session_project story-a codex - ""; session_listing busy; session_tell; }
# Claude Code's list fails: the state is unknown, and the tell is refused.
fx_session_state_unknown() { session_project story-a claude "${SESSION_ID}" working; session_tell; }
# A session the list no longer holds: gone, and the tell is refused for good.
fx_session_state_gone() {
  session_project story-a claude "${SESSION_ID}" idle
  printf '[]\n' > "${ROOT}/listing.json"
  session_tell
}

# session_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's.
# shellcheck disable=SC2016 # the inner bash expands $1
session_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# session_body <entry> <arg>... — for tests/nopy_list.txt: on a tree with the entry's marker, run
# swarm.sh <entry> <arg>... with its stdout, stderr and exit status dropped, so the line checks only
# what it starts; on a tree with none, run nothing, so the two trees match.
session_body() {
  local entry="$1"; shift
  if tree_runs "${TREE}" "${entry}"; then
    session_bin > /dev/null 2>&1 || true
    FX_CMD=(bash -c '"$@" > /dev/null 2>&1; exit 0' _ bash "${TREE}/bin/swarm.sh" "${entry}" "$@")
  else
    FX_CMD=(true)
  fi
  FX_CALLS=()
}

# _session-state on a waiting session's listing on stdin.
fx_session_state_body() {
  session_project conduct-e claude "${SESSION_ID}" blocked
  session_listing waiting "${SESSION_WHY}"
  FX_STDIN="${ROOT}/listing.json"
  session_body _session-state "${ROOT}/proj/.swarm/agents.tsv" conduct-e ok
}

# _session-id on a two-line agents.tsv: the agent's older line, then its newer one.
fx_session_id_body() {
  session_project conduct-e claude "${SESSION_ID}" idle
  printf '2026-12-02\tconduct\tconduct-e\tclaude\topus\thigh\tbbbbbbbb-1111-2222-3333-444444444444\n' >> "${ROOT}/proj/.swarm/agents.tsv"
  session_body _session-id "${ROOT}/proj/.swarm/agents.tsv" conduct-e
}
