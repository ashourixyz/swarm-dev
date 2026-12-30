# shellcheck shell=bash
# diff_fixtures_refs_body.sh — tests/speed_run.sh's body fixture for the binary's _fetch-branch and _ref-in
# entries (cmd/swarm/refs.go), which bash's fetch_branch and ref_in (bin/lib/merge.sh) run. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with both entries' markers
# (bin/ported/_fetch-branch and bin/ported/_ref-in) runs its binary straight, as `<binary> _fetch-branch
# <dir> <branch>` and `<binary> _ref-in <dir> <ref> <branch>`, never through swarm.sh, whose own start
# runs awk; neither entry needs a frame. An older tree runs its own fetch_branch and ref_in, with within,
# the functions' lines out of that tree's bin/lib/merge.sh, and REF_READ_WAIT at its 60 s. The project
# is a clone of a local bare origin, so nothing reaches the network. The command prints each case's name
# and exit, whether the fetch left origin/story/p at origin's head, then RF_DONE, which its FX_EXPECT
# names. It makes no gh or herdr call, so FX_CALLS names none. speed_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
