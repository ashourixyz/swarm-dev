# shellcheck shell=bash
# diff_fixtures_builder_state.sh — tests/speed_run.sh's body fixture for the binary's _builder-state entry
# (cmd/swarm/builder_state.go), which bash's builder_state (bin/lib/board.sh) ran. It is for
# tests/nopy_test.sh, which bars python3 and awk for it. A tree with the entry's marker
# (bin/ported/_builder-state) runs its binary straight, as `<binary> _builder-state <slug>` with the frame
# binary_run hands it set here, never through swarm.sh, whose own start runs awk. An older tree runs its
# own builder_state, the function's lines out of that tree's bin/lib/board.sh, after bin/swarm.sh's
# agent_name and json, and its own_panes: the tree's binary's _own-panes where its bin/lib/agents.sh
# runs that, else the bash function's own lines (a tag such as v0.47.2, before _own-panes).
# The state folder's tab record puts builder s in pane w1:p1. The cases: outside herdr (none, no call);
# herdr's list with s in w1:p1 (open), with s in another project's pane and another name in w1:p1
# (none), and a list herdr fails to give (unknown). The command prints `<case>: <state>` for each, then
# BS_DONE, which its FX_EXPECT names. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# BS_DONE: the line the body prints once every case has run.
BS_DONE="builder state body: done"

# BS_CHECK: the body's cases, as bash -c's program after a function that prints builder_state
# of s. Its words are BS_DONE and the folder of the lists. Each list case sets BS_LIST, the file the
# herdr stub prints for `herdr agent list`; a missing file fails the list. A case that exits non-zero
# is named on stderr, and the command then exits 1 without BS_DONE.
# shellcheck disable=SC2016 # the program's own $1, $2 and names
BS_CHECK='done_line="$1" lists="$2" failed=""
one() { local got rc=0; got="$(BS_LIST="${lists}/$2" bs_state)" || rc=$?; echo "$1: ${got}"
  [[ ${rc} -eq 0 ]] || { echo "builder state body: $1 exited ${rc}" >&2; failed=1; }; }
( unset HERDR_ENV; one outside open.json )
one open open.json
one other-pane other.json
one failed missing.json
[[ -z "${failed}" ]] || exit 1
printf "%s\n" "${done_line}"'
