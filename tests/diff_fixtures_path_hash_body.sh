# shellcheck shell=bash
# diff_fixtures_path_hash_body.sh — tests/diff_run.sh's body fixture for the binary's _path-hash entry
# (cmd/swarm/pathhash.go), which bash's path_hash (bin/lib/build.sh) runs. It is for tests/nopy_test.sh,
# which bars python3, awk, sed and perl for it. A tree with the entry's marker (bin/ported/_path-hash)
# runs its binary straight, as `<binary> _path-hash <dir>`, never through swarm.sh, whose own start runs
# awk; the entry needs no frame. An older tree runs its own path_hash, the function's lines out of that
# tree's bin/lib/build.sh, with PROJECT_DIR set to each dir. Each dir is a fixed path, never under the
# fixture root, so both trees hash the same bytes; none need exist. The command checks each hash's raw
# bytes against cksum's, recorded in PH_DIRS, prints them, then prints PH_DONE, which its FX_EXPECT names.
# It makes no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PH_DONE: the line the body prints once every hash is cksum's.
PH_DONE="path hash body: done"
# PH_DIRS: <dir> <hash> pairs, each hash what `printf '%s' <dir> | cksum` gives, mod 2^24 in six hex
# digits: a short path, one whose hash starts with zeros, one with UTF-8 bytes, and the empty string.
PH_DIRS=("/Users/a/Work/app" 2640d6 "/Users/b/Work/app-71" 008384 "/home/zoë/プロジェクト/app" 57a289 "" ffffff)

# PH_CHECK: the body's check, as bash -c's program after a ph_hash <dir> function that prints <dir>'s
# hash. Its words are PH_DONE, then PH_DIRS' pairs. Each hash's raw bytes (an x after them keeps a
# newline that $(...) would drop) must be the pair's hash alone, from a run that exits 0: it prints
# `<hash> <dir>` for each, then PH_DONE, else says which dir failed on stderr and exits 1.
# shellcheck disable=SC2016 # the program's own $1, $2, $# and names
PH_CHECK='done_line="$1"; shift
while [[ $# -ge 2 ]]; do
  got="$(ph_hash "$1" && echo x)" || { printf "the hash of %q failed\n" "$1" >&2; exit 1; }
  got="${got%x}"
  [[ "${got}" == "$2" ]] || { printf "the hash of %q is %q, not %s\n" "$1" "${got}" "$2" >&2; exit 1; }
  printf "%s %s\n" "$2" "$1"
  shift 2
done
printf "%s\n" "${done_line}"'

# ph_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
ph_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# Each dir of PH_DIRS, through the tree's binary, or its bash path_hash on an older tree.
fx_path_hash_body() {
  local bin fn
  FX_CALLS=(); FX_EXPECT="${PH_DONE}"
  if tree_runs "${TREE}" _path-hash; then
    bin="$(ph_bin)"
    FX_ENV=("PH_BIN=${bin}")
    # shellcheck disable=SC2016 # the program expands PH_BIN
    FX_CMD=(bash -c 'ph_hash() { "${PH_BIN}" _path-hash "$1"; }
'"${PH_CHECK}" _ "${PH_DONE}" "${PH_DIRS[@]}")
  else
    fn="$(sed -n '/^path_hash() {/,/^}/p' "${TREE}/bin/lib/build.sh")"
    [[ -n "${fn}" ]] || { echo "path hash body: no path_hash() in ${TREE}/bin/lib/build.sh" >&2; return 1; }
    # shellcheck disable=SC2016 # the program sets PROJECT_DIR for path_hash
    FX_CMD=(bash -c "${fn}"'
ph_hash() { PROJECT_DIR="$1" path_hash; }
'"${PH_CHECK}" _ "${PH_DONE}" "${PH_DIRS[@]}")
  fi
}
