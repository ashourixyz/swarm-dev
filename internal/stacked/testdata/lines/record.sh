# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/merge.sh, the bash that lines.go replaces. Run it from
# anywhere, with no argument: `/bin/bash internal/stacked/testdata/lines/record.sh`.
#
# It cuts stacked_lines, stacked_child and stacked_parent out of merge.sh and runs them as they are,
# with bash's own json helper and worktree_for from bin/swarm.sh. Each <case>.stub here is one case,
# and every other read is a stub that answers from it. The stub's lines:
#   story <slug> <status> <repo>  a story file on the board, in board order (repo - for none)
#   repodir <repo> <dir>          repo_dir <repo> (- for none) is the case's folder <dir>; else it fails
#   worktree <slug>               the story's worktree is a folder
#   on <slug> <parents>           stacked_parents <slug> on (none when no such line)
#   left <slug> <parents>         stacked_parents <slug> left
#   herdr 1                       HERDR_ENV=1
#   builder <slug> <state>        builder_state <slug> (open when no such line)
#   pr <p> <json>                 gh pr list --head story/<p>'s reply ([] when no such line)
#   pr-fail <p> 1                 that gh call fails
#   fetch <branch> <rc>           fetch_branch's status for <branch> (0 when no such line)
#   ref <dir> <ref> <branch> <rc> ref_in's status for <ref> in <branch> (0 when no such line)
#   base <dir> <name>             base_for <dir>; it fails when no such line
#
# The stubs log each builder, gh, fetch, ref and base call, in order, with folders named relative to
# the case's root. Each row is <case> TAB <stdout> TAB <calls>, the last two Go-quoted without their
# quotes (\\ \" \t \n \r), as strconv.Unquote reads them. lines_test.go reads the rows, so it needs no
# bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff. A case whose run writes to stderr stops the recording.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

for f in stacked_lines stacked_child stacked_parent; do
  eval "$(cut_fn bin/lib/merge.sh "${f}")"
done
eval "$(grep -E '^(json|worktree_for)\(\) \{.*\}$' "${root}/bin/swarm.sh")"

log() { echo "$*" >> "${CALLS}"; }
rel() { printf '%s' "${1#"${CASE_ROOT}/"}"; }
# stub_value <key> <arg> — the rest of stub's first `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${STUB}"; }
# stub_value3 <key> <arg> <arg2> <arg3> — the rest of stub's first `<key> <arg> <arg2> <arg3> ...` line.
stub_value3() {
  awk -v k="$1" -v a="$2" -v b="$3" -v c="$4" \
    '$1 == k && $2 == a && $3 == b && $4 == c { sub(/^[^ ]+ [^ ]+ [^ ]+ [^ ]+ ?/, ""); print; exit }' "${STUB}"
}
stub_has() { awk -v k="$1" '$1 == k { f = 1 } END { exit !f }' "${STUB}"; }

board() { [[ "$1" == stories ]] || return 99; awk -v b="${BOARD}" '$1 == "story" { print b "/stories/" $2 ".md" }' "${STUB}"; }
fm() {
  local slug v
  slug="$(basename "$1" .md)"
  case "$2" in
    status) stub_value story "${slug}" | awk '{ print $1 }' ;;
    repo) v="$(stub_value story "${slug}" | awk '{ print $2 }')"; [[ "${v}" == - ]] || printf '%s\n' "${v}" ;;
    *) return 99 ;;
  esac
}
repo_dir() { local v; v="$(stub_value repodir "${1:--}")"; [[ -n "${v}" ]] || return 1; echo "${CASE_ROOT}/${v}"; }
stacked_parents() { stub_value "$2" "$1"; }
builder_state() { local v; log "builder $1"; v="$(stub_value builder "$1")"; echo "${v:-open}"; }
gh() {
  [[ "$1 $2 $3" == "pr list --head" ]] || return 99
  log "gh $(rel "${PWD}") ${4#story/}"
  [[ -z "$(stub_value pr-fail "${4#story/}")" ]] || return 1
  local v; v="$(stub_value pr "${4#story/}")"; printf '%s\n' "${v:-[]}"
}
fetch_branch() { local v; log "fetch $(rel "$1") $2"; v="$(stub_value fetch "$2")"; return "${v:-0}"; }
ref_in() { local v; log "ref $(rel "$1") $2 $3"; v="$(stub_value3 ref "$(rel "$1")" "$2" "$3")"; return "${v:-0}"; }
base_for() { local v; log "base $(rel "$1")"; v="$(stub_value base "$(rel "$1")")"; [[ -n "${v}" ]] || return 1; echo "${v}"; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <case> — stacked_lines over the case's stub, as one row.
run_case() {
  local name="$1" got calls d s
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls" STUB="${here}/${name}.stub"
  BOARD="${CASE_ROOT}/board"
  mkdir -p "${BOARD}/stories"
  : > "${CALLS}"
  while read -r s; do touch "${BOARD}/stories/${s}.md"; done < <(awk '$1 == "story" { print $2 }' "${STUB}")
  while read -r d; do mkdir -p "${CASE_ROOT}/${d}"; done < <(awk '$1 == "repodir" { print $3 }' "${STUB}")
  while read -r s; do
    d="$(repo_dir "$(fm "${BOARD}/stories/${s}.md" repo)")" && mkdir -p "$(worktree_for "${d}" "${s}")"
  done < <(awk '$1 == "worktree" { print $2 }' "${STUB}")
  unset HERDR_ENV
  ! stub_has herdr || export HERDR_ENV=1
  ( stacked_lines > "${tmp}/out" 2> "${tmp}/err" )
  if [[ -s "${tmp}/err" ]]; then echo "record.sh: ${name} wrote to stderr:" >&2; cat "${tmp}/err" >&2; exit 1; fi
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"
  calls="$(cat "${CALLS}"; printf x)"; calls="${calls%x}"
  printf '%s\t%s\t%s\n' "${name}" "$(q "${got}")" "$(q "${calls}")"
}

: > "${tmp}/rows"
for f in "${here}"/*.stub; do
  run_case "$(basename "${f}" .stub)" >> "${tmp}/rows"
done
mv "${tmp}/rows" "${out}"
