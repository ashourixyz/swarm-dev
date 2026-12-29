# shellcheck shell=bash
# diff_fixtures_stacked_parents_body.sh — tests/diff_run.sh's body fixture for the binary's
# _stacked-parents entry (cmd/swarm/stacked_parents.go), which bash's stacked_parents (bin/lib/merge.sh)
# runs. It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with the
# entry's marker (bin/ported/_stacked-parents) runs its binary straight, as `<binary> _stacked-parents
# <child> [on|left]` with SWARMDEV_PROJECT and SWARMDEV_EVENTS_LOG set as binary_run sets them, never
# through swarm.sh, whose own start runs awk. An older tree runs its own stacked_parents, the function's
# lines out of that tree's bin/lib/merge.sh, after its bin/lib/agents.sh, which sets EVENT_OUTCOME_AWK.
# The log holds every form the rule reads, a key=value tail on some rows. The command prints each
# child's answer in each mode, and a project with no log, then SP_DONE, which its FX_EXPECT names. It
# makes no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SP_DONE: the line the body prints once every case has run.
SP_DONE="stacked parents body: done"

# SP_LOG: the events.tsv rows, as printf's format. done stacked on p and left q and r out, then its
# build was done; closed, reset, failed and redone stacked and then had their start closed, reset, fail
# or a build from the base follow; starting stacked and has no story row yet; nosplit's stacked event
# is not stack_start's. A ~~ tail is on done's, closed's and starting's stacked rows.
SP_LOG='2026-12-01T00:00:01Z\tstacked\tdone\tw:p\tok (on p; left q: conflicts with p in a.txt; left r: conflicts with p in b.txt) ~~ round=1\n'\
'2026-12-01T00:00:02Z\tstory\tdone\tw:p\tok ~~ model=opus\n'\
'2026-12-01T00:00:03Z\tstacked\tclosed\tw:p\tok (on p) ~~ round=1\n'\
'2026-12-01T00:00:04Z\tclose\tclosed\tw:p\tok\n'\
'2026-12-01T00:00:05Z\tstacked\treset\tw:p\tok (on p q)\n'\
'2026-12-01T00:00:06Z\treset:hard\treset\tw:p\tok\n'\
'2026-12-01T00:00:07Z\tstacked\tfailed\tw:p\tok (on p)\n'\
'2026-12-01T00:00:08Z\tstory\tfailed\tw:p\tfailed: no worktree\n'\
'2026-12-01T00:00:09Z\tstacked\tredone\tw:p\tok (on p)\n'\
'2026-12-01T00:00:10Z\tstory\tredone\tw:p\tok\n'\
'2026-12-01T00:00:11Z\tstory\tredone\tw:p\tok\n'\
'2026-12-01T00:00:12Z\tstacked\tstarting\tw:p\tok (on s; left t: conflicts with s in c.txt) ~~ round=2\n'\
'2026-12-01T00:00:13Z\tstacked\tnosplit\tw:p\trefused (p has no PR)\n'

# SP_CHECK: the body's cases, as bash -c's program after an sp_parents <project> <child> [mode] function
# that runs the tree's stacked_parents over <project>'s events.tsv. Its words are SP_DONE, the project,
# and a project with no events.tsv. Each case prints `<child> <mode>: [<answer>] <exit>`. A case that
# exits non-zero is named on stderr, and the command then exits 1 without SP_DONE, so a read that never
# ran is red.
# shellcheck disable=SC2016 # the program's own $1 to $3 and names
SP_CHECK='done_line="$1" proj="$2" bare="$3" failed=""
one() { local got rc=0 dir="$1"; shift; got="$(sp_parents "${dir}" "$@")" || rc=$?; echo "$1 ${2:-none}: [${got}] ${rc}"
  [[ ${rc} -eq 0 ]] || { echo "stacked parents body: $1 ${2:-none} exited ${rc}" >&2; failed=1; }; }
for child in done closed reset failed redone starting nosplit nobody; do
  one "${proj}" "${child}"; one "${proj}" "${child}" on; one "${proj}" "${child}" left
done
one "${bare}" done; one "${bare}" done on
[[ -z "${failed}" ]] || exit 1
printf "%s\n" "${done_line}"'

# sp_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
sp_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# The cases, through the tree's binary, or its bash stacked_parents on an older tree.
fx_stacked_parents_body() {
  local proj="${ROOT}/proj" bare="${ROOT}/bare" bin fn
  mkdir -p "${proj}/.swarm" "${bare}/.swarm"
  # shellcheck disable=SC2059 # SP_LOG is the format
  printf "${SP_LOG}" > "${proj}/.swarm/events.tsv"
  FX_CALLS=(); FX_EXPECT="${SP_DONE}"
  if tree_runs "${TREE}" _stacked-parents; then
    bin="$(sp_bin)"
    FX_ENV=("SP_BIN=${bin}")
    # shellcheck disable=SC2016 # the program expands SP_BIN
    FX_CMD=(bash -c 'sp_parents() { local dir="$1"; shift
  SWARMDEV_PROJECT="${dir}" SWARMDEV_EVENTS_LOG="${dir}/.swarm/events.tsv" "${SP_BIN}" _stacked-parents "$@"; }
'"${SP_CHECK}" _ "${SP_DONE}" "${proj}" "${bare}")
  else
    fn="$(sed -n '/^stacked_parents() {/,/^}/p' "${TREE}/bin/lib/merge.sh")"
    [[ -n "${fn}" ]] || { echo "stacked parents body: no stacked_parents() in ${TREE}/bin/lib/merge.sh" >&2; return 1; }
    FX_ENV=("SP_TREE=${TREE}")
    # shellcheck disable=SC2016 # the program sources the tree's agents.sh and sets EVENTS_LOG
    FX_CMD=(bash -c "${fn}"'
sp_parents() { local dir="$1"; shift
  ( PROJECT_DIR="${dir}"; SWARM_HOME="${SP_TREE}"; . "${SP_TREE}/bin/lib/agents.sh"; EVENTS_LOG="${dir}/.swarm/events.tsv"; stacked_parents "$@" ); }
'"${SP_CHECK}" _ "${SP_DONE}" "${proj}" "${bare}")
  fi
}
