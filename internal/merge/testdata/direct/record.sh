#!/usr/bin/env bash
# record.sh — records bash's direct merge (merge_pr's direct branch, with merged_state and review_required)
# and pull_forward, from this checkout's bin/lib/merge.sh, over each case in cases.json, and prints the
# cases with what bash did as JSON, which direct_test.go reads from direct.json:
#
#   bash internal/merge/testdata/direct/record.sh > internal/merge/testdata/direct/direct.json
#
# The direct branch is merge_pr's own text, cut from merge.sh between its first comment and the `fi`
# before "# Either way, CI on the merge commit on the base", and run as a function with merge_pr's locals
# set as the case says. merged_state, review_required and pull_forward are merge.sh's, and json and
# worktree_for swarm.sh's. Every other function they call (merge_lock, merge_fail, merge_landed,
# release_moved, base_moved, base_rounds, ci_gate, red_base, record_event, gh, sleep, fm, repo_dir,
# binary_run, mktemp, within) is a stub that logs its call, one line of tab-separated words, and answers
# as the case says. merge_fail and merge_landed stop the case there, as merge_pr's refusal and landed
# paths do. pull_first prints internal/merge's PullFirst, the line the binary's _pull-first prints.
# The lock is a folder in the case's temp dir, named /lock in what is recorded, and lock_held says
# whether it is still there once the case ends, its EXIT trap run.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${here%/internal/merge/testdata/direct}"
cases="${here}/cases.json"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
H=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

# shellcheck disable=SC2329 # the stubs are called by the merge.sh code a case runs
run_case() {
  local c="$1"
  set -euo pipefail
  PROJECT_DIR="${tmp}/p"; BOARD="${PROJECT_DIR}/docs"
  # shellcheck source=bin/lib/merge.sh
  source "${root}/bin/lib/merge.sh"
  eval "$(grep '^json() ' "${root}/bin/swarm.sh")"
  eval "$(grep '^worktree_for() ' "${root}/bin/swarm.sh")"
  eval "direct_branch() {
$(sed -n '/# One direct merge at a time into this repo and base/,/# Either way, CI on the merge commit on the base/p' "${root}/bin/lib/merge.sh" | sed '$d' | sed '$d')
}"
  q() { jq -r "$1 // empty" <<< "${c}"; }
  log() { local IFS=$'\t'; printf '%s\n' "$*" >> "${tmp}/calls"; }
  merge_fail() { log merge_fail "$@"; exit 1; }
  merge_landed() { log merge_landed "$1"; trap - EXIT; exit 0; }
  # Logs its name through FUNCNAME: the stub takes no project lock, so the lock scan (tests/port_locks_test.sh) must not read its log line as a take site.
  merge_lock() {
    log "${FUNCNAME[0]}" "$@"
    [[ -z "$(q .lock.why)" ]] || merge_fail "$(q .lock.why)"
    [[ -z "$(q .lock.landed)" ]] || merge_landed "$(q .lock.landed)"
    mkdir "${tmp}/lock"; MERGE_LOCK="${tmp}/lock"
  }
  release_moved() { log release_moved "$@"; [[ -z "$(q .release_moved)" ]] || merge_fail "$(q .release_moved)"; }
  base_moved() {
    log base_moved "$@"
    [[ -z "$(q .base_moved.why)" ]] || merge_fail "$(q .base_moved.why)"
    [[ -z "$(q .base_moved.count)" ]] || { BASE_BEHIND="$(q .base_moved.count)"; return 1; }
  }
  # base_rounds as the case's rounds say: a wait that frees the lock, a retake, a look that lands, a
  # refusal (with its hold), BASE_LANDED, and the head it leaves.
  base_rounds() {
    log base_rounds "${head}" "${lock}"
    BASE_LANDED=""
    [[ "$(q .rounds.free)" != true ]] || { rm -rf "${lock}"; lock=""; trap - EXIT; }
    # shellcheck disable=SC2064 # the path is fixed now, as merge_pr sets its trap
    [[ "$(q .rounds.retake)" != true ]] || { mkdir "${tmp}/lock"; lock="${tmp}/lock"; trap "rm -rf '${lock}'" EXIT; }
    [[ -z "$(q .rounds.look)" ]] || merge_landed "$(q .rounds.look)"
    [[ -z "$(q .rounds.why)" ]] || merge_fail "$(q .rounds.why)" ${hold:+"hold=${hold}"}
    [[ "$(q .rounds.landed)" != true ]] || BASE_LANDED=1
    head="$(q .rounds.head)"; head="${head:-${H}}"
  }
  ci_gate() {
    log ci_gate "$@"
    [[ "$(jq -r .admin_check.ok <<< "${c}")" != false ]] || { printf '%s' "$(q .admin_check.why)"; return 1; }
  }
  red_base() { log red_base "$@"; [[ -z "$(q .red_base)" ]] || merge_fail "$(q .red_base)"; }
  pull_first() { sed -n 's/^const PullFirst = "\(.*\)"$/\1/p' "${root}/internal/merge/basemoved.go"; }
  record_event() { log record_event "$@"; }
  sleep() { log sleep "$@"; }
  # gh answers gh pr merge, merged_state's reads (in turn, the last one again once they run out) and
  # review_required's read. A read is a number (that exit, nothing printed) or a string (printed, exit 0).
  gh() {
    log gh "$@"
    local i r
    case "$1 $2 $*" in
      "pr merge "*) printf '%s' "$(q .merge.out)"; printf '%s' "$(q .merge.err)" >&2; return "$(jq -r '.merge.rc // 0' <<< "${c}")" ;;
      "pr view "*reviewDecision*) printf '%s' "$(q .decision.out)"; return "$(jq -r '.decision.rc // 0' <<< "${c}")" ;;
      "pr view "*)
        i="$(cat "${tmp}/reads")"; echo $((i + 1)) > "${tmp}/reads"
        r="$(jq -c --argjson i "${i}" '.reads | .[[$i, length - 1] | min]' <<< "${c}")"
        if [[ "${r}" =~ ^[0-9]+$ ]]; then return "${r}"; fi
        jq -j . <<< "${r}" ;;
      *) echo "record.sh: unexpected gh $*" >&2; return 99 ;;
    esac
  }
  fm() { echo r; }
  repo_dir() { [[ "$(q .repo_dir_fail)" != true ]] || return 1; echo "${tmp}/src/r"; }
  binary_run() { log binary_run "$@"; printf '%s' "$(q .pull.out)"; return "$(jq -r '.pull.rc // 0' <<< "${c}")"; }
  mktemp() { [[ "$(q .mktemp_fail)" != true ]] || return 1; command mktemp "$@"; }
  within() { log within "$1" "${@:4:3}"; cp "$7" "${tmp}/msg"; printf '%s' "$(q .tell.out)"; return "$(jq -r '.tell.rc // 0' <<< "${c}")"; }
  SWARM_HOME="${root}"
  MERGE_TARGET=the-story; url=https://github.com/o/r/pull/7; repo=o/r; n=7; base=main; head="${H}"
  if [[ "$(q .kind)" == pull ]]; then
    mkdir -p "${BOARD}/stories"
    [[ "$(q .story)" != true ]] || : > "${BOARD}/stories/the-story.md"
    pull_forward "${H}" bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb story/the-story
    return 0
  fi
  only="$(q .route)"; method=squash; CFG_merge_admin=off; admin=()
  [[ "$(q .admin)" != true ]] || { CFG_merge_admin=on; admin=(--admin); }
  hold="$(q .rounds.hold)"; lock=""; before=""; why=""; ran=1; state=""; oid=""
  unset SWARM_MERGE_READ_WAIT
  direct_branch
}

n="$(jq length "${cases}")"
for ((i = 0; i < n; i++)); do
  rm -rf "${tmp}/p" "${tmp}/lock" "${tmp}/calls" "${tmp}/msg"; : > "${tmp}/calls"; echo 0 > "${tmp}/reads"
  c="$(jq -c ".[${i}]" "${cases}")"
  # Run as a command of its own, never under || or if, where bash would ignore set -e inside it.
  set +e; ( run_case "${c}" ) > "${tmp}/out" 2> "${tmp}/err"; rc=$?; set -e
  # A stub or the cut branch that broke is a harness error, never a want: stderr holds only the json
  # helper's Python tracebacks, which name this machine's paths, and is not recorded.
  if grep -qE "unbound variable|command not found|record.sh:|syntax error" "${tmp}/err"; then cat "${tmp}/err" >&2; exit 1; fi
  held=false; [[ ! -d "${tmp}/lock" ]] || held=true
  msg=""; [[ ! -f "${tmp}/msg" ]] || msg="$(cat "${tmp}/msg"; echo .)"
  norm() { sed -e "s#${tmp}##g" "$1"; }
  jq -n --argjson c "${c}" --argjson rc "${rc}" --arg out "$(norm "${tmp}/out"; echo .)" \
    --arg calls "$(norm "${tmp}/calls")" --arg msg "${msg}" \
    --argjson held "${held}" \
    '$c + {want: {rc: $rc, stdout: ($out | rtrimstr(".")),
      calls: ($calls | split("\n") | map(select(. != ""))), lock_held: $held, msg: ($msg | rtrimstr("."))}}'
done | jq -s .
