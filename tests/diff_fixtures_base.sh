# shellcheck shell=bash
# diff_fixtures_base.sh — tests/speed_run.sh's fixtures for swarm.sh base: the branch a story repo's
# stories start from and merge into (base_for), asked of origin and fetched, for a repo found by name
# (repo_dir). In a tree with bin/ported/base the binary runs both, through internal/base; in an older
# one bash does. Each public fixture runs `swarm.sh base [<repo>]` on base_world's project and repo,
# each a clone of a local bare origin, so every git call stays on the machine. The body fixture runs
# _base and _reader repo-dir on the tree's binary directly. speed_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# base_world [config line]... — a project at ${ROOT}/proj and a repo at ${ROOT}/svc, under the
# project's default repos_dir (its parent), each a clone of its own bare origin (${ROOT}/proj.git and
# ${ROOT}/svc.git) whose default branch is trunk and which has dev and main too. The project's config
# holds the lines given, and the command's cwd is the project. Commits get diff_gate_git_env's fixed
# author and no signing.
base_world() {
  local o
  diff_gate_git_env
  for o in proj svc; do
    git init -q -b trunk "${ROOT}/${o}.seed"
    git -C "${ROOT}/${o}.seed" commit -q --allow-empty -m first
    git -C "${ROOT}/${o}.seed" branch dev
    git -C "${ROOT}/${o}.seed" branch main
    git clone -q --bare "${ROOT}/${o}.seed" "${ROOT}/${o}.git"
    git clone -q "${ROOT}/${o}.git" "${ROOT}/${o}"
  done
  mkdir -p "${ROOT}/proj/.claude/swarm"
  if [[ $# -gt 0 ]]; then printf '%s\n' "$@" > "${ROOT}/proj/.claude/swarm/config"
  else : > "${ROOT}/proj/.claude/swarm/config"; fi
  FX_CWD="${ROOT}/proj"
}

# base_cmd [args] — the command: the tree's swarm.sh base [args].
base_cmd() { FX_CMD=(bash "${TREE}/bin/swarm.sh" base "$@"); }

# base_branches = dev main, and origin has both: dev, fetched.
fx_base_pick() { base_world "base_branches = dev main"; base_cmd svc; FX_EXPECT=dev; }
