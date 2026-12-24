# shellcheck shell=bash
# diff_fixtures_conflict_settle.sh — tests/diff_run.sh's fixtures for when wait --lead prints a conflict:
# line: only once two heads passes have read the PR's head CONFLICTING, as GitHub can read a PR CONFLICTING
# minutes after it opens and MERGEABLE minutes later. Each builds on tests/diff_fixtures_lead_prs.sh's
# project (lp_project), with one building story's PR conflicting and no pr-heads record of it, so no
# earlier pass read the conflict. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# cs_project — lp_project with story cs-c building and its PR LP_URL at LP_H read CONFLICTING.
cs_project() {
  lp_project
  lp_item cs-c "kind: code" "status: ready"
  lp_pr cs-c "${LP_URL}" "${LP_H}" CONFLICTING
  FX_CALLS+=("gh pr list -R o/r")
}

# One run of one poll, the first heads pass to read the conflict: no conflict: line.
fx_conflict_settle_one() {
  cs_project
}
# One run, a poll a second and a heads pass each poll: the first pass reads the conflict and prints nothing,
# the second reads it again and prints the conflict: line.
fx_conflict_settle_two() {
  cs_project
  lp_runs 60000
  FX_ENV+=(SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1)
}
