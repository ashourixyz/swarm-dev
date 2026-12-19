# shellcheck shell=bash
# diff_fixtures_dropped_body.sh — tests/diff_run.sh's fixture for the binary's dropped-lines command and
# _dropped-hold entry: swarm.sh execs the first, and bash's dropped_hold (bin/lib/merge.sh) runs the
# second. The public commands' fixtures (diff_fixtures_dropped.sh's dropped-lines and merge ones, and
# diff_fixtures_net_read.sh's) are the parity proof. fx_dropped_body runs both alone, for
# tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here and never through
# swarm.sh, whose frame starts awk. It reads diff_fixtures_dropped.sh's project (dropped_project, with
# DROPPED_LATE, so the line prints without --story), but with a project of its own that has no .swarm/, so the origin read keeps no name there. Its gh is that
# project's stub, first on PATH, so no call reaches diff_run.sh's shim and both trees make the same
# calls (none). Both trees print DROPPED_BODY_LINE and exit 0: a tree with bin/ported/dropped-lines and
# bin/ported/_dropped-hold only when dropped-lines passed PR 7's head with --story s, as the head
# deletes the story's own file, and found the line it drops without; _dropped-hold passed the head on
# the story route and held it off it; and the fetches left no ref under refs/swarm. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# DROPPED_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
DROPPED_BODY_LINE="dropped_body: own story passed, its drop found, the hold passed and held, refs dropped"

fx_dropped_body() {
  local bin
  DROPPED_LATE=1 dropped_project
  mkdir -p "${ROOT}/body/docs"
  dropped_git init -q "${ROOT}/body"; dropped_git -C "${ROOT}/body" remote add origin "${ROOT}/origin.git"
  FX_CWD="${ROOT}/body"
  FX_CALLS=()
  FX_EXPECT="${DROPPED_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/dropped-lines" || ! -f "${TREE}/bin/ported/_dropped-hold" ]]; then
    FX_CMD=(echo "${DROPPED_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'export PATH="$3/bin:${PATH}" SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3/body" SWARMDEV_BOARD="$3/body/docs"
    export SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_CFG_repos_dir="$3"
    url=https://github.com/o/r/pull/7
    "$1" dropped-lines --story s o/r 7 "$4" main > /dev/null 2>&1 || exit 1
    rc=0; "$1" dropped-lines o/r 7 "$4" main > /dev/null 2>&1 || rc=$?
    [[ ${rc} -eq 1 ]] || exit 1
    out="$("$1" _dropped-hold o/r 7 "$4" main "${url}" 60 s 2> /dev/null)" || exit 1
    [[ "${out}" == "pass
=" ]] || exit 1
    out="$("$1" _dropped-hold o/r 7 "$4" main "${url}" 60 2> /dev/null)" || exit 1
    [[ "${out}" == "held
=dropped base lines: 1, first docs/stories/s.md: fix: true"* ]] || exit 1
    [[ -z "$(git -C "$3/r" for-each-ref refs/swarm)" ]] || exit 1
    echo "$5"' _ "${bin}" "${TREE}" "${ROOT}" "${OWN}" "${DROPPED_BODY_LINE}")
}
