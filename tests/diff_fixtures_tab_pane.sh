# shellcheck shell=bash
# diff_fixtures_tab_pane.sh — tests/diff_run.sh's body fixture for the binary's _tab-pane entry
# (cmd/swarm/tab_pane.go, internal/startretry's TabPane), which bash's tab_pane (bin/lib/build.sh) runs.
# It is for tests/nopy_test.sh, which bars python3 and awk for it. A tree with the entry's marker
# (bin/ported/_tab-pane) runs its binary straight, as `<binary> _tab-pane t s`, never through swarm.sh,
# whose own start runs awk; the frame's STATE_DIR is set as binary_run sets it. An older tree runs its
# own tab_pane, sourced from that tree's bin/lib/build.sh, with swarm.sh's json helper.
# The project: tab t's record names s in w:1 and in w:9, which herdr no longer lists, and other in w:3;
# t-2's names s in w:2, and t-x's (no digit after the dash, so no record of t's) names s in w:3. So the
# pane is w:2, the last live one, which FX_EXPECT names. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets. start_herdr_stub is
# tests/diff_fixtures_start.sh's, moved_bin tests/diff_fixtures_moved.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

fx_tab_pane_body() {
  local p="${ROOT}/proj" h="${ROOT}/h"
  mkdir -p "${p}/.swarm/state" "${h}"
  printf 'w:1 s\nw:3 other\nw:9 s\n' > "${p}/.swarm/state/t"
  printf 'w:2 s\n' > "${p}/.swarm/state/t-2"
  printf 'w:3 s\n' > "${p}/.swarm/state/t-x"
  printf 'w:1 %s w\nw:2 %s w\nw:3 %s w\n' "${p}" "${p}" "${p}" > "${h}/panes"
  start_herdr_stub "${ROOT}/herdr-stub" "${h}"
  FX_HERDR="${ROOT}/herdr-stub"; FX_CWD="${p}"; FX_EXPECT="w:2"
  FX_CALLS=("herdr pane list")
  if [[ -f "${TREE}/bin/ported/_tab-pane" ]]; then
    FX_ENV=("SWARMDEV_STATE_DIR=${p}/.swarm/state")
    FX_CMD=("$(moved_bin)" _tab-pane t s)
    return 0
  fi
  # The tree's tab_pane goes to a file, sourced below: in a "$( )", macOS's bash 3.2 brace-expands the
  # sed program's {/,/^} although it is quoted.
  sed -n '/^tab_pane() {/,/^}/p' "${TREE}/bin/lib/build.sh" > "${ROOT}/tab_pane.sh"
  # shellcheck disable=SC2016 # the inner bash expands its own names
  FX_CMD=(env "STATE_DIR=${p}/.swarm/state" bash -c '
    json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
    source "$1"; tab_pane t s' _ "${ROOT}/tab_pane.sh")
}
