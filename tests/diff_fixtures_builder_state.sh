# shellcheck shell=bash
# diff_fixtures_builder_state.sh — tests/diff_run.sh's body fixture for the binary's _builder-state entry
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
# BS_DONE, which its FX_EXPECT names. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BS_DONE: the line the body prints once every case has run.
BS_DONE="builder state body: done"

# BS_CHECK: the body's cases, as bash -c's program after a bs_state function that prints builder_state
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

# bs_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
bs_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# bs_herdr — FX_HERDR becomes a herdr whose agent list prints the file BS_LIST names, failing when it
# is missing, and which fails every other call.
# shellcheck disable=SC2016 # the stub expands its own variables
bs_herdr() {
  printf '#!/bin/sh\n[ "$1 $2" = "agent list" ] && [ -f "${BS_LIST}" ] && exec cat "${BS_LIST}"\nexit 1\n' > "${ROOT}/herdr-bs"
  chmod +x "${ROOT}/herdr-bs"
  FX_HERDR="${ROOT}/herdr-bs"
}

# bs_own_panes — the older tree's own_panes, as bash -c's program text: one that runs the binary's
# _own-panes in its bin/lib/agents.sh runs the tree's binary straight, with STATE_DIR from the
# environment; else the function's own lines.
# shellcheck disable=SC2016 # the program expands BS_BIN and STATE_DIR
bs_own_panes() {
  local agents="${TREE}/bin/lib/agents.sh" fn
  if grep -q '^own_panes() {.*_own-panes' "${agents}"; then
    echo 'own_panes() { "${BS_BIN}" _own-panes "${STATE_DIR}" 2>/dev/null || true; }'; return
  fi
  fn="$(sed -n '/^own_panes() {/,/^}/p' "${agents}")"
  [[ -n "${fn}" ]] || { echo "builder state body: no own_panes() in ${agents}" >&2; return 1; }
  printf '%s\n' "${fn}"
}

# The cases, through the tree's binary, or its bash builder_state on an older tree.
fx_builder_state_body() {
  local p="${ROOT}/proj" lists="${ROOT}/lists" bin fn own
  mkdir -p "${p}/.swarm/state" "${p}/docs" "${lists}"
  printf 'w1:p1 s\n' > "${p}/.swarm/state/t-tab"
  printf '{"result":{"agents":[{"name":"s","pane_id":"w1:p1"}]}}\n' > "${lists}/open.json"
  printf '{"result":{"agents":[{"name":"s","pane_id":"w9:p1"},{"name":"t","pane_id":"w1:p1"}]}}\n' > "${lists}/other.json"
  bs_herdr
  bin="$(bs_bin)"
  FX_CALLS=("herdr agent list"); FX_EXPECT="${BS_DONE}"
  FX_ENV=("BS_BIN=${bin}" "STATE_DIR=${p}/.swarm/state" HERDR_ENV=1)
  if tree_runs "${TREE}" _builder-state; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/
      SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE= "SWARMDEV_STATE_DIR=${p}/.swarm/state"
      SWARMDEV_AGENT_NAME_MAX=32)
    # shellcheck disable=SC2016 # the program expands BS_BIN
    FX_CMD=(bash -c 'bs_state() { "${BS_BIN}" _builder-state s; }
'"${BS_CHECK}" _ "${BS_DONE}" "${lists}")
  else
    fn="$(sed -n -e '/^builder_state() {/,/^}/p' -e '/^agent_name() {/,/^}/p' -e '/^json() /p' \
      "${TREE}/bin/lib/board.sh" "${TREE}/bin/swarm.sh")"
    [[ -n "${fn}" ]] || { echo "builder state body: no builder_state() in ${TREE}/bin/lib/board.sh" >&2; return 1; }
    own="$(bs_own_panes)" || return 1
    FX_CMD=(bash -c "AGENT_NAME_MAX=32
${fn}
${own}"'
bs_state() { builder_state s; }
'"${BS_CHECK}" _ "${BS_DONE}" "${lists}")
  fi
}
