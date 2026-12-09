# shellcheck shell=bash
# diff_fixtures_watch_waiting.sh — tests/diff_run.sh's fixtures for watch's waiting-agents lines
# (watch_prs, bin/lib/merge.sh): `agent(s) waiting: <name> (<why>)` for each agent of this project
# that waits for the user. A tree with the binary's _waiting-agents entry (bin/ported/_waiting-agents)
# reads them through the binary; an older tree through its inline Python. Each fixture runs
# `swarm.sh watch svc` once, with a gh stub that lists no open PR, a herdr stub that lists the agents
# the fixture wrote, and a claude stub first on PATH that prints the session list the fixture wrote,
# or fails when it wrote none. WATCH_UNTIL is past, so a watch with no line ends after one poll.
# Both trees must print the same lines, write the same watch-seen and make the same gh and herdr calls.
# The nopy fixture runs diff_fixtures_session_state.sh's session_body. diff_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# WAITING_SID, WAITING_BUSY_SID: the sessions agents.tsv records for the Claude agents a and b.
WAITING_SID=aaaaaaaa-1111-2222-3333-555555555555
WAITING_BUSY_SID=bbbbbbbb-1111-2222-3333-555555555555

# waiting_project — the project at ${ROOT}/proj, its repo svc (${ROOT}/repos/svc, origin o/svc), and
# the stubs. agents.tsv records Claude agents a and b with sessions and codex agent c; the tab records
# put a in pane w:1, b in w:2 and c in w:3. herdr prints ${ROOT}/agents.json, which waiting_agents
# writes. claude prints ${ROOT}/listing.json, which waiting_listing writes; with none it fails. gh
# fails the GraphQL poll and lists no open PR by REST.
waiting_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${p}/docs/epics" "${p}/docs/stories" "${ROOT}/repos" "${ROOT}/stub-bin"
  echo "repos_dir = ${ROOT}/repos" > "${p}/.claude/swarm/config"
  git init -q "${ROOT}/repos/svc"
  git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
  printf 'w:1 a\n' > "${p}/.swarm/state/ta"
  printf 'w:2 b\n' > "${p}/.swarm/state/tb"
  printf 'w:3 c\n' > "${p}/.swarm/state/tc"
  {
    printf '2026-12-01\tcode\ta\tclaude\topus\thigh\t%s\n' "${WAITING_SID}"
    printf '2026-12-01\tcode\tb\tclaude\topus\thigh\t%s\n' "${WAITING_BUSY_SID}"
    printf '2026-12-01\tcode\tc\tcodex\tgpt\thigh\t-\n'
  } > "${p}/.swarm/agents.tsv"
  cat > "${ROOT}/herdr-stub" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") cat "${ROOT}/agents.json" ;;
  *) exit 0 ;;
esac
STUB
  cat > "${ROOT}/stub-bin/claude" <<STUB
#!/bin/sh
[ "\$*" = "agents --json" ] && [ -f "${ROOT}/listing.json" ] && exec cat "${ROOT}/listing.json"
echo "claude stub: no listing" >&2
exit 1
STUB
  cat > "${ROOT}/gh-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
esac
case "$2 $3" in
  "--paginate repos/o/svc/pulls?"*) exit 0 ;;
esac
echo "stub gh: unexpected $*" >&2; exit 1
STUB
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/stub-bin/claude" "${ROOT}/gh-stub"
  session_bin > /dev/null 2>&1 || true
  FX_CWD="${p}"; FX_GH="${ROOT}/gh-stub"; FX_HERDR="${ROOT}/herdr-stub"
  # A scaled poll under 2 s leaves the poll cache off; WATCH_UNTIL 1 ends the watch after one poll.
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_SLEEP_SCALE=0.002 WATCH_UNTIL=1)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" watch svc)
  FX_CALLS=("herdr agent list")
}

# waiting_agents <a status> <b status> <c status> [<pane of a>] — herdr's list: a, b and c with those
# herdr statuses, a in pane w:1 unless <pane of a> names another.
waiting_agents() {
  printf '{"result":{"agents":[{"name":"a","pane_id":"%s","agent_status":"%s"},{"name":"b","pane_id":"w:2","agent_status":"%s"},{"name":"c","pane_id":"w:3","agent_status":"%s"}]}}\n' \
    "${4:-w:1}" "$1" "$2" "$3" > "${ROOT}/agents.json"
}

# waiting_listing <a status> [<a waitingFor>] — Claude Code's list: a's session in <a status>, with
# <a waitingFor> when given, and b's busy.
waiting_listing() {
  local why=""
  [[ -z "${2:-}" ]] || why=",\"waitingFor\":\"$2\""
  printf '[{"sessionId":"%s","status":"%s"%s},{"sessionId":"%s","status":"busy"}]\n' \
    "${WAITING_SID}" "$1" "${why}" "${WAITING_BUSY_SID}" > "${ROOT}/listing.json"
}

# a's session waits on a question while herdr has it working, and b's session is busy while herdr has
# it blocked: the session decides each, so the line names a with its question, and not b.
# tests/speed_list.txt times it.
fx_watch_waiting() {
  waiting_project
  waiting_agents working blocked working
  waiting_listing waiting 'Do you want to allow   this command to run?'
}

# a's session waits with no waitingFor: the line names a alone.
fx_watch_waiting_no_why() { waiting_project; waiting_agents idle working working; waiting_listing waiting; }

# a waits, but in pane w:9, which no tab record of this project names: no line, and one poll.
fx_watch_waiting_other_project() {
  waiting_project
  waiting_agents blocked working working w:9
  waiting_listing waiting 'Proceed?'
}

# The codex agent c, which has no session, is blocked in herdr: herdr answers for it, so the line names c.
fx_watch_waiting_codex() { waiting_project; waiting_agents idle working blocked; waiting_listing idle; }

# Claude Code's list fails: nothing changes, though herdr has every agent blocked, and one poll.
fx_watch_waiting_list_failed() { waiting_project; waiting_agents blocked blocked blocked; }

# _waiting-agents on herdr's list with one agent waiting, for tests/nopy_list.txt.
fx_waiting_agents_body() {
  waiting_project
  waiting_agents working blocked working
  waiting_listing waiting 'Proceed?'
  FX_STDIN="${ROOT}/agents.json"
  FX_ENV=(SWARM_OWN="w:1 w:2 w:3" "SWARM_SESSIONS=$(cat "${ROOT}/listing.json")")
  FX_CWD="${ROOT}/proj"
  session_body _waiting-agents "${ROOT}/proj/.swarm/agents.tsv"
}
