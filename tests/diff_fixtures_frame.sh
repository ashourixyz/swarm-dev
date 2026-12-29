# shellcheck shell=bash
# diff_fixtures_frame.sh — tests/diff_run.sh's fixtures for the frame, what bin/swarm.sh does before a
# command runs: each stop it makes (SWARM_SLEEP_SCALE, no project, SWARM_PROJECT, SWARM_FORBID_PROJECT, a
# bad config line), what a caller's own SWARMDEV_ names change (nothing), and version and update, which
# need no project. Each fixture runs swarm.sh from outside, a case at a time (FRAME_RUN). No case calls gh
# or herdr, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# The project SWARM_FORBID_PROJECT names is refused: from a cd into it, by SWARM_PROJECT, with the name a
# symbolic link to it, and through its worktree, from a cd there and by SWARM_PROJECT. wait-pr and
# dropped-lines exit 2 on it. A name that is another project, or no folder, forbids nothing here.
# shellcheck disable=SC2016 # the inner bash expands them
fx_frame_forbid() {
  frame_project proj "merge = agent"
  frame_project other "merge = human"
  dropped_git -C "${ROOT}/proj" worktree add -q -b story/a "${ROOT}/proj-wt/a"
  ln -s "${ROOT}/proj" "${ROOT}/link"
  frame_cases '
    p="SWARM_FORBID_PROJECT=${root}/proj"
    run proj "${p}" bash "${sw}" config project
    run other "${p}" "SWARM_PROJECT=${root}/proj" bash "${sw}" config project
    run proj "SWARM_FORBID_PROJECT=${root}/link" bash "${sw}" config project
    run proj-wt/a "${p}" bash "${sw}" config project
    run other "${p}" "SWARM_PROJECT=${root}/proj-wt/a" bash "${sw}" config project
    run other "${p}" "SWARM_PROJECT=${root}/proj-wt/a" bash "${sw}" wait-pr "$1"
    run other "${p}" "SWARM_PROJECT=${root}/proj-wt/a" bash "${sw}" dropped-lines "$1"
    run other "${p}" bash "${sw}" config project
    run proj "SWARM_FORBID_PROJECT=${root}/gone" bash "${sw}" config project' "${FRAME_URL}"
}

# Every other stop, each on config, wait-pr and dropped-lines, as those two exit 2 on a frame die (their
# EXIT trap) and the rest exit 1: a SWARM_SLEEP_SCALE that is no number, a folder that is no project,
# SWARM_PROJECT naming no folder, and a config line with no =. Then an unknown command outside a project,
# which stops there and prints no usage, and version, which needs no project, with a scale no wait takes.
# shellcheck disable=SC2016 # the inner bash expands them
fx_frame_stops() {
  frame_project proj "merge = agent"
  frame_project bad "no key here"
  mkdir -p "${ROOT}/none"
  frame_cases '
    each() {
      run "$@" bash "${sw}" config project
      run "$@" bash "${sw}" wait-pr "${url}"
      run "$@" bash "${sw}" dropped-lines "${url}"
    }
    url="$1"
    each proj SWARM_SLEEP_SCALE=fast
    each none
    each proj "SWARM_PROJECT=${root}/gone"
    each bad
    run none bash "${sw}" nosuch
    run none SWARM_SLEEP_SCALE=0 "SWARM_LATEST_URL=file://${root}/gone" bash "${sw}" version' "${FRAME_URL}"
}

# frame_no_project — the command a diff_fixtures_plugin_cmds.sh fixture set, run in a folder that is no
# project, then in a project whose config is bad, where every other command stops: the same lines twice.
# shellcheck disable=SC2016 # the inner bash expands them
frame_no_project() {
  mkdir -p "${ROOT}/none"
  frame_project bad "no key here"
  frame_cases '
    run none "$@"
    run bad "$@"' "${FX_CMD[@]}"
}
# version and update, on that file's stubs: a file:// URL serving a newer version, and a claude stub.
fx_frame_version() {
  version_served 99.0.0; frame_no_project
  FX_EXPECT="WARNING: swarm-dev 99.0.0 is out; this is ${PLUGIN_CMDS_VERSION}. To update, run:"
}
fx_frame_update() { fx_update_checkout; frame_no_project; FX_EXPECT="new copy ran: version"; }
