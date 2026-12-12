# shellcheck shell=bash
# diff_fixtures_release_stage.sh — tests/diff_run.sh's fixtures for the retro gate, the stage rule and
# the report's board snapshot, through next and merge --release. They build on
# diff_fixtures_release_gates.sh's projects: next on diff_gate_next_project's (the board in docs/, the
# tag v1.2.0, a gh stub listing the merged PRs), merge --release on diff_gate_release_project's
# (tests/merge_fixture.sh's release origin). Each commit has a fixed author, committer and date, so
# both trees' runs see the same SHAs. fx_reader_retro_body runs the retro gate's reader, the binary's
# _reader retro-done, alone. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# rs_item <path> <front-matter line>... — docs/<path>, with those lines as its front matter.
rs_item() {
  local f="docs/$1"; shift
  mkdir -p "$(dirname "${f}")"
  { echo ---; printf '%s\n' "$@"; echo ---; } > "${f}"
}
# rs_commit <message> — commit every change in the project.
rs_commit() { git add -A; git commit -q -m "$1"; }
# rs_retro <front-matter line>... — docs/retros/v1.3.0.md with those lines, committed.
rs_retro() { rs_item retros/v1.3.0.md "$@"; rs_commit "Retro v1.3.0"; }
# rs_fix — a fix: true story's PR that changes bin/x.
rs_fix() { diff_gate_planned fx 'fix: true'; diff_gate_story_pr fx bin/x; }
# rs_stage [<stage: line>] — e1, an active epic with that stage (v1.3.0 by default), and s1, its story
# in review, which no other arm of next builds or plans; committed after the tag.
rs_stage() {
  rs_item epics/e1.md 'status: active' "${1:-stage: v1.3.0}"
  rs_item stories/s1.md 'status: review' 'kind: code' 'epic: e1'
  rs_commit "Plan e1"
}

# --- The retro gate, through next: a story with no fix: line makes the release a minor.

# A done docs/retros/v1.3.0.md covering v1.2.0..v1.3.0: release v1.3.0.
fx_retro_next_done() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x
  rs_retro 'covers: v1.2.0..v1.3.0' 'done: 2026-11-01'; diff_gate_next
}
# No retro file: next's retro v1.3.0 step.
fx_retro_next_none() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x; diff_gate_next
}
# A retro file with neither done: nor covers: is a note, not a retro.
fx_retro_next_note() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x
  rs_retro 'title: notes'; diff_gate_next
}
# A retro whose covers: starts at v1.2.5, after the tag v1.2.0: not done.
fx_retro_next_covers_late() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x
  rs_retro 'covers: v1.2.5..v1.3.0' 'done: 2026-11-01'; diff_gate_next
}

# --- The retro gate, through merge --release of a minor, 1.2.0 to 1.3.0.

# rs_release <front-matter line>... — diff_gate_release_project, with origin's main holding
# docs/retros/v1.3.0.md with those lines (none: the file deleted), then the release PR of a minor. The
# head's one check failed, so a retro gate that passes stops at the CI read, before any merge.
rs_release() {
  diff_gate_release_project
  if [[ $# -gt 0 ]]; then
    { echo ---; printf '%s\n' "$@"; echo ---; } > "${P}/docs/retros/v1.3.0.md"; git -C "${P}" add -f docs/retros/v1.3.0.md
  else git -C "${P}" rm -q docs/retros/v1.3.0.md; fi
  git -C "${P}" commit -q -m "Retro v1.3.0"; git -C "${P}" push -q origin HEAD:refs/heads/main
  diff_gate_release minor; checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# A done retro covering v1.2.0..v1.3.0: the gate passes.
fx_retro_release_done() { rs_release 'covers: v1.2.0..v1.3.0' 'done: 2026-11-02'; }
# No retro file: refused.
fx_retro_release_none() { rs_release; }
# A retro file with neither field: refused as a note.
fx_retro_release_note() { rs_release 'title: notes'; }
# A retro whose covers: starts after the tag: refused.
fx_retro_release_covers_late() { rs_release 'covers: v1.2.5..v1.3.0' 'done: 2026-11-02'; }

# --- The retro gate's reader alone: _reader retro-done.

# The body: _reader retro-done on the tree's binary directly, with the frame set here, never through
# swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl and curl
# for it. A repo whose docs/retros/v1.3.0.md covers v1.2.0..v1.3.0: retro-done HEAD 1.3.0 1.2.0 must
# exit 0 with the covers line, and retro-done HEAD 1.3.0 1.1.0, whose covers: starts after that tag,
# must exit 1. Their stdout and stderr are dropped, and the command exits 1 when either answers
# otherwise. The base tree's bin/ported/_reader has no retro-done form, so a tree with no
# cmd/swarm/reader_retro.go runs nothing: both trees then match, and the run shows only whether the
# form starts a program it must not. reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's
# binary, and eg_git (diff_fixtures_epic_guard.sh) commits with a fixed author and date.
fx_reader_retro_body() {
  local bin p
  if [[ ! -f "${TREE}/cmd/swarm/reader_retro.go" ]]; then FX_CMD=(true); return 0; fi
  bin="$(reader_plugin_bin)"
  mkdir -p "${ROOT}/proj/docs/retros"; p="$(cd "${ROOT}/proj" && pwd -P)"
  printf -- '---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n' > "${p}/docs/retros/v1.3.0.md"
  eg_git -C "${p}" init -q; eg_git -C "${p}" add -A; eg_git -C "${p}" commit -q -m "Retro v1.3.0"
  FX_ENV=("${EG_GIT_ENV[@]}" "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_BOARD_REL=docs/" "SWARMDEV_BOARD_IN_REPO=1")
  # shellcheck disable=SC2016 # the inner bash expands $1 and out
  FX_CMD=(bash -c 'out="$("$1" _reader retro-done HEAD 1.3.0 1.2.0 2> /dev/null)" &&
    [ "${out}" = "covers v1.2.0..v1.3.0, done 2026-11-01" ] &&
    { "$1" _reader retro-done HEAD 1.3.0 1.1.0 > /dev/null 2>&1; [ $? -eq 1 ]; }' _ "${bin}")
}

# --- The stage rule, through next: next_release_test.sh's stage cases.

# The stage epic's file deleted since the tag, its stage read at the deleting commit's parent, and a
# done retro: release v1.3.0.
fx_stage_next_release() {
  diff_gate_next_project; rs_item epics/e1.md 'status: active' 'stage: v1.3.0'; rs_commit "Plan e1"
  git rm -q docs/epics/e1.md; rs_commit "Finish e1"
  rs_retro 'covers: v1.2.0..v1.3.0' 'done: 2026-11-01'
  diff_gate_planned s9; diff_gate_story_pr s9 bin/x; diff_gate_next
}
# An open stage epic and a fix since the tag, with no staged work merged: the patch below the stage.
fx_stage_next_patch() { diff_gate_next_project; rs_stage; rs_fix; diff_gate_next; }
# A story of the stage epic merged (deleted) since the tag: held, no release step.
fx_stage_next_held() {
  diff_gate_next_project; rs_stage; diff_gate_planned s0 'status: ready' 'epic: e1'; diff_gate_story_pr s0 bin/x; diff_gate_next
}
# A story of the stage epic kept on the board at status: done, done since the tag: held.
fx_stage_next_held_done() {
  diff_gate_next_project; rs_stage; rs_item stories/s0.md 'status: done' 'kind: code' 'epic: e1'; rs_commit "Done s0"
  rs_fix; diff_gate_next
}
# The stage one patch above the tag: the patch would be the stage's own version, so held.
fx_stage_next_next_patch() { diff_gate_next_project; rs_stage 'stage: v1.2.1'; rs_fix; diff_gate_next; }
# A malformed stage on an epic this checkout edited, so origin/main's copy is read too: named once.
fx_stage_next_malformed() {
  diff_gate_next_project; rs_stage 'stage: 1.3'; rs_fix; diff_gate_next
  echo '# e1' >> docs/epics/e1.md
}
# A deleted epic's malformed stage is ignored: its merged story is not staged work, so the patch.
fx_stage_next_deleted_malformed() {
  diff_gate_next_project; rs_stage
  rs_item epics/d1.md 'status: active' 'stage: 1.3'; rs_item stories/s0.md 'status: ready' 'kind: code' 'epic: d1'; rs_commit "Plan d1"
  diff_gate_planned fx 'fix: true'; git rm -q docs/stories/s0.md docs/epics/d1.md; diff_gate_story_pr fx bin/x; diff_gate_next
}
# A child epic with no stage: whose parent: carries it; the child's fix story merged: held.
fx_stage_next_chain() {
  diff_gate_next_project
  rs_item epics/e1.md 'status: split' 'stage: v1.3.0'; rs_item epics/c1.md 'status: active' 'parent: e1'
  rs_item stories/s1.md 'status: review' 'kind: code' 'epic: c1'; rs_commit "Plan c1"
  diff_gate_planned s0 'fix: true' 'epic: c1'; diff_gate_story_pr s0 bin/x; diff_gate_next
}
# The stage epic deleted here in a commit not pushed: origin/main still has it, so it holds the stage.
fx_stage_next_base_copy() {
  diff_gate_next_project; rs_stage; rs_fix; diff_gate_next
  git rm -q docs/epics/e1.md; rs_commit "Drop e1"
}

# --- The report's snapshot: an edit to a board file during next shows only on the next report.

# next inside herdr, with the stage epic e1 and its story s0 done since the tag, so the stage is held.
# herdr's agent list, which next reads after report_start takes its snapshot and before next_step,
# first rewrites e1 with no stage: line and s0 at status: review, then lists no agent. next answers
# from the snapshot: held, no release step. A next that read the files would see no staged work and
# print the patch.
fx_stage_next_mid_edit() {
  diff_gate_next_project; rs_stage; rs_item stories/s0.md 'status: done' 'kind: code' 'epic: e1'; rs_commit "Done s0"
  rs_fix; diff_gate_next
  { printf '#!/bin/sh\nP=%q\n' "${P}"
    cat <<'HERDR'
case "$1 $2" in
  "agent list")
    if [ ! -e "${P}/../herdr-edited" ]; then
      : > "${P}/../herdr-edited"
      printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/e1.md"
      printf -- '---\nstatus: review\nkind: code\nepic: e1\n---\n' > "${P}/docs/stories/s0.md"
    fi
    echo '{"result":{"agents":[]}}'; exit 0 ;;
esac
exit 1
HERDR
  } > "${ROOT}/bin/herdr"
  chmod +x "${ROOT}/bin/herdr"
  FX_HERDR="${ROOT}/bin/herdr"; FX_ENV+=(HERDR_ENV=1); FX_CALLS=("herdr agent list")
}

# --- The binary's two forms, run directly: release_due's and release_stage's body.

# READER_STAGE_DUE and READER_STAGE_STAGE: what _reader release-due and release-stage print on
# fx_stage_next_patch's project, where one fix merged since the tag v1.2.0 under the open stage epic
# e1: the patch below the stage, which only the fixes function (the patch gate, over gh) can give.
READER_STAGE_DUE='1 v1.2.0 main'
READER_STAGE_STAGE='patch 1.2.1
release-held: v1.3.0, open epics: e1, patches only'

# The body: both forms run as the tree's binary (reader_plugin_bin) with the frame set here, never
# through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar the programs the bash
# body started: awk and basename in release_stage, and release_fixes' python3, perl, tr, date, cat, mv
# and rm. The project is fx_stage_next_patch's, pushed, and its gh stub names the own repo and lists
# the merged PRs, so release-stage reaches its patch branch and asks the patch gate. Its stdout and
# stderr are dropped, and it exits 1 when a form fails or prints another answer. A tree with no
# cmd/swarm/reader_stage.go runs nothing, so it makes none of the gh calls: the story's allow entry
# (scripts/allow/stage-2/release-stage-switch.md) names them.
fx_reader_stage_body() {
  local p
  diff_gate_next_project; rs_stage; rs_fix
  git push -q --tags origin HEAD:main; git fetch -q origin; git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  if [[ ! -f "${TREE}/cmd/swarm/reader_stage.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${P}" && pwd -P)"
  FX_CWD="${p}"; FX_GH="${ROOT}/bin/gh"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
    "SWARMDEV_BOARD_IN_REPO=1")
  # shellcheck disable=SC2016 # the inner bash expands $1 to $3, d and s
  FX_CMD=(bash -c 'd="$("$1" _reader release-due "" - 30 -- ":(exclude)docs/" 2> /dev/null)" && [ "${d}" = "$2" ] &&
    s="$("$1" _reader release-stage "" - 30 v1.2.0 main -- ":(exclude)docs/" 2> /dev/null)" && [ "${s}" = "$3" ]' \
    _ "$(reader_plugin_bin)" "${READER_STAGE_DUE}" "${READER_STAGE_STAGE}")
}
