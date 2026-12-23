# shellcheck shell=bash
# record.sh — rewrites expected.tsv and kinds from bin/lib/lifecycle.sh's restart_build, the bash that
# restart.go ports. Run it from anywhere, with no argument, in a checkout whose lifecycle.sh still has
# restart_build's body (such as c9ad92228): `/bin/bash internal/restart/testdata/restart/record.sh`.
#
# It cuts restart_build and manual_marked out of lifecycle.sh, with what they run in the shell
# (agent_kind, agent_name, worktree_for, json, within, under_lead_hold and their constants), and runs
# each row of cases.tsv in a fresh project. A row is the case's name, then tab-separated key=value
# pairs that change the defaults below; in a value, \n stands for a newline and \t for a tab.
#   slug     the slug passed (rs-a)
#   mode     build, or check for restart_build <slug> check
#   lock     free, or held when another step-up holds the step lock
#   hold     none, lead:<why> for the lead's hold, fail when the holds cannot be read
#   marker   1 when .swarm/briefs/<slug>.step-up is there
#   wt       1 when the worktree ROOT/project-wt/<slug> is there
#   gitdir   ok when git rev-parse --absolute-git-dir prints ROOT/gitdir, fail when it fails
#   step     a file made in ROOT/gitdir (a git step left unfinished), - for none
#   branch   what git symbolic-ref -q --short HEAD prints (story/<slug>)
#   list     herdr agent list's stdout, fail for an exit 1, hang for a list that outlives the wait
#   agents   agents.tsv's text
#   prs      gh pr list's stdout, fail for an exit 1
#   env      story_env's names, fail for its refusal
#   ready    ok, or fail for restart_fresh_ready's refusal
#   argv     none, ok for a resume command resume_file wrote for the session, bad for any other file
#   took     1 when the session took a prompt (restart_took)
#   manual   the builder's manual mark, - for none
#   wait     SWARM_RESTART_READ_WAIT, - for unset
#   story    the story file's text, - for none
# The other reads are stubs that write a line each to the transcript: herdr's list, the two starts
# (restart_resume and restart_fresh, with their arguments and STEP_PR), restart_fresh_ready, record_event
# and die, which exits 1. After the run the transcript gets `lock: held` or `lock: free`, and `mark:
# there` or `mark: gone` for the manual mark.
#
# Each expected.tsv row is <case> TAB <status> TAB <transcript>, Go-quoted without its quotes, with the
# case's root written ROOT. restart_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a
# case, and read the diff.
# The globals below are read by the functions cut from the bash, and C_list is JSON text, never words.
# shellcheck disable=SC2034,SC2089,SC2090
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

eval "$(cut_fn bin/lib/lifecycle.sh restart_build)"
eval "$(cut_fn bin/lib/lifecycle.sh manual_marked)"
eval "$(cut_fn bin/lib/build.sh agent_kind)"
eval "$(cut_fn bin/swarm.sh agent_name)"
eval "$(cut_fn bin/swarm.sh under_lead_hold)"
eval "$(cut_fn bin/lib/merge.sh within)"
eval "$(grep -E '^worktree_for\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^json\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^LEAD_HOLD_WHY=' "${root}/bin/swarm.sh")"
eval "$(grep -E '^AGENT_NAME_MAX=' "${root}/bin/swarm.sh")"
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^HERDR_LIST_WAIT=' "${root}/bin/lib/merge.sh")"

# log <line> — a line of the transcript.
log() { printf '%s\n' "$*" >> "${tmp}/out"; }

# The stubs, over the case's fields (C_*). repo_dir gives the project for an empty repo: and fails with
# repo_dir's line for any other, a folder name with no checkout under REPOS_DIR.
die() { log "$*"; exit 1; }
exit_on_signals() { :; }
fm() { sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
# shellcheck disable=SC2016 # $0 is awk's
get_fm() {
  awk -v k="$2" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }' "$1" 2>/dev/null || true
}
step_lock() { [[ "${C_lock}" == free ]] && mkdir -p "$1"; }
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
  case "$*" in
    "-C ${WT} rev-parse --absolute-git-dir") [[ "${C_gitdir}" == ok ]] && echo "${GD}" ;;
    "-C ${WT} symbolic-ref -q --short HEAD") echo "${C_branch}" ;;
    "-C ${PROJECT_DIR} remote get-url origin") echo https://github.com/o/r ;;
    *) echo "unexpected git $*" >&2; return 99 ;;
  esac
}
# herdr and gh run under within, a perl exec, so they are programs on PATH, not functions: each reads the
# case from the environment.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/herdr" <<'STUB'
#!/bin/bash
[[ "$*" == "agent list" ]] || { echo "unexpected herdr $*" >&2; exit 99; }
printf 'herdr agent list\n' >> "${C_out}"
case "${C_list}" in
  fail) exit 1 ;;
  hang) sleep 5 ;;
  *) printf '%s' "${C_list}" ;;
esac
STUB
cat > "${tmp}/bin/gh" <<'STUB'
#!/bin/bash
[[ "$*" == "pr list -R https://github.com/o/r --head story/${C_slug} --state all --json state,url,autoMergeRequest" ]] \
  || { echo "unexpected gh $*" >&2; exit 99; }
[[ "${C_prs}" != fail ]] || exit 1
printf '%s' "${C_prs}"
STUB
chmod +x "${tmp}/bin/herdr" "${tmp}/bin/gh"
export PATH="${tmp}/bin:${PATH}" C_out="${tmp}/out"
story_env() { [[ "${C_env}" != fail ]] || { echo "story_env: bad env: line"; return 1; }; echo "${C_env}"; }
restart_fresh_ready() { log "ready $*"; [[ "${C_ready}" == ok ]] || die "restart: ready refused"; }
restart_session() {
  local f="${RESUME_DIR}/$1.argv"
  [[ "$(sed -n 1p "${f}")" == python3 && "$(sed -n 3p "${f}")" == "${RESUME_DIR}/$1.py" ]] || return 1
  sed -n 6p "${f}"
}
restart_took() { [[ "${C_took}" == 1 ]]; }
restart_resume() { log "resume $1 | $2 | $3 | $4 | $5"; }
restart_fresh() { log "fresh $1 | $2 | $3 | $4 | $5 | pr=${STEP_PR}"; }
record_event() { log "event $*"; }

# field <text> — a cases.tsv value as it stands for: \n is a newline and \t a tab.
field() { local v="$1"; v="${v//\\n/$'\n'}"; printf '%s' "${v//\\t/$'\t'}"; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

: > "${out}"
while IFS= read -r line; do
  [[ -n "${line}" && "${line}" != '#'* ]] || continue
  name="${line%%$'\t'*}"
  C_slug=rs-a C_mode=build C_lock=free C_hold=none C_marker=0 C_wt=1 C_gitdir=ok C_step=- C_branch=""
  C_list='{"result":{"agents":[{"name":"other"}]}}' C_agents="" C_prs='[]' C_env="A B" C_ready=ok C_argv=none
  C_took=1 C_manual=- C_wait=- C_story=""
  rest="${line#"${name}"}"
  while [[ -n "${rest}" ]]; do
    rest="${rest#$'\t'}"; kv="${rest%%$'\t'*}"; rest="${rest#"${kv}"}"
    v="$(field "${kv#*=}"; printf x)"; printf -v "C_${kv%%=*}" '%s' "${v%x}"
  done
  [[ -n "${C_branch}" ]] || C_branch="story/${C_slug}"
  [[ -n "${C_agents}" ]] || C_agents="2026-12-22T10:00:00Z"$'\t'"builder"$'\t'"${C_slug}"$'\t'"claude"$'\t'"opus"$'\t'"w:1"$'\t'"sess-1"$'\n'
  [[ -n "${C_story}" ]] || C_story=$'---\nkind: code\nstatus: ready\nepic: ep\n---\n'
  case_root="${tmp}/${name}"
  PROJECT_DIR="${case_root}/project"; BOARD="${PROJECT_DIR}/board"; REPOS_DIR="${case_root}/repos"
  EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"; AGENTS_LOG="${PROJECT_DIR}/.swarm/agents.tsv"
  RESUME_DIR="${case_root}/resume"; LEAD_MANUAL="${PROJECT_DIR}/.swarm/lead/manual"
  WT="$(worktree_for "${PROJECT_DIR}" "${C_slug}")"; GD="${case_root}/gitdir"
  lock="${PROJECT_DIR}/.swarm/locks/step-up-${C_slug}"
  mkdir -p "${BOARD}/stories" "${REPOS_DIR}" "${RESUME_DIR}" "${LEAD_MANUAL}" "${GD}" "${PROJECT_DIR}/.swarm/briefs"
  [[ "${C_lock}" == free ]] || mkdir -p "${lock}"
  [[ "${C_marker}" != 1 ]] || : > "${PROJECT_DIR}/.swarm/briefs/${C_slug}.step-up"
  [[ "${C_wt}" != 1 ]] || mkdir -p "${WT}"
  [[ "${C_step}" == - ]] || : > "${GD}/${C_step}"
  [[ "${C_story}" == - ]] || printf '%s' "${C_story}" > "${BOARD}/stories/${C_slug}.md"
  printf '%s' "${C_agents}" > "${AGENTS_LOG}"
  case "${C_argv}" in
    ok) printf '%s\n' python3 -I "${RESUME_DIR}/sess-1.py" claude --resume sess-2 --model opus > "${RESUME_DIR}/sess-1.argv" ;;
    bad) printf 'not a resume command\n' > "${RESUME_DIR}/sess-1.argv" ;;
  esac
  [[ "${C_manual}" == - ]] || printf '%s\n' "${C_manual}" > "${LEAD_MANUAL}/$(agent_name "${C_slug}")"
  : > "${tmp}/out"
  export C_slug C_list C_prs
  rc=0
  check=""; [[ "${C_mode}" != check ]] || check=check
  ( if [[ "${C_wait}" != - ]]; then export SWARM_RESTART_READ_WAIT="${C_wait}"; else unset SWARM_RESTART_READ_WAIT; fi
    STEP_PR=""; restart_build "${C_slug}" ${check} >> "${tmp}/out" ) 2> "${tmp}/err" || rc=$?
  if [[ -d "${lock}" ]]; then log "lock: held"; else log "lock: free"; fi
  if [[ -f "${LEAD_MANUAL}/$(agent_name "${C_slug}")" ]]; then log "mark: there"; else log "mark: gone"; fi
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  printf '%s\t%s\t%s\n' "${name}" "${rc}" "$(q "${got}")" >> "${out}"
done < "${here}/cases.tsv"
printf '%s\n' "${AGENT_KINDS}" > "${here}/kinds"
