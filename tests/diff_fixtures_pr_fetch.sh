# shellcheck shell=bash
# diff_fixtures_pr_fetch.sh — tests/diff_run.sh's fixture for the binary's _pr-fetch, _remerge-git and
# _refs-drop entries, which bash's pr_fetch, remerge_git and dropped_refs_drop (bin/lib/merge.sh) run.
# The public commands' fixtures (diff_fixtures_dropped.sh's, diff_fixtures_dropped_entry.sh's and the
# merge fixtures, whose dropped-lines hold and merges-only check fetch through them) are the parity proof.
# fx_pr_fetch_body runs the three entries alone, for tests/nopy_list.txt: the tree's binary, straight,
# with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk. Its clone's
# origin is a local bare repo whose path ends in o/r, so the entry asks gh nothing, and FX_CALLS names no
# call. Both trees print PR_FETCH_BODY_LINE and exit 0: a tree with bin/ported/_pr-fetch only when
# _pr-fetch printed the refs' stem, the fetched base and the clone, _remerge-git passed git against 2.0,
# and _refs-drop left no ref under refs/swarm. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PR_FETCH_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
PR_FETCH_BODY_LINE="pr_fetch_body: fetched, git new enough, refs dropped"

fx_pr_fetch_body() {
  local top="${ROOT}/pf" head tip bin
  mkdir -p "${top}/o" "${top}/w" "${top}/proj"
  dropped_git init -q --bare "${top}/o/r.git"
  dropped_git init -q "${top}/w"
  dropped_git -C "${top}/w" commit -q --allow-empty -m main0
  tip="$(dropped_git -C "${top}/w" rev-parse HEAD)"
  dropped_git -C "${top}/w" push -q "${top}/o/r.git" HEAD:refs/heads/main
  dropped_git -C "${top}/w" commit -q --allow-empty -m pr
  head="$(dropped_git -C "${top}/w" rev-parse HEAD)"
  dropped_git -C "${top}/w" push -q "${top}/o/r.git" HEAD:refs/pull/7/head
  dropped_git clone -q "${top}/o/r.git" "${top}/r"
  dropped_git init -q "${top}/proj"
  top="$(cd "${top}" && pwd -P)"
  FX_CWD="${top}/proj"
  FX_CALLS=()
  FX_EXPECT="${PR_FETCH_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_pr-fetch" ]]; then
    FX_CMD=(echo "${PR_FETCH_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $6
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3/proj" SWARMDEV_BOARD="$3/proj/docs" SWARMDEV_CFG_repos_dir="$3"
    printf -v want "%s\n%s\n%s" refs/swarm/dropped-lines/7-1 "$5" "$3/r"
    out="$("$1" _pr-fetch body o/r 7 "$4" main 1 60 60 2> /dev/null)" || exit 1
    [[ "${out}" == "${want}" ]] || exit 1
    "$1" _remerge-git 2.0 > /dev/null 2>&1 || exit 1
    "$1" _refs-drop "$3/r" refs/swarm/dropped-lines/7-1 > /dev/null 2>&1 || exit 1
    [[ -z "$(git -C "$3/r" for-each-ref refs/swarm)" ]] || exit 1
    echo "$6"' _ "${bin}" "${TREE}" "${top}" "${head}" "${tip}" "${PR_FETCH_BODY_LINE}")
}
