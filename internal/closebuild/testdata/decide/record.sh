# shellcheck shell=bash
# record.sh — rewrites expected.tsv, kinds and namemax from bin/lib/lifecycle.sh's failed_build and
# impossible_refused, the bash that decide.go replaced. Run it from anywhere, with no argument, in a
# checkout whose lifecycle.sh still has both, from before swarm.sh close ran in the binary (such as
# e1bdad44): `/bin/bash internal/closebuild/testdata/decide/record.sh`.
#
# It cuts the two functions out of lifecycle.sh, with what they run in the shell (agent_kind,
# agent_name, json, BUILD_MERGING, AGENT_KINDS, AGENT_NAME_MAX), and runs each row of cases.tsv in a
# fresh project. A cases.tsv row is, tab-separated:
#   rule     f for failed_build, i for impossible_refused
#   case     the case's name
#   slug     the name passed
#   drop     1 sets CLOSE_DROP
#   pane     1 when herdr lists the slug's builder in one of the project's panes
#   origin   ok when git -C <repo> remote get-url origin prints https://github.com/o/r, fail when it fails
#   gh_exit  gh pr list's exit status
#   gh_out   what gh pr list prints on stdout
#   gh_err   what gh pr list prints on stderr
#   story    the story file's text, or - for no story file
# In gh_err and story, \n stands for a newline; a field that is - is empty (but story's, as above).
# Fields an i row does not read are -.
# The other reads are stubs: fm is fm's sed and get_fm is get_fm's awk, as bash reads an item with no
# board state file; agent_field answers w:p1 for the slug's agent name when pane is 1; repo_dir gives
# the project for an empty repo: and fails with repo_dir's line for any other; git and gh answer only
# the one call failed_build makes, and fail any other.
#
# Python's traceback, which the json helper prints on stderr when it raises, is left out of the rows.
#
# Each expected.tsv row is <rule> TAB <case> TAB <status> TAB <stdout> TAB <stderr>, the last two
# Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them, with the case's
# root written ROOT. decide_test.go reads the rows, so it needs no bash.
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

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}`
# alone on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

eval "$(cut_fn bin/lib/lifecycle.sh failed_build)"
eval "$(cut_fn bin/lib/lifecycle.sh impossible_refused)"
eval "$(cut_fn bin/lib/build.sh agent_kind)"
eval "$(cut_fn bin/swarm.sh agent_name)"
eval "$(grep -E '^json\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^BUILD_MERGING=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^AGENT_NAME_MAX=' "${root}/bin/swarm.sh")"

# The stubs, over the case's fields (C_*).
fm() { sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
# shellcheck disable=SC2016 # $0 is awk's
get_fm() {
  awk -v k="$2" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }' "$1" 2>/dev/null || true
}
agent_field() { if [[ "${C_pane}" == 1 && "$1" == "$(agent_name "${C_slug}")" && "$2" == pane_id ]]; then echo w:p1; fi; }
repo_dir() {
  if [[ -z "$1" ]]; then echo "${PROJECT_DIR}"; return 0; fi
  echo "no repo at ${REPOS_DIR}/$1"; return 1
}
git() {
  [[ "$*" == "-C ${PROJECT_DIR} remote get-url origin" ]] || { echo "unexpected git $*" >&2; return 99; }
  if [[ "${C_origin}" == ok ]]; then echo https://github.com/o/r; return 0; fi
  echo "error: No such remote 'origin'" >&2; return 2
}
gh() {
  [[ "$*" == "pr list -R https://github.com/o/r --head story/${C_slug} --state all --json number,state,url,autoMergeRequest,headRefOid" ]] \
    || { echo "unexpected gh $*" >&2; return 99; }
  printf '%s' "${C_gh_out}"; printf '%s' "${C_gh_err}" >&2
  return "${C_gh_exit}"
}

# field <text> — a cases.tsv field as it stands for: - is empty, and \n is a newline.
field() { local v="$1"; [[ "${v}" != - ]] || v=""; printf '%s' "${v//\\n/$'\n'}"; }

# untrace — stdin without the traceback the json helper's Python prints when it raises: its
# Traceback line, the indented lines under it and the exception's line. The Go raises none.
untrace() {
  awk '/^Traceback / { t = 1; next } t && /^ / { next } t { t = 0; next } { print }'
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

: > "${out}"
while IFS=$'\t' read -r rule name C_slug drop C_pane C_origin C_gh_exit gh_out gh_err story; do
  [[ "${rule}" != '#'* ]] || continue
  C_gh_out="$(field "${gh_out}"; printf x)"; C_gh_out="${C_gh_out%x}"
  C_gh_err="$(field "${gh_err}"; printf x)"; C_gh_err="${C_gh_err%x}"
  case_root="${tmp}/${rule}-${name}"
  PROJECT_DIR="${case_root}/project"; BOARD="${PROJECT_DIR}/board"; REPOS_DIR="${case_root}/repos"
  mkdir -p "${BOARD}/stories" "${REPOS_DIR}"
  if [[ "${story}" != - ]]; then field "${story}" > "${BOARD}/stories/${C_slug}.md"; fi
  CLOSE_DROP=""; [[ "${drop}" != 1 ]] || CLOSE_DROP=1
  rc=0
  if [[ "${rule}" == f ]]; then
    ( failed_build "${C_slug}" ) > "${tmp}/out" 2> "${tmp}/err" || rc=$?
  else
    ( impossible_refused "${C_slug}" ) > "${tmp}/out" 2> "${tmp}/err" || rc=$?
  fi
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  err="$(untrace < "${tmp}/err"; printf x)"; err="${err%x}"; err="${err//${case_root}/ROOT}"
  printf '%s\t%s\t%s\t%s\t%s\n' "${rule}" "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" >> "${out}"
done < "${here}/cases.tsv"
printf '%s\n' "${AGENT_KINDS}" > "${here}/kinds"
printf '%s\n' "${AGENT_NAME_MAX}" > "${here}/namemax"
