# shellcheck shell=bash
# diff_fixtures_lead_lines.sh — tests/speed_run.sh's body fixtures for the binary's three entries behind
# wait --lead's PR lines (cmd/swarm/lead_lines.go): _pr-lines (the conflict: and unmerged: lines),
# _story-pr-rows (the rows the stuck: lines read) and _main-red-lines (the
# main-red: lines). They are for tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for them.
# Each runs the tree's binary straight, with the frame the tree's swarm.sh hands that entry, never through
# swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub
# plugin root whose swarm.sh starts no program and fails every call, but for the two an older tree's binary
# asks, _lead-reads review-pass (every pair a pass) and ci-data (each line as it is): this tree's reads both
# in process, off the project's own files. ps on PATH prints no process. Each fixture runs its
# entry on non-empty work, checks its exit and that its output is the lines it must print there, then prints
# LL_DONE, which its FX_EXPECT names. A tree with no marker for the entry (bin/ported/<entry>) prints LL_DONE
# alone, so a --base run against a tree from before the switch matches; tests/diff_fixtures_lead_prs.sh
# compares the real lines through wait --lead on both trees. No fixture makes a gh or herdr call.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LL_DONE: the line each body prints once its entry did its work.
LL_DONE="lead lines body: done"
# LL_H*: four PR heads. LL_URL*: their PRs, of o/r. LL_OPENED: when each was opened, long before any
# queue_minutes, as the heads pass writes it (epoch seconds).
LL_H1=1111111111111111111111111111111111111111
LL_H2=2222222222222222222222222222222222222222
LL_H3=3333333333333333333333333333333333333333
LL_H4=4444444444444444444444444444444444444444
LL_URL1=https://github.com/o/r/pull/7
LL_URL2=https://github.com/o/r/pull/8
LL_URL3=https://github.com/o/r/pull/9
LL_URL4=https://github.com/o/r/pull/10
LL_OPENED=1790000000
# LL_RED*: three red base heads.
LL_RED1=aaaaaaa000000000000000000000000000000000
LL_RED2=bbbbbbb000000000000000000000000000000000
LL_RED3=ccccccc000000000000000000000000000000000

# LL_CHECK: the body's command, as bash -c's program: run <binary> <entry> [arg...] and print LL_DONE when it
# exits 0 and prints <want>, else say what it did on stderr and exit 1. Its words: <binary> <entry> <want>
# <done line> [arg...]. stdin goes to the entry.
# shellcheck disable=SC2016 # the program's own $1 to $4 and names
LL_CHECK='bin="$1" entry="$2" want="$3" done="$4"; shift 4
out="$("${bin}" "${entry}" "$@")" && rc=0 || rc=$?
if [[ ${rc} -ne 0 || "${out}" != "${want}" ]]; then
  printf "%s exited %s and printed:\n%s\nnot:\n%s\n" "${entry}" "${rc}" "${out}" "${want}" >&2; exit 1
fi
printf "%s\n" "${done}"'

# ll_bin — the tree's binary, as its swarm.sh finds it under speed_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
ll_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}
