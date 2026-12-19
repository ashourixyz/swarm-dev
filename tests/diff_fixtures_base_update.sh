# shellcheck shell=bash
# diff_fixtures_base_update.sh — tests/diff_run.sh's fixture for the binary's _base-update entry, which
# bash's merge_base_update (bin/lib/merge.sh) runs. The public command's fixtures (diff_fixtures_merge_base.sh's,
# whose merges have GitHub merge a moved base in through it, and the list-file conflicts that
# tests/merge_base_moved_test.sh resolves) are the parity proof. fx_base_update_body runs the entry alone,
# for tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here and never through
# swarm.sh, whose frame starts awk. Its gh is a stub of the fixture's own, first on PATH, so no call reaches
# diff_run.sh's shim and both trees make the same calls (none). The stub takes the request to merge main
# into PR 7's head BASE_UPDATE_HEAD, moves the head to BASE_UPDATE_NEW, a web-flow merge with its signature verified of
# BASE_UPDATE_HEAD and main's head BASE_UPDATE_TIP, and lists no file in any compare, so the entry accepts BASE_UPDATE_NEW. Both trees
# print BASE_UPDATE_BODY_LINE and exit 0: a tree with bin/ported/_base-update only when the entry exited 0
# with BASE_UPDATE_NEW ending its last line and logged its base-merged line, which the body then deletes, so the
# files stream is the same on both trees.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BASE_UPDATE_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
BASE_UPDATE_BODY_LINE="base_update_body: GitHub's merge of the base taken"
BASE_UPDATE_HEAD=1111111111111111111111111111111111111111
BASE_UPDATE_NEW=3333333333333333333333333333333333333333
BASE_UPDATE_TIP=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb

fx_base_update_body() {
  local p bin
  mkdir -p "${ROOT}/body" "${ROOT}/base-update-gh"
  p="$(cd "${ROOT}/body" && pwd -P)"
  printf '#!/bin/sh\nH=%s N=%s B=%s\n' "${BASE_UPDATE_HEAD}" "${BASE_UPDATE_NEW}" "${BASE_UPDATE_TIP}" > "${ROOT}/base-update-gh/gh"
  cat >> "${ROOT}/base-update-gh/gh" <<'EOF'
case "$*" in
  "api -X PUT -f expected_head_sha=$H repos/o/r/pulls/7/update-branch") echo '{"message":"Updating pull request branch."}' ;;
  "pr view 7 --repo o/r --json headRefOid") echo "{\"headRefOid\":\"$N\"}" ;;
  "api repos/o/r/commits/$N")
    echo "{\"committer\":{\"login\":\"web-flow\"},\"commit\":{\"verification\":{\"verified\":true}},\"parents\":[{\"sha\":\"$H\"},{\"sha\":\"$B\"}]}" ;;
  "api repos/o/r/branches/main") echo "{\"commit\":{\"sha\":\"$B\"}}" ;;
  "api repos/o/r/compare/"*) echo '{"files":[]}' ;;
  *) exit 1 ;;
esac
EOF
  chmod +x "${ROOT}/base-update-gh/gh"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${BASE_UPDATE_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_base-update" ]]; then
    FX_CMD=(echo "${BASE_UPDATE_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $7
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4" SWARMDEV_BOARD="$4/docs"
    out="$(echo "Co-Authored-By: Test Bot <bot@example.com>" | "$2" _base-update o/r 7 "$5" main 1 s story/s 60 60 0 60 2> /dev/null)" || exit 1
    [[ "${out}" == *"$6" ]] || exit 1
    [[ "$(< "$4/.swarm/events.tsv")" == *"base-merged $6 from $5"* ]] || exit 1
    rm -rf "$4/.swarm"
    echo "$7"' _ "${ROOT}/base-update-gh" "${bin}" "${TREE}" "${p}" "${BASE_UPDATE_HEAD}" "${BASE_UPDATE_NEW}" "${BASE_UPDATE_BODY_LINE}")
}
