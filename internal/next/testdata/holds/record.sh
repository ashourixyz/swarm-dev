# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in holds.go replaces. Run it
# from anywhere, with no argument: `bash internal/next/testdata/holds/record.sh`.
#
# It builds one project from this folder, as holds_test.go builds it: a git checkout with no commit
# (repo_dir wants a .git), with board/ as its board, swarm/ as its .swarm/ (events.tsv and the tab
# records under state/), and a folder <project>-wt/<slug> for each slug in worktrees: a one-off whose
# build has started. It sources board.sh as bin/swarm.sh does, with die, agent_kind from build.sh,
# pr_words and story_prs from lifecycle.sh, EVENT_SEP and EVENT_OUTCOME_AWK from agents.sh, repo_dir
# and worktree_for from bin/swarm.sh, and a binary_run that runs a swarm binary built from this tree.
#
# Three helpers read gh, the HLDs or the conductors' briefs, so they are stand-ins here, as HoldsDeps
# takes them as funcs and holds_test.go gives it the same stand-ins:
#   costs_tag <file>      " (costs money)" for a slug listed in costs, else nothing;
#   granted_merge <slug>  each slug listed in granted, one a line: an HLD over it grants merge;
#   conduct_epic <name>   backlog for conduct-backlog, else the name without conduct-.
#
# It prints one row per call: <merge> TAB <function> TAB <argument> TAB <output>, under merge = human
# for every rule and again under merge = agent for the two that read it (agent_work_left and
# review_agent_owns). A true-or-false function's output is true or false; review_agent_owns' files are
# given as their slugs. note_group's argument is "<slug> <epic>", the epic its epic: or "". Both the
# argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote
# reads them. holds_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO, BOARD_STATE_DIR, EVENTS_LOG, STATE_DIR and
# CFG_merge are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}/p"
BOARD="${PROJECT_DIR}/board"
BOARD_IN_REPO=0
BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
STATE_DIR="${PROJECT_DIR}/.swarm/state"
mkdir -p "${BOARD_STATE_DIR}"
git init -q "${PROJECT_DIR}"
cp -R "${here}/board" "${BOARD}"
cp -R "${here}/swarm/." "${PROJECT_DIR}/.swarm/"
while IFS= read -r s; do mkdir -p "${PROJECT_DIR}-wt/${s}"; done < "${here}/worktrees"

# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(sed -n '/^AGENT_KINDS=/,/^}/p' "${root}/bin/lib/build.sh")"
eval "$(sed -n '/^pr_words() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^story_prs\(\) ' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^(EVENT_SEP|EVENT_OUTCOME_AWK)=' "${root}/bin/lib/agents.sh")"
eval "$(grep -E '^(repo_dir|worktree_for)\(\) ' "${root}/bin/swarm.sh")"
costs_tag() { if grep -qx -- "$(basename "$1" .md)" "${here}/costs"; then printf ' (costs money)'; fi; }
granted_merge() { local s; for s in "$@"; do if grep -qx -- "${s}" "${here}/granted"; then echo "${s}"; fi; done; }
conduct_epic() { if [[ "$1" == conduct-backlog ]]; then echo backlog; else echo "${1#conduct-}"; fi; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <merge> <function> <argument> <output> — one expected row.
row() { printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$(q "$3")" "$(q "$4")"; }

# tf <command>... — true or false, by its status.
tf() { if "$@"; then echo true; else echo false; fi; }

# slugs — the slug of each file read on stdin, one a line.
slugs() { local f; while IFS= read -r f; do basename "${f}" .md; done; }

# merge_rows <merge> — the rows of the rules that read CFG_merge.
merge_rows() {
  local e f reviews=() epics=()
  CFG_merge="$1"
  for f in "${BOARD}"/epics/*.md; do epics+=("$(basename "${f}" .md)"); done
  for e in "${epics[@]}" -; do
    row "$1" agent_work_left "${e}" "$(tf agent_work_left "${e}")"
    row "$1" agent_work_left_count "${e}" "$(agent_work_left "${e}" count || true)"
  done
  for f in "${BOARD}"/stories/*.md; do
    [[ "$(fm "${f}" status)" != review ]] || reviews+=("${f}")
  done
  row "$1" review_agent_owns - "$(review_agent_owns "${reviews[@]}" | slugs)"
}

{
  merge_rows human
  row human blocking_leads - "$(blocking_leads)"
  for f in "${BOARD}"/stories/*.md; do
    b="$(basename "${f}" .md)"
    row human by_hand_blocked "${b}" "$(tf by_hand_blocked "${f}")"
    row human lead_held "${b}" "$(tf lead_held "${f}")"
    row human reopened_ready "${b}" "$(tf reopened_ready "${f}")"
    row human epic_held "${b}" "$(tf epic_held "${f}")"
    row human merge_refused "${b}" "$(tf merge_refused "${b}")"
    e="$(fm "${f}" epic)"
    row human note_group "${b} ${e}" "$(note_group "${b}" "${e}")"
    [[ "${b}" != fix-main-* ]] || row human fix_main_owner "${b}" "$(fix_main_owner "${b}")"
  done
  row human fix_main_owner wy-1 "$(fix_main_owner wy-1)"
  merge_rows agent
} > "${here}/expected.tsv"
