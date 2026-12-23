# shellcheck shell=bash
# record.sh — rewrites expected.tsv and kinds from bin/lib/lifecycle.sh's step_up_story, the bash that
# story.go replaced. Run it from anywhere, with no argument, in a checkout whose lifecycle.sh still has
# its body, from before step_up_story ran the binary (such as a0060f02e):
# `/bin/bash internal/stepup/testdata/story/record.sh`.
#
# It cuts step_up_story out of lifecycle.sh, with what it runs in the shell (agent_kind, worktree_for,
# json, under_lead_hold, LEAD_HOLD_NONE, AGENT_KINDS), and runs each row of cases.tsv in a fresh
# project. A cases.tsv row is, tab-separated:
#   case     the case's name
#   slug     the name passed
#   hold     none for no lead hold, lead:<why> for one, fail when the holds cannot be read
#   origin   ok when git -C <project> remote get-url origin prints https://github.com/o/r, fail when it fails
#   wt       1 when the story's worktree, ROOT/project-wt/<slug>, is there
#   gh_exit  gh pr list's exit status
#   gh_out   what gh pr list prints on stdout
#   story    the story file's text, or - for no story file
# In story, \n stands for a newline; a field that is - is empty (but story's, as above).
# The other reads are stubs: fm is fm's sed and get_fm is get_fm's awk, as bash reads an item with no
# board state file; die prints its line on stdout and exits 1; _hold --why (binary_run's) answers from
# the hold field, exiting 3 (the binary's holdFailed) for fail; repo_dir gives the project for an empty
# repo: and fails with repo_dir's line for any other; git and gh answer only the one call step_up_story
# makes, and fail any other. gh's stderr says gh-said, which step_up_story drops.
#
# Python's traceback, which the json helper prints on stderr when it raises, is left out of the rows.
#
# Each expected.tsv row is <case> TAB <status> TAB <stdout> TAB <stderr>, the last two Go-quoted
# without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them, with the case's root written
# ROOT. On a pass stdout is STEP_SRC, STEP_PR and STEP_PRS, a line each. story_test.go reads the rows,
# so it needs no bash.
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

eval "$(cut_fn bin/lib/lifecycle.sh step_up_story)"
eval "$(cut_fn bin/lib/build.sh agent_kind)"
eval "$(cut_fn bin/swarm.sh under_lead_hold)"
eval "$(grep -E '^worktree_for\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^json\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^LEAD_HOLD_WHY=' "${root}/bin/swarm.sh")"
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"

# The stubs, over the case's fields (C_*).
die() { printf '%s\n' "$*"; exit 1; }
fm() { sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
# shellcheck disable=SC2016 # $0 is awk's
get_fm() {
  awk -v k="$2" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }' "$1" 2>/dev/null || true
}
binary_run() {
  [[ "$*" == "_hold --why ${C_slug}" ]] || { echo "unexpected binary_run $*" >&2; return 99; }
  case "${C_hold}" in
    none) return "${LEAD_HOLD_NONE}" ;;
    fail) return 3 ;;
    lead:*) echo "${C_hold#lead:}" ;;
  esac
}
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
  [[ "$*" == "pr list -R https://github.com/o/r --head story/${C_slug} --state all --json state,url,autoMergeRequest" ]] \
    || { echo "unexpected gh $*" >&2; return 99; }
  printf '%s' "${C_gh_out}"; echo gh-said >&2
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
while IFS=$'\t' read -r name C_slug C_hold C_origin wt C_gh_exit gh_out story; do
  [[ "${name}" != '#'* ]] || continue
  C_gh_out="$(field "${gh_out}"; printf x)"; C_gh_out="${C_gh_out%x}"
  case_root="${tmp}/${name}"
  PROJECT_DIR="${case_root}/project"; BOARD="${PROJECT_DIR}/board"; REPOS_DIR="${case_root}/repos"
  EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
  mkdir -p "${BOARD}/stories" "${REPOS_DIR}"
  [[ "${wt}" != 1 ]] || mkdir -p "$(worktree_for "${PROJECT_DIR}" "${C_slug}")"
  if [[ "${story}" != - ]]; then field "${story}" > "${BOARD}/stories/${C_slug}.md"; fi
  rc=0
  ( STEP_SRC="" STEP_PR="" STEP_PRS=""; step_up_story "${C_slug}"
    printf '%s\n' "${STEP_SRC}" "${STEP_PR}" "${STEP_PRS}" ) > "${tmp}/out" 2> "${tmp}/err" || rc=$?
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  err="$(untrace < "${tmp}/err"; printf x)"; err="${err%x}"; err="${err//${case_root}/ROOT}"
  printf '%s\t%s\t%s\t%s\n' "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" >> "${out}"
done < "${here}/cases.tsv"
printf '%s\n' "${AGENT_KINDS}" > "${here}/kinds"
