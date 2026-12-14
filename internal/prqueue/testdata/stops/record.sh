# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh's user_merges and stop_lines, the bash
# the Go in stops.go replaces. Run it from anywhere, with no argument:
# `bash internal/prqueue/testdata/stops/record.sh`. Since _stop-lines runs the Go, user_merges is gone and
# stop_lines runs the binary, so run it on a checkout from before that switch, such as f95dc614.
#
# For each case it builds a project from this folder, as stops_test.go builds it: board/ as its board,
# swarm/ as its .swarm/ (board-state/ in it is the board's state dir), every file and folder's mtime
# set 1000 seconds before the pinned time, then the times in times applied in order (<seconds before
# the pin, maybe with a fraction> <path>). Each story slug under board/stories/ tries one rule; seen is LEAD_SEEN.
#
# It sources board.sh as bin/swarm.sh does, for fm, get_fm and costs_tag, and takes user_merges and
# stop_lines from lifecycle.sh, list_field from agents.sh, conductor_report from build.sh and json
# from bin/swarm.sh. The reads stops.go takes as Stops' funcs and fields are stand-ins here, as
# stops_test.go's are:
#   herdr's list (LEAD_AGENTS)  listings/<listing>.json; a case's listing - is no list (LEAD_AGENTS_OK empty)
#   own_panes                   panes
#   no_agent_granted            true for a slug listed in granted
#   prs_held                    a line `held` for a URL listed in held, else an empty line
#   conduct_epic                the agent's name less conduct-
#   story_conductor             conduct-of-<slug>
#   perl's time                 the pinned time
#
# cases.tsv: <name> TAB <merge> TAB <grace> TAB <listing>: CFG_merge, STOP_GRACE and the listing.
#
# It prints, for each case, one row per story file, `user_merges` TAB <case> TAB <slug> TAB <status>,
# then one `stop_lines` TAB <case> TAB - TAB <output> row, the output Go-quoted without its quotes
# (\\ \" \t \n \r), as strconv.Unquote reads it, and the project's path as <project>. stops_test.go
# reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# One change since is by hand: StopLines no longer hides a note whose tell reached a running conductor,
# as stop_lines did. So the stop_lines rows of the cases with a list that parses (human, agent, grace0
# and badafter) also name the told notes s-alive, s-samesec and s-subsec, in their sorted places, with
# the same text as an untold note's. A new recording drops those lines: put them back.
# PROJECT_DIR, BOARD, BOARD_STATE_DIR, EVENTS_LOG, LEAD_*, CFG_merge, STOP_GRACE, EVENT_SEP and
# EVENT_OUTCOME_AWK are read by the functions sourced.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

# The pinned time, 2026-12-12T09:00:00Z, and how long before it every file is set.
PIN=1797066000
BASE_AGE=1000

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
eval "$(grep -hE '^(conductor_report|json)\(\) ' "${root}/bin/lib/build.sh" "${root}/bin/swarm.sh")"
# body <function> <file> — <function>'s lines in <file>, from its first line to the first } that starts a
# line. A function, as bash 3.2 misreads the braces of a sed range quoted inside "$( )".
body() { sed -n "/^$1() {/,/^}/p" "$2"; }
eval "$(body list_field "${root}/bin/lib/agents.sh")"
for f in user_merges stop_lines; do eval "$(body "${f}" "${root}/bin/lib/lifecycle.sh")"; done

own_panes() { cat "${here}/panes"; }
no_agent_granted() { grep -qxF -- "$1" "${here}/granted"; }
prs_held() {
  local u
  shift
  for u in "$@"; do if grep -qxF -- "${u}" "${here}/held"; then echo held; else echo; fi; done
}
conduct_epic() { echo "${1#conduct-}"; }
story_conductor() { echo "conduct-of-$1"; }
lead_agents() { die "lead_agents: the case sets LEAD_AGENTS_READ"; }
# perl — the one perl stop_lines runs, with its time pinned.
perl() { command perl -e "${2/time/${PIN}}" "${@:3}"; }

# q <text> — <text> Go-quoted without its quotes, the project's path as <project>.
q() {
  local v="${1//${PROJECT_DIR}/<project>}"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# stamp <seconds before the pin> <path>... — set each path's times; the seconds may have a fraction.
stamp() {
  command perl -MTime::HiRes=utime -e 'my $t = shift; utime $t, $t, @ARGV or die' "$(command perl -e 'print $ARGV[0] - $ARGV[1]' "${PIN}" "$1")" "${@:2}"
}

# use_project <name> — a fresh project at ${tmp}/<name>, set as the one the functions read.
use_project() {
  local a p
  PROJECT_DIR="${tmp}/$1"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
  mkdir -p "${PROJECT_DIR}/.swarm"
  cp -R "${here}/board" "${PROJECT_DIR}/board"
  cp -R "${here}/swarm/." "${PROJECT_DIR}/.swarm/"
  command perl -MFile::Find -e 'my $t = shift; find(sub { utime $t, $t, $_ or die }, @ARGV)' "$((PIN - BASE_AGE))" "${PROJECT_DIR}"
  while read -r a p; do
    [[ "${p}" == swarm/* ]] && p=".swarm/${p#swarm/}"
    stamp "${a}" "${PROJECT_DIR}/${p}"
  done < "${here}/times"
}

{
  while IFS=$'\t' read -r -u 3 name CFG_merge STOP_GRACE listing; do
    use_project "${name}"
    LEAD_SEEN="${here}/seen"
    LEAD_AGENTS_READ=1; LEAD_AGENTS_OK=""; LEAD_AGENTS=""
    if [[ "${listing}" != - ]]; then LEAD_AGENTS_OK=1; LEAD_AGENTS="$(cat "${here}/listings/${listing}.json")"; fi
    for s in "${BOARD}"/stories/*.md "${BOARD}"/stories/.*.md; do
      rc=0; user_merges "${s}" || rc=$?
      printf 'user_merges\t%s\t%s\t%s\n' "${name}" "$(basename "${s}" .md)" "${rc}"
    done
    out="$(stop_lines; echo x)"
    printf 'stop_lines\t%s\t-\t%s\n' "${name}" "$(q "${out%x}")"
  done 3< "${here}/cases.tsv"
} > "${here}/expected.tsv"
