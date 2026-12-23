# shellcheck shell=bash
# diff_fixtures_recorded_current.sh — tests/diff_run.sh's fixture for the binary's _recorded-current
# entry: the session an agent is in now by agents.tsv's record (its recorded session followed through
# its resume command in RESUME_DIR to where a /clear moved it), which bash's recorded_current
# (bin/lib/lifecycle.sh) runs for upgrade, and which internal/restart's RecordedCurrent reads.
# tests/upgrade_test.sh is the parity proof through swarm.sh upgrade. fx_recorded_current_body runs the
# entry alone, for tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here and
# never through swarm.sh, whose frame starts awk. Both trees print RECORDED_CURRENT_BODY_LINE and exit 0:
# a tree with bin/ported/_recorded-current only when a /clear's move gave the new session, a misshapen
# resume command gave the recorded one, and an agent with none recorded gave nothing. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RECORDED_CURRENT_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
RECORDED_CURRENT_BODY_LINE="recorded_current_body: sess-2, sess-3, then none"

fx_recorded_current_body() {
  local p resume="${ROOT}/resume"
  mkdir -p "${ROOT}/body" "${resume}"
  p="$(cd "${ROOT}/body" && pwd -P)"
  printf '2026-12-01\tbuild\tb-clear\tclaude\topus\thigh\tsess-1\n2026-12-01\tbuild\tb-bad\tclaude\topus\thigh\tsess-3\n2026-12-01\tbuild\tb-none\tclaude\topus\thigh\t-\n' > "${ROOT}/agents.tsv"
  printf '%s\n' python3 -I "${resume}/sess-1.py" claude --resume sess-2 --model sonnet > "${resume}/sess-1.argv"
  printf '%s\n' python3 -I /elsewhere/sess-3.py claude --resume sess-4 > "${resume}/sess-3.argv"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${RECORDED_CURRENT_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_recorded-current" ]]; then
    FX_CMD=(echo "${RECORDED_CURRENT_BODY_LINE}")
    return 0
  fi
  # shellcheck disable=SC2016 # the inner bash expands $1 to $6
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$1" SWARMDEV_PROJECT="$2" SWARMDEV_BOARD="$2/docs" SWARMDEV_RESUME_DIR="$3" SWARMDEV_AGENTS_LOG="$4"
    [[ "$("$5" _recorded-current b-clear)" == sess-2 ]] || exit 1
    [[ "$("$5" _recorded-current b-bad)" == sess-3 ]] || exit 1
    out="$("$5" _recorded-current b-none)" || exit 1
    [[ -z "${out}" ]] || exit 1
    echo "$6"' _ "${TREE}" "${p}" "${resume}" "${ROOT}/agents.tsv" "$(config_bin)" "${RECORDED_CURRENT_BODY_LINE}")
}
