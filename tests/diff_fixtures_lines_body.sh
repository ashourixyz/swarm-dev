# shellcheck shell=bash
# diff_fixtures_lines_body.sh — tests/speed_run.sh's body fixture for the binary's three entries behind
# wait --lead's reported:, sign-blocked: and restack: lines (cmd/swarm/lead_agent_lines.go): _reported-lines,
# _sign-blocked-lines and _restack-lines, which the lead queue's _lead-queue runs in-process. It is for
# tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for it. It runs the tree's binary straight,
# with the frame the tree's swarm.sh hands those entries, never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub plugin root whose swarm.sh answers
# the _lead-starts of a tree from before its arm went with a fixed line, starts no program, and fails every other call on stderr: none of the three entries asks bash anything. The body runs each entry on non-empty work, checks its exit,
# what it printed and the restack files it leaves, then prints LAL_DONE, which its FX_EXPECT names. A tree
# with no marker for an entry (bin/ported/<entry>) prints LAL_DONE alone, so a --base run against a tree
# from before the switch matches. The fixture makes no gh or herdr call. speed_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LAL_DONE: the line the body prints once the three entries did their work.
LAL_DONE="lead agent lines body: done"
# LAL_H*: two PR heads. LAL_URL*: PRs of o/r: 1 the parent's, 2 and 3 its stacked children's.
LAL_H1=1111111111111111111111111111111111111111
LAL_H3=3333333333333333333333333333333333333333
LAL_URL1=https://github.com/o/r/pull/1
LAL_URL2=https://github.com/o/r/pull/2
LAL_URL3=https://github.com/o/r/pull/3
# LAL_AT: when each restack lead line was written. LAL_PRS_AT: when the last heads pass started, after it.
LAL_AT=1790000000
LAL_PRS_AT=1790000100
# LAL_COMMIT: when the blocked builder's worktree was last committed, the time its incident names.
LAL_COMMIT=2026-12-01T00:00:00Z
# LAL_EXIT: the restack: line's exit, after its child's name.
LAL_EXIT="'s worktree to merge the base in and push, as its Stacked line in swarm.sh status says"

# LAL_CHECK: the body's command, as bash -c's program. Its words: <binary> <done line> <world> <project>
# <herdr list file> <LEAD_PRS_AT> <reported: line> <sign-blocked: line> <restack: line> <lal-q's restack
# file after>. It copies <world> to <project>, where the frame points, runs the three entries in turn there,
# and prints the done line when each exits 0 and prints its line, lal-q's restack file is as given, and
# lal-gone's file and nudge are gone; else it says what differed on stderr and exits 1. It removes the copy
# as it exits, so the run leaves every file of the fixture root as the build left it, as the tree with no
# marker does. Builtins, cp, rm and the binary alone: no other program starts.
# shellcheck disable=SC2016 # the program's own names
LAL_CHECK='bin="$1" done="$2" W="$3" P="$4" list="$5" at="$6"; R="${P}/.swarm/restack"
trap '"'"'rm -rf "${P}"'"'"' EXIT
fail() { printf "%s\n" "$@" >&2; exit 1; }
cp -Rp "${W}" "${P}" || fail "could not copy ${W} to ${P}"
out="$("${bin}" _reported-lines)" || fail "_reported-lines exited $?"
[[ "${out}" == "$7" ]] || fail "_reported-lines printed:" "${out}" "not:" "$7"
out="$("${bin}" _sign-blocked-lines < "${list}")" || fail "_sign-blocked-lines exited $?"
[[ "${out}" == "$8" ]] || fail "_sign-blocked-lines printed:" "${out}" "not:" "$8"
out="$("${bin}" _restack-lines "${at}")" || fail "_restack-lines exited $?"
[[ "${out}" == "$9" ]] || fail "_restack-lines printed:" "${out}" "not:" "$9"
[[ "$(< "${R}/lal-q")" == "${10}" ]] || fail "lal-q'"'"'s restack file holds:" "$(< "${R}/lal-q")" "not:" "${10}"
[[ ! -e "${R}/lal-gone" && ! -e "${R}/lal-gone.nudge.md" ]] || fail "lal-gone'"'"'s restack file or nudge stands"
printf "%s\n" "${done}"'
