# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that exit.go and procs.go
# replace. Run it from anywhere, with no argument: `/bin/bash internal/noagent/testdata/exit/record.sh`.
#
# It cuts no_agent_exit, no_agent_theirs, no_agent_granted, granted_merge, review_brief_url,
# no_review_pr, no_agent_busy, resend_busy, step_up_running, step_up_closed, story_prs, pr_words,
# pr_held and prs_held out of bin/lib, with worktree_for, NO_AGENT_ASKS and AGENT_NAME_MAX, and runs
# them as they are. It also writes asks and max, the NO_AGENT_ASKS and AGENT_NAME_MAX it ran with, for
# the test to pass in, so each keeps its one copy in the bash.
#
# Each folder here is one case, named for the function it runs (exit-, theirs-, granted-, brief-,
# noreviewpr-, busy-, resend- or stepup-). It is a project root: board/ for its stories, swarm/
# (renamed .swarm/ in the copy each case runs in, since git ignores every .swarm folder), repos/ for a
# repo dir and its worktrees, ps for NO_AGENT_PS, args for the function's words, and stub for the reads
# the cut functions make of the rest of swarm.sh. fm and get_fm are the item reads of board.sh's fm and
# get_fm_or_gone with no state file or snapshot. The stub's lines:
#   model <slug> <model>       builder_model <slug>
#   repo <name> <dir>          repo_dir <name> prints <case root>/<dir>; it fails for a name with none
#   origin <dir> <url>         git -C <case root>/<dir> remote get-url origin; it fails with none
#   pass <slug> <head>         review_pass <slug> <head> succeeds
#   walk <slug> <why>          money_walk's line for <slug> ("" with none)
#   stories <url> <slug>       pr_stories <url>; stories-fail <url> 1 makes it fail
#   grants <slug> <grant>...   the binary's _reader item-grants line for <slug>; grants-fail 1 fails it
#   alive <pid> 1              kill -0 <pid> succeeds
# A theirs- case's args are the slug, the status and the prs; a noreviewpr- case's the slug, wrote and
# the prs; a resend- case's the name, then 1 or - for backlog, then wait or -.
#
# Each row is <function> TAB <case> TAB <status> TAB <stdout>, the stdout Go-quoted without its quotes
# (\\ \" \t \n \r), as strconv.Unquote reads it. A theirs- case also has a pr_held row: pr_held's
# output for each of its PRs in turn, the reasons the Go test hands Theirs. A stepup- case has a row
# for step_up_running and one for step_up_closed. exit_test.go and procs_test.go read the rows, so
# they need no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>: its first line, and when that does
# not end the function, each line to the first `}` alone on a line.
cut_fn() {
  awk -v f="$2() {" 'index($0, f) == 1 { on = 1; print; if ($0 ~ /}$/) exit; next } on { print } on && /^}$/ { exit }' "${root}/$1"
}

for f in no_agent_exit no_agent_theirs no_agent_granted granted_merge review_brief_url no_review_pr \
  no_agent_busy resend_busy step_up_running step_up_closed story_prs pr_words; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
for f in pr_held prs_held; do eval "$(cut_fn bin/lib/board.sh "${f}")"; done
eval "$(cut_fn bin/swarm.sh worktree_for)"
eval "$(grep -E '^NO_AGENT_ASKS=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^AGENT_NAME_MAX=' "${root}/bin/swarm.sh")"
PR_WORDS=""

# stub_value <key> <arg> — the rest of stub's first `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }

# The item reads: fm's and get_fm_or_gone's reads of the file itself.
fm() { sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
get_fm() {
  # shellcheck disable=SC2016 # $0 is awk's
  awk -v k="$2" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }' "$1" 2>/dev/null || true
}
# The rest of swarm.sh.
builder_model() { stub_value model "$1"; }
repo_dir() { local v; v="$(stub_value repo "$1")"; [[ -n "${v}" ]] || return 1; printf '%s\n' "${CASE_ROOT}/${v}"; }
git() {
  local v
  [[ "$1" == -C && "$3 $4 $5" == "remote get-url origin" ]] || return 99
  v="$(stub_value origin "${2#"${CASE_ROOT}/"}")"
  [[ -n "${v}" ]] || return 2
  printf '%s\n' "${v}"
}
review_pass() { [[ -n "$2" && "$(stub_value pass "$1")" == "$2" ]]; }
# money_walk <slug>... — one line per slug: its stub reason, or an empty line.
money_walk() { local a; for a in "$@"; do printf '%s\n' "$(stub_value walk "${a}")"; done; }
pr_stories() { [[ -z "$(stub_value stories-fail "$1")" ]] || return 1; stub_value stories "$1"; }
binary_run() {
  local f s
  [[ "$1 $2" == "_reader item-grants" ]] || return 99
  shift 2
  [[ -z "$(awk '$1 == "grants-fail" { print 1 }' "${CASE_ROOT}/stub")" ]] || return 1
  for f in "$@"; do s="${f##*/}"; printf '%s\n' "$(stub_value grants "${s%.md}")"; done
}
kill() { [[ "$1" == -0 && -n "$(stub_value alive "$2")" ]]; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <function> <case> <words>... — the function run over the case with <words>, as one row.
row() {
  local fn="$1" name="$2" rc=0 got
  shift 2
  ( "${fn}" "$@" > "${tmp}/out" ) || rc=$?
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"
  printf '%s\t%s\t%s\t%s\n' "${fn}" "${name}" "${rc}" "$(q "${got}")"
}

# run_case <case> — every row of a copy of the case.
run_case() {
  local name="$1" a=() u prs held bl w
  export CASE_ROOT="${tmp}/${name}"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  touch "${CASE_ROOT}/stub"
  PROJECT_DIR="${CASE_ROOT}"; BOARD="${CASE_ROOT}/board"
  NO_AGENT_PS="$(cat "${CASE_ROOT}/ps" 2>/dev/null || true)"
  read -r -a a < "${CASE_ROOT}/args" || true
  case "${name}" in
    exit-*) row no_agent_exit "${name}" "${a[0]}" ;;
    theirs-*)
      prs="${a[*]:2}"
      row no_agent_theirs "${name}" "${a[0]}" "${a[1]}" "${prs}"
      held="$(for u in ${prs}; do pr_held "${u}"; done; printf x)"
      printf '%s\t%s\t0\t%s\n' pr_held "${name}" "$(q "${held%x}")" ;;
    granted-*) row no_agent_granted "${name}" "${a[0]}" ;;
    brief-*) row review_brief_url "${name}" "${a[0]}" ;;
    noreviewpr-*) row no_review_pr "${name}" "${a[0]}" "${a[1]}" "${a[*]:2}" ;;
    busy-*) row no_agent_busy "${name}" "${a[0]}" "${a[1]}" "${a[*]:2}" ;;
    resend-*)
      bl="${a[1]}"; w="${a[2]}"
      [[ "${bl}" != - ]] || bl=""
      [[ "${w}" != - ]] || w=""
      row resend_busy "${name}" "${a[0]}" "${bl}" "${w}" ;;
    stepup-*)
      row step_up_running "${name}" "${a[0]}"
      row step_up_closed "${name}" "${a[0]}" ;;
  esac
}

{
  for d in "${here}"/*/; do run_case "$(basename "${d}")"; done
} > "${out}"
printf '%s\n' "${NO_AGENT_ASKS}" > "${here}/asks"
printf '%s\n' "${AGENT_NAME_MAX}" > "${here}/max"
