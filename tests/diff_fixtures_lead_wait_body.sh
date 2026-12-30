# shellcheck shell=bash
# diff_fixtures_lead_wait_body.sh — tests/speed_run.sh's body fixtures for wait's --lead form in the binary
# (cmd/swarm/lead_wait.go), for tests/nopy_list.txt, which bars python3, awk, sed, perl and curl for them.
# Each runs the tree's binary straight, `<bin> wait --lead 0`, with the frame the tree's swarm.sh hands the
# binary (as diff_fixtures_prompt_body.sh builds it), never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check). Each builds on tests/diff_fixtures_lead_prs.sh's project
# (lp_project: origin o/r, the gh, herdr and ps stubs), and SWARMDEV_HOME names a stub plugin root whose
# swarm.sh answers each _lead-reads kind an older tree's poll asks for with the lines the real read gives on
# the fixture's board (this tree's poll makes those reads in process), logs each `_fix-main` and `review-agent` start (and `_lead-starts review-restart`, which
# starts review-agent) to ${ROOT}/stub.log and exits 0, starting no listed program. So the real detached
# children stay out of the check; tests/diff_fixtures_lead_wait.sh's fixtures cover them.
# Each runs one poll on work it must do, then LWB_CHECK checks the poll's exit and the lines it must leave
# (in its stdout, a file it writes, herdr's log or the stub's), with shell builtins, sleep, cp, rm and mv only,
# and prints LWB_DONE, which its FX_EXPECT names. So a run that stops before its work is red.
# A tree with no Go --lead form (no cmd/swarm/lead_wait.go, so its binary runs no poll for --lead) prints
# LWB_DONE alone, so a --base run against a tree from before the form matches, as does a run against the
# stage's tag. For that, the poll leaves nothing else to compare: it reaches the gh
# and herdr stubs straight from ${ROOT}/bin, ahead of speed_run.sh's shims, so no call is logged (FX_CALLS
# names none), and LWB_CHECK puts the project and the gh stub's files back as the build left them.
# tests/diff_fixtures_lead_wait.sh's fixtures compare the poll's lines, files and calls on both trees.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LWB_DONE: the line each body prints once the poll did its work.
LWB_DONE="lead wait body: done"

# LWB_HELD: the held: line the story gives.
LWB_HELD="held: lwb-h (a call the user must make)"

# LWB_CHECK: the body's command, as bash -c's program, run in the fixture root: <binary> <exit> <done line>
# [<file> <line>]... It runs `<binary> wait --lead 0` in proj, with bin (the gh and herdr stubs) first on
# PATH, and is red, saying why on stderr, unless the run exits <exit> and each <file> holds its <line> as a
# whole line within 10 s (a detached start logs after the poll ends), and the stub swarm.sh (stub.log) logged
# no call it had no answer for. A <file> of - is the run's stdout. Then it puts proj and fx (the gh stub's
# files) back from the copies it took first, removes the two logs and prints <done line>.
# shellcheck disable=SC2016 # the program's own names
LWB_CHECK='bin="$1" want="$2" done="$3"; shift 3
R="${PWD}"
fail() { printf "%s\n" "$@" >&2; exit 1; }
# has <text> <line> — <text> holds <line> as a whole line.
has() { local l; while IFS= read -r l; do [[ "${l}" != "$2" ]] || return 0; done <<< "$1"; return 1; }
# holds <file> <line> — <file> holds <line> as a whole line within 10 s.
holds() {
  local i
  for ((i = 0; i < 100; i++)); do
    [[ ! -f "$1" ]] || ! has "$(< "$1")" "$2" || return 0
    sleep 0.1
  done
  return 1
}
cp -R proj proj.was; cp -R fx fx.was
out="$(cd proj && PATH="${R}/bin:${PATH}" HERDR_BIN_PATH="${R}/bin/herdr" "${bin}" wait --lead 0)" && rc=0 || rc=$?
[[ ${rc} -eq ${want} ]] || fail "wait --lead 0 exited ${rc}, not ${want}, and printed:" "${out}"
while [[ $# -ge 2 ]]; do
  if [[ "$1" == - ]]; then has "${out}" "$2" || fail "wait --lead 0 printed no line \"$2\", but:" "${out}"
  else holds "$1" "$2" || fail "$1 holds no line \"$2\" within 10 s"; fi
  shift 2
done
if [[ -f stub.log ]]; then
  while IFS= read -r l; do [[ "${l}" != unanswered* ]] || fail "the stub swarm.sh had no answer: ${l#unanswered }"; done < stub.log
fi
rm -rf proj fx stub.log herdr.log
mv proj.was proj; mv fx.was fx
printf "%s\n" "${done}"'
