# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that reported.go, sign.go,
# restack.go and unsent.go replace. Run it from anywhere, with no argument:
# `/bin/bash internal/leadagents/testdata/lines/record.sh`. Since _reported-lines, _sign-blocked-lines and
# _restack-lines run the Go, sign_seen is gone and the other three run the binary, so run it on a checkout
# from before that switch, such as 4bdee150.
#
# It cuts reported_lines, sign_blocked_lines, sign_seen, restack_lines and unsent_lines out of
# lifecycle.sh, within out of merge.sh and worktree_for out of swarm.sh, and runs them as they are.
# Each folder here whose name starts with reported-, sign-, restack- or unsent- is one case: a project
# root with board/ and swarm/, and a file stub that answers the reads the functions make. The copy
# each case runs in renames swarm/ to .swarm/: git ignores every .swarm folder, so the fixtures keep
# theirs under another name. Every other read is a stub here that answers from that file or the
# case's own files, and logs its call:
#   agent_work_left <group> count   prints `work-left <group> <n>`'s n (0 when none), exits 1 for 0
#   list_field <name> pane_id       prints `pane <name> <pane>`'s pane, nothing when none
#   fm <story> <key>                the story's first <key>: line, as fm reads front matter
#   repo_dir <value>                <root>/<value>, failing for an empty value
#   open_item <story>               false for a story that is gone or has status: done
#   no_agent_exit <slug>            swarm.sh restart <slug>
#   story_prs <story>               `prs <slug> <url>...`'s URLs, space-separated
#   git (on PATH, as within runs a program) -C <worktree> status|log ...: the worktree's git-status
#                                   or git-log file, failing when <name>.fail is there
# `agents-ok 1` in stub sets LEAD_AGENTS_OK, and `prs-at <n>` LEAD_PRS_AT.
#
# Each row is <function> TAB <case> TAB <stdout> TAB <calls> TAB <restack files after>, the last three
# Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them. <calls> is the call
# log's lines, sorted, since awk's for-in gives sign_blocked_lines' builders in no set order; a path in
# it is relative to the case's root. The last field is each file left in .swarm/restack, `== <name>`
# and then its text, for restack_lines, and - for the others. lines_test.go reads the rows, so it
# needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C
unset TZ GIT_OPTIONAL_LOCKS

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

for f in reported_lines sign_blocked_lines sign_seen restack_lines unsent_lines; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
eval "$(cut_fn bin/lib/merge.sh within)"
eval "$(grep -E '^worktree_for\(\) ' "${root}/bin/swarm.sh")"
eval "$(grep -E '^SIGN_STATUS_WAIT=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^EVENT_SEP=' "${root}/bin/lib/agents.sh")"
eval "$(grep -E '^EVENT_OUTCOME_AWK=' "${root}/bin/lib/agents.sh")"

# The git stub: logs `git <worktree> <args> lock=<GIT_OPTIONAL_LOCKS> tz=<TZ>`, then prints the
# worktree's git-<command> file, or fails when git-<command>.fail is there.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/git" <<'GIT'
#!/bin/bash
[[ "$1" == -C ]] || exit 2
wt="$2"; shift 2
echo "git ${wt#"${CASE_ROOT}/"} $* lock=${GIT_OPTIONAL_LOCKS-unset} tz=${TZ-unset}" >> "${CALLS}"
[[ ! -e "${wt}/git-$1.fail" ]] || exit 1
cat "${wt}/git-$1"
GIT
chmod +x "${tmp}/bin/git"
export PATH="${tmp}/bin:${PATH}"

log() { echo "$*" >> "${CALLS}"; }
rel() { printf '%s' "${1#"${CASE_ROOT}/"}"; }
# stub_value <key> <arg> — the rest of stub's `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
agent_work_left() {
  local n
  log "work-left $1 $2"
  n="$(stub_value work-left "$1")"
  echo "${n:-0}"
  (( ${n:-0} > 0 ))
}
list_field() { log "pane $1 $2"; stub_value pane "$1"; }
lead_agents() { log lead_agents; }
fm() { log "fm $(rel "$1") $2"; sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
repo_dir() { log "repo $1"; [[ -n "$1" ]] && echo "${CASE_ROOT}/$1"; }
open_item() { log "open $(rel "$1")"; [[ -f "$1" ]] && [[ "$(sed -n 's/^status: *//p' "$1" | head -1)" != "done" ]]; }
no_agent_exit() { log "exit $1"; echo "swarm.sh restart $1"; }
story_prs() { local s="${1##*/}"; log "prs $(rel "$1")"; stub_value prs "${s%.md}" | tr -d '\n'; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# restack_after — each file left in RESTACK_DIR, its name and then its text.
restack_after() {
  local f
  for f in "${RESTACK_DIR}"/*; do
    [[ -e "${f}" ]] || continue
    printf '== %s\n' "${f##*/}"; cat "${f}"
  done
}

# run_case <function> <case> — the function over a copy of the case, as one row.
run_case() {
  local fn="$1" name="$2" got calls after=-
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  : > "${CALLS}"
  PROJECT_DIR="${CASE_ROOT}"; BOARD="${CASE_ROOT}/board"; EVENTS_LOG="${CASE_ROOT}/.swarm/events.tsv"
  LEAD_DIR="${CASE_ROOT}/.swarm/lead"; LEAD_SEEN="${LEAD_DIR}/seen"; LEAD_PRS="${LEAD_DIR}/prs"
  RESTACK_DIR="${CASE_ROOT}/.swarm/restack"
  LEAD_AGENTS=""; LEAD_AGENTS_READ=1
  LEAD_AGENTS_OK="$(awk '$1 == "agents-ok" { print 1; exit }' "${CASE_ROOT}/stub")"
  LEAD_PRS_AT="$(awk '$1 == "prs-at" { print $2; exit }' "${CASE_ROOT}/stub")"
  LEAD_PRS_AT="${LEAD_PRS_AT:-0}"
  got="$("${fn}" 2>/dev/null; printf x)"; got="${got%x}"
  calls="$(LC_ALL=C sort "${CALLS}")"
  [[ "${fn}" != restack_lines ]] || { after="$(restack_after; printf x)"; after="${after%x}"; }
  printf '%s\t%s\t%s\t%s\t%s\n' "${fn}" "${name}" "$(q "${got}")" "$(q "${calls}")" "$(q "${after}")"
}

{
  for d in "${here}"/*/; do
    name="$(basename "${d}")"
    case "${name}" in
      reported-*) run_case reported_lines "${name}" ;;
      sign-*) run_case sign_blocked_lines "${name}" ;;
      restack-*) run_case restack_lines "${name}" ;;
      unsent-*) run_case unsent_lines "${name}" ;;
    esac
  done
} > "${out}"
