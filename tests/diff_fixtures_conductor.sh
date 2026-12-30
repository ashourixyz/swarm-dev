# shellcheck shell=bash
# diff_fixtures_conductor.sh — tests/speed_run.sh's body fixture for conductor_name and conduct_epic
# (bin/lib/build.sh), which the binary's _conductor and _conduct-epic entries (cmd/swarm/conductor.go,
# internal/conductor) run. It is for tests/nopy_test.sh, which bars python3, awk, sed, perl, basename,
# ls, tr and cksum for it. A tree with bin/ported/_conductor runs its binary straight, never through
# swarm.sh, whose own start runs awk. An older tree runs its own bash functions, their lines taken from
# bin/swarm.sh, bin/lib/build.sh and bin/lib/board.sh, with the path hash and name slug through its
# binary's _path-hash and _name-slug. The backlog names are of fixed dirs,
# never under the fixture root, so both trees hash the same bytes; none need exist. conduct_epic reads
# the fixture's project: two briefs that share a cut name (the newer wins), a board epic past 32
# characters, and neither. The command prints each read, then CB_DONE; its FX_EXPECT is a backlog name.
# It makes no gh or herdr call, so FX_CALLS names none. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# CB_DONE: the line the body prints once every read has run.
CB_DONE="conductor body: done"
# CB_DIRS: the dirs whose backlog conductor's name the body prints: two of one name, and one whose name
# has multibyte characters. CB_BACKLOG is the first's, as bash's conductor_name gave it.
CB_DIRS=("/Users/a/Work/app" "/Users/b/Work/app" "/Users/a/Work/zoë-prøjects-and-more")
CB_BACKLOG="conduct-backlog-app-2640d6"
# CB_LONG: two epics past 32 characters whose conductors share one cut name, conduct-an-epic-with-a-slug-long.
CB_LONG=(an-epic-with-a-slug-long-enough-one an-epic-with-a-slug-long-enough-two)

# CB_CHECK: the body's program, after a cname <dir> <epic> function (conductor_name for the project at
# <dir>) and a cepic <name> one (conduct_epic in the fixture's project). Its words are CB_DONE, then
# CB_DIRS. Each read prints its label, what it printed as a caller's $( ) reads it and its exit status.
# shellcheck disable=SC2016 # the program's own $1 and names
CB_CHECK='done_line="$1"; shift
look() { local label="$1" out rc=0; shift; out="$("$@")" || rc=$?; printf "%s:\n%s\n%s exit=%s\n" "${label}" "${out}" "${label}" "${rc}"; }
for d in "$@"; do look "backlog of ${d}" cname "${d}" backlog; done
look "a long epic" cname "$1" an-epic-with-a-slug-long-enough-to-cut
look "the newer brief" cepic conduct-an-epic-with-a-slug-long
look "a name past 32" cepic conduct-an-epic-with-a-slug-long-enough-one-more
look "the board epic" cepic conduct-a-board-epic-whose-slug-i
look "neither" cepic Conduct-Nothing.Here
look "the backlog" cepic "$(cname "${CB_PROJECT}" backlog)"
printf "%s\n" "${done_line}"'
