# shellcheck shell=bash
# diff_fixtures_epic_guard.sh — tests/diff_run.sh's fixtures for the epic guard's ticket and stage
# checks, through the public commands that run them: board-pr open on an epic set active with no
# ticket, with an agreed: date an epic the PR deletes had, with an hld: whose epics grant is at the base
# only, with one the PR sets agreed, and with one at both ends, which opens; merge --board of a PR the
# stage gate refuses; and next's draft epic line for a draft the lead may set active.
# fx_reader_epicguard_body runs the binary's three forms of the guard on their own, for
# tests/nopy_list.txt. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, H1 and URL

# Every commit has this date, so its SHA is the same in each run and on each tree.
EG_GIT_DATE="2026-11-19T12:00:00Z"
# The git settings a commit needs, as NAME=value words: no user config, a fixed author and date.
EG_GIT_ENV=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t
  GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t "GIT_AUTHOR_DATE=${EG_GIT_DATE}" "GIT_COMMITTER_DATE=${EG_GIT_DATE}")
EG_URL=https://github.com/o/r/pull/9

# eg_git <args>... — git in the fixture's build with EG_GIT_ENV.
eg_git() { env "${EG_GIT_ENV[@]}" git -c init.defaultBranch=main "$@"; }

# eg_file <path> <front-matter line>... — <path> holding those lines as front matter, and a heading
# that names the file.
eg_file() {
  local f="$1" n; shift; n="$(basename "${f}" .md)"
  mkdir -p "$(dirname "${f}")"
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${n}"; } > "${f}"
}

# eg_board_project — a project at ${ROOT}/proj, its board in docs/, whose origin (${ROOT}/origin.git,
# default branch main) holds every file the fixture wrote under ${ROOT}/proj/docs before this call, in
# one commit. Then board PR x's worktree, ${ROOT}/proj-wt/_board-x on board/x, cut from origin/main
# as board-pr start cuts it, for the fixture's edits. The command is the tree's board-pr open x, from
# the main checkout, with the body ${ROOT}/body.md. Its commits get EG_GIT_ENV; its gh is
# ${ROOT}/gh-stub, which lists no PR on board/x and creates ${EG_URL}.
eg_board_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"
  : > "${p}/.claude/swarm/config"; echo .swarm/ > "${p}/.gitignore"; echo '# Stories' > "${p}/docs/stories/README.md"
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  eg_git -C "${p}" init -q; eg_git -C "${p}" remote add origin "${ROOT}/origin.git"
  eg_git -C "${p}" add -A; eg_git -C "${p}" commit -q -m init; eg_git -C "${p}" push -q origin HEAD:refs/heads/main
  eg_git -C "${p}" fetch -q origin
  eg_git -C "${p}" worktree add -q -b board/x "${ROOT}/proj-wt/_board-x" origin/main
  echo "The board edit." > "${ROOT}/body.md"
  cat > "${ROOT}/gh-stub" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "pr list") echo '[]' ;;
  "pr create") echo '${EG_URL}' ;;
  *) echo "stub: unexpected gh \$*" >&2; exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"; FX_CWD="${p}"; FX_ENV=("${EG_GIT_ENV[@]}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" board-pr open x "Epic" "${ROOT}/body.md")
}
# eg_wt — the board in board PR x's worktree.
eg_wt() { echo "${ROOT}/proj-wt/_board-x/docs"; }

# board-pr open on a new epic set active with no agreed:, parent: or hld:: refused, naming it, with no
# gh call and nothing pushed.
fx_epic_guard_board_pr_unticketed() {
  eg_board_project
  eg_file "$(eg_wt)/epics/e-new.md" "status: active"
}

# board-pr open on a PR that deletes draft epic old, agreed today, and adds an active epic new, unpaired
# with it, that carries the same agreed: date: refused, naming old as the epic whose date it reuses.
fx_epic_guard_board_pr_reused() {
  local today; today="$(date +%F)"
  eg_file "${ROOT}/proj/docs/epics/old.md" "status: draft" "agreed: ${today}"
  eg_board_project
  rm "$(eg_wt)/epics/old.md"
  { printf -- '---\nstatus: active\nagreed: %s\n---\n\n# new\n\n' "${today}"
    echo 'A new epic written from scratch, which shares no line of its body with the one the PR deletes.'; } > "$(eg_wt)/epics/new.md"
}

# board-pr open on an epic set active under hld: h, which is agreed and grants epics at the base, and
# whose grants: the PR changes to [merge]: refused, as the ticket needs the grant at both ends.
fx_epic_guard_board_pr_hld_base_only() {
  eg_file "${ROOT}/proj/docs/hld/h.md" "status: agreed" "grants: [epics]"
  eg_board_project
  eg_file "$(eg_wt)/hld/h.md" "status: agreed" "grants: [merge]"
  eg_file "$(eg_wt)/epics/e-h.md" "status: active" "hld: h"
}

# board-pr open on an epic set active under hld: h, a draft at the base that the PR sets agreed: refused,
# so a PR cannot grant itself the ticket.
fx_epic_guard_board_pr_hld_head_only() {
  eg_file "${ROOT}/proj/docs/hld/h.md" "status: draft" "grants: [epics]"
  eg_board_project
  eg_file "$(eg_wt)/hld/h.md" "status: agreed" "grants: [epics]"
  eg_file "$(eg_wt)/epics/e-h.md" "status: active" "hld: h"
}

# board-pr open on an epic set active under hld: h, agreed and granting epics at both ends: it passes
# the guard, commits, pushes board/x and creates the PR.
fx_epic_guard_board_pr_hld_both() {
  eg_file "${ROOT}/proj/docs/hld/h.md" "status: agreed" "grants: [epics]"
  eg_board_project
  eg_file "$(eg_wt)/epics/e-h.md" "status: active" "hld: h"
  FX_CALLS=("gh pr create")
}

# merge --board of a board PR that sets epic e1 active at stage v0.2.0, under hld: hs (agreed and
# granting epics at both ends, so only the stage can refuse it), on a base with no v-tag, which allows
# v0.1.0 at most: refused, with no pr merge. diff_fixtures_merge.sh's project, with one commit on
# origin's main for the gate's fetch.
fx_epic_guard_merge_stage() {
  diff_merge_project
  epr e1
  fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"
  fx_at e1.md "${H1}" "status: active" "stage: v0.2.0" "hld: hs"
  eg_git -C "${P}" commit -q --allow-empty -m init; eg_git -C "${P}" push -q origin HEAD:refs/heads/main
  git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  # The guard's read of hs at the base, as the calls stream logs it (the space and ? quoted). Each
  # backslash is doubled because diff_run.sh hands each FX_CALLS value to awk -v.
  FX_CALLS=('gh api -H Accept:\\ application/vnd.github.raw repos/o/r/contents/docs/hld/hs.md\\?ref=main')
  diff_merge --board "${URL}"
}

# next on a board in a git repo with three drafts: underh, under hld: h (agreed, granting epics), and
# kid, whose parent: par is split, are the lead's to set active; plain keeps the /epic path. The
# project has no origin and runs outside herdr, so next makes no gh or herdr call.
fx_epic_guard_next_draft_lead() {
  local d="${ROOT}/proj/docs"
  mkdir -p "${ROOT}/proj/.claude/swarm" "${d}/stories"
  : > "${ROOT}/proj/.claude/swarm/config"; echo '# Stories' > "${d}/stories/README.md"
  git -C "${ROOT}/proj" init -q
  eg_file "${d}/hld/h.md" "status: agreed" "grants: [epics]"
  eg_file "${d}/epics/underh.md" "status: draft" "hld: h"
  eg_file "${d}/epics/par.md" "status: split"
  eg_file "${d}/epics/kid.md" "status: draft" "parent: par"
  eg_file "${d}/epics/plain.md" "status: draft"
  FX_CWD="${ROOT}/proj"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# The body: the guard's three forms of _reader, run as the tree's binary with the frame set here,
# never through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed
# and perl for them. A board PR's worktree, its board in docs/, whose origin/main has hld h (agreed,
# granting epics): epic-unticketed names e-new, set active with no ticket, and passes e-h, active
# under h; stage-gate refuses e-stage, active under h at a stage no tag allows; draft-lead-why gives
# the draft d-h, under h, its hld line. Their stdout and stderr are dropped, and it exits 1 when a
# form fails or prints another answer. A tree whose binary has no epic-unticketed form runs nothing,
# so both trees match and the run shows only whether the forms start a program they must not.
fx_reader_epicguard_body() {
  local bin wt paths
  bin="$(reader_plugin_bin)"
  if [[ "$(SWARMDEV_PROJECT=/ "${bin}" _reader 2>&1)" != *epic-unticketed* ]]; then FX_CMD=(true); return 0; fi
  mkdir -p "${ROOT}/wt"; wt="$(cd "${ROOT}/wt" && pwd -P)"
  eg_file "${wt}/docs/hld/h.md" "status: agreed" "grants: [epics]"
  eg_git -C "${wt}" init -q; eg_git -C "${wt}" add -A; eg_git -C "${wt}" commit -q -m base
  eg_git -C "${wt}" update-ref refs/remotes/origin/main HEAD
  eg_file "${wt}/docs/epics/e-new.md" "status: active"
  eg_file "${wt}/docs/epics/e-h.md" "status: active" "hld: h"
  eg_file "${wt}/docs/epics/e-stage.md" "status: active" "hld: h" "stage: v0.2.0"
  eg_file "${wt}/docs/epics/d-h.md" "status: draft" "hld: h"
  paths="$(printf '%s\n' docs/epics/e-new.md docs/epics/e-h.md docs/epics/e-stage.md)"
  FX_ENV=("${EG_GIT_ENV[@]}" "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${wt}" "SWARMDEV_BOARD=${wt}/docs"
    "SWARMDEV_BOARD_REL=docs/" "SWARMDEV_BOARD_IN_REPO=1")
  # shellcheck disable=SC2016 # the inner bash expands $1 to $3 and out
  FX_CMD=(bash -c 'out="$("$1" _reader epic-unticketed board "$2" main "" "$3" 2> /dev/null)" && [ "${out}" = e-new ] &&
    out="$("$1" _reader stage-gate board "$2" main "" "$3" 2> /dev/null)" && [ "${out%% *}" = e-stage ] &&
    out="$("$1" _reader draft-lead-why "$2/docs/epics/d-h.md" 2> /dev/null)" && [ "${out}" = "hld h grants epics" ]' \
    _ "${bin}" "${wt}" "${paths}")
}
