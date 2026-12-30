# shellcheck shell=bash
# diff_fixtures_init.sh — tests/speed_run.sh's fixtures for swarm.sh init, run on both trees. Each
# builds fresh repos under ROOT, each with a local bare origin (<name>.origin) holding one commit, and
# runs the tree's init from a script (ROOT/fx.sh) with HOME pinned to ROOT/home, git's system config
# off and CLAUDE_CONFIG_DIR as speed_run.sh sets it, ROOT/claude-config, unless the fixture says
# otherwise. speed_run.sh's snapshot leaves out every .git, so after each init the script prints the
# hook git would run from .git/hooks/pre-commit (its bytes, then an end marker, so a missing last
# newline shows; then its mode, as ls -l gives it) and git config core.hooksPath. init makes no gh or
# herdr call, so FX_CALLS names none. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings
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
