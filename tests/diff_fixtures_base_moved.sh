# shellcheck shell=bash
# diff_fixtures_base_moved.sh — tests/diff_run.sh's fixture for the binary's _base-moved and _pull-first
# entries, which bash's base_moved and pull_first (bin/lib/merge.sh) run. The public commands' fixtures
# (diff_fixtures_merge_base.sh's, whose merges compare the head with the base through it) are the parity
# proof. fx_base_moved_body runs both entries alone, for tests/nopy_list.txt: the tree's binary,
# straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk. Its
# _base-moved compare finds one commit on a board path only, in the board's own repo, so the entry reads
# the project's origin through git and gh too, and finds nothing to merge in. Its gh is a stub of the
# fixture's own, first on PATH, so the call never reaches diff_run.sh's shim and both trees make the same
# calls (none). Both trees print BASE_MOVED_BODY_LINE and exit 0: a tree with bin/ported/_base-moved only
# when _base-moved exited 0 and _pull-first printed pull_first's sentence.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BASE_MOVED_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
BASE_MOVED_BODY_LINE="base_moved_body: nothing to merge in"

fx_base_moved_body() {
  local p bin
  mkdir -p "${ROOT}/body" "${ROOT}/base-moved-gh"
  git -C "${ROOT}/body" init -q
  git -C "${ROOT}/body" remote add origin https://github.com/Acme/Widgets.git
  p="$(cd "${ROOT}/body" && pwd -P)"
  cat > "${ROOT}/base-moved-gh/gh" <<'EOF'
#!/bin/sh
case "$1" in
  api) echo '{"ahead_by":1,"files":[{"filename":"docs/stories/t.md","status":"modified"}]}' ;;
  repo) echo '{"nameWithOwner":"Acme/Widgets"}' ;;
  *) exit 1 ;;
esac
EOF
  chmod +x "${ROOT}/base-moved-gh/gh"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${BASE_MOVED_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_base-moved" ]]; then
    FX_CMD=(echo "${BASE_MOVED_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4" SWARMDEV_BOARD="$4/docs"
    "$2" _base-moved acme/widgets 1111111111111111111111111111111111111111 main 7 "docs/stories/" 60 0 > /dev/null 2>&1 || exit 1
    out="$("$2" _pull-first 2> /dev/null)" || exit 1
    [[ "${out}" == "the builder pulls its branch (git pull --ff-only) before it pushes: "* ]] || exit 1
    echo "$5"' _ "${ROOT}/base-moved-gh" "${bin}" "${TREE}" "${p}" "${BASE_MOVED_BODY_LINE}")
}
