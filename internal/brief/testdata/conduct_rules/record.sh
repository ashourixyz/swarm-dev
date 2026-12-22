#!/usr/bin/env bash
# record.sh — records what bin/lib/build.sh's auth_rule, goal_rule, goal_rule_if_on, give_up_rule,
# stacked_rule and clash_rule print, one <case>.txt file per case beside this script, for
# conduct_rules_test.go to compare its Go with. Run it from anywhere in a checkout whose six rules are
# still bash (before conduct-brief-go): bash internal/brief/testdata/conduct_rules/record.sh
# Each case is a project of its own whose config holds the case's settings. In it, a copy of
# bin/swarm.sh (its last line, the main call, cut) is sourced and the rule run, with the binary this
# checkout builds for the _rule and _stack-text calls stacked_rule and clash_rule make.
# CLAUDE_PROJECTS_DIR is /claude/projects, so no file holds a path of the machine that recorded it.
# Its cases match conduct_rules_test.go's, name for name.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${scratch}"' EXIT
(cd "${root}" && go build -o "${scratch}/swarm" ./cmd/swarm)
mkdir -p "${scratch}/tree/internal/agentenv"
cp -R "${root}/bin" "${scratch}/tree/"
cp "${root}/internal/agentenv/lists.txt" "${scratch}/tree/internal/agentenv/"
sed '$d' "${root}/bin/swarm.sh" > "${scratch}/tree/bin/swarm.sh"

# rec <case> <config> <rule> [args] — what <rule> [args] prints in a project whose config is <config>.
rec() {
  local p="${scratch}/$1" out="${here}/$1.txt" config="$2"
  shift 2
  mkdir -p "${p}/.claude/swarm"
  git -C "${p}" init -q
  printf '%s' "${config}" > "${p}/.claude/swarm/config"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  (cd "${p}" && env -i HOME="${scratch}" PATH="${PATH}" SWARM_PROJECT="${p}" SWARMDEV_BIN="${scratch}/swarm" \
    CLAUDE_PROJECTS_DIR=/claude/projects bash -c 'source "$1"; shift; "$@"' record "${scratch}/tree/bin/swarm.sh" "$@") > "${out}"
}

goal=$'goal = 3\n'
ladder=$'escalate_ladder = sonnet,opus\n'
rec auth "" auth_rule
rec goal "${goal}" goal_rule
rec goal-ladder "${goal}${ladder}" goal_rule
rec goal-if-on-off "" goal_rule_if_on
rec goal-if-on-off-ladder "${ladder}" goal_rule_if_on
rec goal-if-on "${goal}" goal_rule_if_on
rec goal-if-on-ladder "${goal}${ladder}" goal_rule_if_on
rec give-up-off-0 $'escalate_after = 0\n' give_up_rule
rec give-up-off-2 $'escalate_after = 2\n' give_up_rule
rec give-up-goal-0 "${goal}"$'escalate_after = 0\n' give_up_rule
rec give-up-goal-2 "${goal}"$'escalate_after = 2\n' give_up_rule
rec stacked-e "" stacked_rule e
rec stacked-backlog "" stacked_rule backlog
rec clash "" clash_rule
