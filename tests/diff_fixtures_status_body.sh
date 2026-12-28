# shellcheck shell=bash
# diff_fixtures_status_body.sh — tests/diff_run.sh's fixture for status's binary alone, for
# tests/nopy_list.txt. fx_status_body runs the status entry on the tree's binary, inside herdr, on
# fx_next_step_story's board (one ready code story, a), with the frame the tree's swarm.sh hands the
# binary: diff_fixtures_next.sh's nxf_body reads it and makes the stub plugin root (SWARMDEV_HOME).
# herdr (FX_HERDR) lists one idle agent, a1, in this project's pane w:1, so every section's Go runs:
# the agent list, the no-agent lines, the pane, workspace and tab lists, a1's pane read and its row.
# tests/claude_stub.sh, first on PATH, lists no session. This file's stub swarm.sh in the plugin root
# answers with fixed lines the one bash read a base tree's binary makes for the board (`_next-reads red`),
# and those it makes for the agents (status-agents; or pane-check, upgrade-status and `_lead-reads
# claude-agents`) with fixed lines and the pane check's own read and file, all of which the head makes in
# process; it fails any other with a line on stderr. So the run starts no swarm.sh of the tree's own: what it starts is
# the binary's. FX_EXPECT is the Next section's step line, so a run that stops before its body is red.
# It names no FX_CALLS, as next's body fixtures name none: a tree whose binary has no status entry
# makes none of them.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STATUS_BODY_ASKS and STATUS_BODY_STARTS: the <asks> and <starts per review> an older tree's dispatch
# passes the entry, bin/lib/lifecycle.sh's NO_AGENT_ASKS and bin/lib/build.sh's STARTS_PER_REVIEW. A tree
# whose entry reads both itself ignores them. With no story started, the no-agent lines read neither.
STATUS_BODY_ASKS="tell story review-agent step-up _step-up restart agent"
STATUS_BODY_STARTS=3
# STATUS_BODY_SEEN: when the pane check first saw a1's pane (SWARM_WAIT_STARTED, epoch seconds).
STATUS_BODY_SEEN=1796600000

# status's body: the binary's status entry, its one argument empty, as `swarm.sh status` gives it.
fx_status_body() {
  local home="${ROOT}/stub-home" bin sum
  nxf_body _step
  bin="${FX_CMD[0]}"
  # a1's pane file, as the pane check keeps it: its text's checksum, when it first saw it, and no stop.
  sum="$(printf 'a1 is idle' | cksum)"
  # shellcheck disable=SC2016 # the stub's own sh expands $1, $2 and $*
  printf '%s\n' '#!/bin/sh' \
    'checked() { herdr agent read "$2" --source recent-unwrapped > /dev/null; mkdir -p .swarm/panes' \
    "  printf '%s\\t%s\\t\\n' '${sum}' ${STATUS_BODY_SEEN} > \".swarm/panes/\$1\"; printf 'checked\\t%s\\n' \"\$1\"; }" \
    'case "$1 $2" in' \
    '  "_next-reads red") printf "no-agent-exit\t2\nexclude\t:(exclude)docs/\n"; exit 0 ;;' \
    '  "_next-reads status-agents") printf "claude\t[]\nclaude-exit\t0\n"; checked "$3" "$4"; exit 0 ;;' \
    '  "_next-reads pane-check") checked "$3" "$4"; exit 0 ;;' \
    '  "_next-reads upgrade-status") exit 0 ;;' \
    '  "_lead-reads claude-agents") printf "claude-agents\t[]\n"; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${home}/bin/swarm.sh"
  mkdir -p "${ROOT}/proj/.swarm/state" "${home}/.claude-plugin"
  echo '{"version":"1.0.0"}' > "${home}/.claude-plugin/plugin.json"   # the installed version, for the old-version lines
  echo "w:1 a1" > "${ROOT}/proj/.swarm/state/a1"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' \
    "  'agent list') echo '{\"result\":{\"agents\":[{\"name\":\"a1\",\"agent_status\":\"idle\",\"pane_id\":\"w:1\"}]}}' ;;" \
    "  'pane list') echo '{\"result\":{\"panes\":[{\"pane_id\":\"w:1\"}]}}' ;;" \
    "  'workspace list') echo '{\"result\":{\"workspaces\":[]}}' ;;" \
    "  'tab list') echo '{\"result\":{\"tabs\":[]}}' ;;" \
    "  'agent read') echo 'a1 is idle' ;;" \
    '  *) exit 1 ;;' 'esac' > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV+=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me "SWARM_WAIT_STARTED=${STATUS_BODY_SEEN}")
  FX_CMD=("${bin}" status "" "${STATUS_BODY_ASKS}" "${STATUS_BODY_STARTS}")
  FX_EXPECT="  story a"
}
