# shellcheck shell=bash
# record.sh — rewrites expected.tsv from unpushed_lines in bin/lib/lifecycle.sh, the bash that
# unpushed.go replaces. Run it from anywhere, with no argument:
# `/bin/bash internal/leadagents/testdata/unpushed/record.sh`. Since _lead-queue runs the Go, unpushed_lines
# and REFSPEC_MAPS_AWK are gone, so run it on a checkout from before that switch, such as 2e40532f.
#
# It cuts unpushed_lines and REFSPEC_MAPS_AWK out of lifecycle.sh, within out of merge.sh, agent_kind
# and AGENT_KINDS out of build.sh, and agent_name and worktree_for out of swarm.sh, and runs them as
# they are. Each folder here is one case: a project root with board/ and swarm/, a repos/ folder of
# worktrees, and a file stub that answers the reads the function makes. The copy each case runs in
# renames swarm/ to .swarm/: git ignores every .swarm folder, so the fixtures keep theirs under another
# name. Every other read is a stub here that answers from that file or the case's own files, and logs
# its call:
#   date +%s                        stub's `now <n>`
#   list_field <name> pane_id       `pane <name> <pane>`'s pane, nothing when none
#   fm <story> <key>                the story's first <key>: line, as fm reads front matter
#   repo_dir <value>                <root>/<value>, failing for an empty value
#   git (on PATH, as within runs a program) -C <worktree> <command> ...: the worktree's git-<command>
#                                   file, failing when git-<command>.fail is there or the file is not
# `agents-ok 1` in stub sets LEAD_AGENTS_OK, and `queue <n>` CFG_queue_minutes.
#
# Each row is <case> TAB <stdout> TAB <calls>, the last two Go-quoted without their quotes
# (\\ \" \t \n \r), as strconv.Unquote reads them. <calls> is the call log's lines in the order the
# bash made them; a path in it is relative to the case's root. unpushed_test.go reads the rows, so it
# needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The globals below are read by the function cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C
unset GIT_OPTIONAL_LOCKS

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

eval "$(cut_fn bin/lib/lifecycle.sh unpushed_lines)"
eval "$(cut_fn bin/lib/merge.sh within)"
eval "$(cut_fn bin/lib/build.sh agent_kind)"
eval "$(cut_fn bin/swarm.sh agent_name)"
eval "$(grep -E '^worktree_for\(\) ' "${root}/bin/swarm.sh")"
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^AGENT_NAME_MAX=' "${root}/bin/swarm.sh")"
eval "$(grep -E '^SIGN_STATUS_WAIT=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^EVENT_SEP=' "${root}/bin/lib/agents.sh")"
eval "$(sed -n "/^REFSPEC_MAPS_AWK='/,/'\$/p" "${root}/bin/lib/lifecycle.sh")"

# The git stub: logs `git <worktree> <args> lock=<GIT_OPTIONAL_LOCKS>`, then prints the worktree's
# git-<command> file, or fails when git-<command>.fail is there.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/git" <<'GIT'
#!/bin/bash
[[ "$1" == -C ]] || exit 2
wt="$2"; shift 2
echo "git ${wt#"${CASE_ROOT}/"} $* lock=${GIT_OPTIONAL_LOCKS-unset}" >> "${CALLS}"
[[ ! -e "${wt}/git-$1.fail" ]] || exit 1
cat "${wt}/git-$1"
GIT
chmod +x "${tmp}/bin/git"
export PATH="${tmp}/bin:${PATH}"

log() { echo "$*" >> "${CALLS}"; }
rel() { printf '%s' "${1#"${CASE_ROOT}/"}"; }
# stub_value <key> <arg> — the rest of stub's `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_arg <key> — the argument of stub's first `<key> <arg>` line.
stub_arg() { awk -v k="$1" '$1 == k { print $2; exit }' "${CASE_ROOT}/stub"; }
date() { [[ "$*" == +%s ]] || exit 2; stub_arg now; }
list_field() { log "pane $1 $2"; stub_value pane "$1"; }
lead_agents() { log lead_agents; }
fm() { log "fm $(rel "$1") $2"; sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
repo_dir() { log "repo $1"; [[ -n "$1" ]] && echo "${CASE_ROOT}/$1"; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <case> — unpushed_lines over a copy of the case, as one row.
run_case() {
  local name="$1" got calls
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  : > "${CALLS}"
  BOARD="${CASE_ROOT}/board"; EVENTS_LOG="${CASE_ROOT}/.swarm/events.tsv"; LEAD_SEEN="${CASE_ROOT}/.swarm/lead/seen"
  LEAD_AGENTS=""; LEAD_AGENTS_READ=1
  LEAD_AGENTS_OK="$(awk '$1 == "agents-ok" { print 1; exit }' "${CASE_ROOT}/stub")"
  CFG_queue_minutes="$(stub_arg queue)"
  got="$(unpushed_lines 2>/dev/null; printf x)"; got="${got%x}"
  calls="$(cat "${CALLS}")"
  printf '%s\t%s\t%s\n' "${name}" "$(q "${got}")" "$(q "${calls}")"
}

{
  for d in "${here}"/*/; do
    run_case "$(basename "${d}")"
  done
} > "${out}"
