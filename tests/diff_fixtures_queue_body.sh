# shellcheck shell=bash
# diff_fixtures_queue_body.sh — tests/diff_run.sh's body fixture for the binary's _lead-queue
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
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# qb_git <args> — git for the fixture's repos, with no global or system config, so it never signs with the
# caller's key.
qb_git() {
  env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
    git -c user.name=Builder -c user.email=builder@example.test -c commit.gpgsign=false "$@"
}

# qb_item <dir> <slug> <front-matter line>... — an item file under the world's board's <dir>.
qb_item() { { echo ---; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $2"; } > "${W}/docs/$1/$2.md"; }
# qb_ev <command> <target> <outcome> — one more events.tsv line in the world, as append_event writes it.
qb_ev() { printf '2026-12-01T00:00:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${W}/.swarm/events.tsv"; }

# qb_project — W, ${ROOT}/w: the world the body copies to P, ${ROOT}/run, a git checkout, where the entry
# runs; the stub plugin root; and the ps stub. Herdr lists no agent of the project's (its own pane w:p1
# holds none).
#   held: and escalated:  qb-h is a lead story held for the user, qb-x one escalated with no hold.
#   no-agent:             qb-r is ready in epic e, its builder closed with its worktree beside the
#                         project, and agents.tsv has it on opus: the restart exit. qb-e is ready, its
#                         builder started and gone with no event that says why: the entry writes its
#                         no-agent events.tsv line.
#   reported:             epic e is active and its conductor wrote its report, with qb-r still an agent's.
#   restack:              qb-p's PR merged under two stacked children, each with a lead line written at
#                         QB_AT: qb-k's PR is still on the head it had (its restack: line), and qb-q's is on
#                         a new head the last heads pass read (a pushed line).
#   main-red:             red_mains names QB_RED on o/r's main, whose fix-main story is not on the board.
qb_project() {
  W="${ROOT}/w"; P="${ROOT}/run"
  mkdir -p "${W}/.claude/swarm" "${W}/docs/stories" "${W}/docs/epics" "${W}/.swarm/lead" "${W}/.swarm/state" \
    "${W}/.swarm/restack" "${ROOT}/run-wt/qb-r" "${ROOT}/bin" "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects"
  qb_git -C "${W}" init -q
  echo "merge = human" > "${W}/.claude/swarm/config"
  : > "${W}/.swarm/lead/seen"; : > "${W}/.swarm/events.tsv"
  echo "w:p1 conduct-e" > "${W}/.swarm/state/conductors"
  qb_item stories qb-h "kind: lead" "status: ready" "escalated_from: code" "held_for: a call the user must make"
  qb_item stories qb-x "kind: lead" "status: ready" "escalated_from: code"
  qb_item epics e "status: active"
  echo "# report" > "${W}/.swarm/conduct-e.report.md"
  qb_item stories qb-r "kind: code" "status: ready" "epic: e"
  qb_ev story qb-r ok; qb_ev close qb-r ok
  printf '2026-12-01\tcode\tqb-r\tclaude\topus\thigh\ts-qb-r\n' > "${W}/.swarm/agents.tsv"
  qb_item stories qb-e "kind: code" "status: ready" "epic: e"
  qb_ev story qb-e ok
  qb_item stories qb-k "kind: code" "status: ready" "epic: e" "depends_on: [qb-p]"
  qb_item stories qb-q "kind: code" "status: ready" "epic: e" "depends_on: [qb-p]"
  echo "qb-p ${QB_URL1} ${QB_URL2} ${QB_H1} lead ${QB_AT}" > "${W}/.swarm/restack/qb-k"
  echo "qb-p ${QB_URL1} ${QB_URL3} ${QB_H1} lead ${QB_AT}" > "${W}/.swarm/restack/qb-q"
  { echo "= . o/r"
    printf '+ o/r qb-k %s %s MERGEABLE pending %s\n' "${QB_URL2}" "${QB_H1}" "${QB_AT}"
    printf '+ o/r qb-q %s %s MERGEABLE pending %s\n' "${QB_URL3}" "${QB_H3}" "${QB_AT}"; } > "${W}/.swarm/lead/prs"
  echo '{"result":{"agents":[]}}' > "${ROOT}/agents"
  # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads holds") exit 0 ;;' \
    '  "_lead-reads builder-model") shift 2; for s in "$@"; do printf "builder-model\t%s\topus\n" "${s}"; done; exit 0 ;;' \
    '  "_lead-reads review-pass") shift 2; while [ $# -ge 2 ]; do printf "review-pass\t%s\t%s\t1\n" "$1" "$2"; shift 2; done; exit 0 ;;' \
    '  "_lead-reads ci-data") while IFS= read -r l; do printf "ci-data\t%s\n" "${l}"; done; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
  # A read of every process prints none, never the machine's own, where another test's swarm.sh merge may run.
  printf '#!/bin/sh\nexit 0\n' > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
}

# qb_frame <binary> — FX_ENV: the frame the tree's swarm.sh hands the binary for _lead-queue in P, read in
# the build, on a copy of W that goes once read, through a stand-in binary: it passes every other call (such
# as _settings-load) to the real one, and for _lead-queue writes its SWARMDEV_ names alone and exits; the
# file goes once read. So the run gets every setting and log path swarm.sh would give it, and the backlog
# conductor's name, which binary_run hands _lead-queue, and no other name of the build's. SWARMDEV_BIN is
# left out, SWARMDEV_HOME is the stub plugin root, and the ps stub goes first on PATH. That swarm.sh runs
# with diff_run.sh's CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none of the caller's names that move a
# frame path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names the fixture's own Claude projects
# folder and gh cache, never the caller's session logs.
qb_frame() {
  local bin="$1" line
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _lead-queue ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  cp -Rp "${W}" "${P}"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" _lead-queue < /dev/null > /dev/null
  # A binary that builds its own frame takes P from SWARM_PROJECT; an older tree hands it over in the frame.
  FX_ENV=("SWARM_PROJECT=${P}" "SWARMDEV_HOME=${ROOT}/stub-home" "PATH=${ROOT}/bin:${PATH}")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -rf "${ROOT}/frame.env" "${ROOT}/frame-dump" "${P}"
}

# The queue over qb_project, its lines in the queue's order: held: and escalated:, qb-r's no-agent:, the
# restack: line, the main-red: line and the reported: line; qb-q's restack file gains its pushed line and
# events.tsv qb-e's no-agent line.
fx_lead_queue_body() {
  local bin
  FX_CALLS=(); FX_EXPECT="${QB_DONE}"
  if ! tree_runs "${TREE}" _lead-queue; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${QB_DONE}")
    return 0
  fi
  qb_project
  bin="$(lal_bin)"
  qb_frame "${bin}"
  FX_CWD="${ROOT}"
  FX_CMD=(bash -c "${QB_CHECK}" _ "${bin}" "${QB_DONE}" "${W}" "${P}" "${ROOT}/agents"
    "held: qb-h (a call the user must make)
escalated: qb-x
no-agent: qb-r, exit: swarm.sh restart qb-r, or swarm.sh hold qb-r <reason>
restack: qb-k ${QB_URL2} (parent qb-p merged), exit: start a builder in qb-k's worktree to merge the base in and push, as its Stacked line in swarm.sh status says
main-red: aaaaaaa o/r main (test), exit: fix main by hand, as no fix-main story covers it yet
reported: e (4 stories still an agent's), exit: swarm.sh conduct e"
    "qb-p ${QB_URL1} ${QB_URL3} ${QB_H1} lead ${QB_AT}"$'\n'"qb-p ${QB_URL1} ${QB_URL3} ${QB_H3} pushed ${QB_PRS_AT}"
    "	no-agent	qb-e	-	ok"
    1 "${QB_PRS_AT}" "w:p1" "${QB_ASKS}" 3 --start-grace 600 --main-red-pick "" --red-mains "${QB_RED} o/r main test")
}
