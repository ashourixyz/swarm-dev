# shellcheck shell=bash
# diff_fixtures_merges_only.sh — tests/diff_run.sh's fixture for the binary's _base-merges-only entry,
# which bash's base_merges_only (bin/lib/merge.sh) runs. The public commands' fixtures
# (diff_fixtures_dropped.sh's merge --head and review --head ones, whose head check reads through it)
# are the parity proof. fx_merges_only_body runs the entry alone, for tests/nopy_list.txt: the tree's
# binary, straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts
# awk. Its clone's origin is a local bare repo whose path ends in o/r, so the entry asks gh nothing,
# and FX_CALLS names no call. Both trees print MERGES_ONLY_BODY_LINE and exit 0: a tree with
# bin/ported/_base-merges-only only when the entry printed the one clean merge of main after the
# reviewed head, refused a commit of the PR's own after it with exit 1, and left no ref under
# refs/swarm. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# MERGES_ONLY_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
MERGES_ONLY_BODY_LINE="merges_only_body: a clean merge taken, a commit of its own refused, refs dropped"

fx_merges_only_body() {
  local top="${ROOT}/mo" rev merge own bin
  mkdir -p "${top}/o" "${top}/w" "${top}/proj"
  dropped_git init -q --bare "${top}/o/r.git"
  dropped_git init -q "${top}/w"
  dropped_git -C "${top}/w" commit -q --allow-empty -m main0
  dropped_git -C "${top}/w" checkout -q -b pr
  dropped_git -C "${top}/w" commit -q --allow-empty -m pr
  rev="$(dropped_git -C "${top}/w" rev-parse HEAD)"
  dropped_git -C "${top}/w" checkout -q main
  dropped_git -C "${top}/w" commit -q --allow-empty -m main1
  dropped_git -C "${top}/w" push -q "${top}/o/r.git" HEAD:refs/heads/main
  dropped_git -C "${top}/w" checkout -q pr
  dropped_git -C "${top}/w" merge -q --no-ff --no-edit main
  merge="$(dropped_git -C "${top}/w" rev-parse HEAD)"
  dropped_git -C "${top}/w" commit -q --allow-empty -m own
  own="$(dropped_git -C "${top}/w" rev-parse HEAD)"
  dropped_git -C "${top}/w" push -q "${top}/o/r.git" "${merge}:refs/pull/7/head" "${own}:refs/pull/8/head"
  dropped_git clone -q "${top}/o/r.git" "${top}/r"
  dropped_git init -q "${top}/proj"
  top="$(cd "${top}" && pwd -P)"
  FX_CWD="${top}/proj"
  FX_CALLS=()
  FX_EXPECT="${MERGES_ONLY_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_base-merges-only" ]]; then
    FX_CMD=(echo "${MERGES_ONLY_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $7
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3/proj" SWARMDEV_BOARD="$3/proj/docs" SWARMDEV_CFG_repos_dir="$3"
    [[ "$("$1" _base-merges-only o/r 7 "$4" "$5" main 2.0 60 60 2> /dev/null)" == "$5" ]] || exit 1
    rc=0; "$1" _base-merges-only o/r 8 "$5" "$6" main 2.0 60 60 > /dev/null 2>&1 || rc=$?
    [[ ${rc} -eq 1 ]] || exit 1
    [[ -z "$(git -C "$3/r" for-each-ref refs/swarm)" ]] || exit 1
    echo "$7"' _ "${bin}" "${TREE}" "${top}" "${rev}" "${merge}" "${own}" "${MERGES_ONLY_BODY_LINE}")
}
