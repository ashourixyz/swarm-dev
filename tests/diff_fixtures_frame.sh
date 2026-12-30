# shellcheck shell=bash
# diff_fixtures_frame.sh — tests/speed_run.sh's fixtures for the frame, what bin/swarm.sh does before a
# command runs: each stop it makes (SWARM_SLEEP_SCALE, no project, SWARM_PROJECT, SWARM_FORBID_PROJECT, a
# bad config line), what a caller's own SWARMDEV_ names change (nothing), and version and update, which
# need no project. Each fixture runs swarm.sh from outside, a case at a time (FRAME_RUN). No case calls gh
# or herdr, so FX_CALLS names none. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

FRAME_URL=https://github.com/o/r/pull/7   # the PR wait-pr and dropped-lines are given; no case reads it

# FRAME_RUN: the start of each fixture's command. run <dir> [NAME=value]... <command> [args] runs one case
# there. Its label, all but the dir's root, goes to stdout and stderr both, so each stream shows which case
# printed what, and its exit code follows on stdout. sw is the tree's swarm.sh and root the fixture root.
# shellcheck disable=SC2016 # the inner bash expands them
FRAME_RUN='sw="$1" root="$2"; shift 2
run() {
  local dir="$1" rc=0; shift
  echo "== in ${dir}: $*"; echo "== in ${dir}: $*" >&2
  (cd "${root}/${dir}" && exec env "$@") || rc=$?
  echo "exit ${rc}"
}
'

# frame_cases <bash text> [args] — the fixture's command: FRAME_RUN, then the text, whose $@ is the args.
frame_cases() {
  local text="$1"; shift
  FX_CMD=(bash -c "${FRAME_RUN}${text}" _ "${TREE}/bin/swarm.sh" "${ROOT}" "$@")
}

# frame_project <name> <config line> — a git repo at ${ROOT}/<name> with that line in its config, a story a
# on its board, and one commit.
frame_project() {
  local dir="${ROOT}/$1"
  mkdir -p "${dir}/.claude/swarm" "${dir}/docs/stories"
  printf '%s\n' "$2" > "${dir}/.claude/swarm/config"
  printf -- '---\nstatus: ready\n---\n' > "${dir}/docs/stories/a.md"
  dropped_git init -q "${dir}"
  dropped_git -C "${dir}" add -A
  dropped_git -C "${dir}" commit -q -m one
}

# A run that passes the frame, and the one tests/speed_list.txt times: the project, the plugin's repo and a
# story's file, which the binary reads from SWARMDEV_PROJECT, SWARMDEV_HOME and SWARMDEV_BOARD. Each is
# printed with a clean environment, then with all three exported and naming another project, whose
# plugin.json names another repo: the same answers.
# shellcheck disable=SC2016 # the inner bash expands them
fx_frame() {
  frame_project proj "merge = agent"
  frame_project other "merge = human"
  mkdir -p "${ROOT}/other/.claude-plugin"
  printf '{"name": "other", "version": "1.0.0", "repository": "https://github.com/acme/other"}\n' > "${ROOT}/other/.claude-plugin/plugin.json"
  frame_cases '
    asks() {
      run proj "$@" bash "${sw}" config project
      run proj "$@" bash "${sw}" _reader plugin-repo
      run proj "$@" bash "${sw}" _reader item-file a
    }
    asks
    asks "SWARMDEV_HOME=${root}/other" "SWARMDEV_PROJECT=${root}/other" "SWARMDEV_BOARD=${root}/other/docs"'
}
