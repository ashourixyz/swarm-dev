# shellcheck shell=bash disable=SC2034,SC2329 # the globals and stubs the eval'd bash reads and calls
# record.sh — rewrites expected.tsv from bin/lib/board.sh's drop_gone_state, gone_merged, fm_gone and
# gone_copy, the bash gone.go ports. Run it from anywhere, with no argument:
# `/bin/bash internal/reconcile/testdata/gone/record.sh`.
#
# It cuts those functions, and the reads of an item's values they run (fm, get_fm, state_value and theirs),
# out of board.sh, and board_rel and die out of swarm.sh, and runs each row of cases.tsv in a fresh project.
# A row is, tab-separated:
#   rule    d drop_gone_state, m gone_merged, f fm_gone, c gone_copy
#   case    its name
#   board   fixture.sh's board: a folder of the project, . or .. (BOARD_IN_REPO is 0 for .. alone)
#   args    m and c: <folder>/<slug>; f: <folder>/<slug> <key>; d: -
#   steps   fixture.sh's steps, which make the board and its state
# Three calls are stubs, whose answers go by their argument. pr_state: PRs 7 and 17 are MERGED, 8 is OPEN and
# any other cannot be read. merged_build: it cannot close the pane of the slug kept, and dies for the slug
# dies. state_drop removes what the binary's _state-drop does, which is Go already (internal/frontmatter's
# Drop). git is real.
#
# Each expected.tsv row is <rule> TAB <case> TAB <exit> TAB <stdout> TAB <stderr> TAB <left>: stdout and
# stderr Go-quoted without their quotes, with the case's root written ROOT, and left the paths under .swarm/
# afterwards, separated by spaces. gone_test.go reads the rows.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a case,
# and read the diff.
set -euo pipefail
export LC_ALL=C GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, one line or to the first `}` alone.
cut_fn() { awk -v f="$2() {" 'index($0, f) == 1 { on = 1 } on { print } on && (/^}$/ || (index($0, f) == 1 && /}$/)) { exit }' "${repo}/$1"; }
for fn in drop_gone_state gone_merged fm_gone gone_copy fm get_fm get_fm_or_gone state_value state_path state_name \
  state_read item_read item_gone gone_ok; do
  eval "$(cut_fn bin/lib/board.sh "${fn}")"
done
for fn in board_rel die; do eval "$(cut_fn bin/swarm.sh "${fn}")"; done
eval "$(grep -E '^SET_FM_KEYS=' "${repo}/bin/lib/board.sh")"
eval "$(grep -E '^ITEM_GONE=' "${repo}/bin/lib/board.sh")"
DIE_FILE=""; DIE_LEVEL=-1

board_snap_read() { return 1; }
pr_state() {
  case "${1##*/}" in 7|17) echo MERGED ;; 8) echo OPEN ;; *) return 1 ;; esac
}
merged_build() {
  CLOSE_PANE_KEPT=""; echo "merged_build $1"
  case "$1" in kept) CLOSE_PANE_KEPT=1 ;; dies) die "build died" ;; esac
}
record_event() { echo "event $*"; }
state_drop() {
  state_name "$1"
  rm -rf "${STATE_PATH}" "${STATE_PATH}.lock"
  [[ "$1" != */stories/* ]] || rm -f "${PROJECT_DIR}/.swarm/escalated/$(basename "$1" .md)"
}

# run_rule <rule> <args> — the rule over the case.
run_rule() {
  local item="${BOARD}/${2%% *}.md"
  case "$1" in
    d) drop_gone_state ;;
    m) gone_merged "${item}" ;;
    f) fm_gone "${item}" "${2#* }" ;;
    c) gone_copy "${item}" ;;
  esac
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"
  printf '%s' "${v}"
}

: > "${out}"
while IFS=$'\t' read -r rule name place args steps; do
  case_root="${tmp}/${rule}-${name}"; mkdir -p "${case_root}"
  BOARD="$(/bin/bash "${here}/fixture.sh" "${case_root}" "${place}" "${steps}")"
  PROJECT_DIR="${case_root}/project"; BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  BOARD_IN_REPO=1; [[ "${place}" != .. ]] || BOARD_IN_REPO=0
  set +e; ( set -e; run_rule "${rule}" "${args}" ) > "${tmp}/out" 2> "${tmp}/err" < /dev/null; rc=$?; set -e
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  err="$(cat "${tmp}/err"; printf x)"; err="${err%x}"; err="${err//${case_root}/ROOT}"
  left=""; [[ ! -d "${PROJECT_DIR}/.swarm" ]] || left="$(cd "${PROJECT_DIR}/.swarm" && find . -mindepth 2 | sort | tr '\n' ' ')"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "${rule}" "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" "${left% }" >> "${out}"
done < "${here}/cases.tsv"
