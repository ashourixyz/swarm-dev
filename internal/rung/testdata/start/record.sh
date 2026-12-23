# shellcheck shell=bash disable=SC2016,SC2034 # the stubs are written out quoted, for the harness to read
# record.sh — rewrites the <case>.txt files here from bin/lib/lifecycle.sh's start_rung, the bash
# start.go ports. Run it from anywhere, with no argument: `/bin/bash internal/rung/testdata/start/record.sh`.
#
# It cuts start_rung and step_up_die out of lifecycle.sh, and agent_name and worktree_for out of
# swarm.sh, and runs start_rung s1 in its own bash for each row of cases.tsv, in a fresh project. A row
# is, tab-separated, the case's name and any <key>=<value> that is not the default below:
#   trigger=rounds from=sonnet to=opus role=code tail=   the marker's first line (tail: a stalled one's reads)
#   findings=0     1: the step-up's findings file is beside the marker
#   step=          a git step's file left in the worktree's git dir (index.lock, MERGE_HEAD, ...)
#   gd=ok          fail: git cannot read the worktree
#   repo=ok        fail: repo_dir fails
#   base=ok        fail: base_for fails
#   start=ok       fail: start_agent exits 1
#   rec=1          0: start_agent records no agents.tsv line for s1
#   other=0        1: another conductor records its line during the start
#   warn=0         1: start_agent says herdr did not show the turn start
#   stop=0         1: start_agent sends its step-up a TERM
#   late=1         what rung_late returns: 0 taken, 2 unsure, 1 not taken
#   kept=0         1: shut_agent leaves CLOSE_PANE_KEPT set
#   goal=none      set or fail: PREFLIGHT_GOAL is set, and send_goal sets it or fails
# Those, with fm, story_env, git, date, handover_brief, start_agent, rung_late, shut_agent, send_goal,
# record_event, die, state_lock and state_unlock, are stubs; start_test.go's fakes say the same.
# state_lock and state_unlock are a bare mkdir and rmdir, logged as calls: the lock's own rules are
# start_test.go's Go tests.
#
# Each <case>.txt is the exit status, then stdout, stderr, the die text, events.tsv, the calls,
# agents.tsv and each file in .swarm/briefs, each under its == header, with the case's root written ROOT.
# start_test.go reads them.
#
# The recorded files came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

# cut_fn <file> <function> — the function's definition from <file>, one line or to the first `}` alone.
cut_fn() { awk -v f="$2() {" 'index($0, f) == 1 { on = 1 } on { print } on && (/^}$/ || (index($0, f) == 1 && /}$/)) { exit }' "${repo}/$1"; }
lib="${tmp}/lib.sh"
{
  cut_fn bin/lib/lifecycle.sh start_rung
  cut_fn bin/lib/lifecycle.sh step_up_die
  cut_fn bin/swarm.sh agent_name
  cut_fn bin/swarm.sh worktree_for
  grep -E '^AGENT_NAME_MAX=' "${repo}/bin/swarm.sh"
  cat <<'SH'
fm() { [[ "$2" != epic ]] || echo e1; }
repo_dir() { [[ "${C_repo}" != fail ]] || { echo "no repo at o/r"; return 1; }; echo "${ROOT}/repo"; }
story_env() { echo "FOO_TOKEN"; }
git() { [[ "${C_gd}" != fail ]] || { echo "fatal: not a git repository: $2" >&2; return 128; }; echo "${ROOT}/gd"; }
base_for() { [[ "${C_base}" != fail ]] || { echo "swarm: origin's default branch: unreachable" >&2; return 1; }; echo main; }
date() { echo 1766400000; }
handover_brief() { printf 'brief %s\n' "$*"; }
start_agent() {
  echo "start_agent $*"
  echo "start: opening $6" >&2
  [[ "${C_rec}" != 1 ]] || printf '2026-12-22\tcode-opus\t%s\tclaude\topus\thigh\tsess-2\n' "$(agent_name "$6")" >> "${AGENTS_LOG}"
  [[ "${C_other}" != 1 ]] || printf '2026-12-22\tconductor\tconduct-e2\tclaude\topus\thigh\tsess-3\n' >> "${AGENTS_LOG}"
  [[ "${C_warn}" != 1 ]] || echo "swarm: warning: herdr did not show the turn start for $6" >&2
  [[ "${C_stop}" != 1 ]] || kill -TERM $$
  [[ "${C_start}" != fail ]] || { echo "swarm: start failed: herdr refused" >&2; return 1; }
}
rung_late() { printf 'rung_late %s %s [%s]\n' "$1" "$2" "$3" >&2; return "${C_late}"; }
shut_agent() { echo "shut_agent $1" >> "${ROOT}/calls"; CLOSE_PANE_KEPT=""; [[ "${C_kept}" != 1 ]] || CLOSE_PANE_KEPT=1; }
send_goal() {
  echo "send_goal $1 $2 $3 $4" >&2
  [[ "${C_goal}" == set ]] || { echo "swarm: $1: the /goal did not set" >&2; return 1; }
}
record_event() { local IFS=$'\t'; echo "$*" >> "${ROOT}/events"; }
die() { printf '%s\n' "$*" > "${ROOT}/die"; exit 1; }
state_lock() { echo "lock $1" >> "${ROOT}/calls"; mkdir "$1"; }
state_unlock() { echo "unlock $1" >> "${ROOT}/calls"; rmdir "$1"; }
SH
} > "${lib}"
printf 'set -euo pipefail\nsource %q\nstart_rung s1\n' "${lib}" > "${tmp}/harness.sh"

# section <name> <file> — the file under its header, its root written ROOT; nothing under it when it is missing.
section() {
  local t=""
  echo "== $1"
  [[ ! -f "$2" ]] || t="$(cat "$2"; echo .)"
  t="${t%.}"; printf '%s' "${t//"${root}"/ROOT}"
}

while IFS=$'\t' read -r -a row; do
  name="${row[0]}"
  C_trigger=rounds C_from=sonnet C_to=opus C_role=code C_tail="" C_findings=0 C_step="" C_gd=ok C_repo=ok
  C_base=ok C_start=ok C_rec=1 C_other=0 C_warn=0 C_stop=0 C_late=1 C_kept=0 C_goal=none
  for kv in "${row[@]:1}"; do eval "C_${kv%%=*}=\"\${kv#*=}\""; done
  root="${tmp}/${name}"
  p="${root}/p"
  mkdir -p "${p}/.swarm/briefs" "${root}/gd"
  printf '%s %s %s %s%s\npid 4242\nclosed\n' "${C_trigger}" "${C_from}" "${C_to}" "${C_role}" "${C_tail:+ ${C_tail}}" > "${p}/.swarm/briefs/s1.step-up"
  [[ "${C_findings}" != 1 ]] || echo "- a finding" > "${p}/.swarm/briefs/s1.findings.md"
  [[ -z "${C_step}" ]] || touch "${root}/gd/${C_step}"
  printf '2026-12-20\tcode-sonnet\ts1\tclaude\tsonnet\thigh\tsess-1\n2026-12-21\tconductor\tconduct-e1\tclaude\topus\thigh\tsess-0\n' > "${p}/.swarm/agents.tsv"
  goal=""; [[ "${C_goal}" == none ]] || goal="/goal finish s1's story"
  status=0
  env ROOT="${root}" PROJECT_DIR="${p}" BOARD="${p}/docs" AGENTS_LOG="${p}/.swarm/agents.tsv" PREFLIGHT_GOAL="${goal}" \
    C_rec="${C_rec}" C_other="${C_other}" C_warn="${C_warn}" C_stop="${C_stop}" C_start="${C_start}" C_late="${C_late}" \
    C_kept="${C_kept}" C_goal="${C_goal}" C_gd="${C_gd}" C_repo="${C_repo}" C_base="${C_base}" \
    /bin/bash "${tmp}/harness.sh" > "${root}/stdout" 2> "${root}/stderr" || status=$?
  {
    echo "status ${status}"
    section stdout "${root}/stdout"
    section stderr "${root}/stderr"
    section die "${root}/die"
    section events "${root}/events"
    section calls "${root}/calls"
    section agents.tsv "${p}/.swarm/agents.tsv"
    echo "== briefs"
    for f in "${p}/.swarm/briefs"/*; do section "${f##*/}" "${f}"; done
  } > "${here}/${name}.txt"
done < "${here}/cases.tsv"
