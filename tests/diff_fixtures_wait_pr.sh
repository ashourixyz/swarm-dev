# shellcheck shell=bash
# diff_fixtures_wait_pr.sh — tests/speed_run.sh's wait-pr fixtures: each way `swarm.sh wait-pr` ends, so
# the Go port (the port-wait-pr epic) is held to what the bash does. Green, a story PR's first green, red
# with the ladder off and red in the story's review pane under the ladder below its threshold; each
# exit-2 form; and TERM, HUP and INT in a pause, each sent to swarm.sh's pid alone and to its process
# group. Each runs on tests/merge_fixture.sh's project and gh stub, through diff_fixtures_ci_gate.sh's
# diff_ci_gate_project, with SWARM_MERGE_POLL=1 so no fixture pauses past a second.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2119,SC2120 # a helper's optional argument that no fixture passes now
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# wait_pr_project [config line]... — diff_ci_gate_project's project, with each line added to its
# config; FX_CMD is swarm.sh wait-pr, the caller's arguments to come.
wait_pr_project() {
  diff_ci_gate_project
  [[ $# -eq 0 ]] || printf '%s\n' "$@" >> "${P}/.claude/swarm/config"
  WAIT_PR=(bash "${TREE}/bin/swarm.sh" wait-pr)
}

# wait_pr_calls <sha> — FX_CALLS: the head read and ci_gate's check-runs read on <sha>.
wait_pr_calls() { diff_ci_gate_calls "$1"; FX_CALLS+=("gh pr view 7"); }

# Green on a PR off any story branch: the head line, then each check indented under green:; exit 0, and
# no first-green line, as the branch names no story.
fx_wait_pr_green() {
  wait_pr_project
  echo feature > "${FX}/headref"
  checks "${FX}/${H1}.checks" "$(run test completed success)" "$(run lint completed success)"
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}
