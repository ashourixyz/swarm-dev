# shellcheck shell=bash
# diff_fixtures_lines_body.sh — tests/diff_run.sh's body fixture for the binary's three entries behind
# wait --lead's reported:, sign-blocked: and restack: lines (cmd/swarm/lead_agent_lines.go): _reported-lines,
# _sign-blocked-lines and _restack-lines, which the lead queue's _lead-queue runs in-process. It is for
# tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for it. It runs the tree's binary straight,
# with the frame the tree's swarm.sh hands those entries, never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub plugin root whose swarm.sh answers
# _lead-reads, and the _lead-starts of a tree from before its arm went, with fixed lines, starts no program,
# and fails every other call on stderr: none of the three entries asks bash anything. The body runs each entry on non-empty work, checks its exit,
# what it printed and the restack files it leaves, then prints LAL_DONE, which its FX_EXPECT names. A tree
# with no marker for an entry (bin/ported/<entry>) prints LAL_DONE alone, so a --base run against a tree
# from before the switch matches; tests/diff_fixtures_lead_stuck.sh compares the real lines through
# wait --lead on both trees. The fixture makes no gh or herdr call. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# lal_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
lal_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}"
}

# lal_git <args> — git for the fixture's repos, with no global or system config, so it never signs with the
# caller's key.
lal_git() {
  env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
    git -c user.name=Builder -c user.email=builder@example.test -c commit.gpgsign=false "$@"
}

# lal_item <dir> <slug> <front-matter line>... — an item file under the world's board's <dir>.
lal_item() { { echo ---; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $2"; } > "${W}/docs/$1/$2.md"; }

# lal_project — W, ${ROOT}/w: the world the body copies to P, ${ROOT}/run, a git checkout, where the entries
# run; and the stub plugin root.
#   reported:      epic e is active, its conductor wrote its report, and its story lal-r is ready.
#   sign-blocked:  builder lal-b runs in pane w:b, a pane of the project's tab records; its worktree
#                  ${ROOT}/run-wt/lal-b (the copy's) holds work.txt uncommitted on a commit at LAL_COMMIT, and its
#                  incident in events.tsv names that commit. ${ROOT}/agents is herdr's list, naming it.
#   restack:       lal-p's PR merged under two stacked children, each with a lead line written at LAL_AT:
#                  lal-k's PR is still on the head it had (its restack: line), and lal-q's is on a new head
#                  the last heads pass read (a pushed line); lal-gone's story is off the board.
lal_project() {
  W="${ROOT}/w"; P="${ROOT}/run"
  mkdir -p "${W}/docs/stories" "${W}/docs/epics" "${W}/.swarm/lead" "${W}/.swarm/state" "${W}/.swarm/restack" \
    "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects"
  lal_git -C "${W}" init -q
  : > "${W}/.swarm/lead/seen"
  lal_item epics e "status: active"
  lal_item stories lal-r "kind: code" "status: ready" "epic: e"
  echo "# report" > "${W}/.swarm/conduct-e.report.md"
  lal_item stories lal-b "kind: code" "status: ready"
  echo "w:b lal-b" > "${W}/.swarm/state/builders"
  local w="${ROOT}/run-wt/lal-b"
  mkdir -p "${w}"; lal_git -C "${w}" init -q
  echo one > "${w}/a.txt"; lal_git -C "${w}" add a.txt
  GIT_AUTHOR_DATE="${LAL_COMMIT}" GIT_COMMITTER_DATE="${LAL_COMMIT}" lal_git -C "${w}" commit -q -m one
  echo work > "${w}/work.txt"
  printf '2026-12-01T00:00:00Z\tincident\tlal-b\tw:b\tsign-blocked: lal-b (unsigned work since %s)\n' "${LAL_COMMIT}" \
    > "${W}/.swarm/events.tsv"
  echo '{"result":{"agents":[{"name":"lal-b","agent_status":"idle","pane_id":"w:b"}]}}' > "${ROOT}/agents"
  lal_item stories lal-k "kind: code" "status: ready" "depends_on: [lal-p]"
  lal_item stories lal-q "kind: code" "status: ready" "depends_on: [lal-p]"
  echo "lal-p ${LAL_URL1} ${LAL_URL2} ${LAL_H1} lead ${LAL_AT}" > "${W}/.swarm/restack/lal-k"
  echo "lal-p ${LAL_URL1} ${LAL_URL3} ${LAL_H1} lead ${LAL_AT}" > "${W}/.swarm/restack/lal-q"
  echo "lal-p ${LAL_URL1} ${LAL_URL3} ${LAL_H1} lead ${LAL_AT}" > "${W}/.swarm/restack/lal-gone"
  echo "# nudge" > "${W}/.swarm/restack/lal-gone.nudge.md"
  { echo "= . o/r"
    printf '+ o/r lal-k %s %s MERGEABLE green %s\n' "${LAL_URL2}" "${LAL_H1}" "${LAL_AT}"
    printf '+ o/r lal-q %s %s MERGEABLE green %s\n' "${LAL_URL3}" "${LAL_H3}" "${LAL_AT}"; } > "${W}/.swarm/lead/prs"
  # shellcheck disable=SC2016 # the stub's own $1, $2 and $*
  printf '%s\n' 'case "$1" in' \
    '  _lead-reads) printf "lead-reads\tstub\n"; exit 0 ;;' \
    '  _lead-starts) printf "lead-starts\tstub\n"; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
}

# lal_frame — FX_ENV: the frame the tree's swarm.sh hands the binary for _reported-lines in P, read in the
# build, on a copy of W that goes once read, through a stand-in binary: it passes every other call (such as _settings-load) to the real
# one, and for _reported-lines writes its SWARMDEV_ names alone and exits; the file goes once read. The
# three entries get the same frame, as binary_run hands the backlog conductor's name to none of them.
# SWARMDEV_BIN is left out, and SWARMDEV_HOME is the stub plugin root. That swarm.sh runs with diff_run.sh's
# CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none of the caller's names that move a frame path
# (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names the fixture's own Claude projects folder and gh
# cache, never the caller's session logs.
lal_frame() {
  local bin="$1" line
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _reported-lines ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  cp -Rp "${W}" "${P}"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" _reported-lines < /dev/null > /dev/null
  # A binary that builds its own frame takes P from SWARM_PROJECT; an older tree hands it over in the frame.
  FX_ENV=("SWARM_PROJECT=${P}" "SWARMDEV_HOME=${ROOT}/stub-home")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -rf "${ROOT}/frame.env" "${ROOT}/frame-dump" "${P}"
}

# The three entries on lal_project: e's reported: line, lal-b's sign-blocked: line, and lal-k's restack:
# line, with a pushed line appended to lal-q's file and lal-gone's file and nudge removed.
fx_lead_agent_lines_body() {
  local e bin
  FX_CALLS=(); FX_EXPECT="${LAL_DONE}"
  for e in _reported-lines _sign-blocked-lines _restack-lines; do
    if [[ ! -f "${TREE}/bin/ported/${e}" ]]; then
      # shellcheck disable=SC2016 # the inner bash expands $1
      FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${LAL_DONE}")
      return 0
    fi
  done
  lal_project
  bin="$(lal_bin)"
  lal_frame "${bin}"
  FX_CMD=(bash -c "${LAL_CHECK}" _ "${bin}" "${LAL_DONE}" "${W}" "${P}" "${ROOT}/agents" "${LAL_PRS_AT}"
    "reported: e (1 stories still an agent's), exit: swarm.sh conduct e"
    "sign-blocked: lal-b (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
    "restack: lal-k ${LAL_URL2} (parent lal-p merged), exit: start a builder in lal-k${LAL_EXIT}"
    "lal-p ${LAL_URL1} ${LAL_URL3} ${LAL_H1} lead ${LAL_AT}"$'\n'"lal-p ${LAL_URL1} ${LAL_URL3} ${LAL_H3} pushed ${LAL_PRS_AT}")
}
