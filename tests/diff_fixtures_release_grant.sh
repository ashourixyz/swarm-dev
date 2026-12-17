# shellcheck shell=bash
# diff_fixtures_release_grant.sh — tests/diff_run.sh's fixtures for merge --release's grant check
# under merge = human: internal/release's Grant, which the binary's `_reader release-check` runs, the
# board state among them. Each is the same swarm.sh merge --release <url> on both trees, a minor (1.2.0
# to 1.3.0, with its retro) on diff_fixtures_release_gates.sh's project (diff_gate_release_project,
# diff_gate_retag, diff_gate_release), which this file edits none of. The board's commits land on
# origin's main after the tag, so each counts as since v1.2.0. A refusal stops there; a grant that
# passes goes on to the docs gate, which passes as only the board changed, and stops at the head's one
# red check, which merge reads next. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# diff_grant_land <file> <front-matter line>... — <file> with that front matter, committed on main and
# pushed to origin.
diff_grant_land() {
  local f="$1"; shift
  mkdir -p "$(dirname "${P}/${f}")"
  { echo ---; printf '%s\n' "$@"; echo ---; } > "${P}/${f}"
  git -C "${P}" add -f "${f}"; git -C "${P}" commit -q -m "land ${f}"; git -C "${P}" push -q origin HEAD:refs/heads/main
}
# diff_grant_gone <file>... — each <file> deleted in one commit on main, pushed: a story's PR deleting
# its story.
diff_grant_gone() { git -C "${P}" rm -q "$@"; git -C "${P}" commit -q -m "rm $*"; git -C "${P}" push -q origin HEAD:refs/heads/main; }
# diff_grant_merge_in <second parent> [tree] — a merge commit on main, its first parent main's head,
# holding [tree] (main's own unless given), pushed.
diff_grant_merge_in() {
  git -C "${P}" update-ref HEAD "$(git -C "${P}" commit-tree -p HEAD -p "$1" -m "merge $1" "${2:-HEAD}^{tree}")"
  git -C "${P}" push -q origin HEAD:refs/heads/main
}
# diff_grant_hld <name> <status> <grants> — docs/hld/<name>.md, and docs/epics/<name>.md under it.
diff_grant_hld() {
  diff_grant_land "docs/hld/$1.md" "status: $2" "grants: $3"; diff_grant_land "docs/epics/$1.md" "hld: $1"
}
# diff_grant_shipped <story> <epic> — a story under <epic>, landed and then deleted on main.
diff_grant_shipped() { diff_grant_land "docs/stories/$1.md" "epic: $2"; diff_grant_gone "docs/stories/$1.md"; }
# diff_grant_done <slug> — <slug>'s file on origin's board, status active, its state done: its PR left
# the file, so reconcile marked it done in .swarm/board-state.
diff_grant_done() {
  diff_grant_land "docs/stories/$1.md" "status: active" "epic: none-such"
  mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: done\nstatus@base: active\n' > "${P}/.swarm/board-state/stories/$1"
}
# diff_grant_run — the release PR, a minor, under merge = human, its head's one check red.
diff_grant_run() {
  diff_gate_release minor; echo "merge = human" >> "${P}/.claude/swarm/config"
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
}

# No story merged since the tag.
fx_release_grant_none() { diff_gate_release_project; diff_grant_run; }
# A story under an epic no file holds, so under no HLD.
fx_release_grant_no_hld() { diff_gate_release_project; diff_grant_shipped stray none-such; diff_grant_run; }
# A story under a draft HLD that grants release.
fx_release_grant_draft() { diff_gate_release_project; diff_grant_hld d draft '[release]'; diff_grant_shipped s1 d; diff_grant_run; }
# A story under an agreed HLD that grants release: the grant passes.
fx_release_grant_granted() { diff_gate_release_project; diff_grant_hld ship agreed '[merge, release]'; diff_grant_shipped s1 ship; diff_grant_run; }
# An agreed HLD whose grants: is a block list, which hld_grants cannot read.
fx_release_grant_unreadable() {
  diff_gate_release_project
  diff_grant_land docs/hld/ship.md "status: agreed" "grants:" "  - release"; diff_grant_land docs/epics/ship.md "hld: ship"
  diff_grant_shipped s1 ship; diff_grant_run
}
# A story under no HLD that a merge commit deletes, against its first parent alone: the side branch
# still holds it.
fx_release_grant_merge_commit() {
  local side
  diff_gate_release_project; diff_grant_land docs/stories/away.md "epic: none-such"
  side="$(git -C "${P}" commit-tree -p HEAD -m side 'HEAD^{tree}')"
  git -C "${P}" rm -q docs/stories/away.md; diff_grant_merge_in "${side}" "$(git -C "${P}" write-tree)"
  diff_grant_run
}
# A story branch cut before main deleted old (under no HLD) merges main back in after the tag, then
# merges into main beside a granted story: its merge of main deletes old against the branch, but old
# left main before the tag, so only the granted story is listed and the grant passes.
fx_release_grant_branch_merge() {
  local side
  diff_gate_release_project; diff_grant_land docs/stories/old.md "epic: none-such"
  side="$(git -C "${P}" commit-tree -p HEAD -m side 'HEAD^{tree}')"
  diff_grant_gone docs/stories/old.md; diff_gate_retag
  diff_grant_hld ship agreed '[release]'; diff_grant_shipped s1 ship
  diff_grant_merge_in "$(git -C "${P}" commit-tree -p "${side}" -p HEAD -m "merge main into the branch" 'HEAD^{tree}')"
  diff_grant_run
}
# A story whose epic its own PR deletes with it: the epic is gone on origin, and read at the deleting
# commit's parent, under an HLD that grants release, so the grant passes.
fx_release_grant_epic_gone() {
  diff_gate_release_project; diff_grant_hld ship agreed '[release]'
  diff_grant_land docs/stories/s1.md "epic: ship"; diff_grant_gone docs/stories/s1.md docs/epics/ship.md
  diff_grant_run
}
# A story done only in .swarm/board-state, its file still on origin's board as active, its PR from
# story/kept merged at main's head, under no grant: get_fm reads its state with BOARD naming the view,
# so it counts, and is refused.
fx_release_grant_board_state() {
  diff_gate_release_project; diff_grant_done kept; diff_grant_run
  printf '[{"mergeCommit":{"oid":"%s"}}]' "$(git -C "${P}" rev-parse HEAD)" > "${FX}/prlist.kept"
}
# The same done story, with gh unable to list its PRs: it may have merged, so it is refused saying so.
fx_release_grant_gh_fails() { diff_gate_release_project; diff_grant_done kept; diff_grant_run; : > "${FX}/prlist.kept.fail"; }
# The board outside the repo, a story under no HLD shipped on main: the retro gate, which runs
# first, can read no retro file there, so it refuses before the grant.
fx_release_grant_outside() {
  diff_gate_release_project; diff_grant_shipped stray none-such; diff_grant_run
  mkdir -p "${ROOT}/outside-board/stories"; echo 'board_dir = ../outside-board' >> "${P}/.claude/swarm/config"
}
