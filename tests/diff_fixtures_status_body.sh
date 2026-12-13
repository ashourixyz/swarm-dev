# shellcheck shell=bash
# diff_fixtures_status_body.sh — tests/diff_run.sh's fixture for status's binary alone, for
# tests/nopy_list.txt. fx_status_body runs the status entry on the tree's binary, inside herdr, on
# fx_next_step_story's board (one ready code story, a), with the frame the tree's swarm.sh hands the
# binary: diff_fixtures_next.sh's nxf_body reads it and makes the stub plugin root (SWARMDEV_HOME).
# herdr (FX_HERDR) lists one idle agent, a1, in this project's pane w:1, so every section's Go runs:
# the agent list, the no-agent lines, the pane, workspace and tab lists, a1's pane read and its row.
# This file's stub swarm.sh in the plugin root answers each bash read status makes here with fixed
# lines (`_next-reads red` and status-agents; and pane-check, upgrade-status and `_lead-reads
# claude-agents`, which a base tree's binary reads in status-agents' place), and fails
# any other with a line on stderr. So the run starts no swarm.sh of the tree's own: what it starts is
# the binary's. FX_EXPECT is the Next section's step line, so a run that stops before its body is red.
# It names no FX_CALLS, as next's body fixtures name none: a tree whose binary has no status entry
# makes none of them.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STATUS_BODY_ASKS and STATUS_BODY_STARTS: the <asks> and <starts per review> dispatch passes the
# entry, bin/lib/lifecycle.sh's NO_AGENT_ASKS and bin/lib/build.sh's STARTS_PER_REVIEW. With no story
# started, the no-agent lines read neither.
STATUS_BODY_ASKS="tell story review-agent step-up _step-up restart agent"
STATUS_BODY_STARTS=3

# status's body: the binary's status entry, its one argument empty, as `swarm.sh status` gives it.
fx_status_body() {
  local home="${ROOT}/stub-home" bin
  nxf_body _step
  bin="${FX_CMD[0]}"
  # shellcheck disable=SC2016 # the stub's own sh expands $1, $2 and $*
  printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' \
    '  "_next-reads red") printf "no-agent-exit\t2\nexclude\t:(exclude)docs/\n"; exit 0 ;;' \
    '  "_next-reads status-agents") printf "claude\t[]\nclaude-exit\t0\nchecked\t%s\n" "$3"; exit 0 ;;' \
    '  "_next-reads pane-check") printf "checked\t%s\n" "$3"; exit 0 ;;' \
    '  "_next-reads upgrade-status") exit 0 ;;' \
    '  "_lead-reads claude-agents") printf "claude-agents\t[]\n"; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${home}/bin/swarm.sh"
  mkdir -p "${ROOT}/proj/.swarm/state"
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
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:me)
  FX_CMD=("${bin}" status "" "${STATUS_BODY_ASKS}" "${STATUS_BODY_STARTS}")
  FX_EXPECT="  story a"
}
