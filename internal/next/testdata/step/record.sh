# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh's next_step, the bash the Go in step.go
# replaces. Run it from anywhere, with no argument: `/bin/bash internal/next/testdata/step/record.sh`.
#
# It copies board/ into a project, sources board.sh, and replaces each read next_step makes (main_red,
# no_agent_lines, running_conductors, conductor_report, conductor_stop, between_turns, blocking_leads,
# plannable_epic, unblocked_epic, buildable_story, one_off_started, stage_due, epic_built,
# epic_report_stale, hlds_due, hld_blocked, hld_pr_open, is_escalated, reset_at, impossible_block,
# release_due, release_stage, release_bare and waiting_on_user) with a stub that answers from
# cases.tsv. fm, get_fm and board stay real, over the fixture board. step_test.go hands Step the same
# answers as funcs, so the two run the same arms on the same reads.
#
# cases.tsv is <case> TAB <key> TAB <value>, one row per answer; a key a case leaves out is empty. The
# value's \n is a newline. Keys: herdr (HERDR_ENV=1), main_red (<sha> <checks>), no_agent and
# no_agent_fail, seen (next-seen's lines), conductors, reported (conductors with a report), stop and
# stop_fail, plannable and plannable_fail, unblocked and unblocked_fail, between, leads and leads_fail,
# buildable and started (story slugs), stage (stage_due's line), built, stale and epic_reported
# (epics), hlds (<due> <hld> lines) and hlds_fail, hld_blocked (<hld> <why> lines), pr_open (<hld>
# <kind> lines), escalated, reset (<slug> <time> lines) and impossible, release (the arm's lines),
# release_held and release_fail, waiting and waiting_fail. A *_fail key makes its read fail.
#
# Each case runs next_step in its own subshell under errexit, as next_report runs it, and prints one
# row: <case> TAB <exit> TAB <stdout> TAB <RELEASE_HELD> TAB <NO_AGENT_SET> TAB <NO_AGENT_CHECKED> TAB
# <NEXT_NO_AGENT> TAB <NO_AGENT_NOW>, each text Go-quoted without its quotes (\\ \" \t \n \r). A case
# that exits non-zero has - for each of the variables after its stdout.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO, BOARD_STATE_DIR and NEXT_SEEN are read by
# board.sh; the stubs are called by next_step, and read the C_<key> variables run_case sets.
# shellcheck disable=SC2034,SC2154,SC2329
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() { die "record.sh: next_step started the binary ($*)"; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}/project"
BOARD="${PROJECT_DIR}/board"
BOARD_IN_REPO=1
mkdir -p "${PROJECT_DIR}/.swarm/board-state" "${PROJECT_DIR}/.swarm/lead"
cp -R "${here}/board" "${BOARD}"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
NEXT_SEEN="${PROJECT_DIR}/.swarm/lead/next-seen"
eval "$(grep -E '^FIX_MAIN_LINE_CHARS=' "${root}/bin/lib/merge.sh")"
eval "$(grep -E '^ci_data\(\) ' "${root}/bin/lib/merge.sh")"

KEYS="herdr main_red no_agent no_agent_fail seen conductors reported stop stop_fail plannable
  plannable_fail unblocked unblocked_fail between leads leads_fail buildable started stage built stale
  epic_reported hlds hlds_fail hld_blocked pr_open escalated reset impossible release release_held
  release_fail waiting waiting_fail"

# in_list <word> <list> — true when <list>'s words (spaces or newlines between them) name <word>.
in_list() { case " ${2//$'\n'/ } " in *" $1 "*) return 0 ;; esac; return 1; }
# lines <text> — <text>'s lines, none for empty text.
lines() { [[ -z "$1" ]] || printf '%s\n' "$1"; }
# ok <key> — fail when the case sets <key>_fail.
ok() { local v="C_$1_fail"; [[ -z "${!v}" ]]; }

main_red() { local s r; [[ -z "${C_main_red}" ]] || { read -r s r <<< "${C_main_red}"; echo "${s} o/r main ${r}"; }; }
no_agent_lines() { lines "${C_no_agent}"; ok no_agent; }
running_conductors() { lines "${C_conductors}"; }
conductor_report() { if in_list "$1" "${C_reported}"; then echo "${here}/record.sh"; else echo "${tmp}/none"; fi; }
conductor_stop() { lines "${C_stop}"; ok stop; }
between_turns() { [[ -n "${C_between}" ]]; }
blocking_leads() { lines "${C_leads}"; ok leads; }
plannable_epic() { lines "${C_plannable}"; ok plannable; }
unblocked_epic() { lines "${C_unblocked}"; ok unblocked; }
buildable_story() { in_list "$(basename "$1" .md)" "${C_buildable}"; }
one_off_started() { in_list "$1" "${C_started}"; }
stage_due() { lines "${C_stage}"; }
epic_built() { in_list "$1" "${C_built}"; }
epic_report_stale() { in_list "$1" "${C_stale}"; }
hlds_due() {
  local d s
  [[ -z "${C_hlds}" ]] || while read -r d s; do echo "${d} ${BOARD}/hld/${s}.md"; done <<< "${C_hlds}"
  ok hlds
}
hld_blocked() {
  local s w
  [[ -z "${C_hld_blocked}" ]] || while read -r s w; do [[ "${s}" != "$(basename "$1" .md)" ]] || echo "${w}"; done <<< "${C_hld_blocked}"
  return 0
}
hld_pr_open() { grep -qxF -- "$1 $2" <<< "${C_pr_open}"; }
is_escalated() { in_list "$(basename "$1" .md)" "${C_escalated}"; }
reset_at() {
  local s w
  [[ -z "${C_reset}" ]] || while read -r s w; do [[ "${s}" != "$1" ]] || echo "${w}"; done <<< "${C_reset}"
  return 0
}
impossible_block() { in_list "$(basename "$1" .md)" "${C_impossible}"; }
# The release arm: release_due is due when the case has release lines or a held line. With lines,
# release_stage gives no stage and release_bare prints them; with a held line alone, release_stage's
# first line is no case next_step knows, so the arm falls through with RELEASE_HELD set.
release_due() { [[ -z "${C_release}${C_release_held}" ]] || echo "3 v1.2.3 main"; }
release_stage() { if [[ -n "${C_release}" ]]; then printf '\n%s\n' "${C_release_held}"; else printf 'held\n%s\n' "${C_release_held}"; fi; }
release_bare() { lines "${C_release}"; ok release; }
waiting_on_user() { lines "${C_waiting}"; ok waiting; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <case> — set the case's answers, run next_step and print its row.
run_case() {
  local k c key v rc
  for k in ${KEYS}; do printf -v "C_${k}" '%s' ""; done
  while IFS=$'\t' read -r c key v; do
    [[ "${c}" == "$1" ]] || continue
    in_list "${key}" "${KEYS}" || die "cases.tsv: no key ${key}"
    printf -v "C_${key}" '%b' "${v}"
  done < "${here}/cases.tsv"
  rm -f "${NEXT_SEEN}" "${PROJECT_DIR}"/.swarm/conduct-*.report.md
  [[ -z "${C_seen}" ]] || printf '%s\n' "${C_seen}" > "${NEXT_SEEN}"
  for k in ${C_epic_reported}; do : > "${PROJECT_DIR}/.swarm/conduct-${k}.report.md"; done
  HERDR_ENV="${C_herdr}"
  set +e
  (
    set -e
    next_step > "${tmp}/out"
    printf '%s\t%s\t%s\t%s\t%s' "$(q "${RELEASE_HELD}")" "${NO_AGENT_SET:+1}" "${NO_AGENT_CHECKED:+1}" \
      "$(q "${NEXT_NO_AGENT}")" "$(q "${NO_AGENT_NOW}")" > "${tmp}/vars"
  )
  rc=$?
  set -e
  [[ ${rc} == 0 ]] || printf -- '-\t-\t-\t-\t-' > "${tmp}/vars"
  printf '%s\t%s\t%s\t%s\n' "$1" "${rc}" "$(q "$(< "${tmp}/out")")" "$(< "${tmp}/vars")"
}

cut -f1 "${here}/cases.tsv" | uniq | while IFS= read -r c; do run_case "${c}" < /dev/null; done > "${here}/expected.tsv"
