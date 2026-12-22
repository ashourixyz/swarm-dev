# shellcheck shell=bash
# diff_fixtures_restart_session.sh — tests/diff_run.sh's fixture for the binary's _restart-session
# entry: the --resume id of a session's resume command (resume_file's .argv in RESUME_DIR), which bash's
# restart_session (bin/lib/lifecycle.sh) runs for restart_build and recorded_current, and which
# internal/restart's Session reads. tests/diff_fixtures_restart.sh's restart fixtures are the parity
# proof through swarm.sh restart. fx_restart_session_body runs the entry alone, for tests/nopy_list.txt:
# the tree's binary, straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame
# starts awk. Both trees print RESTART_SESSION_BODY_LINE and exit 0: a tree with
# bin/ported/_restart-session only when the resume command of resume_file's shape gave its id, and one
# whose .py lies elsewhere gave nothing and exit 1. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RESTART_SESSION_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
RESTART_SESSION_BODY_LINE="restart_session_body: sess-2, then none"

fx_restart_session_body() {
  local p resume="${ROOT}/resume"
  mkdir -p "${ROOT}/body" "${resume}"
  p="$(cd "${ROOT}/body" && pwd -P)"
  printf '%s\n' python3 -I "${resume}/sess-1.py" claude --resume sess-2 --model sonnet > "${resume}/sess-1.argv"
  printf '%s\n' python3 -I /elsewhere/sess-3.py claude --resume sess-4 > "${resume}/sess-3.argv"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${RESTART_SESSION_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_restart-session" ]]; then
    FX_CMD=(echo "${RESTART_SESSION_BODY_LINE}")
    return 0
  fi
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$1" SWARMDEV_PROJECT="$2" SWARMDEV_BOARD="$2/docs" SWARMDEV_RESUME_DIR="$3"
    [[ "$("$4" _restart-session sess-1)" == sess-2 ]] || exit 1
    out="$("$4" _restart-session sess-3)" && exit 1
    [[ $? == 1 && -z "${out}" ]] || exit 1
    echo "$5"' _ "${TREE}" "${p}" "${resume}" "$(config_bin)" "${RESTART_SESSION_BODY_LINE}")
}
