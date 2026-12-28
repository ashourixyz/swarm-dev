# shellcheck shell=bash
# diff_fixtures_drop.sh — tests/diff_run.sh's fixtures for swarm.sh drop (cmd/swarm/drop.go and
# internal/boarditem's Drop; an older tree's drop_story, bin/lib/board.sh). fx_drop's command is one
# script, ${ROOT}/run.sh, that runs drop in turn. On a board outside the repo (the project q, its board
# ${ROOT}/q/board): an escalated story, a fix-main story swarm.sh wrote that no build has started, one
# whose build has started, a plain story, and a call with no slug, no reason, a blank reason, a bad slug
# and a slug the board lacks. On a board in the repo (the project proj, its origin a local bare repo):
# an escalated story through its board PR, one not on origin's base, and an unstarted fix-main story,
# which goes in place with no board PR. diff_run.sh's snapshot leaves out every .git, so after each run
# the script prints its exit, stdout, stderr and new events.tsv lines, then proj's board/* branches, its
# worktrees with their paths made relative to the fixture root, and origin's board/* branches. gh is
# ${ROOT}/gh-stub: it names the repo o/r, lists no PR and creates ${DROP_URL}.
# fx_drop_body, for tests/nopy_list.txt, drops an escalated story on a board outside the repo with no
# swarm.sh around it, as its own start runs awk: a tree with bin/ported/drop runs the tree's binary with
# the frame set here, and one without it bash's drop_story with board.sh sourced and binary_run's frame
# set as swarm.sh sets it (escalated_file, which an older state_drop runs, among it). It prints the
# moved: line and dropped: s, its FX_EXPECT.
# fin_item (diff_fixtures_finish.sh) writes each item, and bpf_git and BPF_GIT_ENV
# (diff_fixtures_board_pr.sh) run the build's git. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

DROP_URL=https://github.com/o/r/pull/9

# drop_red <events.tsv> <sha> — the main-red line fix_main logs once it has written fix-main-<short sha>.
drop_red() { printf '2026-12-14T10:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "$2" >> "$1"; }

# drop_outside — the project ${ROOT}/q/proj, in git with no origin, and its board ${ROOT}/q/board outside
# it: the escalated story esc, the plain story plain, the fix-main story fix-main-abcdef1 that events.tsv
# says swarm.sh wrote, and fix-main-abcdef3, whose build's worktree is there.
drop_outside() {
  local q="${ROOT}/q/proj" b="${ROOT}/q/board"
  mkdir -p "${q}/.claude/swarm" "${q}/.swarm" "${b}/stories" "${ROOT}/q/proj-wt/fix-main-abcdef3"
  git -C "${q}" init -q
  printf 'board_dir = ../board\n' > "${q}/.claude/swarm/config"
  echo '# Stories' > "${b}/stories/README.md"
  fin_item "${b}/stories/esc.md" 'status: ready' 'kind: lead' 'escalated_from: code'
  fin_item "${b}/stories/plain.md" 'status: ready' 'kind: code'
  fin_item "${b}/stories/fix-main-abcdef1.md" 'status: ready' 'kind: code'
  fin_item "${b}/stories/fix-main-abcdef3.md" 'status: ready' 'kind: code'
  drop_red "${q}/.swarm/events.tsv" abcdef1abcdef1abcdef1abcdef1abcdef1abcd
  drop_red "${q}/.swarm/events.tsv" abcdef3abcdef3abcdef3abcdef3abcdef3abcd
}

# drop_repo — the project ${ROOT}/proj, board_dir = board, all in one commit on origin's main
# (${ROOT}/origin.git): the escalated story e. Then the escalated story l is written in the main checkout
# and never pushed, and so is fix-main-abcdef2, which events.tsv says swarm.sh wrote.
drop_repo() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/board/stories"
  echo 'board_dir = board' > "${p}/.claude/swarm/config"
  echo .swarm/ > "${p}/.gitignore"
  echo '# Stories' > "${p}/board/stories/README.md"
  fin_item "${p}/board/stories/e.md" 'status: ready' 'kind: lead' 'escalated_from: code'
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  bpf_git -C "${p}" init -q; bpf_git -C "${p}" remote add origin "${ROOT}/origin.git"
  bpf_git -C "${p}" add -A; bpf_git -C "${p}" commit -q -m init; bpf_git -C "${p}" push -q origin HEAD:refs/heads/main
  bpf_git -C "${p}" fetch -q origin
  fin_item "${p}/board/stories/l.md" 'status: ready' 'kind: lead' 'escalated_from: code'
  fin_item "${p}/board/stories/fix-main-abcdef2.md" 'status: ready' 'kind: code'
  mkdir -p "${p}/.swarm"; drop_red "${p}/.swarm/events.tsv" abcdef2abcdef2abcdef2abcdef2abcdef2abcd
}

fx_drop() {
  drop_outside; drop_repo
  cat > "${ROOT}/gh-stub" <<'DROP_GH'
#!/bin/sh
# The repo is o/r; no PR is open on any branch, and a create gives the fixture's URL.
case "$1 $2" in
  "repo view") echo o/r ;;
  "pr list") echo '[]' ;;
  "pr create") echo https://github.com/o/r/pull/9 ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
DROP_GH
  chmod +x "${ROOT}/gh-stub"
  mkdir -p "${ROOT}/fx"
  printf '#!/usr/bin/env bash\nSW=%q P=%q Q=%q R=%q RR=%q\n' "${TREE}/bin/swarm.sh" "${ROOT}/proj" "${ROOT}/q/proj" \
    "${ROOT}" "$(cd "${ROOT}" && pwd -P)" > "${ROOT}/run.sh"
  cat >> "${ROOT}/run.sh" <<'DROP_RUN'
set -u
# rel — stdin with the fixture root, as given and as pwd -P prints it, cut from each path.
rel() { sed -e "s#${RR}/##g" -e "s#${R}/##g"; }
# state — proj's board/* branches, its worktrees and origin's board/* branches.
state() {
  echo "branches:"; git -C "${P}" branch --list 'board/*' | sed 's/^/  /'
  echo "worktrees:"; git -C "${P}" worktree list --porcelain | rel | sed 's/^/  /'
  echo "origin:"; git -C "${P}" ls-remote origin 'refs/heads/board/*' | sed 's/^/  /'
}
# step <project> <label> <drop args>... — run drop from <project> and print its exit, stdout, stderr
# and events.tsv lines (command, target, outcome without its key=value tail), then state.
step() {
  local dir="$1" label="$2" n=0 rc=0; shift 2
  [[ ! -f "${dir}/.swarm/events.tsv" ]] || n="$(wc -l < "${dir}/.swarm/events.tsv")"
  echo "== ${label}: drop $*"
  (cd "${dir}" && bash "${SW}" drop "$@") > "${R}/fx/out" 2> "${R}/fx/err" || rc=$?
  echo "exit ${rc}"; rel < "${R}/fx/out" | sed 's/^/out: /'; rel < "${R}/fx/err" | sed 's/^/err: /'; rm -f "${R}/fx/out" "${R}/fx/err"
  [[ ! -f "${dir}/.swarm/events.tsv" ]] || tail -n "+$((n + 1))" "${dir}/.swarm/events.tsv" \
    | awk -F'\t' '{ o = $5; i = index(o, " ~~ "); if (i) o = substr(o, 1, i - 1); print "event: " $2 " " $3 " " o }'
  state
}
step "${Q}" "an escalated story outside the repo" esc split into two stories
step "${Q}" "an unstarted fix-main story" fix-main-abcdef1 a second story for one red
step "${Q}" "a fix-main story whose build has started" fix-main-abcdef3 why
step "${Q}" "a plain story" plain why
step "${Q}" "no slug"
step "${Q}" "no reason" plain
step "${Q}" "a blank reason" plain " "
step "${Q}" "a bad slug" Bad_Slug why
step "${Q}" "no such story" nope why
step "${P}" "an escalated story through a board PR" e too big to build
step "${P}" "a story not on origin's base" l why
step "${P}" "an unstarted fix-main story in the repo" fix-main-abcdef2 a second story for one red
DROP_RUN
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  # shellcheck disable=SC2016 # the inner bash expands $1
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_GH="${ROOT}/gh-stub"; FX_CWD="${ROOT}"; FX_ENV=("${BPF_GIT_ENV[@]}")
  FX_CALLS=("gh pr list" "gh pr create")
  FX_CMD=(bash "${ROOT}/run.sh")
}

# The body: the escalated story s on a board outside the repo is dropped with no swarm.sh around it, and
# moved into stories/done/.
fx_drop_body() {
  local q b bin
  diff_empty_project
  q="$(cd "${ROOT}/proj" && pwd -P)"; b="${q}/../board"
  mkdir -p "${b}/stories"; b="$(cd "${b}" && pwd -P)"
  fin_item "${b}/stories/s.md" 'status: ready' 'kind: lead' 'escalated_from: code'
  bin="$(reader_plugin_bin)"
  FX_EXPECT="dropped: s"
  if ! tree_runs "${TREE}" drop; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$3" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      export SWARMDEV_BIN="$4"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      escalated_file() { echo "${PROJECT_DIR}/.swarm/escalated/$1"; }
      . "$5" && . "$1/bin/lib/board.sh" && drop_story s "too big to build"' _ "${TREE}" "${q}" "${b}" "${bin}" "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${q}" "SWARMDEV_BOARD=${b}")
  FX_CMD=("${bin}" drop s too big to build)
}
