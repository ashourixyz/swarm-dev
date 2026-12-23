# shellcheck shell=bash
# diff_fixtures_step_up_story.sh — tests/diff_run.sh's body fixture for step_up_story (bin/lib/lifecycle.sh),
# which the binary's _step-up-story entry (cmd/swarm/step_up_story.go, internal/stepup's Story) runs: a
# ready code story whose worktree is there and whose one PR is open passes, and STEP_SRC, STEP_PR and
# STEP_PRS are printed a line each. A tree with bin/ported/_step-up-story runs its binary straight, with
# the frame set here, never through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar
# python3, awk and sed for it. An older tree runs its own bash step_up_story, sourced from bin/lib with
# swarm.sh's readers it calls and the frame's globals as bin/swarm.sh sets them. Once the entry is on
# main every base has the marker, so that side runs only on the PR that ported it. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # diff_run.sh reads the FX_ settings; the stub and the bash -c expand their own names

# SUS_PR: the open PR the gh stub lists on story/b1, and the body's STEP_PR line (FX_EXPECT).
SUS_PR=https://github.com/o/r/pull/7

# The body: step_up_story b1 in project ROOT/proj, a git checkout with origin https://github.com/o/r and
# its board in docs/, b1's worktree ROOT/proj-wt/b1 there, and the lead holding another story (so the
# holds are read and b1's is none). ROOT/gh-stub lists one open PR for pr list and fails any other call.
fx_step_up_story_body() {
  local p bin
  mkdir -p "${ROOT}/proj/.claude/swarm" "${ROOT}/proj/docs/stories" "${ROOT}/proj/.swarm" "${ROOT}/proj-wt/b1"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git init -q "${p}"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "${p}" remote add origin https://github.com/o/r
  : > "${p}/.claude/swarm/config"
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" --- "" "# b1" > "${p}/docs/stories/b1.md"
  printf '2026-12-22T10:00:00Z\thold\tb2\tw:lead\tlead (waiting on the user)\n' > "${p}/.swarm/events.tsv"
  printf '#!/bin/sh\ncase "$1 $2" in "pr list") echo %s ;; *) exit 1 ;; esac\n' \
    "'[{\"autoMergeRequest\":null,\"state\":\"OPEN\",\"url\":\"${SUS_PR}\"}]'" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
  FX_CWD="${p}"
  FX_ENV=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
  FX_EXPECT="${SUS_PR}"
  FX_CALLS=("gh pr list -R https://github.com/o/r --head story/b1 --state all")
  bin="$(moved_bin)"
  if [[ -f "${TREE}/bin/ported/_step-up-story" ]]; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_IN_REPO=1
      "SWARMDEV_AGENT_KINDS=code docs chore" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv")
    FX_CMD=("${bin}" _step-up-story b1)
    return 0
  fi
  FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" EVENTS_LOG="$2/.swarm/events.tsv"
source "$1/bin/lib/agents.sh"; source "$1/bin/lib/binary.sh"; source "$1/bin/lib/build.sh"; source "$1/bin/lib/board.sh"
source "$1/bin/lib/lifecycle.sh"
eval "$(sed -n -e "/^under_lead_hold()/,/^}/p" -e "/^LEAD_HOLD_WHY=/p" -e "/^worktree_for()/p" -e "/^repo_dir()/p" -e "/^json()/p" "$1/bin/swarm.sh")"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; board_rel() { :; }; BOARD_IN_REPO=1
step_up_story b1; printf "%s\n" "${STEP_SRC}" "${STEP_PR}" "${STEP_PRS}"' _ "${TREE}" "${p}")
}
