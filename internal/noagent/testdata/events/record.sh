# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that events.go replaces. Run it
# from anywhere, with no argument: `/bin/bash internal/noagent/testdata/events/record.sh`.
#
# It cuts no_agent_events, no_review_events and review_restart_try out of lifecycle.sh, with
# NO_AGENT_STARTS beside them and EVENT_SEP and EVENT_OUTCOME_AWK out of agents.sh, and runs them as
# they are. Each folder here whose name starts with noagent-, noreview- or restart- is one case: its
# events.tsv (a case with none has no log) and its args file, the one line of words the function
# takes. For restart- cases that line is the slug and then STARTS_PER_REVIEW.
#
# It also writes starts, the NO_AGENT_STARTS it ran with, for the test to pass to Events, so the list
# keeps its one copy in the bash.
#
# Each row is <function> TAB <case> TAB <stdout>, the stdout Go-quoted without its quotes
# (\\ \" \t \n \r), as strconv.Unquote reads it. events_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a
# case, and read the diff.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

for f in no_agent_events no_review_events review_restart_try; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
eval "$(grep -E '^NO_AGENT_STARTS=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^EVENT_SEP=' "${root}/bin/lib/agents.sh")"
eval "$(grep -E '^EVENT_OUTCOME_AWK=' "${root}/bin/lib/agents.sh")"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <function> <case> — the function over the case's log and args, as one row.
run_case() {
  local fn="$1" name="$2" got args
  EVENTS_LOG="${here}/${name}/events.tsv"
  read -r -a args < "${here}/${name}/args"
  if [[ "${fn}" == review_restart_try ]]; then
    STARTS_PER_REVIEW="${args[1]}"
    got="$("${fn}" "${args[0]}"; printf x)"
  else
    got="$("${fn}" "${args[@]}"; printf x)"
  fi
  got="${got%x}"
  printf '%s\t%s\t%s\n' "${fn}" "${name}" "$(q "${got}")"
}

{
  for d in "${here}"/*/; do
    name="$(basename "${d}")"
    case "${name}" in
      noagent-*) run_case no_agent_events "${name}" ;;
      noreview-*) run_case no_review_events "${name}" ;;
      restart-*) run_case review_restart_try "${name}" ;;
    esac
  done
} > "${out}"
printf '%s\n' "${NO_AGENT_STARTS}" > "${here}/starts"
