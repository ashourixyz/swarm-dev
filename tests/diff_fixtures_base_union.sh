# shellcheck shell=bash
# diff_fixtures_base_union.sh — tests/diff_run.sh's fixture for the binary's _base-union entry, which
# bash's base_union (bin/lib/merge.sh) runs. The public command's fixtures (diff_fixtures_merge_union.sh's,
# whose merges resolve a list-file conflict through it) are the parity proof. fx_base_union_body runs the
# entry alone, for tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here and
# never through swarm.sh, whose frame starts awk. PR 7's head and main each add a row to docs/port/x.tsv
# on a bare origin whose pre-receive hook refuses every push, so the entry runs each step, the signed
# commit included, and stops at the push, which leaves the origin's files as they were (a refused push's
# objects go with its quarantine). Its gh and gpg are stubs of the fixture's own, gh first on PATH, so no
# call reaches diff_run.sh's shim and both trees make the same calls (none). Both trees print
# BASE_UNION_BODY_LINE and exit 0: a tree with bin/ported/_base-union only when the entry exited 1 on the
# refused push.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BASE_UNION_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
BASE_UNION_BODY_LINE="base_union_body: merged, signed and refused at the push"

# bu_git <dir> <args...> — git in <dir> as a plain committer, with no config of the caller's.
bu_git() { GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$1" -c user.name=t -c user.email=t@t -c commit.gpgSign=false "${@:2}"; }

# bu_put <work repo> <rows...> — its docs/port/x.tsv holds the rows, committed on its branch.
bu_put() {
  printf '%s\n' "${@:2}" > "$1/docs/port/x.tsv"
  bu_git "$1" add -A; bu_git "$1" commit -qm rows
}

fx_base_union_body() {
  local top bin head
  top="$(cd "${ROOT}" && pwd -P)"
  mkdir -p "${top}/w/docs/port" "${top}/o" "${top}/body" "${top}/base-union-bin"
  git init -q -b main "${top}/w"; git init -q "${top}/body"; git init -q --bare "${top}/o/r.git"
  bu_put "${top}/w" a; bu_git "${top}/w" checkout -q -b pr; bu_put "${top}/w" a p; head="$(bu_git "${top}/w" rev-parse HEAD)"
  bu_git "${top}/w" checkout -q main; bu_put "${top}/w" a m
  bu_git "${top}/w" push -q "${top}/o/r.git" main pr:refs/heads/story/s pr:refs/pull/7/head
  GIT_CONFIG_GLOBAL=/dev/null git clone -q "${top}/o/r.git" "${top}/r"
  bu_git "${top}/r" config user.name t; bu_git "${top}/r" config user.email t@t
  bu_git "${top}/r" config gpg.format openpgp; bu_git "${top}/r" config gpg.program "${top}/base-union-bin/gpg"
  printf '#!/bin/sh\ncat > /dev/null\necho "story/s is protected" >&2\nexit 1\n' > "${top}/o/r.git/hooks/pre-receive"
  printf '#!/bin/sh\necho '"'"'{"isCrossRepository": false}'"'"'\n' > "${top}/base-union-bin/gh"
  printf '#!/bin/sh\ncat > /dev/null\necho "[GNUPG:] SIG_CREATED D 1 8 00 1 STUB" >&2\n' > "${top}/base-union-bin/gpg"
  printf 'printf -- "-----BEGIN PGP SIGNATURE-----\\n\\nc3R1Yg==\\n-----END PGP SIGNATURE-----\\n"\n' >> "${top}/base-union-bin/gpg"
  chmod +x "${top}/o/r.git/hooks/pre-receive" "${top}/base-union-bin/gh" "${top}/base-union-bin/gpg"
  FX_CWD="${top}/body"
  FX_CALLS=()
  FX_EXPECT="${BASE_UNION_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_base-union" ]]; then
    FX_CMD=(echo "${BASE_UNION_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $6
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4/body" SWARMDEV_BOARD="$4/body/docs" \
      SWARMDEV_CFG_repos_dir="$4" SWARMDEV_SRC_repos_dir=config GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
    out="$(echo "Co-Authored-By: Test Bot <bot@example.com>" | "$2" _base-union o/r 7 "$5" main story/s 60 60 2> /dev/null)" && exit 1
    [[ "${out}" == "git cannot push "*" to origin"?"s story/s: "* ]] || exit 1
    echo "$6"' _ "${top}/base-union-bin" "${bin}" "${TREE}" "${top}" "${head}" "${BASE_UNION_BODY_LINE}")
}
