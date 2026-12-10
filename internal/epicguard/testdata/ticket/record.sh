# shellcheck shell=bash
# record.sh — rewrites expected.tsv and grants.tsv from bin/lib/board.sh as v0.43.0 has it (BASH_TAG),
# the last release whose epic guard is the bash the Go in ticket.go replaces: since then bash's
# epic_unticketed and draft_lead_why run the Go. Run it from anywhere in a clone that has the tag, with
# no argument: `bash internal/epicguard/testdata/ticket/record.sh`.
#
# It writes each case in cases.txt to a temp folder, each <NUL> a NUL byte, sources board.sh as bin/swarm.sh does (set -euo
# pipefail, with die), and runs the case's function as its callers do, inside $( ) beside ||:
#   epic_unticketed case_reader <paths> <changed>, the reader reading the case's base/ and head/ files;
#   draft_lead_why <epic>, with the case's head/ files as the project and its board.
# date prints the case's today, for epic_ticket_agreed's window. expected.tsv gets one row a case:
# <case> TAB <exit> TAB <output, as $( ) hands it back>. grants.tsv gets one row for each HLD file,
# hld_grants' answer on it: <case> TAB <end> TAB <path> TAB <exit> TAB <stdout> TAB <stderr>, with the
# file's path in stderr as <file>. A file with a NUL byte gets a second row, its end <end>-mac, for
# its lines cut at their first NUL, as ticket.go's ticketMacView cuts them. Each output is Go-quoted without its quotes (\\ \" \t \n \r), as
# strconv.Unquote reads it. ticket_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to
# add a case, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_STATE_DIR and CFG_lead_epics are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

die() { echo "swarm: $*" >&2; exit 1; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}/none"
BOARD="${PROJECT_DIR}/board"
BASH_TAG=v0.43.0
git -C "${root}" show "${BASH_TAG}:bin/lib/board.sh" > "${tmp}/board.sh"
# shellcheck source=/dev/null
source "${tmp}/board.sh"
# board_rel is bin/swarm.sh's.
board_rel() { [[ "${BOARD}" == "${PROJECT_DIR}" ]] || echo "${BOARD#"${PROJECT_DIR}"/}/"; }

# date -v-<n>d +%F — the day <n> days before the case's today, as epic_ticket_agreed asks it.
date() { local n="${1#-v-}"; command date -j -v-"${n%d}"d -f %F "${TODAY}" +%F; }

# quote <text> — <text> Go-quoted without its quotes.
quote() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# case_reader base|head|from <path> — the case's file at that end (1 when it is not there), or the
# old path its from: line names; 2 for a read its fail: line names.
case_reader() {
  ! grep -qxF -- "$1 $2" <<< "${FAILS}" || return 2
  if [[ "$1" == from ]]; then
    P="$2" awk '$1 == ENVIRON["P"] { print $2; exit }' <<< "${FROMS}"
    return 0
  fi
  [[ -f "${CASE}/$1/$2" ]] || return 1
  cat "${CASE}/$1/$2"
}

# Split cases.txt into <tmp>/cases/<name>/{settings,base/...,head/...}.
case_re='^== (.+) ==$'
file_re='^-- (base|head) (.+) --$'
dir="" out=""
while IFS= read -r line; do
  if [[ "${line}" =~ ${case_re} ]]; then   # loose-match: ok case_re is a fixed regex
    dir="${tmp}/cases/${BASH_REMATCH[1]}"; out=""
    mkdir -p "${dir}"; : > "${dir}/settings"
  elif [[ "${line}" =~ ${file_re} ]]; then   # loose-match: ok file_re is a fixed regex
    out="${dir}/${BASH_REMATCH[1]}/${BASH_REMATCH[2]}"
    mkdir -p "${out%/*}"; : > "${out}"
  elif [[ -n "${out}" ]]; then
    printf '%s\n' "${line}" >> "${out}"
  elif [[ -n "${dir}" && -n "${line}" && "${line}" != "#"* ]]; then
    printf '%s\n' "${line}" >> "${dir}/settings"
  fi
done < "${here}/cases.txt"
find "${tmp}/cases" -type f -exec perl -pi -e 's/<NUL>/\0/g' {} +

: > "${here}/expected.tsv"
: > "${here}/grants.tsv"
while IFS= read -r name; do
  CASE="${tmp}/cases/${name}"
  fn=unticketed board=board TODAY=2026-12-10 CFG_lead_epics=off paths="" changed="" FROMS="" FAILS=""
  while IFS= read -r line; do
    v="${line#*: }"
    case "${line%%: *}" in
      fn) fn="${v}" ;;
      board) board="${v}" ;;
      today) TODAY="${v}" ;;
      lead_epics) CFG_lead_epics="${v}" ;;
      paths) paths="$(tr ' ' '\n' <<< "${v}")" ;;
      changed) changed="$(tr ' ' '\n' <<< "${v}")" ;;
      from) FROMS+="${v}"$'\n' ;;
      fail) FAILS+="${v}"$'\n' ;;
      *) die "${name}: unknown setting: ${line}" ;;
    esac
  done < "${CASE}/settings"
  rc=0
  if [[ "${fn}" == draft ]]; then
    PROJECT_DIR="${CASE}/head"
    BOARD="${PROJECT_DIR}/${board}"; [[ "${board}" != . ]] || BOARD="${PROJECT_DIR}"
    BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
    got="$(draft_lead_why "${PROJECT_DIR}/${paths}")" || rc=$?
  else
    PROJECT_DIR="${tmp}/project"
    BOARD="${PROJECT_DIR}/${board}"; [[ "${board}" != . ]] || BOARD="${PROJECT_DIR}"
    BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
    got="$(epic_unticketed case_reader "${paths}" "${changed}")" || rc=$?
  fi
  printf '%s\t%s\t%s\n' "${name}" "${rc}" "$(quote "${got}")" >> "${here}/expected.tsv"
  for end in base head; do
    [[ -d "${CASE}/${end}" ]] || continue
    while IFS= read -r f; do
      rc=0; got="$(hld_grants "${f}" 2> "${tmp}/err")" || rc=$?
      err="$(cat "${tmp}/err")"
      printf '%s\t%s\t%s\t%s\t%s\t%s\n' "${name}" "${end}" "${f#"${CASE}/${end}/"}" "${rc}" \
        "$(quote "${got}")" "$(quote "${err//"${f}"/<file>}")" >> "${here}/grants.tsv"
      # A file with a NUL gets a second row, <end>-mac, for its lines cut at their first NUL.
      ! perl -ne 'exit 1 if /\0/' "${f}" || continue
      perl -pe 's/\0[^\n]*//' "${f}" > "${tmp}/mac.md"
      rc=0; got="$(hld_grants "${tmp}/mac.md" 2> "${tmp}/err")" || rc=$?
      err="$(cat "${tmp}/err")"
      printf '%s\t%s\t%s\t%s\t%s\t%s\n' "${name}" "${end}-mac" "${f#"${CASE}/${end}/"}" "${rc}" \
        "$(quote "${got}")" "$(quote "${err//"${tmp}/mac.md"/<file>}")" >> "${here}/grants.tsv"
    done < <(find "${CASE}/${end}" -path '*/hld/*.md' -type f | LC_ALL=C sort)
  done
done < <(sed -n 's/^== \(.*\) ==$/\1/p' "${here}/cases.txt")
