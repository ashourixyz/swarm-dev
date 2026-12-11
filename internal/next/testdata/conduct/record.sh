# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh and bin/lib/merge.sh, the bash the Go in
# conduct.go replaces. Run it from anywhere, with no argument: `bash internal/next/testdata/conduct/record.sh`.
#
# For each case it builds a project from this folder, as conduct_test.go builds it: board/ as its
# board, swarm/ as its .swarm/ (board-state/ in it is the board's state dir), then the times in times
# applied in order (TZ=UTC touch -t, a folder with everything under it), then the case's own touch.
# It sources board.sh as bin/swarm.sh does, and takes running_conductors and conductor_stop from it,
# group_conductor, conduct_ready, report_collected and conduct_stop from merge.sh, conductor_report from
# build.sh, session_state, login_expired, agent_field and list_field from agents.sh, and json from
# bin/swarm.sh, with a binary_run that runs a swarm binary built from this tree.
#
# The reads conduct.go takes as ConductDeps' funcs are stand-ins here, as conduct_test.go's are:
#   herdr agent list     listings/<listing>.json, or a failure for the listing fail
#   own_panes            panes
#   claude_agents        claude.json; session logs under projects/
#   stop_kind            stops: <name> <kind>
#   conductor_name       names: <epic> <name> for a long epic's cut name, else conduct-<epic>;
#                        the backlog's is conduct-backlog-proj-abc123
#   conduct_epic         names read back; the backlog's name is backlog; else the name less conduct-
#   board_ready          ready/<ready>
#   one_off_started      a slug listed in started
#   merge_rule_stop      the case's rule column, or no stop for -
#   report_cuts          0, and with the cut column 1, 1 from its second call on
#   start_conductor      ok prints one line and exits 0; fail prints two and exits 3
#   record_event         nothing: the Go writes no event, as swarm.sh conduct logs its own
#
# cases.tsv: <name> <listing> <ready> <say> <HERDR_ENV> <SWARM_AGENT> <rule> <cut> <start> <touch>,
# tab-separated. say is - for none, else say:<groups>, the groups comma-separated. touch is - or
# "<time> <path>", as stamp takes them.
#
# It prints one row per call: <function> TAB <argument> TAB <output> TAB <exit code>. A conduct_ready
# row's argument is the case, and its starts row lists the arguments start_conductor got. Both the
# argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote
# reads them, and the project's path reads <project>. conduct_test.go reads the rows, so it needs no
# bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_STATE_DIR, AGENTS_LOG, EVENTS_LOG, CLAUDE_PROJECTS,
# EVENT_SEP and EVENT_OUTCOME_AWK are read by the functions sourced.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

BACKLOG_NAME=conduct-backlog-proj-abc123
die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO=1 "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=1
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(grep -E '^(EVENT_SEP|EVENT_OUTCOME_AWK)=' "${root}/bin/lib/agents.sh")"
eval "$(grep -hE '^(agent_field|group_conductor|conductor_report|json)\(\) ' "${root}/bin/lib/agents.sh" \
  "${root}/bin/lib/merge.sh" "${root}/bin/lib/build.sh" "${root}/bin/swarm.sh")"
# body <function> <file> — <function>'s lines in <file>, from its first line to the first } that starts a
# line. A function, as bash 3.2 misreads the braces of a sed range quoted inside "$( )".
body() { sed -n "/^$1() {/,/^}/p" "$2"; }
for f in session_state list_field; do eval "$(body "${f}" "${root}/bin/lib/agents.sh")"; done
eval "$(grep -E '^login_expired\(\) ' "${root}/bin/lib/agents.sh")"
for f in conduct_ready report_collected conduct_stop; do eval "$(body "${f}" "${root}/bin/lib/merge.sh")"; done

herdr() {
  [[ "$1 $2" == "agent list" && "${LISTING}" != fail ]] || return 1
  cat "${here}/listings/${LISTING}.json"
}
own_panes() { cat "${here}/panes"; }
claude_agents() { cat "${here}/claude.json"; }
stop_kind() {
  local k
  k="$(awk -v n="$1" '$1 == n { print $2 }' "${here}/stops")"
  [[ -n "${k}" ]] && echo "${k}"
}
conductor_name() {
  if [[ "$1" == backlog ]]; then echo "${BACKLOG_NAME}"; return; fi
  awk -v e="$1" '$1 == e { print $2; f = 1 } END { if (!f) print "conduct-" e }' "${here}/names"
}
conduct_epic() {
  [[ "$1" != "${BACKLOG_NAME}" ]] || { echo backlog; return; }
  awk -v n="$1" '$2 == n { print $1; f = 1 } END { if (!f) { sub(/^conduct-/, "", n); print n } }' "${here}/names"
}
board_ready() { cat "${here}/ready/${READY}"; }
one_off_started() { grep -qxF -- "$1" "${here}/started"; }
merge_rule_stop() { [[ "${RULE}" != - ]] || return 1; echo "${RULE}"; }
report_cuts() {
  local n
  n="$(cat "${tmp}/cuts")"; echo $((n + 1)) > "${tmp}/cuts"
  if [[ "${CUT}" == 1 && ${n} -gt 0 ]]; then echo 1; else echo 0; fi
}
start_conductor() {
  echo "$1" >> "${tmp}/starts"
  if [[ "${START}" == ok ]]; then echo "conductor up"; return 0; fi
  echo "building the brief"; echo "swarm: conduct: $1: the workspace could not be made"; return 3
}
record_event() { :; }

# q <text> — <text> Go-quoted without its quotes, the project's path as <project>.
q() {
  local v="${1//${PROJECT_DIR}/<project>}"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <function> <argument> <output> <code> — one expected row.
row() { printf '%s\t%s\t%s\t%s\n' "$1" "$(q "$2")" "$(q "$3")" "$4"; }

# stamp <time> <path> — set <path>'s times, and everything's under it, in UTC. A <time> with a T is
# touch -d's YYYY-MM-DDThh:mm:SS[.frac]Z, which makes <path> when it is missing; else it is touch -t's.
stamp() {
  if [[ "$1" == *T* ]]; then touch -d "$1" "$2"; return; fi
  find "$2" -exec env TZ=UTC touch -t "$1" {} +
}

# make_project <dir> <touch> — the project above.
make_project() {
  local t p
  mkdir -p "$1/.swarm"
  cp -R "${here}/board" "$1/board"
  cp -R "${here}/swarm/." "$1/.swarm/"
  while read -r t p; do
    [[ "${p}" == swarm/* ]] && p=".swarm/${p#swarm/}"
    stamp "${t}" "$1/${p}"
  done < <(cat "${here}/times"; [[ "$2" == - ]] || echo "$2")
}

# use_project <name> [touch] — a fresh project at ${tmp}/<name>, set as the one the functions read.
use_project() {
  PROJECT_DIR="${tmp}/$1"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  AGENTS_LOG="${PROJECT_DIR}/.swarm/agents.tsv"
  EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
  CLAUDE_PROJECTS="${here}/projects"
  make_project "${PROJECT_DIR}" "${2:--}"
}

{
  use_project base
  for f in "${here}"/listings/*.json; do
    LISTING="$(basename "${f}" .json)"
    row running_conductors "${LISTING}" "$(running_conductors)" 0
  done
  LISTING=stops
  for n in conduct-e-auth conduct-e-stuck conduct-e-model conduct-e-stuckauth conduct-e-busy conduct-e-old-done2 conduct-e-reported; do
    row conductor_stop "${n}" "$(conductor_stop "${n}")" 0
  done
  for n in e-gone e-collected e-idleclosed e-idlebusy e-same e-colon e-closex e-short e-reported e-start; do
    for tried in "" tried; do
      rc=0; report_collected "conduct-${n}" "$(conductor_report "conduct-${n}")" ${tried:+"${tried}"} || rc=$?
      row report_collected "conduct-${n}${tried:+ tried}" "" "${rc}"
    done
  done
  while IFS=$'\t' read -r name LISTING READY say HERDR_ENV agent RULE CUT START touch; do
    use_project "${name}" "${touch}"
    echo 0 > "${tmp}/cuts"; : > "${tmp}/starts"
    SWARM_AGENT=""; [[ "${agent}" == 0 ]] || SWARM_AGENT=builder
    args=(); [[ "${say}" == - ]] || args=(--say "$(tr , '\n' <<< "${say#say:}")")
    rc=0; out="$(conduct_ready ${args[@]+"${args[@]}"})" || rc=$?
    row conduct_ready "${name}" "${out}" "${rc}"
    row starts "${name}" "$(cat "${tmp}/starts")" 0
  done < "${here}/cases.tsv"
} > "${here}/expected.tsv"
