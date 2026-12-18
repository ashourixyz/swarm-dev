# shellcheck shell=bash
# diff_fixtures_origin.sh — tests/diff_run.sh's fixture for the binary's _origin-repo entry, which
# bash's origin_repo (bin/lib/merge.sh) runs. The public commands' fixtures (diff_fixtures_dropped.sh's
# and the merge fixtures, whose merges read the board's repo through it) are the parity proof.
# fx_origin_repo_body runs the entry alone, for tests/nopy_list.txt: the tree's binary, straight, with
# the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk. Its project has no
# .swarm folder, so the entry has no name kept and asks gh, and keeps none (repo_name put writes nothing
# there either): the tree with no entry, which runs nothing, writes no file either. Its gh is a stub of
# the fixture's own, first on PATH, so the call never reaches diff_run.sh's shim and both trees make
# the same calls (none). Both trees print ORIGIN_BODY_LINE and exit 0: a tree with
# bin/ported/_origin-repo only when the entry printed the name in lower case and exited 0.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ORIGIN_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
ORIGIN_BODY_LINE="origin_repo_body: acme/widgets"

fx_origin_repo_body() {
  local p bin
  mkdir -p "${ROOT}/body" "${ROOT}/origin-gh"
  git -C "${ROOT}/body" init -q
  git -C "${ROOT}/body" remote add origin https://github.com/Acme/Widgets.git
  p="$(cd "${ROOT}/body" && pwd -P)"
  cat > "${ROOT}/origin-gh/gh" <<'EOF'
#!/bin/sh
echo '{"nameWithOwner":"Acme/Widgets"}'
EOF
  chmod +x "${ROOT}/origin-gh/gh"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${ORIGIN_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_origin-repo" ]]; then
    FX_CMD=(echo "${ORIGIN_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'out="$(PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4" SWARMDEV_BOARD="$4/docs" "$2" _origin-repo 60 2> /dev/null)" \
    || exit 1
    [[ "${out}" == acme/widgets ]] || exit 1
    echo "$5"' _ "${ROOT}/origin-gh" "${bin}" "${TREE}" "${p}" "${ORIGIN_BODY_LINE}")
}
