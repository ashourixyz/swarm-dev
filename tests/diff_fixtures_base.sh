# shellcheck shell=bash
# diff_fixtures_base.sh — tests/diff_run.sh's fixtures for swarm.sh base: the branch a story repo's
# stories start from and merge into (base_for), asked of origin and fetched, for a repo found by name
# (repo_dir). In a tree with bin/ported/base the binary runs both, through internal/base; in an older
# one bash does. Each public fixture runs `swarm.sh base [<repo>]` on base_world's project and repo,
# each a clone of a local bare origin, so every git call stays on the machine. The body fixture runs
# _base and _reader repo-dir on the tree's binary directly. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# origin lacks the first listed branch: the next one, main.
fx_base_pick_next() { base_world "base_branches = nope main"; base_cmd svc; }
# origin has none of them: stopped, naming the list as the config gives it.
fx_base_pick_missed() { base_world "base_branches = nope other"; base_cmd svc; }
# No base_branches, and origin's default moved from trunk to main after the clone: main, as origin has
# it now, not the clone's cached origin/HEAD.
fx_base_pick_default() { base_world; git -C "${ROOT}/svc.git" symbolic-ref HEAD refs/heads/main; base_cmd svc; }
# No repo named: the project's own origin, its default branch.
fx_base_pick_project() { base_world; base_cmd; }
# origin has dev, but a stale origin/dev/x ref in the clone stops dev's fetch: stopped after git's own
# line, never falling back to main.
fx_base_pick_fetch_fails() {
  base_world "base_branches = dev main"
  git -C "${ROOT}/svc" update-ref -d refs/remotes/origin/dev
  git -C "${ROOT}/svc" update-ref refs/remotes/origin/dev/x refs/remotes/origin/trunk
  base_cmd svc
}
# The clone has no origin: ls-remote fails, saying why, then the stop line.
fx_base_pick_no_origin() { base_world "base_branches = dev main"; git -C "${ROOT}/svc" remote remove origin; base_cmd svc; }
# The clone has no origin and no base_branches: set-head fails, quietly, then the stop line.
fx_base_pick_no_default() { base_world; git -C "${ROOT}/svc" remote remove origin; base_cmd svc; }
# A name with a /: refused as a bad repo name, with no git run.
fx_base_pick_bad_name() { base_world; base_cmd svc/x; }
# A name with no folder under repos_dir: no repo there.
fx_base_pick_missing() { base_world; base_cmd nosuch; }

# The body: _reader repo-dir finds svc, then _base picks its base under base_branches = dev main and
# under none, run as the tree's binary with the frame set here, never through swarm.sh, whose own
# start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar awk, sed and
# perl for it. Their stdout and stderr are dropped, and it exits 1 when an entry fails or prints
# another answer. A tree with no bin/ported/_base runs nothing, so both trees match and the run shows
# only whether the entries start a program they must not. reader_plugin_bin (diff_fixtures_plugin.sh)
# finds the tree's binary.
fx_base_body() {
  local p r
  base_world
  if ! tree_runs "${TREE}" _base; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"; r="$(cd "${ROOT}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_CFG_repos_dir=${r}")
  # shellcheck disable=SC2016 # the inner bash expands $1, d and b
  FX_CMD=(bash -c 'd="$("$1" _reader repo-dir svc 2> /dev/null)" && [ "${d}" = "$2/svc" ] &&
    b="$(SWARMDEV_CFG_base_branches="dev main" "$1" _base "${d}" 2> /dev/null)" && [ "${b}" = dev ] &&
    b="$("$1" _base "${d}" 2> /dev/null)" && [ "${b}" = trunk ]' _ "$(reader_plugin_bin)" "${r}")
}
