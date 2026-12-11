# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh's waiting_on_user, the bash the Go in
# waiting.go replaces. Run it from anywhere, with no argument: `bash internal/next/testdata/waiting/record.sh`.
#
# It builds two projects from this folder, as waiting_test.go builds them, each a git checkout with no
# commit:
#   out   BOARD_IN_REPO=0, a board outside the project's repo.
#   in    BOARD_IN_REPO=1, a board inside it.
# Each gets board/ as its board, swarm/ as its .swarm/, and a folder <project>-wt/<name> for each name
# in worktrees: the open plan, finish and stage board PRs. Every @TODAY@ in the board's files becomes
# today's local date (date +%F), as waiting_test.go writes the day its pinned clock gives.
#
# In each it sources board.sh as bin/swarm.sh does (with die, agent_kind from build.sh, repo_dir and
# worktree_for from bin/swarm.sh, and a binary_run that runs a swarm binary built from this tree), and
# prints one row per call:
# <project> TAB <function> TAB <argument> TAB <output>. A true-or-false function's output is true or
# false. Both the argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as
# strconv.Unquote reads them. waiting_test.go reads the rows, so it needs no bash.
#
# The rows are of two kinds. waiting_on_user rows are what the Go must give: its argument is - for no
# [holds], or given=<holds> for a caller that read them. The other rows are the answers of the bash
# helpers WaitDeps takes as funcs, which waiting_test.go's funcs give back: is_escalated per story,
# epic_has_stories per epic, staged_draft over the drafts, stage_worktrees, hld_blocked per HLD,
# hld_pr_open per HLD and kind, and merge_rows per review item (<file>|<holds argument>), with the
# holds protected_holds reads (or the ones given) and the item's costs_tags line, as waiting_on_user
# hands them over.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO, BOARD_STATE_DIR and LEAD_HELD are read by
# board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)
today="$(date +%F)"

# make_project <dir> — one of the two projects above.
make_project() {
  local s f
  mkdir -p "$1/.swarm/board-state"
  git init -q "$1"
  cp -R "${here}/board" "$1/board"
  cp -R "${here}/swarm/." "$1/.swarm/"
  for f in "$1"/board/*/*.md; do
    sed "s/@TODAY@/${today}/g" "${f}" > "${f}.new"
    mv "${f}.new" "${f}"
  done
  while IFS= read -r s; do mkdir -p "$1-wt/${s}"; done < "${here}/worktrees"
}

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
LEAD_HELD="${tmp}/no-lead-held"
# board.sh reads them as it loads; each project sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=0
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(sed -n '/^AGENT_KINDS=/,/^}/p' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^(repo_dir|worktree_for)\(\) ' "${root}/bin/swarm.sh")"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <project> <function> <argument> <output> — one expected row.
row() { printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$(q "$3")" "$(q "$4")"; }

# tf <command>... — true or false, by its status.
tf() { if "$@"; then echo true; else echo false; fi; }

# rel <file> — <file> from the board, as waiting_test.go names it.
rel() { printf '%s' "${1#"${BOARD}/"}"; }

# rows_for <project> <argument> <holds> — merge_rows for each review item, as waiting_on_user calls it.
rows_for() {
  local p="$1" a="$2" holds="$3" f n i=0 rev=() tags=() line
  for f in "${BOARD}"/stories/*.md; do
    [[ "$(fm "${f}" status)" == review && -z "$(get_fm "${f}" kept)" ]] && rev+=("${f}")
  done
  for f in "${BOARD}"/epics/*.md; do [[ "$(fm "${f}" status)" == review ]] && rev+=("${f}"); done
  while IFS= read -r line; do tags+=("${line}"); done < <(costs_tags "${rev[@]}")
  for f in "${rev[@]}"; do
    n="$(basename "${f}" .md)"
    [[ "${f}" != "${BOARD}"/epics/* ]] || n="epic ${n}"
    row "${p}" merge_rows "$(rel "${f}")|${a}" "$(merge_rows "${f}" "${n}" "${holds}" "${tags[i]}")"
    i=$((i + 1))
  done
}

given="https://github.com/o/r/pull/7 docs/x.md"
for p in out in; do
  PROJECT_DIR="${tmp}/${p}"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  if [[ ${p} == in ]]; then BOARD_IN_REPO=1; else BOARD_IN_REPO=0; fi
  make_project "${PROJECT_DIR}"
  for f in "${BOARD}"/stories/*.md; do row "${p}" is_escalated "$(rel "${f}")" "$(tf is_escalated "${f}")"; done
  drafts=()
  for f in "${BOARD}"/epics/*.md; do
    row "${p}" epic_has_stories "$(basename "${f}" .md)" "$(tf epic_has_stories "$(basename "${f}" .md)")"
    [[ "$(fm "${f}" status)" != draft ]] || drafts+=("${f}")
  done
  a=""
  for f in "${drafts[@]}"; do a+="${a:+ }$(rel "${f}")"; done
  row "${p}" staged_draft "${a}" "$(staged_draft "${drafts[@]}")"
  row "${p}" stage_worktrees - "$(stage_worktrees)"
  for f in "${BOARD}"/hld/*.md; do
    b="$(basename "${f}" .md)"
    row "${p}" hld_blocked "$(rel "${f}")" "$(hld_blocked "${f}")"
    for k in plan finish; do row "${p}" hld_pr_open "${b} ${k}" "$(tf hld_pr_open "${b}" "${k}")"; done
  done
  rows_for "${p}" - "$(protected_holds)"
  rows_for "${p}" given= ""
  rows_for "${p}" "given=${given}" "${given}"
  row "${p}" waiting_on_user - "$(waiting_on_user)"
  row "${p}" waiting_on_user given= "$(waiting_on_user "")"
  row "${p}" waiting_on_user "given=${given}" "$(waiting_on_user "${given}")"
done > "${here}/expected.tsv"
