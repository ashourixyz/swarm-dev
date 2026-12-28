# shellcheck shell=bash
# diff_fixtures_init.sh — tests/diff_run.sh's fixtures for swarm.sh init, run on both trees. Each
# builds fresh repos under ROOT, each with a local bare origin (<name>.origin) holding one commit, and
# runs the tree's init from a script (ROOT/fx.sh) with HOME pinned to ROOT/home, git's system config
# off and CLAUDE_CONFIG_DIR as diff_run.sh sets it, ROOT/claude-config, unless the fixture says
# otherwise. diff_run.sh's snapshot leaves out every .git, so after each init the script prints the
# hook git would run from .git/hooks/pre-commit (its bytes, then an end marker, so a missing last
# newline shows; then its mode, as ls -l gives it) and git config core.hooksPath. init makes no gh or
# herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings
# shellcheck disable=SC2016 # fx.sh and each command expand their own variables

# INIT_FX_PAST: a commit whose templates/docs/Board.base is a past template nobody edited (its sha256
# is in internal/initproject/board.go's boardBasePast), the oldest in git history.
INIT_FX_PAST=db657b7c20a8bae4004b16c82fdbad598c75000a
INIT_FX_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# init_fx_git <args> — git as the fixtures build with it: no user or system config, and no signing.
init_fx_git() {
  HOME="${ROOT}/home" GIT_CONFIG_NOSYSTEM=1 git -c user.name=t -c user.email=t@t -c init.defaultBranch=main \
    -c commit.gpgsign=false "$@"
}

# init_fx_repo <name> — a fresh repo ROOT/<name> on main with one commit, its origin the local bare
# repo ROOT/<name>.origin, fetched, with no origin/HEAD cached, so init asks origin for its branch.
init_fx_repo() {
  local d="${ROOT}/$1"
  init_fx_git init -q --bare "${d}.origin"
  init_fx_git init -q "${d}"
  init_fx_git -C "${d}" commit -q --allow-empty -m seed
  init_fx_git -C "${d}" remote add origin "${d}.origin"
  init_fx_git -C "${d}" push -q origin main
  init_fx_git -C "${d}" fetch -q origin
}

# init_fx_setup <repo>... — the home folder, each repo, ROOT/fx.sh, and the environment: HOME pinned,
# git's system config off, no repo found above ROOT. The tree's binary is built here, with the real
# HOME, so the run builds nothing under the pinned one (merge_rule_bin, diff_fixtures_merge_rule.sh).
init_fx_setup() {
  local r
  mkdir -p "${ROOT}/home"
  for r in "$@"; do init_fx_repo "${r}"; done
  merge_rule_bin > /dev/null
  printf '%s\n' \
    'R="${PWD}"   # ROOT, where the command starts' \
    '# run_init [args] — the tree'"'"'s swarm.sh init in the current folder, then its exit code.' \
    'run_init() { local rc=0; bash "${INIT_FX_TREE}/bin/swarm.sh" init "$@" || rc=$?; echo "init exited ${rc}"; }' \
    '# show — .git/hooks/pre-commit: its bytes, an end marker and its mode; then core.hooksPath.' \
    'show() {' \
    '  local h=.git/hooks/pre-commit' \
    '  if [ -f "${h}" ]; then echo "${h}:"; cat "${h}"; echo "<end of ${h}>"; ls -l "${h}" | cut -c1-10' \
    '  else echo "${h}: none"; fi' \
    '  echo "core.hooksPath: $(git config core.hooksPath || echo unset)"' \
    '}' \
    '# at <dir> <command...> — a header, then the command in ROOT/<dir>.' \
    'at() { echo "=== $1"; (cd "${R}/$1" && shift && "$@"); }' \
    '# init_show — run_init, then show.' \
    'init_show() { run_init "$@"; show; }' > "${ROOT}/fx.sh"
  FX_ENV=("HOME=${ROOT}/home" GIT_CONFIG_NOSYSTEM=1 "GIT_CEILING_DIRECTORIES=${ROOT}" "INIT_FX_TREE=${TREE}")
}

# init_fx_cmd <script> — the command: <script> run with fx.sh's functions, from ROOT.
init_fx_cmd() { FX_CMD=(bash -c ". ./fx.sh; $1"); }

# Every file in a fresh repo with no Makefile, then a second run that changes nothing.
fx_init_fresh() {
  init_fx_setup fresh
  init_fx_cmd 'at fresh init_show; at fresh init_show'
}

# board_dir = board, = . and outside the repo, and a board folder not made yet under a symlinked
# parent: init makes it, then reads its real path (mkdir -p and pwd -P), so its lines name real/board/.
fx_init_board_dirs() {
  init_fx_setup b-board b-dot b-out b-link
  local r
  for r in b-board b-dot b-out b-link; do mkdir -p "${ROOT}/${r}/.claude/swarm"; done
  echo "board_dir = board" > "${ROOT}/b-board/.claude/swarm/config"
  echo "board_dir = ." > "${ROOT}/b-dot/.claude/swarm/config"
  echo "board_dir = ../b-out-board" > "${ROOT}/b-out/.claude/swarm/config"
  mkdir -p "${ROOT}/b-link/real" && ln -s real "${ROOT}/b-link/link"
  echo "board_dir = link/board" > "${ROOT}/b-link/.claude/swarm/config"
  init_fx_cmd 'for r in b-board b-dot b-out b-link; do at "${r}" init_show; done'
}

# What init finds already there: a workflow init wrote, with its gate and without; another workflow;
# a hook of the user's; a hook equal to init's; core.hooksPath set locally, and husky's; an edited and
# a past Board.base; a CRLF .gitignore that has every line.
fx_init_existing() {
  local r hook
  init_fx_setup e-ours e-ours-nogate e-other e-husky
  for r in e-ours e-ours-nogate; do
    mkdir -p "${ROOT}/${r}/.github/workflows"
    printf '# swarm-dev wrote this file with swarm.sh init\nname: ci\n' > "${ROOT}/${r}/.github/workflows/ci.yml"
  done
  printf '#!/bin/sh\necho gate\n' > "${ROOT}/e-ours/.github/swarm-board-only.sh"
  printf '#!/bin/sh\necho mine\n' > "${ROOT}/e-ours/.git/hooks/pre-commit"
  chmod +x "${ROOT}/e-ours/.git/hooks/pre-commit"
  mkdir -p "${ROOT}/e-ours/docs" "${ROOT}/e-ours-nogate/docs"
  { cat "${TREE}/templates/docs/Board.base"; echo "# mine"; } > "${ROOT}/e-ours/docs/Board.base"
  printf '.swarm/\r\ndocs/.obsidian/*\r\n!docs/.obsidian/app.json\r\n' > "${ROOT}/e-ours/.gitignore"
  hook="$(cat "${TREE}/templates/pre-commit")"
  printf '%s\n' "${hook/@BOARD@/docs/}" > "${ROOT}/e-ours-nogate/.git/hooks/pre-commit"
  chmod +x "${ROOT}/e-ours-nogate/.git/hooks/pre-commit"
  git -C "${INIT_FX_DIR}" show "${INIT_FX_PAST}:templates/docs/Board.base" > "${ROOT}/e-ours-nogate/docs/Board.base" 2>/dev/null \
    || echo "no git history here: not the past template" > "${ROOT}/e-ours-nogate/docs/Board.base"
  mkdir -p "${ROOT}/e-other/.github/workflows" "${ROOT}/e-other/.githooks"
  printf 'name: build\n' > "${ROOT}/e-other/.github/workflows/build.yml"
  printf 'check:\n\t@true\n' > "${ROOT}/e-other/Makefile"
  init_fx_git -C "${ROOT}/e-other" config core.hooksPath .githooks
  mkdir -p "${ROOT}/e-husky/.husky/_"
  printf '#!/bin/sh\nnpx lint-staged\n' > "${ROOT}/e-husky/.husky/pre-commit"
  init_fx_git -C "${ROOT}/e-husky" config core.hooksPath .husky/_
  init_fx_cmd 'for r in e-ours e-ours-nogate e-other e-husky; do at "${r}" init_show; done'
}

# Auto mode's step over the user's settings: autoMode.environment set, empty, autoMode a string, and a
# list at the top level, each its own CLAUDE_CONFIG_DIR; then --auto-mode-done, then init again.
fx_init_auto_mode() {
  init_fx_setup am
  mkdir -p "${ROOT}/cc-set" "${ROOT}/cc-empty" "${ROOT}/cc-string" "${ROOT}/cc-list"
  printf '{"autoMode": {"environment": ["Source control: github.com/o"]}}\n' > "${ROOT}/cc-set/settings.json"
  printf '{"autoMode": {"environment": []}}\n' > "${ROOT}/cc-empty/settings.json"
  printf '{"autoMode": "on"}\n' > "${ROOT}/cc-string/settings.json"
  printf '["autoMode"]\n' > "${ROOT}/cc-list/settings.json"
  init_fx_cmd 'for c in set empty string list; do echo "--- cc-${c}"; CLAUDE_CONFIG_DIR="${R}/cc-${c}" at am run_init; done
    at am run_init --auto-mode-done; CLAUDE_CONFIG_DIR="${R}/cc-empty" at am run_init'
}

# With CLAUDE_CONFIG_DIR unset, then set to '', and HOME pinned, the merge-rule step and the auto mode
# step name HOME/.claude/settings.json; a HOME whose settings hold the rule and autoMode.environment
# prints neither.
fx_init_settings_home() {
  init_fx_setup sh
  mkdir -p "${ROOT}/home/.claude" "${ROOT}/home2/.claude"
  printf '{"permissions": {"allow": ["Bash(git status)"]}}\n' > "${ROOT}/home/.claude/settings.json"
  printf '{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}, "autoMode": {"environment": ["Source control: github.com/o"]}}\n' \
    > "${ROOT}/home2/.claude/settings.json"
  init_fx_cmd 'cd sh || exit 1
    echo "--- unset"; (unset CLAUDE_CONFIG_DIR; run_init)
    echo "--- empty"; CLAUDE_CONFIG_DIR= run_init
    echo "--- home2, unset"; (unset CLAUDE_CONFIG_DIR; HOME="${R}/home2" run_init)'
}

# The refusals: from a subdirectory, outside git, and from a repo whose project is another one.
fx_init_refused() {
  init_fx_setup ref ref-other
  mkdir -p "${ROOT}/ref/sub" "${ROOT}/plain" "${ROOT}/ref-other/.claude/swarm"
  : > "${ROOT}/ref-other/.claude/swarm/config"
  init_fx_cmd 'at ref/sub run_init; at plain run_init; SWARM_PROJECT="${R}/ref-other" at ref run_init; at ref show'
}

# The body: init on a fresh repo without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every program the bash init started. A tree
# with bin/ported/init runs its binary's init entry directly, with the frame binary_run hands it; an older
# tree runs bash's init_project with merge.sh's within, binary.sh's binary_run and lifecycle.sh sourced.
# Neither logs an events.tsv line, as a run through swarm.sh does. Its FX_EXPECT is init's last line, with ROOT
# as diff_run.sh prints it.
fx_init_body() {
  local p bin
  init_fx_setup body
  p="$(cd "${ROOT}/body" && pwd -P)"
  bin="$(merge_rule_bin)"
  FX_CWD="${ROOT}/body"
  FX_EXPECT="Last step: run claude once in <root>/body and accept the folder trust prompt. Agents won't start until it is trusted."
  if ! tree_runs "${TREE}" init; then
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }
      board_rel() { [[ "${BOARD}" == "${PROJECT_DIR}" ]] || echo "${BOARD#"${PROJECT_DIR}"/}/"; }
      . "$4" && . "$1/bin/lib/merge.sh" && . "$1/bin/lib/lifecycle.sh" && init_project' _ "${TREE}" "${p}" "${bin}" "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=("${bin}" init)
}
