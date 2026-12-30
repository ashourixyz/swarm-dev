# shellcheck shell=bash
# diff_fixtures_release_stage.sh — tests/speed_run.sh's fixtures for the retro gate, the stage rule and
# the report's board snapshot, through next and merge --release. They build on
# diff_fixtures_release_gates.sh's projects: next on diff_gate_next_project's (the board in docs/, the
# tag v1.2.0, a gh stub listing the merged PRs), merge --release on diff_gate_release_project's
# (tests/merge_fixture.sh's release origin). Each commit has a fixed author, committer and date, so
# both trees' runs see the same SHAs. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# rs_item <path> <front-matter line>... — docs/<path>, with those lines as its front matter.
rs_item() {
  local f="docs/$1"; shift
  mkdir -p "$(dirname "${f}")"
  { echo ---; printf '%s\n' "$@"; echo ---; } > "${f}"
}
# rs_commit <message> — commit every change in the project.
rs_commit() { git add -A; git commit -q -m "$1"; }
# rs_stage [<stage: line>] — e1, an active epic with that stage (v1.3.0 by default), and s1, its story
# in review, which no other arm of next builds or plans; committed after the tag.
rs_stage() {
  rs_item epics/e1.md 'status: active' "${1:-stage: v1.3.0}"
  rs_item stories/s1.md 'status: review' 'kind: code' 'epic: e1'
  rs_commit "Plan e1"
}




# --- The stage rule, through next: next_release_test.sh's stage cases.

# A story of the stage epic merged (deleted) since the tag: held, no release step.
fx_stage_next_held() {
  diff_gate_next_project; rs_stage; diff_gate_planned s0 'status: ready' 'epic: e1'; diff_gate_story_pr s0 bin/x; diff_gate_next
}


# --- The binary's two forms, run directly: release_due's and release_stage's body.

# READER_STAGE_DUE and READER_STAGE_STAGE: what _reader release-due and release-stage print on
# the stage-next-patch project, where one fix merged since the tag v1.2.0 under the open stage epic
# e1: the patch below the stage, which only the fixes function (the patch gate, over gh) can give.
READER_STAGE_DUE='1 v1.2.0 main'
READER_STAGE_STAGE='patch 1.2.1
release-held: v1.3.0, open epics: e1, patches only'
