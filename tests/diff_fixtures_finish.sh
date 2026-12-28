# shellcheck shell=bash
# diff_fixtures_finish.sh — tests/diff_run.sh's fixtures for swarm.sh finish (cmd/swarm/finish.go and
# internal/boarditem; an older tree's finish_item, bin/lib/board.sh). fx_finish's command is one script,
# ${ROOT}/run.sh, that runs finish in turn. On a board outside the repo (the project q, its board
# ${ROOT}/q/board): a story, an epic, an epic with an open story PR, a finished HLD and each refusal.
# On a board in the repo (the project proj, its origin a local bare repo): a story through its board PR,
# a second run that pushes to the same PR, a file not on origin's base, an epic whose story PR is open
# as origin's base has it, and a finished HLD that an epic merged on origin's base since its first run
# refuses. diff_run.sh's snapshot leaves out every .git, so after each run the script prints its exit,
# stdout, stderr and new events.tsv lines, then proj's board/* branches, its worktrees with their paths
# made relative to the fixture root, and origin's board/* branches. gh is ${ROOT}/gh-stub: it names the
# repo o/r, lists the PRs a step wrote to ${ROOT}/fx/prs/<branch, / as -> (none without it), and
# creates ${FIN_URL}.
# fx_finish_body, for tests/nopy_list.txt, finishes a story on a board outside the repo with no swarm.sh
# around it, as its own start runs awk: a tree with bin/ported/finish runs the tree's binary with the
# frame set here, and one without it bash's finish_item with board.sh sourced and binary_run's frame set
# as swarm.sh sets it, with escalated_file, which an older tree's bash state_drop calls. It prints the moved: line, its FX_EXPECT.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

FIN_URL=https://github.com/o/r/pull/9

# fin_item <file> <front-matter line>... — an item file with those lines and its slug as its title.
fin_item() {
  local f="$1" title; shift
  title="$(basename "${f}" .md)"
  mkdir -p "$(dirname "${f}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${f}"
}

# fin_outside — the project ${ROOT}/q, in git with no origin, and its board ${ROOT}/q/board outside it:
# the story s, the epic e with no story, the epic eo whose story x has an open PR, the finished HLD h,
# and an HLD for each refusal: hd a draft, hs superseded, hn never planned, he with its epic e2 left.
fin_outside() {
  local q="${ROOT}/q/proj" b="${ROOT}/q/board"
  mkdir -p "${q}/.claude/swarm" "${b}/stories"
  git -C "${q}" init -q
  printf 'board_dir = ../board\n' > "${q}/.claude/swarm/config"
  echo '# Stories' > "${b}/stories/README.md"
  fin_item "${b}/stories/s.md" 'status: review' 'kind: code'
  fin_item "${b}/epics/e.md" 'status: active'
  fin_item "${b}/epics/eo.md" 'status: active'
  fin_item "${b}/stories/x.md" 'status: review' 'kind: code' 'epic: eo'
  fin_item "${b}/hld/h.md" 'status: agreed' 'planned: [e9]'
  fin_item "${b}/hld/hd.md" 'status: draft' 'planned: [e9]'
  fin_item "${b}/hld/hs.md" 'status: superseded' 'planned: [e9]'
  fin_item "${b}/hld/hn.md" 'status: agreed'
  fin_item "${b}/hld/he.md" 'status: agreed' 'planned: [e2]'
  fin_item "${b}/epics/e2.md" 'status: active' 'hld: he'
}

# fin_repo — the project ${ROOT}/proj, board_dir = board, all in one commit on origin's main
# (${ROOT}/origin.git): the story a, the epic ei and its story y, and the finished HLD hf. Then y goes
# from the main checkout, as a story planned on origin's base and not yet pulled, and the story l is
# written there and never pushed.
fin_repo() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/board/stories"
  echo 'board_dir = board' > "${p}/.claude/swarm/config"
  echo .swarm/ > "${p}/.gitignore"
  echo '# Stories' > "${p}/board/stories/README.md"
  fin_item "${p}/board/stories/a.md" 'status: review' 'kind: code'
  fin_item "${p}/board/epics/ei.md" 'status: active'
  fin_item "${p}/board/stories/y.md" 'status: review' 'kind: code' 'epic: ei'
  fin_item "${p}/board/hld/hf.md" 'status: agreed' 'planned: [z]'
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  bpf_git -C "${p}" init -q; bpf_git -C "${p}" remote add origin "${ROOT}/origin.git"
  bpf_git -C "${p}" add -A; bpf_git -C "${p}" commit -q -m init; bpf_git -C "${p}" push -q origin HEAD:refs/heads/main
  bpf_git -C "${p}" fetch -q origin
  rm "${p}/board/stories/y.md"
  fin_item "${p}/board/stories/l.md" 'status: review' 'kind: code'
}

fx_finish() {
  fin_outside; fin_repo
  mkdir -p "${ROOT}/fx/prs"
  printf '[{"url":"https://github.com/o/r/pull/5","headRefName":"story/x","isCrossRepository":false}]\n' > "${ROOT}/fx/prs/story-x"
  printf '[{"url":"https://github.com/o/r/pull/6","headRefName":"story/y","isCrossRepository":false}]\n' > "${ROOT}/fx/prs/story-y"
  cat > "${ROOT}/gh-stub" <<'FIN_GH'
#!/bin/sh
# The repo is o/r; the PRs on the branch --head names come from fx/prs/<branch with / as ->, or none.
FX="$(dirname "$0")/fx"
case "$1 $2" in
  "repo view") echo o/r ;;
  "pr list") h=""; prev=""; for a in "$@"; do [ "${prev}" != --head ] || h="${a}"; prev="${a}"; done
             f="${FX}/prs/$(echo "${h}" | tr / -)"; if [ -f "${f}" ]; then cat "${f}"; else echo '[]'; fi ;;
  "pr create") echo https://github.com/o/r/pull/9 ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
FIN_GH
  chmod +x "${ROOT}/gh-stub"
  printf '#!/usr/bin/env bash\nSW=%q P=%q Q=%q R=%q RR=%q URL=%q\n' "${TREE}/bin/swarm.sh" "${ROOT}/proj" "${ROOT}/q/proj" \
    "${ROOT}" "$(cd "${ROOT}" && pwd -P)" "${FIN_URL}" > "${ROOT}/run.sh"
  cat >> "${ROOT}/run.sh" <<'FIN_RUN'
set -u
# rel — stdin with the fixture root, as given and as pwd -P prints it, cut from each path.
rel() { sed -e "s#${RR}/##g" -e "s#${R}/##g"; }
# state — proj's board/* branches, its worktrees and origin's board/* branches.
state() {
  echo "branches:"; git -C "${P}" branch --list 'board/*' | sed 's/^/  /'
  echo "worktrees:"; git -C "${P}" worktree list --porcelain | rel | sed 's/^/  /'
  echo "origin:"; git -C "${P}" ls-remote origin 'refs/heads/board/*' | sed 's/^/  /'
}
# step <project> <label> <finish args>... — run finish from <project> and print its exit, stdout, stderr
# and events.tsv lines (command, target, outcome without its key=value tail), then state.
step() {
  local dir="$1" label="$2" n=0 rc=0; shift 2
  [[ ! -f "${dir}/.swarm/events.tsv" ]] || n="$(wc -l < "${dir}/.swarm/events.tsv")"
  echo "== ${label}: finish $*"
  (cd "${dir}" && bash "${SW}" finish "$@") > "${R}/fx/out" 2> "${R}/fx/err" || rc=$?
  echo "exit ${rc}"; rel < "${R}/fx/out" | sed 's/^/out: /'; rel < "${R}/fx/err" | sed 's/^/err: /'; rm -f "${R}/fx/out" "${R}/fx/err"
  [[ ! -f "${dir}/.swarm/events.tsv" ]] || tail -n "+$((n + 1))" "${dir}/.swarm/events.tsv" \
    | awk -F'\t' '{ o = $5; i = index(o, " ~~ "); if (i) o = substr(o, 1, i - 1); print "event: " $2 " " $3 " " o }'
  state
}
step "${Q}" "a story outside the repo" s
step "${Q}" "an epic with no story" e
step "${Q}" "an epic with an open story PR" eo
step "${Q}" "a finished HLD" h
step "${Q}" "a draft HLD" hd
step "${Q}" "a superseded HLD" hs
step "${Q}" "an HLD never planned" hn
step "${Q}" "an HLD with an epic left" he
step "${Q}" "a bad slug" Bad_Slug
step "${Q}" "no such item" nope
step "${P}" "a story through a board PR" a
printf '[{"state":"OPEN","url":"%s","headRefOid":"%s"}]\n' "${URL}" "$(git -C "${P}" rev-parse board/finish-a)" > "${R}/fx/prs/board-finish-a"
step "${P}" "a second run, which pushes to the same PR" a
step "${P}" "a file not on origin's base" l
step "${P}" "an epic whose story PR is open on origin's base" ei
step "${P}" "a finished HLD through a board PR" hf
# An epic of hf merges on origin's main after that run, and is not pulled.
git clone -q "${R}/origin.git" "${R}/other"
printf -- '---\nstatus: active\nhld: hf\n---\n\n# z2\n' > "${R}/other/board/epics/z2.md"
git -C "${R}/other" add -A && git -C "${R}/other" commit -q -m z2 && git -C "${R}/other" push -q origin HEAD:main
rm -rf "${R}/other"
step "${P}" "the HLD again, an epic of it on origin's base" hf
FIN_RUN
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  # shellcheck disable=SC2016 # the inner bash expands $1
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_GH="${ROOT}/gh-stub"; FX_CWD="${ROOT}"; FX_ENV=("${BPF_GIT_ENV[@]}")
  FX_CALLS=("gh repo view" "gh pr list" "gh pr create")
  FX_CMD=(bash "${ROOT}/run.sh")
}

# The body: story s on a board outside the repo is finished with no swarm.sh around it, and moved into
# stories/done/.
fx_finish_body() {
  local q b bin
  diff_empty_project
  q="$(cd "${ROOT}/proj" && pwd -P)"; b="${q}/../board"
  mkdir -p "${b}/stories"; b="$(cd "${b}" && pwd -P)"
  fin_item "${b}/stories/s.md" 'status: review' 'kind: code'
  bin="$(reader_plugin_bin)"
  # The line as the run keeps it, the fixture root masked.
  FX_EXPECT="moved: <root>/board/stories/s.md -> <root>/board/stories/done/s.md"
  if ! tree_runs "${TREE}" finish; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$3" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      export SWARMDEV_BIN="$4"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      escalated_file() { echo "${PROJECT_DIR}/.swarm/escalated/$1"; }
      . "$5" && . "$1/bin/lib/board.sh" && finish_item s' _ "${TREE}" "${q}" "${b}" "${bin}" "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${q}" "SWARMDEV_BOARD=${b}")
  FX_CMD=("${bin}" finish s)
}
