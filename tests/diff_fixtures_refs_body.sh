# shellcheck shell=bash
# diff_fixtures_refs_body.sh — tests/diff_run.sh's body fixture for the binary's _fetch-branch and _ref-in
# entries (cmd/swarm/refs.go), which bash's fetch_branch and ref_in (bin/lib/merge.sh) run. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with both entries' markers
# (bin/ported/_fetch-branch and bin/ported/_ref-in) runs its binary straight, as `<binary> _fetch-branch
# <dir> <branch>` and `<binary> _ref-in <dir> <ref> <branch>`, never through swarm.sh, whose own start
# runs awk; neither entry needs a frame. An older tree runs its own fetch_branch and ref_in, with within,
# the functions' lines out of that tree's bin/lib/merge.sh, and REF_READ_WAIT at its 60 s. The project
# is a clone of a local bare origin, so nothing reaches the network. The command prints each case's name
# and exit, whether the fetch left origin/story/p at origin's head, then RF_DONE, which its FX_EXPECT
# names. It makes no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RF_DONE: the line the body prints once every case has run.
RF_DONE="refs body: done"
# RF_NONE: a commit in no clone here.
RF_NONE=ffffffffffffffffffffffffffffffffffffffff

# RF_CHECK: the body's cases, as bash -c's program after rf_fetch <dir> <branch> and rf_in <dir> <ref>
# <branch> functions that run the tree's fetch_branch and ref_in. Its words are RF_DONE, the project, a
# clone whose origin is gone, and commits A, B and P (main is A then B on origin, and story/p is P, A's
# child, which only origin has), then RF_NONE. Each case prints `<name>: <exit>`.
# shellcheck disable=SC2016 # the program's own $1 to $7 and names
RF_CHECK='done_line="$1" p="$2" lost="$3" a="$4" b="$5" pc="$6" none="$7"
rc() { local c=0; "$@" || c=$?; echo "${c}"; }
echo "fetch a branch only origin has: $(rc rf_fetch "${p}" story/p)"
got="$(git -C "${p}" rev-parse -q --verify "refs/remotes/origin/story/p")" || got=""
if [[ "${got}" == "${pc}" ]]; then echo "origin/story/p matches origin"; else echo "origin/story/p does not match origin"; fi
echo "fetch a branch the clone holds: $(rc rf_fetch "${p}" main)"
echo "fetch a branch origin lacks: $(rc rf_fetch "${p}" story/gone)"
echo "fetch from an origin that is gone: $(rc rf_fetch "${lost}" main)"
echo "A in main: $(rc rf_in "${p}" "${a}" main)"
echo "P in origin/story/p, once fetched: $(rc rf_in "${p}" "${pc}" origin/story/p)"
echo "B in A: $(rc rf_in "${p}" "${b}" "${a}")"
echo "a commit in no clone, in main: $(rc rf_in "${p}" "${none}" main)"
echo "A in a branch origin lacks: $(rc rf_in "${p}" "${a}" origin/story/gone)"
printf "%s\n" "${done_line}"'

# rf_git <args>... — git with a fixed author and no signing, whatever the machine's config says.
rf_git() { git -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }

# rf_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
rf_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# rf_fn <name> — function <name>'s lines out of the tree's bin/lib/merge.sh: its one line, or its lines
# to the first } that starts one.
rf_fn() {
  sed -n -e "/^$1() {.*}\$/{p;q;}" -e "/^$1() {/,/^}/p" "${TREE}/bin/lib/merge.sh"
}

# The cases, through the tree's binary, or its bash fetch_branch and ref_in on an older tree.
fx_refs_body() {
  local seed="${ROOT}/seed" origin="${ROOT}/origin.git" p="${ROOT}/proj" lost="${ROOT}/lost" a b pc bin fns f fn
  rf_git init -q -b main "${seed}"
  rf_git -C "${seed}" commit -q --allow-empty -m a; a="$(git -C "${seed}" rev-parse HEAD)"
  rf_git -C "${seed}" checkout -q -b story/p; rf_git -C "${seed}" commit -q --allow-empty -m p
  pc="$(git -C "${seed}" rev-parse HEAD)"
  rf_git -C "${seed}" checkout -q main; rf_git -C "${seed}" commit -q --allow-empty -m b; b="$(git -C "${seed}" rev-parse HEAD)"
  git clone -q --bare "${seed}" "${origin}"
  # --no-local copies only main's objects, so P reaches the clone only through the fetch.
  git clone -q --no-local --single-branch --branch main "${origin}" "${p}"
  git clone -q --no-local "${origin}" "${lost}"; git -C "${lost}" remote set-url origin "${ROOT}/gone.git"
  FX_CALLS=(); FX_EXPECT="${RF_DONE}"
  if [[ -f "${TREE}/bin/ported/_fetch-branch" && -f "${TREE}/bin/ported/_ref-in" ]]; then
    bin="$(rf_bin)"
    FX_ENV=("RF_BIN=${bin}")
    # shellcheck disable=SC2016 # the program expands RF_BIN
    FX_CMD=(bash -c 'rf_fetch() { "${RF_BIN}" _fetch-branch "$1" "$2"; }
rf_in() { "${RF_BIN}" _ref-in "$1" "$2" "$3"; }
'"${RF_CHECK}" _ "${RF_DONE}" "${p}" "${lost}" "${a}" "${b}" "${pc}" "${RF_NONE}")
  else
    fns="REF_READ_WAIT=60"
    for f in within ref_in fetch_branch; do
      fn="$(rf_fn "${f}")"
      [[ -n "${fn}" ]] || { echo "refs body: no ${f}() in ${TREE}/bin/lib/merge.sh" >&2; return 1; }
      fns+=$'\n'"${fn}"
    done
    # shellcheck disable=SC2016 # the program expands its own $1 to $3
    FX_CMD=(bash -c "${fns}"'
rf_fetch() { fetch_branch "$1" "$2"; }
rf_in() { ref_in "$1" "$2" "$3"; }
'"${RF_CHECK}" _ "${RF_DONE}" "${p}" "${lost}" "${a}" "${b}" "${pc}" "${RF_NONE}")
  fi
}
