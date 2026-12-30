# shellcheck shell=bash
# diff_fixtures_step_up.sh — tests/speed_run.sh's fixtures for `swarm.sh step-up <slug> <trigger>
# [findings]` by hand, `_step-up` (ladder_step's form: SWARM_STALL_READS read, a failure partway exits
# STEP_UP_PARTWAY) and `step-up --resume <slug>` (bin/lib/lifecycle.sh's step_up, step_up_story,
# step_up_resume, start_rung and step_up_failed). A base and a head that port step-up must print the
# same lines, exit the same way, write the same files (events.tsv, agents.tsv, the .swarm/briefs/s.step-up
# marker and the rung's brief s.md) and make the same herdr and gh calls. Each fixture runs in
# tests/diff_fixtures_start_callers.sh's project (callers_project, callers_builder) with
# escalate_ladder = sonnet,opus,fable and story s's code build on sonnet, whose rung is code on opus.
# A fixture with more than one run builds a project per
# case under ROOT/<case> and runs each in turn, so each case's refusal is its own.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# SU_LADDER: the config line every fixture's project has but the empty ladder's case.
SU_LADDER="escalate_ladder = sonnet,opus,fable"
# SU_PR: the open PR on story/s.
SU_PR=https://github.com/o/proj/pull/7
# SU_START: the rung's start, on opus, as the herdr call log has it.
SU_START="herdr agent start s --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus"

# su_project [config line]... — callers_project's project with story s ready, kind: code, its config
# SU_LADDER (or the [config line]s given), and callers_builder's worktree and code build on sonnet with
# no session; gh lists no PR on story/s.
su_project() {
  [[ $# -gt 0 ]] || set -- "${SU_LADDER}"
  callers_project ready code "$@"
  callers_builder sonnet -
}

# su_findings — ROOT/findings.md, the findings a tell was sending when the build stepped up.
su_findings() { printf '%s\n' "- a.sh: the loop never ends (su finding)" > "${ROOT}/findings.md"; }

# A findings step-up: the file's findings are pasted into the opus rung's brief, under Open findings.
fx_step_up_findings() {
  su_project; su_findings
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s findings-3 "${ROOT}/findings.md")
  FX_CALLS=("gh pr list" "${SU_START}")
  FX_EXPECT="stepped up: s from sonnet to opus (code), in <root>/proj-wt/s"
}
