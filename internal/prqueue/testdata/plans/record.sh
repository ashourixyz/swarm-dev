#!/usr/bin/env bash
# record.sh — run the bash's plan_lines on each case folder here and write what it printed into the
# folder's want file, for plans_test.go to hold the Go to. Run it from the repo's root, on a tree whose
# bin/lib/lifecycle.sh still has plan_lines' bash body, from before plan_lines ran the binary's _plan-lines
# (such as f1135ba8): bash internal/prqueue/testdata/plans/record.sh
#
# A case folder holds what one poll starts from. setup has one line per file or folder, `f <age> <path>
# <content>` or `d <age> <path>`: <age> is how many seconds before now its mtime is, <path> is under the
# case's root (the project is proj, its worktrees proj-wt), and <content> is the rest of the line as
# printf's %b reads it (\n, \t, \\ and \xHH), with no newline added. The times are set once every path
# is made. agents is the poll's herdr list (no list when it is missing), bg the names whose session has
# a background task in flight, one a line, seen LEAD_SEEN, and outside, when it is there, puts the board
# at board, outside the repo. PLAN_START_GRACE is 600 seconds.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd -P)"
root="$(pwd -P)"
[[ -f "${root}/bin/lib/lifecycle.sh" ]] || { echo "record.sh: run it from the repo's root" >&2; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

# fn <file> <name> — the function <name> from <file>, a one-line one or one that ends at a line `}`.
fn() {
  awk -v n="$2" 'index($0, n "() {") == 1 { p = 1; print; if ($0 ~ /\}$/) p = 0; next } p { print } p && /^\}/ { p = 0 }' "$1"
}
{
  grep -E '^AGENT_NAME_MAX=' bin/swarm.sh
  grep -E '^PLAN_STALL_MINUTES=' bin/lib/lifecycle.sh
  for f in json worktree_for agent_name; do fn bin/swarm.sh "${f}"; done
  for f in label_record no_agent_name plan_lines; do fn bin/lib/lifecycle.sh "${f}"; done
} > "${work}/funcs.sh"

cat > "${work}/run.sh" <<'RUN'
set -uo pipefail
source "${WORK}/funcs.sh"
PLAN_START_GRACE=600
PROJECT_DIR="${CROOT}/proj"; STATE_DIR="${PROJECT_DIR}/.swarm/state"; LEAD_SEEN="${CROOT}/seen"
BOARD="${PROJECT_DIR}/docs"; BOARD_IN_REPO=1
[[ ! -f "${CASE}/outside" ]] || { BOARD="${CROOT}/board"; BOARD_IN_REPO=0; }
plan_pr_open() { [[ -e "$(worktree_for "${PROJECT_DIR}" "_board-scope-$1")" ]]; }
bg_running() { grep -qxF -- "$1" "${CASE}/bg" 2>/dev/null; }
lead_agents() { :; }
LEAD_AGENTS_READ=1; LEAD_AGENTS=""; LEAD_AGENTS_OK=""
[[ ! -f "${CASE}/agents" ]] || { LEAD_AGENTS="$(cat "${CASE}/agents")"; LEAD_AGENTS_OK=1; }
plan_lines
RUN

for c in "${here}"/*/; do
  c="${c%/}"
  [[ -f "${c}/setup" ]] || continue
  croot="${work}/cases/$(basename "${c}")"
  mkdir -p "${croot}"
  now="$(date +%s)"
  while read -r kind age path content; do
    [[ -n "${kind}" ]] || continue
    if [[ "${kind}" == d ]]; then mkdir -p "${croot}/${path}"
    else mkdir -p "$(dirname "${croot}/${path}")"; printf '%b' "${content}" > "${croot}/${path}"; fi
  done < "${c}/setup"
  while read -r kind age path content; do
    [[ -n "${kind}" ]] || continue
    perl -e 'my $t = $ARGV[0]; utime $t, $t, $ARGV[1]' "$((now - age))" "${croot}/${path}"
  done < "${c}/setup"
  [[ ! -f "${c}/seen" ]] || cp "${c}/seen" "${croot}/seen"
  env -i PATH="${PATH}" HOME="${HOME}" WORK="${work}" CASE="${c}" CROOT="${croot}" bash "${work}/run.sh" > "${c}/want"
  echo "recorded $(basename "${c}")"
done
