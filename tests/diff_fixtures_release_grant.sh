# shellcheck shell=bash
# diff_fixtures_release_grant.sh — tests/diff_run.sh's fixtures for merge --release's grant check
# under merge = human: release_grant in bin/lib/merge.sh, which runs the binary's `_reader
# release-grant` (internal/release's Grant), the board state among them. Each is the same swarm.sh
# merge --release <url> on both trees, a minor (1.2.0 to 1.3.0, with its retro) on
# diff_fixtures_release_gates.sh's project (diff_gate_release_project, diff_gate_retag,
# diff_gate_release), which this file edits none of. The board's commits land on origin's main after
# the tag, so each counts as since v1.2.0. A refusal stops there; a grant that passes goes on to the
# docs gate, which passes as only the board changed, and stops at the head's one red check, which
# merge reads next. fx_reader_release_grant_body runs the binary's form on its own. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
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

# The body: the grant check's form, `_reader release-grant`, run on the tree's binary directly
# (reader_plugin_bin) with the frame set here, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar every program the bash started. On a tree without the form it runs
# nothing. s1 shipped under an agreed HLD that grants release, and kept is done only in
# .swarm/board-state, under no HLD. A gh stub first on PATH answers kept's PR list as RG_GH says:
# merged at main's head, failing, or none. Each case's line must be the one given, and its exit 0:
# kept refused as merged, then as maybe merged, then passed over so s1 alone passes, and with the tag
# as the checked commit no story at all.
fx_reader_release_grant_body() {
  local p own head tag
  diff_gate_release_project
  diff_grant_hld ship agreed '[release]'; diff_grant_shipped s1 ship; diff_grant_done kept
  FX_GH=""; FX_HERDR=""; FX_CALLS=(); FX_ENV=()
  if [[ ! -f "${TREE}/cmd/swarm/reader_release_grant.go" ]]; then FX_CMD=(true); return 0; fi
  own="$(diff_gate_own)"; head="$(git -C "${P}" rev-parse HEAD)"; tag="$(git -C "${P}" rev-parse 'v1.2.0^{commit}')"
  mkdir -p "${ROOT}/rg-bin"
  { printf '#!/bin/sh\nLIST=%q\n' "[{\"mergeCommit\":{\"oid\":\"${head}\"}}]"
    cat <<'GH'
[ "$1 $2 $6" = "pr list story/kept" ] || exit 1
case "${RG_GH}" in
  merged) printf '%s\n' "${LIST}" ;;
  none) printf '[]\n' ;;
  *) exit 1 ;;
esac
GH
  } > "${ROOT}/rg-bin/gh"
  chmod +x "${ROOT}/rg-bin/gh"
  p="$(cd "${P}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1)
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" own="$3" head="$4" tag="$5" PATH="$2:${PATH}" no="is under no agreed HLD that grants release"
    g() { RG_GH="$1" "${x}" _reader release-grant "" - 30 "${own}" main 1.2.0 "${tag}" "$2" -- ":(exclude)docs/" 2> /dev/null; }
    out="$(g merged "${head}")" && [[ "${out}" == "story kept, done on the board since v1.2.0, ${no}" ]] || exit 1
    out="$(g fails "${head}")" &&
      [[ "${out}" == "story kept, done on the board (gh cannot list its PRs, so it may have merged since v1.2.0), ${no}" ]] || exit 1
    out="$(g none "${head}")" && [[ -z "${out}" ]] || exit 1
    out="$(g none "${tag}")" && [[ "${out}" == "no story was merged into main since v1.2.0, so no HLD covers it" ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/rg-bin" "${own}" "${head}" "${tag}")
}
