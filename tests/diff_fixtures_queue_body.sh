# shellcheck shell=bash
# diff_fixtures_queue_body.sh — tests/speed_run.sh's body fixture for the binary's _lead-queue
# (cmd/swarm/lead_queue.go), the lead queue that bash's lead_queue runs. It is for tests/nopy_test.sh,
# which bars python3, awk, sed, perl and curl for it. It runs the tree's binary straight, with the frame
# the tree's swarm.sh hands that entry, never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub plugin root whose swarm.sh starts no program and
# fails every call, but for the _lead-reads reads an older tree's binary asks: holds (none), builder-model
# (every builder on opus), review-pass (no pass) and ci-data (each line as it is). This tree's makes them in
# process, off the world's files. ps on PATH prints no
# process. The body runs the entry on non-empty work, checks its exit, what it printed, the restack file
# it appends to and the events.tsv line it writes, then prints QB_DONE, which its FX_EXPECT names. A tree
# with no marker for the entry (bin/ported/_lead-queue) prints QB_DONE alone, so a --base run against a
# tree from before the switch matches; tests/diff_fixtures_lead_queue.sh and the other lead fixtures
# compare the real lines through wait --lead on both trees. The fixture makes no gh or herdr call.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# QB_DONE: the line the body prints once the entry did its work.
QB_DONE="lead queue body: done"
# QB_H*: two PR heads. QB_URL*: PRs of o/r: 1 the parent's, 2 and 3 its stacked children's.
QB_H1=1111111111111111111111111111111111111111
QB_H3=3333333333333333333333333333333333333333
QB_URL1=https://github.com/o/r/pull/1
QB_URL2=https://github.com/o/r/pull/2
QB_URL3=https://github.com/o/r/pull/3
# QB_AT: when each restack lead line was written, and when each PR was opened. QB_PRS_AT: when the last
# heads pass started, after it.
QB_AT=1790000000
QB_PRS_AT=1790000100
# QB_RED: a red base head red_mains names, with no fix-main story.
QB_RED=aaaaaaa111111111111111111111111111111111
# QB_ASKS: NO_AGENT_ASKS, as lead_queue hands it.
QB_ASKS="tell story review-agent step-up _step-up restart agent"

# QB_CHECK: the body's command, as bash -c's program. Its words: <binary> <done line> <world> <project>
# <herdr list file> <want> <qb-q's restack file after> <events line>, then the entry's arguments. It copies
# <world> to <project>, where the frame points, runs the entry there with the list on stdin, and prints the
# done line when it exits 0 and prints <want>, qb-q's restack file is as given, and events.tsv gained one
# line holding <events line>; else it says what differed on stderr and exits 1. It removes the copy as it
# exits, so the run leaves every file of the fixture root as the build left it, as the tree with no marker
# does. Builtins, cp, rm and the binary alone: no other program starts.
# shellcheck disable=SC2016 # the program's own names
QB_CHECK='bin="$1" done="$2" W="$3" P="$4" list="$5" want="$6" restack="$7" line="$8"; shift 8
trap '"'"'rm -rf "${P}"'"'"' EXIT
fail() { printf "%s\n" "$@" >&2; exit 1; }
cp -Rp "${W}" "${P}" || fail "could not copy ${W} to ${P}"
before="$(< "${P}/.swarm/events.tsv")"
out="$("${bin}" _lead-queue "$@" < "${list}")" || fail "_lead-queue exited $?"
[[ "${out}" == "${want}" ]] || fail "_lead-queue printed:" "${out}" "not:" "${want}"
[[ "$(< "${P}/.swarm/restack/qb-q")" == "${restack}" ]] || fail "qb-q'"'"'s restack file holds:" "$(< "${P}/.swarm/restack/qb-q")" "not:" "${restack}"
after="$(< "${P}/.swarm/events.tsv")"; added="${after#"${before}"$'"'"'\n'"'"'}"
[[ "${after}" != "${before}" && "${added}" != *$'"'"'\n'"'"'* && "${added}" == *"${line}"* ]] \
  || fail "_lead-queue added to events.tsv:" "${added}" "not one line holding:" "${line}"
printf "%s\n" "${done}"'
