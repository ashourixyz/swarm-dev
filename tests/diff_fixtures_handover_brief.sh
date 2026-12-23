# shellcheck shell=bash
# diff_fixtures_handover_brief.sh — tests/diff_run.sh's body fixture for handover_brief (bin/lib/lifecycle.sh),
# the brief a step-up's next rung and a restart's fresh builder start with, which the binary's
# _handover-brief entry (cmd/swarm/handover_brief.go, internal/rung's Brief) writes. tests/diff_fixtures_restart.sh
# and tests/diff_fixtures_tell_ladder.sh reach it through swarm.sh restart and a findings tell's step-up;
# tests/diff_fixtures_handover.sh is swarm.sh handover's, another command. fx_handover_brief_body writes
# s1's brief for a findings-3 step-up from sonnet to opus, with a commit, an uncommitted edit and an
# untracked file holding a run of backticks in s1's worktree, a review file of its HEAD, the step-up's
# findings and a PR whose CI has one failing check. It prints the run's exit status and output from the
# Handover heading on, its stderr merged in, then HANDOVER_BRIEF_DONE. A tree with bin/ported/_handover-brief runs its binary straight, with
# the frame that tree's swarm.sh hands it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh), never through
# swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar the programs the bash ran. An older
# tree runs its bash handover_brief from a copy of its swarm.sh less the last line, which calls main, with
# SWARM_HOME its tree, so the builder's brief names the same paths. It gets its PATH back once sourced, so
# its gh is the fixture's, as the binary's is. Once the entry is on main every base has the marker, so that
# side runs only on the PR that ported it and on a stage run from an older tag.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# HANDOVER_BRIEF_DONE: the line the body prints once the brief is written, and nopy_test.sh's FX_EXPECT.
HANDOVER_BRIEF_DONE="handover brief body: written"

# HANDOVER_BRIEF_PR: s1's open PR, which the step-up's STEP_PR names.
HANDOVER_BRIEF_PR="https://github.com/o/p/pull/7"

# HANDOVER_BRIEF_RUN: the body's program, after the tree's brief function (hb <slug> <src> <base> <trigger>
# <from> <to> <pr> [findings]). It prints the brief from its "## Handover" heading on: the builder's brief
# before it is _brief's, which other stories change and other fixtures compare, so the tag run against an
# older tag reads only this story's part. A run with no such heading prints all it said. Builtins only
# around the run.
# shellcheck disable=SC2016 # the program expands its own names
HANDOVER_BRIEF_RUN='out="$(hb s1 "${P}" main findings-3 sonnet opus "${HANDOVER_BRIEF_PR}" "${R}/findings.md" 2>&1)" && rc=0 || rc=$?
case "${out}" in *"## Handover"*) out="## Handover${out#*## Handover}" ;; esac
printf "exit=%s\n%s\n" "${rc}" "${out}"
[[ ${rc} -ne 0 ]] || printf "%s\n" "${HANDOVER_BRIEF_DONE}"'

# hb_project — the project ROOT/proj (P, its physical path): story s1 of epic e, ready, built on sonnet
# twice (agents.tsv), pushed to its origin ROOT/origin.git, and s1's worktree ROOT/proj-wt/s1 on story/s1
# with one commit past main, an edit to a tracked file and an untracked file. .swarm/reviews/s1.md is a
# review of that HEAD, ROOT/findings.md the findings the step-up took the place of, and ROOT/gh-stub
# answers gh pr checks with one failing check (exit 1) and fails any other call.
hb_project() {
  local wt
  P="${ROOT}/proj"; wt="${ROOT}/proj-wt/s1"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/reviews" "${ROOT}/claude-config"
  : > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" --- "" "# s1" "" "Make the thing." > "${P}/docs/stories/s1.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/e.md"
  printf '%s\n' '.swarm/' > "${P}/.gitignore"
  printf 'one\n' > "${P}/a.txt"
  callers_git init -q --bare "${ROOT}/origin.git"
  callers_git -C "${P}" init -q
  callers_git -C "${P}" add -A
  callers_git -C "${P}" commit -qm init
  callers_git -C "${P}" remote add origin "${ROOT}/origin.git"
  callers_git -C "${P}" push -q origin main 2>/dev/null
  callers_git -C "${P}" worktree add -q -b story/s1 "${wt}" main 2>/dev/null
  printf 'two\n' > "${wt}/b.txt"
  callers_git -C "${wt}" add b.txt
  callers_git -C "${wt}" commit -qm "add b"
  printf 'one\nmore\n' > "${wt}/a.txt"
  printf '%s\n' 'notes' '```' 'a fence' '```' > "${wt}/notes.md"
  P="$(cd "${P}" && pwd -P)"
  printf '2026-12-17\tcode\ts1\tclaude\tsonnet\thigh\tsa\n2026-12-18\tcode\ts1\tclaude\tsonnet\thigh\tsb\n' > "${P}/.swarm/agents.tsv"
  printf 'head: %s\n\nverdict: findings\n\n- a.txt: say more\n' "$(callers_git -C "${wt}" rev-parse HEAD)" > "${P}/.swarm/reviews/s1.md"
  printf 'Fix a.txt: it says too little.\n' > "${ROOT}/findings.md"
  # shellcheck disable=SC2016 # the stub expands its own names
  printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' '  "pr checks") echo "- test: https://github.com/o/p/actions/runs/1"; exit 1 ;;' \
    '  *) exit 1 ;;' 'esac' > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-stub"; FX_EXPECT="${HANDOVER_BRIEF_DONE}"
  FX_CALLS=("gh pr checks ${HANDOVER_BRIEF_PR}")
  FX_ENV=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 "P=${P}" "R=${ROOT}" "HANDOVER_BRIEF_PR=${HANDOVER_BRIEF_PR}"
    "HANDOVER_BRIEF_DONE=${HANDOVER_BRIEF_DONE}")
}

fx_handover_brief_body() {
  local line
  hb_project
  if [[ -f "${TREE}/bin/ported/_handover-brief" ]]; then
    oc_frame "${ROOT}/hb-frame.env" _handover-brief
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/hb-frame.env"
    rm -f "${ROOT}/hb-frame.env"
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'b="$1"; hb() { "${b}" _handover-brief "$@"; }
'"${HANDOVER_BRIEF_RUN}" _ "$(moved_bin)")
    return 0
  fi
  sed -e '$d' -e "s|^SWARM_HOME=.*|SWARM_HOME=$(printf '%q' "${TREE}")|" "${TREE}/bin/swarm.sh" > "${ROOT}/hb-swarm.sh"
  FX_ENV+=("SWARMDEV_BIN=$(config_bin)")
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'FX_PATH="${PATH}"; source "$1"; PATH="${FX_PATH}"; set +euo pipefail
hb() { (set -euo pipefail; STEP_PR="$7"; handover_brief "${@:1:6}" "${@:8}"); }
'"${HANDOVER_BRIEF_RUN}" _ "${ROOT}/hb-swarm.sh")
}
