# shellcheck shell=bash
# diff_fixtures_close_idle.sh — tests/diff_run.sh's fixtures for the idle waiter (internal/idleclose),
# `swarm.sh _close-when-idle <name> <pane> <pid>`: close_when_idle's waiter, which closes a retired
# review agent's pane, or a reported conductor, once <pid> has exited and the agent is done. Each
# fixture runs it from the lead's pane with a <pid> that has already exited, so it reads the agent at
# once, and with SWARM_CLOSE_IDLE_SECONDS=0, so an agent that is not done is left open after that one
# read, and the run makes the same calls every time. The waiter reads Claude Code's state for the
# session first, and herdr's status only when that says herdr (no session recorded) or gone: so the
# session fixtures have herdr say idle while the session is not.
# The project (ROOT/proj): story a's tab record names its builder a (w:b) and review-a retired as
# review-a-done (w:r); epic e's records its conductor conduct-e (w:c). herdr is start_herdr_stub's
# (tests/diff_fixtures_start.sh), state in ROOT/h, behind close_idle_herdr's wrapper; claude is
# tests/claude_stub.sh, listing ROOT/sessions.json.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. start_herdr_stub and start_bin are tests/diff_fixtures_start.sh's, session_bin
# tests/diff_fixtures_session_state.sh's, and ARCHIVE_COPIES tests/diff_fixtures_archive.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CI_SID: the Claude session agents.tsv records for a Claude agent here.
CI_SID=cccccccc-1111-2222-3333-444444444444
# CI_CLAUDE: tests/claude_stub.sh, the claude every fixture here runs.
CI_CLAUDE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/claude_stub.sh"
# CI_CLOSED: what close_pane prints for review-a-done's pane once it closes.
CI_CLOSED="closed pane review-a-done"

# close_idle_herdr <stub> <dir> — write <stub>, a herdr that answers tab list with tab w:t1 labelled e
# (epic e's), refuses pane close while <dir>/close-fail exists, and hands every other call to
# start_herdr_stub's herdr, <stub>.start, with its state in <dir>.
close_idle_herdr() {
  start_herdr_stub "$1.start" "$2"
  { printf '#!/bin/sh\nH=%q\nS=%q\n' "$2" "$1.start"
    cat <<'STUB'
case "$1 $2" in
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"e"}]}}' ;;
  "pane close") if [ -e "$H/close-fail" ]; then
      echo '{"error":{"code":"server_error","message":"the pane could not be closed"}}' >&2; exit 1
    fi; exec "$S" "$@" ;;
  *) exec "$S" "$@" ;;
esac
STUB
  } > "$1"
  chmod +x "$1"
}

# close_idle_project <name> <kind> <session> <herdr status> — the project, with agents.tsv's line for
# <name> (role review, or conduct for conduct-e) of <kind> with <session> (- for none), herdr listing
# a, review-a-done and conduct-e, <name>'s herdr name with <herdr status>, and the stubs. The command
# is `swarm.sh _close-when-idle <name> <pane> <pid>`, <pane> w:c for conduct-e and w:r otherwise, <pid>
# one that has exited.
close_idle_project() {
  local p="${ROOT}/proj" h="${ROOT}/h" role=review pane=w:r who=review-a-done pid
  [[ "$1" != conduct-* ]] || { role=conduct; pane=w:c; who="$1"; }
  diff_empty_project
  mkdir -p "${p}/.swarm/state" "${h}" "${ROOT}/bin"
  printf 'w:b a\nw:r review-a-done\n' > "${p}/.swarm/state/a"
  echo "w:c conductor" > "${p}/.swarm/state/e"
  printf '2026-12-01\t%s\t%s\t%s\topus\thigh\t%s\n' "${role}" "$1" "$2" "$3" > "${p}/.swarm/agents.tsv"
  printf 'a w:b idle\nreview-a-done w:r idle\nconduct-e w:c idle\n' | awk -v n="${who}" -v s="$4" '$1 == n { $3 = s } { print }' > "${h}/agents"
  printf 'w:b %s w\nw:r %s w\nw:c %s w\n' "${p}" "${p}" "${p}" > "${h}/panes"
  close_idle_herdr "${ROOT}/herdr-stub" "${h}"
  cp "${CI_CLAUDE}" "${ROOT}/bin/claude"
  start_bin
  ( exit 0 ) & pid=$!
  wait "${pid}" || true
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead
    "CLAUDE_STUB_AGENTS=${ROOT}/sessions.json" SWARM_CLOSE_IDLE_SECONDS=0)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _close-when-idle "$1" "${pane}" "${pid}")
  FX_CALLS=()
}

# close_idle_sessions <status> [waitingFor] — Claude Code's list: CI_SID in <status>.
close_idle_sessions() {
  local why=""
  [[ -z "${2:-}" ]] || why=",\"waitingFor\":\"$2\""
  printf '[{"sessionId":"%s","pid":1,"status":"%s"%s}]\n' "${CI_SID}" "$1" "${why}" > "${ROOT}/sessions.json"
}

# A retired Claude review agent whose session is idle: its pane closes, with its close-when-idle line,
# and herdr is asked only to close it.
fx_close_idle_review() {
  close_idle_project review-a claude "${CI_SID}" idle
  close_idle_sessions idle
  FX_CALLS=("herdr pane close w:r")
}

# w:r's record names another retired agent, review-b-done: nothing is read or closed.
fx_close_idle_moved() {
  close_idle_project review-a claude "${CI_SID}" idle
  close_idle_sessions idle
  printf 'w:b a\nw:r review-b-done\n' > "${ROOT}/proj/.swarm/state/a"
}

# A conductor herdr reads idle (no session recorded) whose report the lead has not collected: it is
# left open, with the line that says so.
fx_close_idle_uncollected() {
  close_idle_project conduct-e claude - idle
  FX_CALLS=("herdr agent list")
}

# A retired codex review agent herdr reads idle, whose pane herdr cannot close: left open, said so.
fx_close_idle_pane_fail() {
  close_idle_project review-a codex - idle
  : > "${ROOT}/h/close-fail"
  FX_CALLS=("herdr agent list" "herdr pane close w:r")
}

# Claude Code's list says busy while herdr says idle: nothing is closed, and the left open line says
# busy.
fx_close_idle_session_busy() {
  close_idle_project review-a claude "${CI_SID}" idle
  close_idle_sessions busy
}

# The same with the session waiting on a prompt: the line gives its state and what it waits for.
fx_close_idle_session_waiting() {
  close_idle_project review-a claude "${CI_SID}" idle
  close_idle_sessions waiting "permission to run make test"
}

# Claude Code's list cannot be read (CLAUDE_STUB_AGENTS names no file) while herdr says idle: unknown,
# so nothing is closed.
fx_close_idle_session_unknown() {
  close_idle_project review-a claude "${CI_SID}" idle
}

# A retired codex review agent, with no session: herdr's idle is read, and its pane closes.
fx_close_idle_herdr() {
  close_idle_project review-a codex - idle
  FX_CALLS=("herdr agent list" "herdr pane close w:r")
}

# A collected conductor (a close of it logged after its report) whose session Claude Code reads busy
# while herdr says idle, and whose log shows its turn ended with only its own swarm.sh watch live:
# between turns (between_turns), so it closes as collect's close would, its epic's tab and all, and its
# session log is archived. The copy compares by its content (ARCHIVE_COPIES, tests/diff_fixtures_archive.sh),
# as Go's gzip writes other bytes than gzip.
fx_close_idle_conductor_between() {
  close_idle_conductor "swarm.sh watch --epic e"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'rc=0; "${@:3}" || rc=$?; cd "$1" && eval "$2"; exit "${rc}"' _ "${ROOT}/proj" "${ARCHIVE_COPIES}" "${FX_CMD[@]}")
  FX_CALLS=("herdr agent list" "herdr tab close w:t1")
}

# The same with a make test live in place of the watch, launched long ago (a launch with no time on it
# reads so): the conductor is busy at any age of the task, which a close would kill, so it is left open.
fx_close_idle_conductor_old_task() {
  close_idle_conductor "make test"
  FX_CALLS=("herdr agent list")
}

# close_idle_conductor <command> — collected conduct-e, its session read busy, its log's turn ended with
# the background <command> live.
close_idle_conductor() {
  local p="${ROOT}/proj" log="${ROOT}/claude-config/projects/p/${CI_SID}.jsonl"
  close_idle_project conduct-e claude "${CI_SID}" idle
  close_idle_sessions busy
  mkdir -p "${log%/*}"
  printf '%s\n' \
    '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"'"$1"'","run_in_background":true}}]}}' \
    '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}' \
    '{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}' > "${log}"
  touch -t 202612010000 "${log}"
  echo "# e's report" > "${p}/.swarm/conduct-e.report.md"
  touch -t 202612010000 "${p}/.swarm/conduct-e.report.md"
  printf '2026-12-02T00:00:00Z\tclose\tconduct-e\tw:lead\tok\n' > "${p}/.swarm/events.tsv"
}

# The waiter alone, for tests/nopy_list.txt: on a tree with bin/ported/_close-when-idle, fx_close_idle_herdr's
# run through the tree's binary straight, as `<binary> _close-when-idle review-a w:r <pid>`, never through
# swarm.sh, whose own start runs awk; the frame's paths are set as binary_run sets them. FX_EXPECT is the
# close. A tree with none runs fx_close_idle_herdr as it is, so the two trees match.
fx_close_idle_body() {
  local p="${ROOT}/proj" pid
  fx_close_idle_herdr
  pid="${FX_CMD[${#FX_CMD[@]}-1]}"
  FX_EXPECT="${CI_CLOSED}"
  if [[ ! -f "${TREE}/bin/ported/_close-when-idle" ]]; then return 0; fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_STATE_DIR=${p}/.swarm/state"
    "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_RETIRED_LOG=${p}/.swarm/retired.tsv" "SWARMDEV_SESSIONS_DIR=${p}/.swarm/sessions"
    "SWARMDEV_CLAUDE_PROJECTS=${ROOT}/claude-config/projects" SWARMDEV_AGENT_NAME_MAX=32
    "SWARMDEV_CLOSING_DIR=${p}/.swarm/closing" SWARMDEV_CLOSE_IDLE_SECONDS=0 SWARMDEV_CLOSE_CMD_SECONDS=0
    SWARMDEV_CLOSE_IDLE_POLL=0 SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog-proj-000000)
  FX_CMD=("$(session_bin)" _close-when-idle review-a w:r "${pid}")
}
