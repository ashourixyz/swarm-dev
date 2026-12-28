# shellcheck shell=bash
# diff_fixtures_where_body.sh — tests/diff_run.sh's body fixture for `swarm.sh where <agent>`'s Go
# (cmd/swarm/where.go). It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it. It
# runs the tree's binary straight, with the frame the tree's swarm.sh hands that entry, never through
# swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub
# plugin root whose swarm.sh fails every call but the `_next-reads report` a base tree's binary makes, which it
# answers with the fixture's own panes, as that arm gave them; it starts no program. herdr is fx_where's stub (where_project, in
# tests/diff_fixtures_where.sh), so the entry prints fx_where's line, which FX_EXPECT names. A tree with
# no marker for the entry (bin/ported/where) runs fx_where itself, through swarm.sh, so a --base run
# against a tree from before the switch prints the same line and makes the same herdr calls.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# where's line for fx_where's s1.
WB_LINE="s1: pane w1:p1, workspace proj · e1, tab e1-2"

# The body: where s1 on fx_where's lists and tab record, run as the tree's binary. Its frame is the one
# the tree's swarm.sh hands the binary for where in the project, read in the build through a stand-in
# binary: it passes every other call (such as _settings-load) to the real one, and for where writes its
# SWARMDEV_ names alone and exits; the file goes once read. So the run gets every setting and log path
# swarm.sh would give it, and no other name of the build's. SWARMDEV_BIN is left out, and SWARMDEV_HOME
# is the stub plugin root. That swarm.sh runs in the build with diff_run.sh's CLAUDE_CONFIG_DIR,
# ${ROOT}/claude-config, and none of the caller's names that move a frame path (CLAUDE_PROJECTS_DIR,
# SWARM_GH_CACHE), so the frame names the fixture's own Claude projects folder and gh cache.
fx_where_body() {
  local bin line home="${ROOT}/stub-home"
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_EXPECT="${WB_LINE}"
  [[ -f "${TREE}/bin/ported/where" ]] || return 0
  bin="$(where_bin)"
  mkdir -p "${home}/bin"
  # shellcheck disable=SC2016 # the stub's own bash expands $1, $2, $# and $*
  printf '%s\n' 'if [ "$# $1 $2" = "2 _next-reads report" ]; then printf "own\tw1:p1\nown\tw1:p2\n"; exit 0; fi' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${home}/bin/swarm.sh"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = where ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" where s1 < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${home}")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CMD=("${bin}" where s1)
}
